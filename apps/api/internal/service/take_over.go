package service

import (
	"context"
	"errors"
	"strings"
)

// Handing over a workspace whose owner is gone, for the operator (ADR-100).

var (
	// ErrNewOwnerNotMember: only one of the workspace's people can take it over.
	ErrNewOwnerNotMember = errors.New("they aren't a member of the workspace")
	// ErrNewOwnerDisabled: a disabled account couldn't use it.
	ErrNewOwnerDisabled = errors.New("their account is disabled")
	// ErrOwnerJustChanged: the workspace changed hands meanwhile.
	ErrOwnerJustChanged = errors.New("the workspace just got another owner: look again")
)

// Takeover is what handing over a workspace does: who has it, and who gets it.
type Takeover struct {
	Workspace Workspace
	From, To  Member
}

// TakeoverService hands over workspaces whose owner is gone.
type TakeoverService struct {
	members *MemberService
	users   UserStore
}

// NewTakeoverService returns a TakeoverService.
func NewTakeoverService(members *MemberService, users UserStore) *TakeoverService {
	return &TakeoverService{members: members, users: users}
}

// Preview finds the workspace with slug, its owner and the member with
// email, and changes nothing. ErrNoChange if they own it already.
func (s *TakeoverService) Preview(ctx context.Context, slug, email string) (Takeover, error) {
	d := &s.members.d
	ws, err := d.Workspaces.store.GetBySlug(ctx, slug)
	if err != nil {
		return Takeover{}, err
	}
	t := Takeover{Workspace: ws}
	// LockLive for the names it brings; outside a transaction it holds nothing.
	if t.From, err = d.Members.LockLive(ctx, ws.ID, ws.OwnerID); err != nil {
		return t, err
	}
	user, err := s.users.GetUserByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		return t, err
	}
	if user.Disabled {
		return t, ErrNewOwnerDisabled
	}
	if user.ID == ws.OwnerID {
		return t, ErrNoChange
	}
	t.To, err = d.Members.LockLive(ctx, ws.ID, user.ID)
	if errors.Is(err, ErrMembershipNotFound) {
		return t, ErrNewOwnerNotMember
	}
	return t, err
}

// TakeOver makes t.To the owner in place of t.From, who becomes an admin, as
// TransferOwnership does but without the owner. Any member will do: there may
// be no admin left. The audit log names actorLabel.
func (s *TakeoverService) TakeOver(ctx context.Context, t *Takeover, actorLabel string) error {
	m := s.members
	by := roleChanger{label: actorLabel}
	id := t.Workspace.ID
	return m.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		from, to, err := m.lockPair(ctx, id, t.From.UserID, t.To.UserID)
		switch {
		case errors.Is(err, ErrMemberNotFound):
			return ErrNewOwnerNotMember
		case errors.Is(err, ErrWorkspaceForbidden) || (err == nil && from.Role != RoleOwner):
			return ErrOwnerJustChanged
		case err != nil:
			return err
		}
		was := to
		if to.Role != RoleAdmin {
			// Ends the vault grants and old links a promotion does.
			if err := m.setRole(ctx, id, by, &to, RoleAdmin); err != nil {
				return err
			}
			to.Role = RoleAdmin
		}
		if err := m.swapOwner(ctx, &t.Workspace, by, &from, &to); err != nil {
			return err
		}
		return m.notifyRole(ctx, id, nil, &was, RoleOwner)
	})
}
