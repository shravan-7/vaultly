package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Grant expiry (Slice 3.3, ADR-046). Access ends at a grant's expiry through
// can_open_vault() alone; the vault_access:expire job is housekeeping. Every
// minute it warns of grants ending within the hour, then revokes the ones
// that ran out, ends the share links they left behind, marks the requests
// that made them expired, and tells the person. A stalled worker delays the
// cleanup and the emails, never the lockout.

// grantExpiryBatch is how many grants one transaction of the job handles.
const grantExpiryBatch = 100

// metaPreviousExpiresAt is a changed grant's old expiry in vault.access_changed.
const metaPreviousExpiresAt = "previousExpiresAt"

// EndingGrant is a grant the expiry job is warning of or expiring, with what
// its email and audit event name.
type EndingGrant struct {
	VaultGrant
	VaultName     string
	WorkspaceName string
	Email         string
	// Notify is false when the vault or workspace is gone: the grant still
	// ends, but nobody is emailed about it.
	Notify bool
}

// VaultAccessEmailKind says which grant expiry email to send.
type VaultAccessEmailKind string

// Grant expiry emails.
const (
	// VaultAccessEmailEnding: the grant ends within the hour.
	VaultAccessEmailEnding VaultAccessEmailKind = "ending"
	// VaultAccessEmailEnded: the grant ran out.
	VaultAccessEmailEnded VaultAccessEmailKind = "ended"
)

// VaultAccessEmail tells a member or viewer about their grant's expiry.
type VaultAccessEmail struct {
	Kind          VaultAccessEmailKind
	To            string
	VaultID       uuid.UUID
	VaultName     string
	WorkspaceName string
	ExpiresAt     time.Time
}

// VaultAccessMailer queues grant expiry emails (the sealing outbox, ADR-040).
type VaultAccessMailer interface {
	SendVaultAccessEmail(ctx context.Context, e *VaultAccessEmail) error
}

// ExpireGrants is the vault_access:expire job: it warns of the grants
// ending within the hour, then expires the ones that ran out. Running it
// twice, or in two workers at once, handles each grant once: warnings are
// claimed with a guarded update, and expiry takes each grant's row lock,
// skipping the ones another run holds.
func (s *VaultAccessService) ExpireGrants(ctx context.Context) error {
	warned, warnErr := s.warnEnding(ctx)
	expired, err := s.expireDue(ctx)
	s.d.Log.Info("vault access expiry", zap.Int("warned", warned), zap.Int("expired", expired))
	return errors.Join(warnErr, err)
}

// warnEnding claims and emails the warnings, a batch at a time. A claim is
// committed before its email is queued, so a grant is never warned of
// twice; an email that fails to queue is logged and not retried.
func (s *VaultAccessService) warnEnding(ctx context.Context) (int, error) {
	total := 0
	for {
		var batch []EndingGrant
		err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
			var claimErr error
			if batch, claimErr = s.d.Grants.ClaimWarnings(ctx, grantExpiryBatch); claimErr != nil {
				return claimErr
			}
			for i := range batch {
				if notifyErr := s.notify(ctx, &batch[i], false); notifyErr != nil {
					return notifyErr
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		for i := range batch {
			s.email(ctx, &batch[i], VaultAccessEmailEnding)
		}
		total += len(batch)
		if len(batch) < grantExpiryBatch {
			return total, nil
		}
	}
}

// expireDue expires the grants that ran out, a batch per transaction, and
// emails each person once their batch has committed.
func (s *VaultAccessService) expireDue(ctx context.Context) (int, error) {
	total := 0
	for {
		var batch []EndingGrant
		err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
			due, lockErr := s.d.Grants.LockDue(ctx, grantExpiryBatch)
			if lockErr != nil {
				return lockErr
			}
			for i := range due {
				if expireErr := s.expire(ctx, &due[i]); expireErr != nil {
					return expireErr
				}
			}
			batch = due
			return nil
		})
		if err != nil {
			return total, err
		}
		for i := range batch {
			if batch[i].Notify {
				s.email(ctx, &batch[i], VaultAccessEmailEnded)
			}
		}
		total += len(batch)
		if len(batch) < grantExpiryBatch {
			return total, nil
		}
	}
}

// expire ends g, which is locked and past its expiry, inside the caller's
// transaction: it revokes the grant and the share links its holder made
// into the vault (they can no longer open it), moves the request that made
// it to expired, and records vault.access_expired with the system as actor.
func (s *VaultAccessService) expire(ctx context.Context, g *EndingGrant) error {
	if err := s.d.Grants.Revoke(ctx, g.ID); err != nil {
		return err
	}
	vaultID := g.VaultID
	links, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, g.WorkspaceID, nil, g.UserID,
		ShareRevokeFilter{VaultID: &vaultID, LostAccessOnly: true}, ShareRevokedVaultAccessExpired)
	if err != nil {
		return err
	}
	meta := map[string]any{
		metaUserID: g.UserID.String(), metaEmail: g.Email, metaExpiresAt: formatExpiry(g.ExpiresAt),
		metaRevokedShareLinks: links,
	}
	if g.AccessRequestID != nil {
		meta[metaAccessRequestID] = g.AccessRequestID.String()
		if _, err := s.d.Grants.ExpireRequest(ctx, *g.AccessRequestID); err != nil {
			return err
		}
	}
	v := Vault{ID: g.VaultID, WorkspaceID: g.WorkspaceID, Name: g.VaultName}
	if err := s.record(ctx, &v, nil, AuditVaultAccessExpired, meta); err != nil {
		return err
	}
	if !g.Notify {
		return nil
	}
	return s.notify(ctx, g, true)
}

// notify tells g's holder in the app that their access ends soon, or has
// ended, inside the caller's transaction.
func (s *VaultAccessService) notify(ctx context.Context, g *EndingGrant, ended bool) error {
	return s.d.Notifications.Notify(ctx, &NewNotification{
		Kind: NotifyAccessExpiring, WorkspaceID: &g.WorkspaceID, SubjectID: &g.VaultID,
		Data: NotificationData{VaultID: &g.VaultID, VaultName: g.VaultName, ExpiresAt: g.ExpiresAt, Ended: ended},
	}, g.UserID)
}

// email queues a grant expiry email, unless the person turned it off. A
// failure is logged: the grant's state has already changed, and the person
// sees it in the app.
func (s *VaultAccessService) email(ctx context.Context, g *EndingGrant, kind VaultAccessEmailKind) {
	if s.d.Mailer == nil || g.ExpiresAt == nil {
		return
	}
	if s.d.Notifications.MutedEmails(ctx, NotifyAccessExpiring, g.UserID)[g.UserID] {
		return
	}
	if err := s.d.Mailer.SendVaultAccessEmail(ctx, &VaultAccessEmail{
		Kind: kind, To: g.Email, VaultID: g.VaultID, VaultName: g.VaultName,
		WorkspaceName: g.WorkspaceName, ExpiresAt: *g.ExpiresAt,
	}); err != nil {
		s.d.Log.Warn("vault access: queue email", zap.String("kind", string(kind)), zap.Error(err))
	}
}

// Change extends or shortens a live grant: until expiresAt, or permanent
// (nil). The warning is re-armed for the new end. A grant that has already
// run out can't be changed (ErrVaultGrantNotFound): its access has ended,
// and giving it back is a new grant. When an access request made the grant,
// the request's recorded expiry follows.
func (s *VaultAccessService) Change(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, expiresAt *time.Time) (VaultGrantView, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return VaultGrantView{}, err
	}
	if expiryErr := s.checkExpiry(expiresAt); expiryErr != nil {
		return VaultGrantView{}, expiryErr
	}
	var view VaultGrantView
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		v, txErr := s.d.Vaults.Get(ctx, workspaceID, vaultID)
		if txErr != nil {
			return txErr
		}
		m, txErr := s.lockMember(ctx, workspaceID, userID)
		if errors.Is(txErr, ErrMemberNotFound) {
			return ErrVaultGrantNotFound
		}
		if txErr != nil {
			return txErr
		}
		g, txErr := s.d.Grants.LockUnrevoked(ctx, vaultID, userID)
		if txErr != nil {
			return txErr
		}
		if !grantLive(&g, s.d.Now()) {
			return ErrVaultGrantNotFound
		}
		changed, txErr := s.d.Grants.SetExpiry(ctx, g.ID, expiresAt)
		if txErr != nil {
			return txErr
		}
		if g.AccessRequestID != nil {
			if reqErr := s.d.Grants.SetRequestExpiry(ctx, *g.AccessRequestID, expiresAt); reqErr != nil {
				return reqErr
			}
		}
		view = VaultGrantView{VaultGrant: changed, Email: m.Email, FullName: m.FullName, AvatarURL: m.AvatarURL, Role: m.Role}
		return s.record(ctx, &v, actor(a.UserID), AuditVaultAccessChanged, map[string]any{
			metaUserID: userID.String(), metaEmail: m.Email,
			metaExpiresAt: formatExpiry(expiresAt), metaPreviousExpiresAt: formatExpiry(g.ExpiresAt),
		})
	})
	if err != nil {
		return VaultGrantView{}, err
	}
	return view, nil
}
