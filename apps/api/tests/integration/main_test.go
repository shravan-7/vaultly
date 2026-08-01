// Package integration contains HTTP-level integration tests for the Vaultly
// API. Each run starts a real Postgres (testcontainers), applies the embedded
// migrations, wires the real stack (stores → services → handlers → router),
// and exercises the actual HTTP routes through httptest.Server. Docker-less
// runs skip cleanly so CI without Docker stays green; CI's ubuntu-latest has
// Docker, so the suite runs there (mirroring internal/repository/postgres).
package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/api/router"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/migrations"
)

// Credentials used across the suite. Both meet the register/reset password
// policy (min 12, max 128).
const (
	testPassword = "Password123!"    // 12 chars — registration + login password
	newPassword  = "NewPassword123!" // 15 chars — password-reset confirm body
	testFullName = "Integration User"
)

// testApp is the shared, package-wide stack: a real router behind an
// httptest.Server, plus the raw sqlc handle and the captured log observer.
// Built once in TestMain; every test reads routes off app.server and rows off
// app.db.
type testApp struct {
	server *httptest.Server
	db     *sqlc.Queries
	logs   *observer.ObservedLogs
	client *http.Client // no cookie jar: refresh token is ferried explicitly
}

// app holds the stack built in TestMain. It is nil if setup was skipped
// (Docker unavailable); TestMain exits before tests run in that case, so tests
// can dereference it unconditionally.
var app *testApp

// TestMain starts a real Postgres (testcontainers), applies the embedded
// migrations, wires the real API stack, and runs the suite against an
// httptest.Server. If Docker is unavailable the package is skipped, not
// failed — the same posture as internal/repository/postgres. Teardown is
// explicit because os.Exit does not run deferred functions.
func TestMain(m *testing.M) {
	ctx := context.Background()

	container, connStr, err := startPostgres(ctx)
	if err != nil {
		log.Printf("integration tests skipped (Docker unavailable?): %v", err)
		os.Exit(0)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		log.Printf("integration tests skipped: connect: %v", err)
		_ = container.Terminate(ctx)
		os.Exit(0)
	}
	if err := applyMigrations(ctx, pool); err != nil {
		log.Printf("integration tests skipped: apply migrations: %v", err)
		pool.Close()
		_ = container.Terminate(ctx)
		os.Exit(0)
	}

	app = newTestApp(pool)
	code := m.Run()

	app.server.Close()
	pool.Close()
	if err := container.Terminate(ctx); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

// startPostgres brings up a postgres:17-alpine container and waits for the
// SECOND "ready to accept connections" line (postgres emits the first during
// its own init). Returns the container and a plain-DNS connection string.
func startPostgres(ctx context.Context) (testcontainers.Container, string, error) {
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("vaultly"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		return nil, "", fmt.Errorf("start postgres container: %w", err)
	}
	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, "", fmt.Errorf("connection string: %w", err)
	}
	return container, connStr, nil
}

// applyMigrations runs every embedded up-migration against pool in filename
// order, using the simple-query protocol so multi-statement DDL applies
// verbatim with no migration library. Copied from the proven harness in
// internal/repository/postgres/transactor_test.go.
func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection for migrations: %w", err)
	}
	defer conn.Release()

	for _, e := range entries {
		sqlBytes, err := migrations.FS.ReadFile(e.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", e.Name(), err)
		}
		if _, err := conn.Conn().PgConn().Exec(ctx, string(sqlBytes)).ReadAll(); err != nil {
			return fmt.Errorf("apply migration %s: %w", e.Name(), err)
		}
	}
	return nil
}

// newTestApp wires the real API stack over pool and returns it behind an
// httptest.Server. JWT keys are generated in-memory (nothing committed); config
// is built directly (no config.Load / env). AppEnv is "development" so the
// refresh cookie is non-Secure and would ride a cookie jar — though tests ferry
// the refresh token explicitly. The user handler's logger is an observer so the
// debug-emitted reset/verify plaintext tokens are recoverable in tests.
func newTestApp(pool *pgxpool.Pool) *testApp {
	dbPool := &database.Pool{Pool: pool}

	privB64, pubB64, err := generateJWTKeys()
	if err != nil {
		log.Fatalf("integration harness: %v", err)
	}
	jwtManager, err := jwt.NewManager(jwt.ManagerConfig{
		PrivateKey: privB64,
		PublicKey:  pubB64,
		Issuer:     "vaultly-test",
		AccessTTL:  15 * time.Minute,
	})
	if err != nil {
		log.Fatalf("integration harness: init jwt manager: %v", err)
	}

	// Only the two fields the handler actually reads: AppEnv (cookie policy)
	// and JWTRefreshTTL (login/refresh token lifetime).
	cfg := &config.Config{
		AppEnv:        config.AppEnvDevelopment,
		JWTRefreshTTL: 24 * time.Hour,
	}

	userStore := postgres.NewUserStore(dbPool)
	refreshStore := postgres.NewRefreshTokenStore(dbPool)
	singleUseStore := postgres.NewSingleUseTokenStore(dbPool)
	transactor := postgres.NewTransactor(dbPool)

	refreshSvc := service.NewRefreshTokenService(refreshStore, transactor)
	// Minimal Argon2id params keep the (per-request) hash fast; security of the
	// hash is irrelevant to these behavior tests.
	hasher := password.NewHasher(password.Params{
		Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	core, logs := observer.New(zap.DebugLevel)
	logger := zap.New(core)
	userSvc := service.NewUserService(userStore, singleUseStore, refreshSvc, hasher, transactor, logger)

	healthHandler := handler.NewHealthHandler(dbPool)
	userHandler := handler.NewUserHandler(userSvc, refreshSvc, jwtManager, cfg, logger)
	authMiddleware := middleware.NewAuthMiddleware(jwtManager)

	// Access logger is a nop so the observer holds only the user handler's
	// reset/verify token lines. enableDocs=false keeps the surface minimal.
	r, err := router.Setup(
		healthHandler, userHandler, authMiddleware, zap.NewNop(),
		config.DefaultTrustedProxies, []string{"https://example.com"}, false,
	)
	if err != nil {
		log.Fatalf("integration harness: router setup: %v", err)
	}

	return &testApp{
		server: httptest.NewServer(r),
		db:     sqlc.New(dbPool),
		logs:   logs,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

// generateJWTKeys returns base64-PEM RSA private and public keys generated
// in-process, satisfying jwt.NewManager's base64-PEM input format without
// committing key material. 2048 bits clears the manager's minimum.
func generateJWTKeys() (privB64, pubB64 string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", fmt.Errorf("generate rsa key: %w", err)
	}
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", "", fmt.Errorf("marshal public key: %w", err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return base64.StdEncoding.EncodeToString(privPEM), base64.StdEncoding.EncodeToString(pubPEM), nil
}

// ---- HTTP helpers -------------------------------------------------------

// requestOpt mutates an outbound request (sets bearer token or refresh cookie).
type requestOpt func(*http.Request)

// withBearer sets `Authorization: Bearer <token>` when token is non-empty.
func withBearer(token string) requestOpt {
	return func(r *http.Request) {
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	}
}

// withRefreshCookie sets the vaultly_refresh cookie, the source the refresh /
// logout handlers read. Sent explicitly (no cookie jar) so replay tests control
// exactly which token is submitted.
func withRefreshCookie(token string) requestOpt {
	return func(r *http.Request) {
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "vaultly_refresh", Value: token}) //nolint:gosec // test-only cookie over loopback
		}
	}
}

// response carries everything a test needs from a request — status, body, and
// the parsed Set-Cookie cookies — without leaking *http.Response. Closing the
// body inside do keeps bodyclose satisfiable; returning *http.Response defeats
// its inter-procedural tracking and flags every call site.
type response struct {
	statusCode int
	body       []byte
	cookies    []*http.Cookie
}

// cookie returns the named Set-Cookie cookie, or nil if it was not set.
func (r response) cookie(name string) *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// do issues a JSON request and returns a response whose body has already been
// read and closed. body is JSON-marshal'd when non-nil.
func (a *testApp) do(t *testing.T, method, path string, body any, opts ...requestOpt) response {
	t.Helper()

	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(t.Context(), method, a.server.URL+path, bodyReader)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, opt := range opts {
		opt(req)
	}

	resp, err := a.client.Do(req)
	require.NoError(t, err)
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return response{
		statusCode: resp.StatusCode,
		body:       data,
		cookies:    resp.Cookies(),
	}
}

// decodeData unmarshals the envelope's data field into target. Fails the test
// if the body carries an error envelope instead (no data).
func decodeData(t *testing.T, body []byte, target any) {
	t.Helper()
	var env struct {
		Data  json.RawMessage `json:"data"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	// Guard the deref: env.Error is nil on the success path, and passing
	// env.Error.Code to require.Nilf would evaluate it eagerly and nil-deref
	// before the assertion ever runs. Fail manually only when non-nil.
	if env.Error != nil {
		t.Fatalf("expected success data but got error %q (%s): %s", env.Error.Code, env.Error.Message, body)
	}
	require.NoError(t, json.Unmarshal(env.Data, target), "body: %s", body)
}

// uniqueEmail returns a per-call address so tests never collide on the shared
// migrated database.
func uniqueEmail() string {
	return fmt.Sprintf("%s@example.com", uuid.NewString()[:8])
}

// register creates a user via the real register endpoint and returns its
// response shape. Asserts the 201 success path.
func (a *testApp) register(t *testing.T, email string) dto.UserResponse {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    email,
		"password": testPassword,
		"fullName": testFullName,
	})
	require.Equalf(t, http.StatusCreated, res.statusCode, "register: %s", res.body)
	var out dto.RegisterResponse
	decodeData(t, res.body, &out)
	return out.User
}

// login authenticates and returns the access token (from the JSON body) plus
// the plaintext refresh token (from the Set-Cookie header). Asserts the 200
// success path.
func (a *testApp) login(t *testing.T, email, pw string) (accessToken, refreshToken string) {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": pw,
	})
	require.Equalf(t, http.StatusOK, res.statusCode, "login: %s", res.body)
	var out dto.LoginResponse
	decodeData(t, res.body, &out)

	if c := res.cookie("vaultly_refresh"); c != nil {
		refreshToken = c.Value
	}
	require.NotEmpty(t, refreshToken, "login must set the vaultly_refresh cookie")
	return out.AccessToken, refreshToken
}

// refreshRow looks up the stored refresh-token row for a plaintext token by
// hashing it the same way the service does, so a test can read revoked_at.
func (a *testApp) refreshRow(t *testing.T, plainRefreshToken string) sqlc.RefreshToken {
	t.Helper()
	hash, err := opaquetoken.Hash(plainRefreshToken)
	require.NoError(t, err)
	row, err := a.db.GetRefreshTokenByHash(context.Background(), hash)
	require.NoError(t, err)
	return row
}

// extractToken scans observer entries logged since the given index for one
// carrying the plaintext token field under the given message (the reset /
// verification "issued" debug lines). Fails the test if none is found.
func (a *testApp) extractToken(t *testing.T, since int, message string) string {
	t.Helper()
	entries := a.logs.All()[since:]
	for i := range entries {
		if entries[i].Message != message {
			continue
		}
		if v, ok := entries[i].ContextMap()["token"].(string); ok {
			return v
		}
	}
	t.Fatalf("no captured token for message %q since log index %d", message, since)
	return ""
}

// requestResetToken triggers the password-reset flow for email and returns the
// plaintext reset token captured from the handler's debug log (no mailer is
// wired). Asserts the enumeration-safe 200 response.
func (a *testApp) requestResetToken(t *testing.T, email string) string {
	t.Helper()
	since := a.logs.Len()
	res := a.do(t, http.MethodPost, "/api/v1/auth/password-reset/request",
		map[string]string{"email": email})
	require.Equalf(t, http.StatusOK, res.statusCode, "password-reset request: %s", res.body)
	return a.extractToken(t, since, "password reset token issued")
}

// requestVerifyToken triggers the email-verification flow for email and returns
// the plaintext token captured from the handler's debug log.
func (a *testApp) requestVerifyToken(t *testing.T, email string) string {
	t.Helper()
	since := a.logs.Len()
	res := a.do(t, http.MethodPost, "/api/v1/auth/email-verification/request",
		map[string]string{"email": email})
	require.Equalf(t, http.StatusOK, res.statusCode, "email-verification request: %s", res.body)
	return a.extractToken(t, since, "email verification token issued")
}
