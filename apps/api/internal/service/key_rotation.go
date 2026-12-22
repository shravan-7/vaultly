package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// Master key rotation (Slice 6.4, ADR-058): re-encrypt every value sealed
// with an old master key under the active one. It runs as the database
// owner (`migrate rotate-keys`), in batches, each in its own transaction,
// so it can be stopped at any point and run again to carry on.

// SealedVersion is a secret version's ciphertext, for rotation.
type SealedVersion struct {
	ID, SecretID uuid.UUID
	FieldsEnc    string
}

// SealedTOTP is a user's TOTP ciphertexts, for rotation. Either may be nil.
type SealedTOTP struct {
	UserID          uuid.UUID
	Secret, Pending *string
}

// SealedWebhook is a webhook's sealed URL and signing secret, for rotation.
type SealedWebhook struct {
	ID        uuid.UUID
	ConfigEnc string
}

// StaleValues counts what is still sealed with old keys.
type StaleValues struct {
	Versions, TOTP, Webhooks int64
}

// Total is all of it.
func (v StaleValues) Total() int64 { return v.Versions + v.TOTP + v.Webhooks }

// KeyRotationStore reads values sealed with another key than the active one
// and writes them back re-encrypted. activePrefix is crypto.Prefix of the
// active key; a value that starts with it is current. Writes are
// compare-and-swap: a row that changed since it was read reports false.
type KeyRotationStore interface {
	CountStaleVersions(ctx context.Context, activePrefix string) (int64, error)
	ListStaleVersions(ctx context.Context, activePrefix string, after uuid.UUID, limit int) ([]SealedVersion, error)
	// EnableReencrypt opens the version trigger's re-encryption door for the
	// current transaction (migration 000033; owner only).
	EnableReencrypt(ctx context.Context) error
	ReencryptVersion(ctx context.Context, id uuid.UUID, oldEnc, newEnc string) (bool, error)

	CountStaleTOTP(ctx context.Context, activePrefix string) (int64, error)
	ListStaleTOTP(ctx context.Context, activePrefix string, after uuid.UUID, limit int) ([]SealedTOTP, error)
	ReencryptTOTP(ctx context.Context, old, updated SealedTOTP) (bool, error)

	CountStaleWebhooks(ctx context.Context, activePrefix string) (int64, error)
	ListStaleWebhooks(ctx context.Context, activePrefix string, after uuid.UUID, limit int) ([]SealedWebhook, error)
	ReencryptWebhook(ctx context.Context, id uuid.UUID, oldEnc, newEnc string) (bool, error)
}

// RotationProgress reports one kind of value: how many were stale when the
// run started, how many it has re-encrypted, and how many it skipped
// because they changed under it (the next run takes them).
type RotationProgress struct {
	Kind                 string
	Total, Done, Skipped int64
}

// ErrRotationValue means a stale value couldn't be re-encrypted: its key is
// missing from the ring, or it doesn't authenticate. Rotation stops there;
// nothing is skipped silently.
var ErrRotationValue = errors.New("a value can't be re-encrypted")

// KeyRotation re-encrypts stale values with the ring's active key.
type KeyRotation struct {
	store KeyRotationStore
	tx    Transactor
	ring  *crypto.KeyRing
	batch int
}

// NewKeyRotation returns a rotation over store, batch values per
// transaction.
func NewKeyRotation(store KeyRotationStore, tx Transactor, ring *crypto.KeyRing, batch int) *KeyRotation {
	if batch < 1 {
		batch = 500
	}
	return &KeyRotation{store: store, tx: tx, ring: ring, batch: batch}
}

// Stale counts the values still sealed with another key than the active one.
func (k *KeyRotation) Stale(ctx context.Context) (StaleValues, error) {
	var v StaleValues
	var err error
	if v.Versions, err = k.store.CountStaleVersions(ctx, k.versionPrefix()); err != nil {
		return StaleValues{}, fmt.Errorf("count stale versions: %w", err)
	}
	if v.TOTP, err = k.store.CountStaleTOTP(ctx, k.prefix()); err != nil {
		return StaleValues{}, fmt.Errorf("count stale TOTP secrets: %w", err)
	}
	if v.Webhooks, err = k.store.CountStaleWebhooks(ctx, k.prefix()); err != nil {
		return StaleValues{}, fmt.Errorf("count stale webhooks: %w", err)
	}
	return v, nil
}

// Run re-encrypts every stale value, calling report after each batch. It
// stops at the first value that can't be re-encrypted, or when ctx ends;
// what it finished stays finished.
func (k *KeyRotation) Run(ctx context.Context, report func(RotationProgress)) error {
	stale, err := k.Stale(ctx)
	if err != nil {
		return err
	}
	if err := rotateKind(ctx, k, "secret versions", stale.Versions, report, func(ctx context.Context, after uuid.UUID) ([]SealedVersion, error) {
		return k.store.ListStaleVersions(ctx, k.versionPrefix(), after, k.batch)
	}, func(v *SealedVersion) uuid.UUID { return v.ID }, k.versionBatch); err != nil {
		return err
	}
	if err := rotateKind(ctx, k, "TOTP secrets", stale.TOTP, report, func(ctx context.Context, after uuid.UUID) ([]SealedTOTP, error) {
		return k.store.ListStaleTOTP(ctx, k.prefix(), after, k.batch)
	}, func(t *SealedTOTP) uuid.UUID { return t.UserID }, k.totpBatch); err != nil {
		return err
	}
	return rotateKind(ctx, k, "webhooks", stale.Webhooks, report, func(ctx context.Context, after uuid.UUID) ([]SealedWebhook, error) {
		return k.store.ListStaleWebhooks(ctx, k.prefix(), after, k.batch)
	}, func(w *SealedWebhook) uuid.UUID { return w.ID }, k.webhookBatch)
}

// rotateKind re-encrypts one kind of value, a transaction per batch, in id
// order, reporting after each.
func rotateKind[T any](
	ctx context.Context, k *KeyRotation, kind string, total int64, report func(RotationProgress),
	list func(ctx context.Context, after uuid.UUID) ([]T, error), id func(*T) uuid.UUID,
	reseal func(ctx context.Context, rows []T, p *RotationProgress) error,
) error {
	p := RotationProgress{Kind: kind, Total: total}
	after := uuid.Nil
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		rows, err := list(ctx, after)
		if err != nil {
			return fmt.Errorf("list stale %s: %w", kind, err)
		}
		if len(rows) == 0 {
			report(p)
			return nil
		}
		if err := k.tx.RunInTx(ctx, func(ctx context.Context) error { return reseal(ctx, rows, &p) }); err != nil {
			return err
		}
		after = id(&rows[len(rows)-1])
		report(p)
	}
}

func (k *KeyRotation) prefix() string { return crypto.Prefix(k.ring.Active()) }

func (k *KeyRotation) versionPrefix() string {
	return sealedV2Prefix + k.prefix()
}

// versionBatch re-encrypts one batch of versions, in the caller's
// transaction.
func (k *KeyRotation) versionBatch(ctx context.Context, rows []SealedVersion, p *RotationProgress) error {
	if err := k.store.EnableReencrypt(ctx); err != nil {
		return fmt.Errorf("open the re-encryption door: %w", err)
	}
	for i := range rows {
		r := &rows[i]
		updated, err := k.resealVersion(r)
		if err != nil {
			return err
		}
		ok, err := k.store.ReencryptVersion(ctx, r.ID, r.FieldsEnc, updated)
		if err != nil {
			return fmt.Errorf("re-encrypt version %s: %w", r.ID, err)
		}
		countRow(p, ok)
	}
	return nil
}

// resealVersion re-encrypts a version's blob, bound to the same secret and
// version, without decoding the fields: the plaintext bytes are unchanged.
func (k *KeyRotation) resealVersion(r *SealedVersion) (string, error) {
	body, ok := cutSealedV2(r.FieldsEnc)
	if !ok {
		return "", fmt.Errorf("%w: version %s: unknown blob format", ErrRotationValue, r.ID)
	}
	sealed, _, err := k.ring.Reseal(body, secretAAD(r.SecretID, r.ID))
	if err != nil {
		return "", fmt.Errorf("%w: version %s: %w", ErrRotationValue, r.ID, err)
	}
	return sealedV2Prefix + sealed, nil
}

// totpBatch re-encrypts one batch of TOTP secrets, in the caller's
// transaction.
func (k *KeyRotation) totpBatch(ctx context.Context, rows []SealedTOTP, p *RotationProgress) error {
	for i := range rows {
		updated, err := k.resealTOTP(rows[i])
		if err != nil {
			return err
		}
		ok, err := k.store.ReencryptTOTP(ctx, rows[i], updated)
		if err != nil {
			return fmt.Errorf("re-encrypt TOTP secret of user %s: %w", rows[i].UserID, err)
		}
		countRow(p, ok)
	}
	return nil
}

func (k *KeyRotation) resealTOTP(r SealedTOTP) (SealedTOTP, error) {
	out := SealedTOTP{UserID: r.UserID}
	for _, v := range []struct{ in, out **string }{{&r.Secret, &out.Secret}, {&r.Pending, &out.Pending}} {
		if *v.in == nil {
			continue
		}
		sealed, _, err := k.ring.Reseal(**v.in, totpAAD(r.UserID))
		if err != nil {
			return SealedTOTP{}, fmt.Errorf("%w: TOTP secret of user %s: %w", ErrRotationValue, r.UserID, err)
		}
		*v.out = &sealed
	}
	return out, nil
}

// webhookBatch re-encrypts one batch of webhooks, in the caller's
// transaction.
func (k *KeyRotation) webhookBatch(ctx context.Context, rows []SealedWebhook, p *RotationProgress) error {
	for i := range rows {
		r := &rows[i]
		updated, _, err := k.ring.Reseal(r.ConfigEnc, webhookAAD(r.ID))
		if err != nil {
			return fmt.Errorf("%w: webhook %s: %w", ErrRotationValue, r.ID, err)
		}
		ok, err := k.store.ReencryptWebhook(ctx, r.ID, r.ConfigEnc, updated)
		if err != nil {
			return fmt.Errorf("re-encrypt webhook %s: %w", r.ID, err)
		}
		countRow(p, ok)
	}
	return nil
}

func countRow(p *RotationProgress, ok bool) {
	if ok {
		p.Done++
	} else {
		p.Skipped++
	}
}

// cutSealedV2 strips the version blob's format marker.
func cutSealedV2(enc string) (string, bool) {
	if len(enc) < len(sealedV2Prefix) || enc[:len(sealedV2Prefix)] != sealedV2Prefix {
		return "", false
	}
	return enc[len(sealedV2Prefix):], true
}
