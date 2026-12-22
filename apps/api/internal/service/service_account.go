package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Service accounts (Slice 8.1, ADR-065): a workspace's non-person members,
// for scripts, CI jobs and servers. Each is a users row of kind "service"
// that can't sign in; it reads (and, as a member, writes) the vaults it is
// granted with tokens.

// Audit actions for service accounts and their tokens.
const (
	AuditServiceAccountCreated      = "service_account.created"
	AuditServiceAccountRenamed      = "service_account.renamed"
	AuditServiceAccountRoleChanged  = "service_account.role_changed"
	AuditServiceAccountDeleted      = "service_account.deleted"
	AuditServiceAccountTokenCreated = "service_account.token_created"
	AuditServiceAccountTokenRevoked = "service_account.token_revoked"

	// ResourceServiceAccount is the audit resource type.
	ResourceServiceAccount = "service_account"
)

// Audit metadata keys.
const (
	metaTokenID       = AuditMetaTokenID
	metaTokenName     = "tokenName"
	metaRevokedTokens = "revokedTokens"
)

// AuditMetaTokenID names, in an audit entry's metadata, the token a
// service account acted with, or the token an entry is about.
const AuditMetaTokenID = "tokenId"

// ServiceAccountEmailDomain is the domain of every service account's
// address. .invalid never resolves (RFC 6761), so no mail reaches anyone,
// and the outbox drops mail to it before queueing.
const ServiceAccountEmailDomain = "service-accounts.vaultly.invalid"

// IsServiceAccountEmail reports whether addr is a service account's.
func IsServiceAccountEmail(addr string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(addr)), "@"+ServiceAccountEmailDomain)
}

// Service token format: the prefix, then 32 random bytes in base64url. The
// prefix lets secret scanners and the auth middleware tell a token from a
// JWT; ServiceTokenShownPrefix characters are kept to tell tokens apart.
const (
	ServiceTokenPrefix      = "vlt_"
	serviceTokenBytes       = 32
	ServiceTokenShownPrefix = len(ServiceTokenPrefix) + 8
)

// Limits.
const (
	ServiceAccountNameMax   = 100
	ServiceTokenNameMax     = 100
	ServiceTokenMaxLive     = 25
	ServiceTokenMaxLifetime = 366 * 24 * time.Hour
)

var (
	// ErrServiceAccountNotFound: no live service account with that id here.
	ErrServiceAccountNotFound = errors.New("service account not found")
	// ErrServiceAccountName: the name is empty or too long.
	ErrServiceAccountName = errors.New("invalid service account name")
	// ErrServiceAccountNameTaken: another live account here has the name.
	ErrServiceAccountNameTaken = errors.New("service account name taken")
	// ErrServiceAccountRole: service accounts are members or readers.
	ErrServiceAccountRole = errors.New("invalid service account role")
	// ErrServiceTokenName: the token's name is empty or too long.
	ErrServiceTokenName = errors.New("invalid token name")
	// ErrServiceTokenExpiry: the expiry is past or more than a year away.
	ErrServiceTokenExpiry = errors.New("invalid token expiry")
	// ErrServiceTokenLimit: the account already has ServiceTokenMaxLive.
	ErrServiceTokenLimit = errors.New("too many live tokens")
	// ErrServiceTokenNotFound: no unrevoked token with that id here.
	ErrServiceTokenNotFound = errors.New("token not found")
	// ErrInvalidServiceToken: the bearer value isn't a working token.
	ErrInvalidServiceToken = errors.New("invalid service token")
)

// ServiceAccount is a service account as its list and page show it.
type ServiceAccount struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	Name          string
	Role          WorkspaceRole
	CreatedAt     time.Time
	CreatedByName string
	LiveTokens    int
	VaultGrants   int
	LastUsedAt    *time.Time
}

// ServiceToken is one of an account's tokens, never its value.
type ServiceToken struct {
	ID               uuid.UUID
	ServiceAccountID uuid.UUID
	WorkspaceID      uuid.UUID
	Name             string
	Prefix           string
	ExpiresAt        *time.Time
	LastUsedAt       *time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
	CreatedByName    string
}

// NewServiceToken is a token to store: its hash, never its value.
type NewServiceToken struct {
	ServiceAccountID uuid.UUID
	WorkspaceID      uuid.UUID
	Name             string
	Hash             []byte
	Prefix           string
	ExpiresAt        *time.Time
	CreatedBy        uuid.UUID
}

// ServiceTokenIdentity is who a working token acts as.
type ServiceTokenIdentity struct {
	TokenID          uuid.UUID
	ServiceAccountID uuid.UUID
	WorkspaceID      uuid.UUID
}

// ServiceAccountStore persists service accounts and their tokens.
type ServiceAccountStore interface {
	// Create adds the account's user, its service_accounts row and its
	// membership, in the caller's transaction.
	Create(ctx context.Context, workspaceID uuid.UUID, name string, role WorkspaceRole, createdBy uuid.UUID) (uuid.UUID, error)
	List(ctx context.Context, workspaceID uuid.UUID) ([]ServiceAccount, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (ServiceAccount, error)
	// Lock holds a live account until the transaction ends;
	// ErrServiceAccountNotFound if there is none.
	Lock(ctx context.Context, workspaceID, id uuid.UUID) error
	NameTaken(ctx context.Context, workspaceID uuid.UUID, name string, except uuid.UUID) (bool, error)
	Rename(ctx context.Context, id uuid.UUID, name string) error
	SetRole(ctx context.Context, workspaceID, id uuid.UUID, role WorkspaceRole) error
	// Delete revokes its tokens and grants, ends its membership and
	// soft-deletes it, returning how many tokens and grants it ended.
	Delete(ctx context.Context, workspaceID, id uuid.UUID) (tokens, grants int, err error)
	CreateToken(ctx context.Context, t *NewServiceToken) (ServiceToken, error)
	ListTokens(ctx context.Context, workspaceID, id uuid.UUID) ([]ServiceToken, error)
	// RevokeToken: ErrServiceTokenNotFound unless an unrevoked token.
	RevokeToken(ctx context.Context, workspaceID, id, tokenID uuid.UUID) (ServiceToken, error)
	// Authenticate: ErrInvalidServiceToken unless the hash is a working
	// token's.
	Authenticate(ctx context.Context, hash []byte) (ServiceTokenIdentity, error)
	// Touch records the token's use, at most once a minute.
	Touch(ctx context.Context, tokenID uuid.UUID) error
}

// ServiceAccountService manages service accounts. Owners and admins (who
// manage members) do it, and only as people: a token holds none of these
// permissions.
type ServiceAccountService struct {
	store ServiceAccountStore
	tx    Transactor
	audit AuditRecorder
	now   func() time.Time
}

// NewServiceAccountService wires the service.
func NewServiceAccountService(store ServiceAccountStore, tx Transactor, audit AuditRecorder) *ServiceAccountService {
	return &ServiceAccountService{store: store, tx: tx, audit: audit, now: time.Now}
}

// ServiceAccountDetail is an account with its tokens.
type ServiceAccountDetail struct {
	ServiceAccount
	Tokens []ServiceToken
}

// CreatedServiceToken is a new token and, this once, its value.
type CreatedServiceToken struct {
	ServiceToken
	Value string
}

func cleanName(raw string, maxLen int, bad error) (string, error) { //nolint:unparam // each kind has its own limit, equal for now
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" || utf8.RuneCountInString(name) > maxLen {
		return "", bad
	}
	return name, nil
}

func validServiceAccountRole(r WorkspaceRole) bool {
	return slices.Contains(ServiceAccountRoles, r)
}

// List returns the workspace's live service accounts.
func (s *ServiceAccountService) List(ctx context.Context, workspaceID uuid.UUID) ([]ServiceAccount, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return nil, err
	}
	return s.store.List(ctx, workspaceID)
}

// Get returns one account and its tokens.
func (s *ServiceAccountService) Get(ctx context.Context, workspaceID, id uuid.UUID) (ServiceAccountDetail, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return ServiceAccountDetail{}, err
	}
	sa, err := s.store.Get(ctx, workspaceID, id)
	if err != nil {
		return ServiceAccountDetail{}, err
	}
	tokens, err := s.store.ListTokens(ctx, workspaceID, id)
	if err != nil {
		return ServiceAccountDetail{}, err
	}
	return ServiceAccountDetail{ServiceAccount: sa, Tokens: tokens}, nil
}

// Create adds a service account with role member or reader. It starts with
// no tokens and no vault grants.
func (s *ServiceAccountService) Create(ctx context.Context, workspaceID uuid.UUID, rawName string, role WorkspaceRole) (ServiceAccount, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return ServiceAccount{}, err
	}
	name, err := cleanName(rawName, ServiceAccountNameMax, ErrServiceAccountName)
	if err != nil {
		return ServiceAccount{}, err
	}
	if !validServiceAccountRole(role) {
		return ServiceAccount{}, ErrServiceAccountRole
	}
	var id uuid.UUID
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if nameErr := s.checkName(ctx, workspaceID, name, uuid.Nil); nameErr != nil {
			return nameErr
		}
		var createErr error
		id, createErr = s.store.Create(ctx, workspaceID, name, role, a.UserID)
		if createErr != nil {
			return createErr
		}
		return s.record(ctx, workspaceID, a.UserID, id, name, AuditServiceAccountCreated, map[string]any{metaRole: string(role)})
	})
	if err != nil {
		return ServiceAccount{}, err
	}
	return s.store.Get(ctx, workspaceID, id)
}

func (s *ServiceAccountService) checkName(ctx context.Context, workspaceID uuid.UUID, name string, except uuid.UUID) error {
	taken, err := s.store.NameTaken(ctx, workspaceID, name, except)
	if err != nil {
		return err
	}
	if taken {
		return ErrServiceAccountNameTaken
	}
	return nil
}

// ServiceAccountUpdate is a rename, a role change, or both.
type ServiceAccountUpdate struct {
	Name *string
	Role *WorkspaceRole
}

// Update renames an account or changes its role. A role change applies to
// its next request.
func (s *ServiceAccountService) Update(ctx context.Context, workspaceID, id uuid.UUID, in ServiceAccountUpdate) (ServiceAccount, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return ServiceAccount{}, err
	}
	var name string
	if in.Name != nil {
		if name, err = cleanName(*in.Name, ServiceAccountNameMax, ErrServiceAccountName); err != nil {
			return ServiceAccount{}, err
		}
	}
	if in.Role != nil && !validServiceAccountRole(*in.Role) {
		return ServiceAccount{}, ErrServiceAccountRole
	}
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		return s.apply(ctx, a.UserID, workspaceID, id, name, in.Role)
	})
	if err != nil {
		return ServiceAccount{}, err
	}
	return s.store.Get(ctx, workspaceID, id)
}

// apply makes an update inside the caller's transaction: name "" keeps the
// name, role nil keeps the role.
func (s *ServiceAccountService) apply(ctx context.Context, actorID, workspaceID, id uuid.UUID, name string, role *WorkspaceRole) error {
	if err := s.store.Lock(ctx, workspaceID, id); err != nil {
		return err
	}
	before, err := s.store.Get(ctx, workspaceID, id)
	if err != nil {
		return err
	}
	if name != "" && name != before.Name {
		if renameErr := s.rename(ctx, actorID, &before, name); renameErr != nil {
			return renameErr
		}
	}
	if role == nil || *role == before.Role {
		return nil
	}
	if roleErr := s.store.SetRole(ctx, workspaceID, id, *role); roleErr != nil {
		return roleErr
	}
	return s.record(ctx, workspaceID, actorID, id, currentName(name, before.Name), AuditServiceAccountRoleChanged,
		map[string]any{metaFrom: string(before.Role), metaTo: string(*role)})
}

// currentName is the account's name after an update: the new one if given.
func currentName(updated, before string) string {
	if updated != "" {
		return updated
	}
	return before
}

func (s *ServiceAccountService) rename(ctx context.Context, actorID uuid.UUID, before *ServiceAccount, name string) error {
	if err := s.checkName(ctx, before.WorkspaceID, name, before.ID); err != nil {
		return err
	}
	if err := s.store.Rename(ctx, before.ID, name); err != nil {
		return err
	}
	return s.record(ctx, before.WorkspaceID, actorID, before.ID, name, AuditServiceAccountRenamed,
		map[string]any{metaFrom: before.Name, metaTo: name})
}

// Delete ends an account: its tokens stop working at once, its grants are
// revoked and it leaves the workspace. Its audit entries keep its name.
func (s *ServiceAccountService) Delete(ctx context.Context, workspaceID, id uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.Lock(ctx, workspaceID, id); err != nil {
			return err
		}
		sa, err := s.store.Get(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		tokens, grants, err := s.store.Delete(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		return s.record(ctx, workspaceID, a.UserID, id, sa.Name, AuditServiceAccountDeleted,
			map[string]any{metaRole: string(sa.Role), metaRevokedTokens: tokens, metaRevokedVaultGrants: grants})
	})
}

// CreateToken mints a token for the account. Its value is returned this
// once; only its SHA-256 is stored. expiresAt nil means it never expires.
func (s *ServiceAccountService) CreateToken(ctx context.Context, workspaceID, id uuid.UUID, rawName string, expiresAt *time.Time) (CreatedServiceToken, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return CreatedServiceToken{}, err
	}
	name, err := cleanName(rawName, ServiceTokenNameMax, ErrServiceTokenName)
	if err != nil {
		return CreatedServiceToken{}, err
	}
	now := s.now()
	if expiresAt != nil && (!expiresAt.After(now) || expiresAt.Sub(now) > ServiceTokenMaxLifetime) {
		return CreatedServiceToken{}, ErrServiceTokenExpiry
	}
	value, hash, err := newServiceTokenValue()
	if err != nil {
		return CreatedServiceToken{}, err
	}
	t := NewServiceToken{
		ServiceAccountID: id, WorkspaceID: workspaceID, Name: name, Hash: hash,
		Prefix: value[:ServiceTokenShownPrefix], ExpiresAt: expiresAt, CreatedBy: a.UserID,
	}
	var created ServiceToken
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var mintErr error
		created, mintErr = s.mint(ctx, &t)
		return mintErr
	})
	if err != nil {
		return CreatedServiceToken{}, err
	}
	return CreatedServiceToken{ServiceToken: created, Value: value}, nil
}

// mint stores t inside the caller's transaction, under the live-token cap,
// and records it.
func (s *ServiceAccountService) mint(ctx context.Context, t *NewServiceToken) (ServiceToken, error) {
	if err := s.store.Lock(ctx, t.WorkspaceID, t.ServiceAccountID); err != nil {
		return ServiceToken{}, err
	}
	sa, err := s.store.Get(ctx, t.WorkspaceID, t.ServiceAccountID)
	if err != nil {
		return ServiceToken{}, err
	}
	if sa.LiveTokens >= ServiceTokenMaxLive {
		return ServiceToken{}, ErrServiceTokenLimit
	}
	created, err := s.store.CreateToken(ctx, t)
	if err != nil {
		return ServiceToken{}, err
	}
	meta := map[string]any{metaTokenID: created.ID.String(), metaTokenName: t.Name}
	if t.ExpiresAt != nil {
		meta[metaExpiresAt] = t.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return created, s.record(ctx, t.WorkspaceID, t.CreatedBy, t.ServiceAccountID, sa.Name, AuditServiceAccountTokenCreated, meta)
}

// RevokeToken stops one token at once.
func (s *ServiceAccountService) RevokeToken(ctx context.Context, workspaceID, id, tokenID uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermManageMembers)
	if err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.Lock(ctx, workspaceID, id); err != nil {
			return err
		}
		sa, err := s.store.Get(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		t, err := s.store.RevokeToken(ctx, workspaceID, id, tokenID)
		if err != nil {
			return err
		}
		return s.record(ctx, workspaceID, a.UserID, id, sa.Name, AuditServiceAccountTokenRevoked,
			map[string]any{metaTokenID: t.ID.String(), metaTokenName: t.Name})
	})
}

func (s *ServiceAccountService) record(ctx context.Context, workspaceID, actorID, id uuid.UUID, name, action string, meta map[string]any) error {
	return s.audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(actorID), Action: action,
		ResourceType: ResourceServiceAccount, ResourceID: actor(id), ResourceLabel: name,
		Metadata: meta,
	})
}

// newServiceTokenValue returns a fresh token and its SHA-256.
func newServiceTokenValue() (value string, hash []byte, err error) {
	b := make([]byte, serviceTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	value = ServiceTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return value, HashServiceToken(value), nil
}

// HashServiceToken is how a token is stored and looked up.
func HashServiceToken(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

// LooksLikeServiceToken reports whether a bearer value is meant as a
// service token rather than a JWT.
func LooksLikeServiceToken(bearer string) bool {
	return strings.HasPrefix(bearer, ServiceTokenPrefix)
}

// serviceTokenLen is a minted value's length: the prefix and 32 bytes in
// unpadded base64url.
var serviceTokenLen = len(ServiceTokenPrefix) + base64.RawURLEncoding.EncodedLen(serviceTokenBytes)

// wellFormedServiceToken reports whether bearer could have been minted:
// anything else is refused without hashing or a database lookup.
func wellFormedServiceToken(bearer string) bool {
	if len(bearer) != serviceTokenLen || !strings.HasPrefix(bearer, ServiceTokenPrefix) {
		return false
	}
	for _, c := range bearer[len(ServiceTokenPrefix):] {
		ok := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

// ServiceTokenAuthenticator checks a bearer service token on each request.
type ServiceTokenAuthenticator struct {
	store ServiceAccountStore
}

// NewServiceTokenAuthenticator wires the authenticator.
func NewServiceTokenAuthenticator(store ServiceAccountStore) *ServiceTokenAuthenticator {
	return &ServiceTokenAuthenticator{store: store}
}

// Authenticate returns who a working token acts as, and records its use.
// Anything else is ErrInvalidServiceToken.
func (a *ServiceTokenAuthenticator) Authenticate(ctx context.Context, bearer string) (ServiceTokenIdentity, error) {
	if !wellFormedServiceToken(bearer) {
		return ServiceTokenIdentity{}, ErrInvalidServiceToken
	}
	id, err := a.store.Authenticate(ctx, HashServiceToken(bearer))
	if err != nil {
		return ServiceTokenIdentity{}, err
	}
	if err := a.store.Touch(ctx, id.TokenID); err != nil {
		return ServiceTokenIdentity{}, err
	}
	return id, nil
}
