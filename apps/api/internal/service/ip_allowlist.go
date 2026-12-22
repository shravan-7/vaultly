package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// IP allowlists (Slice 12.3, ADR-083): a workspace can be limited to IP
// ranges, for people and service accounts separately. Authorize applies them,
// so every request that acts in the workspace is checked. The client's IP is
// the one the trusted-proxy rules decide (ADR-020).

// MaxIPRanges is how many ranges each list may have: they're read on every
// request.
const MaxIPRanges = 100

// AuditWorkspaceIPAllowlistChanged: the ranges changed; metadata has the old
// and new ones.
const AuditWorkspaceIPAllowlistChanged = "workspace.ip_allowlist_changed"

// IP allowlist errors.
var (
	// ErrIPAllowlistLocksOut: the caller's own address isn't in the new list.
	ErrIPAllowlistLocksOut = errors.New("the IP allowlist leaves out the caller")
	// ErrTooManyIPRanges: more than MaxIPRanges in a list.
	ErrTooManyIPRanges = errors.New("too many IP ranges")
)

// IPNotAllowedError: the caller is a member, but not from this address.
type IPNotAllowedError struct {
	IP string
	// Owned names the workspace that keeps its owner from deleting their
	// account from here.
	Owned string
}

func (e *IPNotAllowedError) Error() string { return "IP address not allowed: " + e.IP }

// InvalidIPRangeError: Value is neither an address nor a range.
type InvalidIPRangeError struct {
	Value string
	// ServiceAccounts: it was in their list, not people's.
	ServiceAccounts bool
}

func (e *InvalidIPRangeError) Error() string { return fmt.Sprintf("invalid IP range %q", e.Value) }

// IPAllowlist is where a workspace may be used from. An empty list is
// anywhere.
type IPAllowlist struct {
	People          []netip.Prefix
	ServiceAccounts []netip.Prefix
}

type serviceAccountCallerKey struct{}

// AsServiceAccount returns ctx marked as a service account's request, which
// Authorize checks against the service accounts' list.
func AsServiceAccount(ctx context.Context) context.Context {
	return context.WithValue(ctx, serviceAccountCallerKey{}, true)
}

// check returns an IPNotAllowedError unless the request's address is in the
// caller's list. An unknown address is in no list.
func (l *IPAllowlist) check(ctx context.Context) error {
	ranges := l.People
	if ctx.Value(serviceAccountCallerKey{}) != nil {
		ranges = l.ServiceAccounts
	}
	ip := RequestInfoFrom(ctx).IP
	if inRanges(ip, ranges) {
		return nil
	}
	return &IPNotAllowedError{IP: ip}
}

func inRanges(ip string, ranges []netip.Prefix) bool {
	if len(ranges) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap().WithZone("")
	return slices.ContainsFunc(ranges, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// parseIPRanges reads addresses and CIDR ranges as someone types them. An
// address is a range of one, and host bits are dropped (10.0.0.7/24 is
// 10.0.0.0/24).
func parseIPRanges(raw []string) ([]netip.Prefix, error) {
	if len(raw) > MaxIPRanges {
		return nil, ErrTooManyIPRanges
	}
	out := make([]netip.Prefix, 0, len(raw))
	for _, r := range raw {
		p, err := parseIPRange(strings.TrimSpace(r))
		if err != nil {
			return nil, &InvalidIPRangeError{Value: r}
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

func parseIPRange(s string) (netip.Prefix, error) {
	if !strings.Contains(s, "/") {
		addr, err := netip.ParseAddr(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		addr = addr.Unmap()
		return addr.WithZone("").Prefix(addr.BitLen())
	}
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	// ::ffff:10.0.0.0/104 is 10.0.0.0/8 to whoever wrote it; an IPv4 client
	// would never match it as written.
	if p.Addr().Is4In6() {
		if p.Bits() < 96 {
			return netip.Prefix{}, errIPv4InIPv6
		}
		p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
	}
	return p.Masked(), nil
}

var errIPv4InIPv6 = errors.New("wider than the IPv4 addresses in IPv6")

// IPRangeStrings writes ranges as CIDRs.
func IPRangeStrings(ranges []netip.Prefix) []string {
	out := make([]string, len(ranges))
	for i := range ranges {
		out[i] = ranges[i].String()
	}
	return out
}

// CheckIP returns an IPNotAllowedError unless the workspace may be used from
// the request's address, for what a signed link opens without a sign-in.
func (s *WorkspaceService) CheckIP(ctx context.Context, workspaceID uuid.UUID) error {
	ws, err := s.store.GetByID(ctx, workspaceID)
	if err != nil {
		return err
	}
	return ws.IPAllowlist.check(ctx)
}

// GetIPAllowlist returns where the workspace may be used from, for its owner
// and admins.
func (s *WorkspaceService) GetIPAllowlist(ctx context.Context, userID, workspaceID uuid.UUID) (IPAllowlist, error) {
	ws, err := s.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return IPAllowlist{}, err
	}
	if !ws.Role.ManagesWorkspace() {
		return IPAllowlist{}, ErrForbidden
	}
	return ws.IPAllowlist, nil
}

// SetIPAllowlist replaces both lists. Only the owner may: an admin could
// otherwise lock the owner out. People's list must include the address this
// request comes from, so the owner can't lock themselves out by mistake.
func (s *WorkspaceService) SetIPAllowlist(ctx context.Context, userID, workspaceID uuid.UUID, people, serviceAccounts []string) (IPAllowlist, error) {
	ws, err := s.authorizeOwner(ctx, userID, workspaceID)
	if err != nil {
		return IPAllowlist{}, err
	}
	var next IPAllowlist
	if next.People, err = parseIPRanges(people); err != nil {
		return IPAllowlist{}, err
	}
	if next.ServiceAccounts, err = parseIPRanges(serviceAccounts); err != nil {
		if bad := (*InvalidIPRangeError)(nil); errors.As(err, &bad) {
			bad.ServiceAccounts = true
		}
		return IPAllowlist{}, err
	}
	if !inRanges(RequestInfoFrom(ctx).IP, next.People) {
		return IPAllowlist{}, ErrIPAllowlistLocksOut
	}
	err = s.changeIPAllowlist(ctx, ws.ID, &next, &AuditEvent{ActorID: actor(userID)})
	return next, err
}

// ClearIPAllowlist lets the workspace with slug be used from anywhere again,
// for the operator, named actorLabel in its audit log: the way back when its
// owner's address changed. ErrNoChange if it wasn't limited.
func (s *WorkspaceService) ClearIPAllowlist(ctx context.Context, slug, actorLabel string) (Workspace, error) {
	ws, err := s.store.GetBySlug(ctx, slug)
	if err != nil {
		return Workspace{}, err
	}
	if len(ws.IPAllowlist.People)+len(ws.IPAllowlist.ServiceAccounts) == 0 {
		return ws, ErrNoChange
	}
	err = s.changeIPAllowlist(ctx, ws.ID, &IPAllowlist{}, &AuditEvent{ActorLabel: actorLabel})
	return ws, err
}

// changeIPAllowlist stores next and records it as by's event. The workspace
// is locked and read again: a person must still own it, and the record says
// what was really there before.
func (s *WorkspaceService) changeIPAllowlist(ctx context.Context, id uuid.UUID, next *IPAllowlist, by *AuditEvent) error {
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		ws, err := s.store.Lock(ctx, id)
		if err != nil {
			return err
		}
		if by.ActorID != nil && ws.OwnerID != *by.ActorID {
			return ErrForbidden
		}
		before := ws.IPAllowlist
		if slices.Equal(before.People, next.People) && slices.Equal(before.ServiceAccounts, next.ServiceAccounts) {
			return nil
		}
		if err := s.store.SetIPAllowlist(ctx, id, next); err != nil {
			return err
		}
		by.WorkspaceID, by.Action = id, AuditWorkspaceIPAllowlistChanged
		by.ResourceType, by.ResourceID, by.ResourceLabel = ResourceWorkspace, actor(id), ws.Name
		by.Metadata = map[string]any{
			metaFrom: map[string]any{"people": IPRangeStrings(before.People), "serviceAccounts": IPRangeStrings(before.ServiceAccounts)},
			metaTo:   map[string]any{"people": IPRangeStrings(next.People), "serviceAccounts": IPRangeStrings(next.ServiceAccounts)},
		}
		return s.audit.Record(ctx, by)
	})
}
