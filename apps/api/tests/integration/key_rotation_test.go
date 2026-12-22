//go:build integration

package integration

import (
	"context"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/keyprovider"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// rotationRing is the ring after the operator switches VAULT_MASTER_KEY_ID
// to 2: the same keys as the app's, sealing with key 2.
func rotationRing(t *testing.T) *crypto.KeyRing {
	t.Helper()
	ring, err := crypto.NewKeyRing(app.masterKeys, 2)
	require.NoError(t, err)
	return ring
}

func newRotation(pool *pgxpool.Pool, ring *crypto.KeyRing, batch int) *service.KeyRotation {
	db := &database.Pool{Pool: pool}
	return service.NewKeyRotation(postgres.NewKeyRotationStore(db), postgres.NewTransactor(db), ring, batch)
}

// captureQueue keeps what the outbox enqueues, as Redis would.
type captureQueue struct{ payloads [][]byte }

func (q *captureQueue) EnqueueContext(_ context.Context, task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	q.payloads = append(q.payloads, task.Payload())
	return &asynq.TaskInfo{}, nil
}

// Slice 6.4: secrets with history, a share link, TOTP secrets and a queued
// email, sealed with key 1, are re-encrypted with key 2 by the owner, in
// batches, and all read back the same. A second run finds nothing to do.
func TestKeyRotation_RotatesEverythingAndReadsItBack(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)

	// Secrets, one with three versions.
	ids := make([]string, 0, 3)
	for i, v := range []string{"sk_a", "sk_b", "sk_c"} {
		s := e.create(t, map[string]any{"type": "api_key", "label": "Key " + v, "fields": map[string]string{"key": v}})
		ids = append(ids, s.ID)
		if i == 0 {
			for _, next := range []string{"sk_a2", "sk_a3"} {
				res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": next}})
				require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
			}
		}
	}
	// A share link to the second secret.
	link := e.share(t, ids[1], map[string]any{"ttl": "24h", "maxViews": 5})

	// A TOTP secret, turned on, and a pending one mid-setup.
	p := app.newPlainPerson(t)
	totpSecret, _ := app.enableTOTP(t, &p)
	pending := app.newPlainPerson(t)
	res := app.authed(t, pending.token, http.MethodPost, "/auth/2fa/totp/setup", map[string]string{"password": testPassword})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// A queued email, sealed with key 1 and not yet sent.
	queue := &captureQueue{}
	require.NoError(t, mail.NewOutbox(queue, app.cipher, "http://localhost:3000").SendSecretExpiryEmail(ctx, &service.SecretExpiryEmail{
		To: "owner@example.com", VaultID: uuid.New(), SecretID: uuid.New(), VaultName: "Production", WorkspaceName: "Acme",
		ExpiresAt: time.Now().Add(time.Hour),
	}))
	require.Len(t, queue.payloads, 1)

	// Everything starts on key 1.
	for _, id := range ids {
		for _, enc := range e.fieldsEnc(t, id) {
			require.True(t, strings.HasPrefix(enc, "v2:k1:"), enc)
		}
	}

	// A webhook's URL and signing secret (Slice 10.2).
	hook := e.createWebhook(t, "https://hooks.example.com/T0/secret", service.AuditVaultCreated)

	ring := rotationRing(t)
	rotation := newRotation(app.pool, ring, 2) // small batches: several commits
	stale, err := rotation.Stale(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(5), stale.Versions)
	assert.Equal(t, int64(1), stale.Webhooks)
	totp := stale.TOTP
	assert.GreaterOrEqual(t, totp, int64(2), "ours, and any the fixtures' accounts have")

	var reports []service.RotationProgress
	require.NoError(t, rotation.Run(ctx, func(p service.RotationProgress) { reports = append(reports, p) }))
	last := map[string]service.RotationProgress{}
	for _, r := range reports {
		last[r.Kind] = r
	}
	assert.Equal(t, service.RotationProgress{Kind: "secret versions", Total: 5, Done: 5}, last["secret versions"])
	assert.Equal(t, service.RotationProgress{Kind: "TOTP secrets", Total: totp, Done: totp}, last["TOTP secrets"])
	assert.Equal(t, service.RotationProgress{Kind: "webhooks", Total: 1, Done: 1}, last["webhooks"])
	assert.Greater(t, len(reports), 2, "progress is reported per batch")

	stale, err = rotation.Stale(ctx)
	require.NoError(t, err)
	assert.Zero(t, stale.Total())
	var configEnc string
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT config_enc FROM webhooks WHERE id = $1`, hook.ID).Scan(&configEnc))
	hookConfig, err := ring.Open(configEnc, []byte("vaultly/webhook/v1/"+hook.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"url":"https://hooks.example.com/T0/secret","secret":"`+hook.Secret+`"}`, string(hookConfig))
	for _, id := range ids {
		for _, enc := range e.fieldsEnc(t, id) {
			assert.True(t, strings.HasPrefix(enc, "v2:k2:"), enc)
		}
	}
	var totpEnc, pendingEnc string
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT totp_secret_enc FROM users WHERE id = $1`, p.id).Scan(&totpEnc))
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT totp_pending_secret_enc FROM users WHERE id = $1`, pending.id).Scan(&pendingEnc))
	assert.True(t, strings.HasPrefix(totpEnc, "k2:"))
	assert.True(t, strings.HasPrefix(pendingEnc, "k2:"))

	// Read back through the app: secrets, every version, the share link,
	// the TOTP sign-in.
	for i, want := range []string{"sk_a3", "sk_b", "sk_c"} {
		revealed, _ := e.reveal(t, ids[i])
		assert.Equal(t, want, revealed.Fields["key"])
	}
	for _, vid := range versionIDs(t, ids[0]) {
		res = e.do(t, http.MethodGet, "/"+ids[0]+"/versions/"+vid+"?reveal=true", nil)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	}
	res = publicGet(t, link.Token, "?reveal=true")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Contains(t, string(res.body), "sk_b")
	challenge := app.passwordStep(t, p.email)
	res = app.secondStep(t, challenge, totpCode(t, totpSecret, 30*time.Second))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// The queued email still goes out: the worker holds key 1 until the
	// queue drains.
	box := &inbox{}
	require.NoError(t, mail.NewDispatcher(box, ring, zap.NewNop()).SendEmail(ctx, queue.payloads[0]))
	assert.Len(t, box.to("owner@example.com"), 1)

	// Once nothing needs key 1, a ring without it reads everything, and the
	// queued email sealed with key 1 fails closed: retried, never opened
	// with another key.
	onlyNew, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{2: app.masterKeys[2]}, 2)
	require.NoError(t, err)
	enc := e.fieldsEnc(t, ids[1])[0]
	_, err = onlyNew.Open(strings.TrimPrefix(enc, "v2:"), []byte("vaultly/secret/v2:"+ids[1]+":"+versionIDs(t, ids[1])[0]))
	require.NoError(t, err, "bound to the same secret and version as before")
	err = mail.NewDispatcher(box, onlyNew, zap.NewNop()).SendEmail(ctx, queue.payloads[0])
	require.ErrorIs(t, err, crypto.ErrUnknownKey)
	assert.Len(t, box.to("owner@example.com"), 1, "not sent again")

	// Nothing left: a second run changes nothing.
	reports = nil
	require.NoError(t, rotation.Run(ctx, func(p service.RotationProgress) { reports = append(reports, p) }))
	for _, r := range reports {
		assert.Zero(t, r.Total, r.Kind)
	}
}

// localProvider is a key provider whose key is in this process.
type localProvider struct{ cipher *crypto.Cipher }

func (p localProvider) Seal(_ context.Context, name string, key []byte, id crypto.KeyID) (sealed []byte, canonical string, err error) {
	s, err := p.cipher.Seal(key, []byte(crypto.Prefix(id)))
	return []byte(s), name, err
}

func (p localProvider) Open(_ context.Context, _ string, sealed []byte, id crypto.KeyID) ([]byte, error) {
	return p.cipher.Open(string(sealed), []byte(crypto.Prefix(id)))
}

func (p localProvider) find(_ context.Context, name string) (keyprovider.Provider, error) {
	if name != keyprovider.AWSKMS {
		return nil, keyprovider.ErrEntry
	}
	return p, nil
}

// Slice 12.1: an instance moves from the key in its environment to one a
// provider seals, and back, with the same rotation. At each end, a ring
// without the key it left opens everything.
func TestKeyRotation_ToAKeyProviderAndBack(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_v1"}})
	vid := uuid.MustParse(versionIDs(t, s.ID)[0])
	e.createWebhook(t, "https://hooks.example.com/T0/secret", service.AuditVaultCreated)

	cipher, err := crypto.NewCipher(make([]byte, crypto.KeySize))
	require.NoError(t, err)
	providers := localProvider{cipher}.find
	// What the settings hold, read the way the API and `migrate` read them.
	ring := func(single, multi string, active int) *crypto.KeyRing {
		cfg := &config.Config{VaultMasterKey: single, VaultMasterKeys: multi, VaultMasterKeyID: active}
		require.NoError(t, cfg.OpenMasterKeys(ctx, providers))
		r, ringErr := cfg.MasterKeyRing()
		require.NoError(t, ringErr)
		return r
	}
	rotate := func(r *crypto.KeyRing) {
		t.Helper()
		rotation := newRotation(app.pool, r, 10)
		require.NoError(t, rotation.Run(ctx, func(service.RotationProgress) {}))
		stale, staleErr := rotation.Stale(ctx)
		require.NoError(t, staleErr)
		assert.Zero(t, stale.Total())
	}
	opens := func(r *crypto.KeyRing) error {
		return service.CheckSealedVersion(r, uuid.MustParse(s.ID), vid, e.fieldsEnc(t, s.ID)[0])
	}

	envKey := hex.EncodeToString(app.masterKeys[1])
	sealed, err := keyprovider.NewSealedKey(ctx, providers, 5, keyprovider.AWSKMS, "arn:aws:kms:eu-west-1:111122223333:key/k")
	require.NoError(t, err)
	rotate(ring(envKey, sealed, 5))
	require.NoError(t, opens(ring("", sealed, 5)), "without the environment's key")
	require.ErrorIs(t, opens(ring(envKey, "", 0)), crypto.ErrUnknownKey)

	back := "6:" + strings.Repeat("ab", crypto.KeySize)
	rotate(ring("", sealed+","+back, 6))
	require.NoError(t, opens(ring("", back, 6)), "without the provider")
}

// A value whose key the ring lacks stops the rotation with an error; what
// finished before it stays finished, and nothing is skipped silently.
func TestKeyRotation_StopsAtAValueItCantOpen(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "K", "fields": map[string]string{"key": "v"}})

	onlyKey3, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{3: make([]byte, crypto.KeySize)}, 3)
	require.NoError(t, err)
	err = newRotation(app.pool, onlyKey3, 10).Run(ctx, func(service.RotationProgress) {})
	require.ErrorIs(t, err, service.ErrRotationValue)
	require.ErrorIs(t, err, crypto.ErrUnknownKey)
	assert.True(t, strings.HasPrefix(e.fieldsEnc(t, s.ID)[0], "v2:k1:"), "left as it was")
}

// The trigger's re-encryption door (migration 000033): only fields_enc may
// change, only with the session flag, and only for the owner. The app role
// can't open it, so it can't re-encrypt; every other update stays refused.
func TestKeyRotation_VersionsStayImmutable(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_v1"}})
	vid := versionIDs(t, s.ID)[0]
	enc := e.fieldsEnc(t, s.ID)[0]
	ring := rotationRing(t)
	resealed, changed, err := ring.Reseal(strings.TrimPrefix(enc, "v2:"), []byte("vaultly/secret/v2:"+s.ID+":"+vid))
	require.NoError(t, err)
	require.True(t, changed)
	newEnc := "v2:" + resealed

	asOwner := func(flag bool, sql string, args ...any) error {
		return pgx.BeginFunc(ctx, app.pool, func(tx pgx.Tx) error {
			if flag {
				if _, flagErr := tx.Exec(ctx, `SELECT set_config('vaultly.reencrypt', 'on', true)`); flagErr != nil {
					return flagErr
				}
			}
			_, execErr := tx.Exec(ctx, sql, args...)
			return execErr
		})
	}

	// Without the flag, even the owner can't change the blob.
	require.ErrorContains(t, asOwner(false, `UPDATE secret_versions SET fields_enc = $1 WHERE id = $2`, newEnc, vid), "immutable")
	// With it, nothing else may change, alone or alongside the blob.
	for name, sql := range map[string]string{
		"renumber":       `UPDATE secret_versions SET fields_enc = $1, version_number = version_number + 1 WHERE id = $2`,
		"backdate":       `UPDATE secret_versions SET fields_enc = $1, created_at = created_at - interval '1 day' WHERE id = $2`,
		"relabel":        `UPDATE secret_versions SET fields_enc = $1, version_label = 'x' WHERE id = $2`,
		"move workspace": `UPDATE secret_versions SET fields_enc = $1, workspace_id = gen_random_uuid() WHERE id = $2`,
		"mark a restore": `UPDATE secret_versions SET fields_enc = $1, restored_from_version_id = id WHERE id = $2`,
	} {
		require.ErrorContainsf(t, asOwner(true, sql, newEnc, vid), "immutable", "%s must be refused", name)
	}
	require.ErrorContains(t, asOwner(true, `DELETE FROM secret_versions WHERE id = $1`, vid), "immutable")

	// The app role: the same flag opens nothing.
	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, string(script))
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `ALTER ROLE vaultly_app PASSWORD 'integration-test-only'`)
	require.NoError(t, err)
	cfg := app.pool.Config().Copy()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = "vaultly_app", "integration-test-only"
	appPool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(appPool.Close)
	err = pgx.BeginFunc(ctx, appPool, func(tx pgx.Tx) error {
		if _, flagErr := tx.Exec(ctx, `SELECT set_config('vaultly.reencrypt', 'on', true)`); flagErr != nil {
			return flagErr
		}
		_, execErr := tx.Exec(ctx, `UPDATE secret_versions SET fields_enc = $1 WHERE id = $2`, newEnc, vid)
		return execErr
	})
	require.ErrorContains(t, err, "immutable", "the app role can't re-encrypt")
	err = newRotation(appPool, ring, 10).Run(ctx, func(service.RotationProgress) {})
	require.ErrorContains(t, err, "immutable", "nor through the rotation")
	assert.Equal(t, enc, e.fieldsEnc(t, s.ID)[0])

	// The owner, with the flag, changing only the blob: allowed, and the
	// secret reads the same.
	require.NoError(t, asOwner(true, `UPDATE secret_versions SET fields_enc = $1 WHERE id = $2`, newEnc, vid))
	revealed, _ := e.reveal(t, s.ID)
	assert.Equal(t, "sk_v1", revealed.Fields["key"])
}
