package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
)

// Asking for a secret (ADR-092): a link someone without an account sends one
// with, once, into a vault. It gives them nothing to read.

// Secret request errors.
var (
	// ErrSecretRequestNotFound: no such request, or a malformed token.
	ErrSecretRequestNotFound = errors.New("secret request not found")
	// ErrSecretRequestEnded: it was answered or withdrawn, ran out, or whoever
	// asked can't put secrets in the vault any more.
	ErrSecretRequestEnded = errors.New("secret request ended")
)

// Secret request audit actions and resource type.
const (
	AuditSecretRequestCreated   = "secret_request.created"
	AuditSecretRequestAnswered  = "secret_request.answered"
	AuditSecretRequestWithdrawn = "secret_request.withdrawn"
	ResourceSecretRequest       = "secret_request"
	// requestSender names the person without an account in the audit log.
	requestSender = "someone with the link"

	secretRequestMessageMax = 500
)

// SecretRequest is a secret someone asked for.
type SecretRequest struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	VaultID     uuid.UUID
	Type        SecretType
	Label       string
	Message     string
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	ExpiresAt   time.Time

	VaultName string
	AskerName string
	// WorkspaceName, AskerEmail and Usable are loaded by token only. The email
	// is for telling them; the page never shows it.
	WorkspaceName string
	AskerEmail    string
	Usable        bool
}

// NewSecretRequest is a request to insert.
type NewSecretRequest struct {
	WorkspaceID uuid.UUID
	VaultID     uuid.UUID
	Type        SecretType
	Label       string
	Message     string
	TokenHash   string
	CreatedBy   uuid.UUID
	ExpiresAt   time.Time
}

// SecretRequestPage is one page of the requests still waiting.
type SecretRequestPage struct {
	Requests []SecretRequest
	Total    int
}

// SecretRequestStore is the persistence port for secret requests. createdBy,
// when set, narrows a call to one person's.
type SecretRequestStore interface {
	Create(ctx context.Context, rec *NewSecretRequest) (SecretRequest, error)
	// ByToken returns the request, or ErrSecretRequestNotFound.
	ByToken(ctx context.Context, tokenHash string) (SecretRequest, error)
	// Answer marks it answered, or ErrSecretRequestEnded.
	Answer(ctx context.Context, id uuid.UUID) error
	ListOpen(ctx context.Context, workspaceID, viewerID uuid.UUID, createdBy *uuid.UUID, limit, offset int) (SecretRequestPage, error)
	// Withdraw ends one that is waiting, or ErrSecretRequestNotFound.
	Withdraw(ctx context.Context, workspaceID, id uuid.UUID, createdBy *uuid.UUID) (SecretRequest, error)
}

// SecretReceivedEmail tells whoever asked that their secret came. It names the
// vault, not the secret (ADR-046 §6).
type SecretReceivedEmail struct {
	To            string
	VaultID       uuid.UUID
	SecretID      uuid.UUID
	VaultName     string
	WorkspaceName string
}

// SecretReceivedMailer queues the email (the sealing outbox, ADR-040).
type SecretReceivedMailer interface {
	SendSecretReceivedEmail(ctx context.Context, e *SecretReceivedEmail) error
}

// SecretRequestService asks for secrets and takes them in.
type SecretRequestService struct {
	d *SecretRequestDeps
}

// SecretRequestDeps are SecretRequestService's collaborators.
type SecretRequestDeps struct {
	Requests SecretRequestStore
	Secrets  *SecretService
	Vaults   VaultGate
	Audit    AuditRecorder
	Tx       Transactor
	Notify   *NotificationService
	Mailer   SecretReceivedMailer
	Log      *zap.Logger
	// Disabled goes with share links: the operator wants no links that work
	// without an account.
	Disabled bool
}

// NewSecretRequestService returns a SecretRequestService.
func NewSecretRequestService(d *SecretRequestDeps) *SecretRequestService {
	return &SecretRequestService{d: d}
}

// SecretRequestInput is what someone asks for.
type SecretRequestInput struct {
	Type    SecretType
	Label   string
	Message string
	TTL     string // one of ShareTTLs
}

// CreatedSecretRequest is a new request and its link's token, which is
// returned once.
type CreatedSecretRequest struct {
	Request SecretRequest
	Token   string
}

// Create asks for a secret, to go into a vault the caller can add secrets to.
func (s *SecretRequestService) Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in SecretRequestInput) (CreatedSecretRequest, error) {
	if s.d.Disabled {
		return CreatedSecretRequest{}, ErrSharingDisabled
	}
	if err := openVault(ctx, s.d.Vaults, workspaceID, vaultID, PermEditSecrets); err != nil {
		return CreatedSecretRequest{}, err
	}
	if _, ok := secretSchemas[in.Type]; !ok {
		return CreatedSecretRequest{}, invalidField("type", "must be one of: %s", oneOf(SecretTypes))
	}
	label, err := normalizeSecretLabel(in.Label)
	if err != nil {
		return CreatedSecretRequest{}, err
	}
	message := strings.TrimSpace(in.Message)
	if utf8.RuneCountInString(message) > secretRequestMessageMax {
		return CreatedSecretRequest{}, invalidField("message", "must be at most %d characters", secretRequestMessageMax)
	}
	ttl, ok := ShareTTLs[in.TTL]
	if !ok {
		return CreatedSecretRequest{}, invalidField("ttl", "must be one of: 1h, 24h, 7d")
	}
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return CreatedSecretRequest{}, fmt.Errorf("generate secret request token: %w", err)
	}
	var made SecretRequest
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		var createErr error
		made, createErr = s.d.Requests.Create(ctx, &NewSecretRequest{
			WorkspaceID: workspaceID, VaultID: vaultID, Type: in.Type, Label: label, Message: message,
			TokenHash: token.Hash, CreatedBy: userID, ExpiresAt: token.ExpiresAt,
		})
		if createErr != nil {
			return createErr
		}
		return s.record(ctx, &made, actor(userID), AuditSecretRequestCreated, map[string]any{
			metaType: in.Type, metaExpiresAt: made.ExpiresAt.UTC().Format(time.RFC3339),
		})
	})
	return CreatedSecretRequest{Request: made, Token: token.Plain}, err
}

// List returns the requests still waiting, newest first: the caller's own, and
// for owners and admins everyone's, into vaults they can open.
func (s *SecretRequestService) List(ctx context.Context, workspaceID uuid.UUID, limit, offset int) (SecretRequestPage, error) {
	a, err := requirePermission(ctx, workspaceID, PermEditSecrets)
	if err != nil {
		return SecretRequestPage{}, err
	}
	return s.d.Requests.ListOpen(ctx, workspaceID, a.UserID, ownRequestsOnly(&a), limit, offset)
}

// Withdraw ends a request: its link stops working. Someone else's answers as
// not found, as for share links (ADR-042).
func (s *SecretRequestService) Withdraw(ctx context.Context, workspaceID, id uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermEditSecrets)
	if err != nil {
		return err
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		r, withdrawErr := s.d.Requests.Withdraw(ctx, workspaceID, id, ownRequestsOnly(&a))
		if withdrawErr != nil {
			return withdrawErr
		}
		return s.record(ctx, &r, actor(a.UserID), AuditSecretRequestWithdrawn, map[string]any{})
	})
}

func ownRequestsOnly(a *Actor) *uuid.UUID {
	if a.Role.Can(PermManageShareLinks) {
		return nil
	}
	return &a.UserID
}

// Inspect returns what someone with the link may know: what is asked for, and
// by whom.
func (s *SecretRequestService) Inspect(ctx context.Context, token string) (SecretRequest, error) {
	hash, err := opaquetoken.Hash(token)
	if err != nil || len(token) != 64 {
		return SecretRequest{}, ErrSecretRequestNotFound
	}
	r, err := s.d.Requests.ByToken(ctx, hash)
	if err != nil {
		return SecretRequest{}, err
	}
	if s.d.Disabled || !r.Usable {
		return SecretRequest{}, ErrSecretRequestEnded
	}
	return r, nil
}

// Answer puts what was sent into the vault, as a secret of whoever asked, and
// tells them. A request takes one answer.
func (s *SecretRequestService) Answer(ctx context.Context, token string, fields SecretFields) error {
	r, err := s.Inspect(ctx, token)
	if err != nil {
		return err
	}
	rec, err := s.d.Secrets.prepare(r.WorkspaceID, r.VaultID, r.CreatedBy, &SecretInput{
		Type: r.Type, Label: r.Label, Fields: fields,
	})
	if err != nil {
		return err
	}
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		// First, so two answers at once make one secret.
		if answerErr := s.d.Requests.Answer(ctx, r.ID); answerErr != nil {
			return answerErr
		}
		created, createErr := s.d.Secrets.store.Create(ctx, rec)
		if createErr != nil {
			return createErr
		}
		if recErr := s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: r.WorkspaceID, ActorLabel: requestSender, Action: AuditSecretCreated,
			ResourceType: ResourceSecret, ResourceID: actor(created.ID), ResourceLabel: created.Label,
			Metadata: map[string]any{metaType: created.Type, metaVersion: created.CurrentVersion, metaVaultID: r.VaultID.String()},
		}); recErr != nil {
			return recErr
		}
		if recErr := s.record(ctx, &r, nil, AuditSecretRequestAnswered, map[string]any{"secretId": created.ID.String()}); recErr != nil {
			return recErr
		}
		return s.d.Notify.Notify(ctx, &NewNotification{
			Kind: NotifySecretReceived, WorkspaceID: &r.WorkspaceID, SubjectID: &created.ID,
			Data: NotificationData{VaultID: &r.VaultID, VaultName: r.VaultName, SecretID: &created.ID},
		}, r.CreatedBy)
	})
	if err != nil {
		return err
	}
	s.email(ctx, &r, rec.ID)
	return nil
}

// email tells whoever asked, once the secret is stored. One that can't be
// queued is logged: the app has told them too.
func (s *SecretRequestService) email(ctx context.Context, r *SecretRequest, secretID uuid.UUID) {
	if s.d.Notify.MutedEmails(ctx, NotifySecretReceived, r.CreatedBy)[r.CreatedBy] {
		return
	}
	if err := s.d.Mailer.SendSecretReceivedEmail(ctx, &SecretReceivedEmail{
		To: r.AskerEmail, VaultID: r.VaultID, SecretID: secretID, VaultName: r.VaultName, WorkspaceName: r.WorkspaceName,
	}); err != nil {
		s.d.Log.Warn("secret request: queue received email", zap.Error(err))
	}
}

func (s *SecretRequestService) record(ctx context.Context, r *SecretRequest, by *uuid.UUID, action string, meta map[string]any) error {
	meta[metaVaultID] = r.VaultID.String()
	e := &AuditEvent{
		WorkspaceID: r.WorkspaceID, ActorID: by, Action: action,
		ResourceType: ResourceSecretRequest, ResourceID: actor(r.ID), ResourceLabel: r.Label, Metadata: meta,
	}
	if by == nil {
		e.ActorLabel = requestSender
	}
	return s.d.Audit.Record(ctx, e)
}
