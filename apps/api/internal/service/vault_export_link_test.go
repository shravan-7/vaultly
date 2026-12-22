package service

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// exportGetStore answers Get only: the link checks need nothing else.
type exportGetStore struct {
	VaultExportStore
	e VaultExport
}

func (s *exportGetStore) Get(_ context.Context, id uuid.UUID) (VaultExport, error) {
	if id != s.e.ID {
		return VaultExport{}, ErrExportNotFound
	}
	return s.e, nil
}

type anyIP struct{}

func (anyIP) CheckIP(context.Context, uuid.UUID) error { return nil }

// A local download link is valid for its hour only, for its export only,
// and while the export is ready and kept (Slice 6.6).
func TestVaultExport_SignedLinks(t *testing.T) {
	ring, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{1: make([]byte, crypto.KeySize)}, 1)
	require.NoError(t, err)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	e := VaultExport{ID: uuid.New(), Status: ExportReady, ExpiresAt: now.Add(ExportRetention), StorageKey: "exports/x.zip"}
	store := &exportGetStore{e: e}
	svc := NewVaultExportService(&VaultExportDeps{Store: store, Keys: ring, IPs: anyIP{}})
	svc.now = func() time.Time { return now }

	expires := now.Add(ExportLinkTTL)
	sig, err := svc.sign(e.ID, expires)
	require.NoError(t, err)
	unix := expires.Unix()
	open := func(id uuid.UUID, exp int64, sig string) error {
		_, openErr := svc.OpenLink(context.Background(), id, strings.TrimSpace(url.QueryEscape(itoa(exp))), sig)
		return openErr
	}
	require.NoError(t, open(e.ID, unix, sig))

	require.ErrorIs(t, open(e.ID, unix+1, sig), ErrExportLinkInvalid, "a longer expiry isn't signed")
	require.ErrorIs(t, open(uuid.New(), unix, sig), ErrExportLinkInvalid, "another export's link")
	// Change the last character, always: replacing it with a fixed one would
	// leave it as it was 1 time in 16 (the last base64url character of a
	// 32-byte MAC carries 4 bits).
	last := "A"
	if strings.HasSuffix(sig, "A") {
		last = "B"
	}
	require.ErrorIs(t, open(e.ID, unix, sig[:len(sig)-1]+last), ErrExportLinkInvalid, "a tampered signature")
	_, err = svc.OpenLink(context.Background(), e.ID, "soon", sig)
	require.ErrorIs(t, err, ErrExportLinkInvalid)

	// Past its hour.
	svc.now = func() time.Time { return expires.Add(time.Second) }
	require.ErrorIs(t, open(e.ID, unix, sig), ErrExportLinkInvalid)

	// A link claiming more than an hour, even correctly signed, is refused.
	svc.now = func() time.Time { return now }
	far := now.Add(48 * time.Hour)
	farSig, err := svc.sign(e.ID, far)
	require.NoError(t, err)
	require.ErrorIs(t, open(e.ID, far.Unix(), farSig), ErrExportLinkInvalid)

	// Not ready, or past its 7 days.
	store.e.Status = ExportFailed
	require.ErrorIs(t, open(e.ID, unix, sig), ErrExportLinkInvalid)
	store.e.Status, store.e.ExpiresAt = ExportReady, now.Add(-time.Minute)
	require.ErrorIs(t, open(e.ID, unix, sig), ErrExportLinkInvalid)

	// A rotated master key ends outstanding links.
	rotated, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{1: make([]byte, crypto.KeySize), 2: append(make([]byte, crypto.KeySize-1), 1)}, 2)
	require.NoError(t, err)
	store.e.ExpiresAt = now.Add(ExportRetention)
	svc.d.Keys = rotated
	assert.ErrorIs(t, open(e.ID, unix, sig), ErrExportLinkInvalid)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
