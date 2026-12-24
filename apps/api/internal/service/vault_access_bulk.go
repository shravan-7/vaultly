package service

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Limits on one GrantMany: every pair is a grant, made in one transaction.
const (
	GrantManyMaxPeople = 50
	GrantManyMaxVaults = 20
)

// GrantManyResult says what a GrantMany did, in pairs of a person and a vault.
type GrantManyResult struct {
	Granted int
	// Already could be opened, and were left as they are.
	Already int
}

// GrantMany gives each person access to each vault, permanently or until
// expiresAt, all or none. A pair with a live grant keeps it, whenever that
// ends, and owners and admins need none.
func (s *VaultAccessService) GrantMany(ctx context.Context, workspaceID uuid.UUID, userIDs, vaultIDs []uuid.UUID, expiresAt *time.Time) (GrantManyResult, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return GrantManyResult{}, err
	}
	if expiryErr := s.checkExpiry(expiresAt); expiryErr != nil {
		return GrantManyResult{}, expiryErr
	}
	// People are locked in the order of their ids, so two of these at once
	// can't each hold who the other waits for.
	userIDs, vaultIDs = sortedOnce(userIDs), sortedOnce(vaultIDs)
	var out GrantManyResult
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		out = GrantManyResult{}
		vaults := make([]Vault, len(vaultIDs))
		for i, id := range vaultIDs {
			v, getErr := s.d.Vaults.Get(ctx, workspaceID, id)
			if getErr != nil {
				return getErr
			}
			vaults[i] = v
		}
		members := make([]Member, len(userIDs))
		for i, id := range userIDs {
			m, lockErr := s.lockMember(ctx, workspaceID, id)
			if lockErr != nil {
				return lockErr
			}
			members[i] = m
		}
		for i := range members {
			n, grantErr := s.grantAll(ctx, vaults, &members[i], a.UserID, expiresAt)
			if grantErr != nil {
				return grantErr
			}
			out.Granted += n
			out.Already += len(vaults) - n
		}
		return nil
	})
	if err != nil {
		return GrantManyResult{}, err
	}
	return out, nil
}

// sortedOnce returns ids in order, each once.
func sortedOnce(ids []uuid.UUID) []uuid.UUID {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(ids)
}

// grantAll gives m the vaults they can't open already, and says how many.
func (s *VaultAccessService) grantAll(ctx context.Context, vaults []Vault, m *Member, by uuid.UUID, expiresAt *time.Time) (granted int, err error) {
	if opensEveryVault(m.Role) {
		return 0, nil
	}
	for i := range vaults {
		_, err := s.grantTo(ctx, &vaults[i], m, by, expiresAt, nil)
		if errors.Is(err, ErrVaultGrantExists) {
			continue
		}
		if err != nil {
			return 0, err
		}
		granted++
	}
	return granted, nil
}
