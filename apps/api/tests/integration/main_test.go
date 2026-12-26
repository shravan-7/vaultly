//go:build integration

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
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/api/router"
	"github.com/shravan-7/vaultly/internal/background"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/devicelogin"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/live"
	"github.com/shravan-7/vaultly/internal/metrics"
	"github.com/shravan-7/vaultly/internal/mfachallenge"
	"github.com/shravan-7/vaultly/internal/oauth"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/ratelimit"
	"github.com/shravan-7/vaultly/internal/refreshsuccessor"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/shareunlock"
	"github.com/shravan-7/vaultly/internal/testutil"
	"github.com/shravan-7/vaultly/internal/testutil/fakegithub"
	"github.com/shravan-7/vaultly/internal/testutil/fakeoidc"
)

// Credentials used across the suite. Both meet the register/reset password
// policy (min 12, max 128).
const (
	testLoginMaxAttempts = 5 // failed logins before an account locks (ADR-027)

	testPassword  = "Password123!"    // 12 chars — registration + login password
	newPassword   = "NewPassword123!" // 15 chars — password-reset confirm body
	testFullName  = "Integration User"
	testJWTIssuer = "vaultly-test" // matches the issuer newTestApp binds into the server's jwt.Manager

	// Google sign-in (Slice 4.6): the web app the API redirects to, and the
	// client registered with the fake provider. The redirect URL is only
	// compared, never fetched: tests carry the callback to the server.
	testWebURL             = "http://web.test"
	testGoogleClientID     = "vaultly-test-client"
	testGoogleClientSecret = "test-client-secret"
	testGoogleRedirectURL  = "http://api.test/api/v1/auth/oauth/google/callback"
	testGitHubClientID     = "vaultly-test-github"
	testGitHubClientSecret = "test-github-secret"
	testGitHubRedirectURL  = "http://api.test/api/v1/auth/oauth/github/callback"
	// The operator's OpenID Connect provider (Slice 9.4), a second fake.
	testOIDCClientID     = "vaultly-test-oidc"
	testOIDCClientSecret = "test-oidc-secret"
	testOIDCRedirectURL  = "http://api.test/api/v1/auth/oauth/oidc/callback"
	testOIDCName         = "Acme SSO"
)

// testApp is the shared, package-wide stack: a real router behind an
// httptest.Server, plus the raw sqlc handle and the captured log observer.
// Built once in TestMain; every test reads routes off app.server and rows off
// app.db.
type testApp struct {
	server   *httptest.Server
	pool     *pgxpool.Pool
	redis    *redis.Client // real Redis (testcontainers) behind the rate limiter
	redisURL string        // the same Redis, for asynq clients/servers in job tests

	// buildRouter assembles another router over the same stack with its own
	// auth rate-limit scope and budget (for the rate-limit tests).
	buildRouter func(scope string, authLimit, userLimit int) http.Handler
	// liveInstance is another API instance: the same stack with its own hub
	// and stream limit (Slice 10.5).
	liveInstance func(h *live.Hub, streams int) http.Handler
	db           *sqlc.Queries
	logs         *observer.ObservedLogs

	// mail records the account emails the stack sends instead of queueing
	// them; cooldown is their per-account pacing, cleared by the request
	// helpers. TestAccountEmailPipeline_* covers the real queue and worker.
	mail     *mock.AccountMailer
	cooldown *mock.EmailCooldown
	// invites records the invitation emails (Slice 2.5).
	invites *mock.InviteMailer
	// accessMail records the access request emails (Slice 3.2).
	accessMail *mock.AccessRequestMailer
	// vaultAccess runs the grant expiry job (Slice 3.3); expiryMail records
	// its emails.
	vaultAccess *service.VaultAccessService
	expiryMail  *mock.VaultAccessMailer
	// shareMail records the "your link was opened" emails (Slice 5.1).
	shareMail *mock.ShareOpenedMailer
	// receivedMail records the "your secret came" emails (ADR-092).
	receivedMail *mock.SecretReceivedMailer
	// secretExpiry runs the secret expiry job and its warnings (Slice 5.3);
	// expiryWarnMail records the warning emails.
	secretExpiry   *service.SecretExpiryService
	expiryWarnMail *mock.SecretExpiryMailer
	// notifications is the notification center (Slice 10.1); roleMail
	// records the role change emails.
	notifications *service.NotificationService
	roleMail      *mock.RoleChangeMailer
	// signup is the instance's signup policy (ADR-056); tests switch its
	// rules and restore them.
	signup *service.SignupPolicy
	client *http.Client // no cookie jar: refresh token is ferried explicitly
	// metrics is what the suite's server counts (Slice 11.1).
	metrics *metrics.API
	// rdb is the stack's Redis, for tests of the stores on it.
	rdb *redis.Client

	// base64-PEM keypair the server validates with. Tests build a second
	// jwt.Manager from these (e.g. a negative-TTL one to mint already-expired
	// access tokens) so token expiry is exercisable without waiting out a TTL.
	jwtPriv, jwtPub string

	// cipher is the master-key cipher the stack seals secrets with, for tests
	// that craft or inspect ciphertext directly.
	cipher *crypto.KeyRing
	// masterKeys are the ring's raw keys: 1 seals, 2 is held for the key
	// rotation tests (Slice 6.4), as on an instance mid-rotation.
	masterKeys map[crypto.KeyID][]byte

	// Vault exports (Slice 6.6): the files' directory, and the builds the
	// API queued (tests run the worker's build themselves).
	exportFiles *export.LocalStorage
	exportQueue *exportQueueStub

	// google is the fake OpenID provider Google sign-in runs against
	// (Slice 4.6), served by googleSrv.
	google    *fakeoidc.Provider
	googleSrv *httptest.Server
	// github is the fake GitHub (Slice 4.7), served by githubSrv.
	github    *fakegithub.Server
	githubSrv *httptest.Server
	// oidc is the fake OpenID Connect provider (Slice 9.4); sso holds
	// accounts to it when a test turns SSO_REQUIRED on (ADR-072).
	oidc    *fakeoidc.Provider
	oidcURL string
	sso     *service.SSOPolicy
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

	container, connStr, err := testutil.StartPostgres(ctx)
	if err != nil {
		log.Printf("integration tests skipped (Docker unavailable?): %v", err)
		os.Exit(0)
	}

	poolConfig, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		log.Fatalf("integration harness: parse database url: %v", err)
	}
	poolConfig.ConnConfig.Tracer = &queries
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		log.Printf("integration tests skipped: connect: %v", err)
		_ = container.Terminate(ctx)
		os.Exit(0)
	}
	if err = testutil.ApplyMigrations(ctx, pool); err != nil {
		// A broken migration is a failure, not a reason to skip: only a
		// missing Docker skips the suite.
		log.Printf("integration tests: apply migrations: %v", err)
		pool.Close()
		_ = container.Terminate(ctx)
		os.Exit(1)
	}

	redisContainer, redisURL, err := testutil.StartRedis(ctx)
	if err != nil {
		log.Printf("integration tests skipped: start redis: %v", err)
		pool.Close()
		_ = container.Terminate(ctx)
		os.Exit(0)
	}
	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatalf("integration harness: parse redis url: %v", err)
	}
	rdb := redis.NewClient(redisOpts)

	app = newTestApp(pool, rdb)
	app.redisURL = redisURL
	code := m.Run()

	app.server.Close()
	app.googleSrv.Close()
	app.githubSrv.Close()
	_ = rdb.Close()
	if err := redisContainer.Terminate(ctx); err != nil {
		log.Printf("terminate redis container: %v", err)
	}
	pool.Close()
	if err := container.Terminate(ctx); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

// newPasskeys wires passkeys (Slice 12.2) for testWebURL.
func newPasskeys(db *database.Pool, rdb *redis.Client, twoFactor *service.TwoFactorService, sso *service.SSOPolicy, logger *zap.Logger) *service.PasskeyService {
	svc, err := service.NewPasskeyService(&service.PasskeyDeps{
		WebURL: testWebURL, Store: postgres.NewPasskeyStore(db), Ceremonies: mfachallenge.NewPasskeyCeremonies(rdb),
		TwoFactor: twoFactor, SSO: sso, Log: logger,
	})
	if err != nil {
		log.Fatalf("integration harness: passkeys: %v", err)
	}
	return svc
}

// newTestApp wires the real API stack over pool and returns it behind an
// httptest.Server. JWT keys are generated in-memory (nothing committed); config
// is built directly (no config.Load / env). AppEnv is "development" so the
// refresh cookie is non-Secure and would ride a cookie jar — though tests ferry
// the refresh token explicitly. Account emails go to a recording mailer, so
// tests read reset and verification tokens from what was "sent".
func newTestApp(pool *pgxpool.Pool, rdb *redis.Client) *testApp {
	dbPool := &database.Pool{Pool: pool}

	privB64, pubB64, err := generateJWTKeys()
	if err != nil {
		log.Fatalf("integration harness: %v", err)
	}
	jwtManager, err := jwt.NewManager(jwt.ManagerConfig{
		PrivateKey: privB64,
		PublicKey:  pubB64,
		Issuer:     testJWTIssuer,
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
		// Where Google sign-in redirects the browser (Slice 4.6).
		AppWebURL:       testWebURL,
		OIDCDisplayName: testOIDCName,
	}

	userStore := postgres.NewUserStore(dbPool)
	refreshStore := postgres.NewRefreshTokenStore(dbPool)
	singleUseStore := postgres.NewSingleUseTokenStore(dbPool)
	transactor := postgres.NewTransactor(dbPool)

	// Minimal Argon2id params keep the (per-request) hash fast; security of the
	// hash is irrelevant to these behavior tests.
	hasher := password.NewHasher(password.Params{
		Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	core, logs := observer.New(zap.DebugLevel)
	logger := zap.New(core)
	// Live updates (Slice 10.5) run for the whole suite, as in production.
	updates := live.NewPublisher(rdb, zap.NewNop())
	hub := live.NewHub(rdb, zap.NewNop())
	background.Start(updates.Run, hub.Run)
	accessSvc := service.NewAccessTokenService(postgres.NewAccessTokenStore(dbPool), logger).WithLive(updates)
	sessions := service.NewSessionRevoker(refreshStore, accessSvc, transactor).WithEmailChanges(postgres.NewAccountStore(dbPool))
	refreshSvc := service.NewRefreshTokenService(refreshStore, transactor, sessions, refreshsuccessor.NewRedisStore(rdb))
	// The real Redis-backed failed-login guard (ADR-027). Tests use unique
	// emails, so their counters never collide.
	loginGuard := service.NewLoginGuard(ratelimit.NewRedisLoginThrottle(rdb), testLoginMaxAttempts, 15*time.Minute, logger)
	mailer, cooldown := mock.NewAccountMailer(), mock.NewEmailCooldown()
	accountEmails := service.NewAccountEmails(singleUseStore, mailer, cooldown, logger)
	userSvc := service.NewUserService(userStore, singleUseStore, sessions, loginGuard, hasher, transactor, accountEmails, logger)
	// Open signup, like a default instance; TestSignup_* switch modes
	// (ADR-056).
	signup := service.NewSignupPolicy(postgres.NewSignupStore(dbPool), transactor, service.SignupRules{Mode: service.SignupOpen})
	userSvc.SetSignupPolicy(signup)
	// Single sign-on, off until a test turns it on (ADR-072).
	sso := service.NewSSOPolicy(postgres.NewOAuthStore(dbPool), false)
	signup.SetSSO(sso)
	userSvc.SetSSOPolicy(sso)

	healthHandler := handler.NewHealthHandler(dbPool, &database.Redis{Client: rdb})
	userHandler := handler.NewUserHandler(userSvc, refreshSvc, accessSvc, sessions, jwtManager, cfg, logger)
	serviceAccounts := postgres.NewServiceAccountStore(dbPool)
	authMiddleware := middleware.NewAuthMiddleware(jwtManager, accessSvc).
		WithServiceTokens(service.NewServiceTokenAuthenticator(serviceAccounts))
	auditLog := postgres.NewAuditStore(dbPool)
	auditStore := service.NewLiveAudit(auditLog, updates)
	memberships := postgres.NewMembershipStore(dbPool)
	workspaceSvc := service.NewWorkspaceService(postgres.NewWorkspaceStore(dbPool), memberships, auditStore, transactor)
	notifications := service.NewNotificationService(postgres.NewNotificationStore(dbPool), logger).WithLive(updates)
	roleMail := mock.NewRoleChangeMailer()
	inviteMailer := mock.NewInviteMailer()
	inviteStore := postgres.NewInviteStore(dbPool)
	vaultStore := postgres.NewVaultStore(dbPool)
	// A fresh random master key per run: nothing committed, and ciphertext
	// from one run can never open in another.
	masterKeys := map[crypto.KeyID][]byte{1: make([]byte, crypto.KeySize), 2: make([]byte, crypto.KeySize)}
	for _, k := range masterKeys {
		if _, randErr := rand.Read(k); randErr != nil {
			log.Fatalf("integration harness: master key: %v", randErr)
		}
	}
	secretCipher, err := crypto.NewKeyRing(masterKeys, 1)
	if err != nil {
		log.Fatalf("integration harness: cipher: %v", err)
	}
	twoFactorSvc := service.NewTwoFactorService(&service.TwoFactorDeps{
		Store: postgres.NewTwoFactorStore(dbPool), Users: userStore, Passwords: userSvc, Sealer: secretCipher,
		Challenges: mfachallenge.NewRedisStore(rdb), EmailCodes: mfachallenge.NewEmailCodes(rdb), Guard: loginGuard, Sessions: sessions,
		Emails: accountEmails, Managers: memberships, Tx: transactor, Log: logger,
	})
	userHandler.WithTwoFactor(twoFactorSvc)
	twoFactorHandler := handler.NewTwoFactorHandler(twoFactorSvc, userHandler)
	passkeySvc := newPasskeys(dbPool, rdb, twoFactorSvc, signup.SSO(), logger)
	// Active sessions and new-browser notices (Slice 7.3).
	sessionListSvc := service.NewSessionListService(postgres.NewSessionListStore(dbPool), refreshSvc, accountEmails, transactor, logger).WithLive(updates)
	userHandler.WithSignInNotices(sessionListSvc)
	reverifyMarks := mfachallenge.NewReverifyMarks(rdb)
	reverifySvc := service.NewReverifyService(refreshSvc, reverifyMarks, twoFactorSvc)
	secretStore := postgres.NewSecretStore(dbPool)
	secretSvc := service.NewSecretService(secretStore, vaultStore, secretCipher, transactor, auditStore)
	// Real Redis for unlock grants and the per-link unlock throttle; minimum
	// bcrypt cost keeps link passwords fast in tests.
	shareLinks := postgres.NewShareLinkStore(dbPool)
	grants := postgres.NewVaultGrantStore(dbPool)
	shareMail := mock.NewShareOpenedMailer()
	receivedMail := mock.NewSecretReceivedMailer()
	expiryWarnMail := mock.NewSecretExpiryMailer()
	secretExpiry := service.NewSecretExpiryService(postgres.NewSecretExpiryStore(dbPool), transactor, auditStore, logger).
		WithWarnings(postgres.NewSecretExpiryStore(dbPool), expiryWarnMail).
		WithNotifications(notifications)
	shareSvc := service.NewShareService(&service.ShareDeps{
		Links: shareLinks, Secrets: secretStore, Vaults: vaultStore,
		Cipher: secretCipher, Unlocks: shareunlock.NewRedisStore(rdb),
		Throttle: ratelimit.NewRedisLoginThrottle(rdb), Audit: auditStore, Tx: transactor, BcryptCost: 4,
		Mailer: shareMail,
	})
	secretHandler := handler.NewSecretHandler(secretSvc, logger)
	expiryMail := mock.NewVaultAccessMailer()
	vaultAccess := service.NewVaultAccessService(&service.VaultAccessDeps{
		Vaults: vaultStore, Members: memberships, Grants: grants, Links: shareLinks, Audit: auditStore, Tx: transactor,
		Mailer: expiryMail, Notifications: notifications, Invites: inviteStore,
	})
	inviteSvc := service.NewInviteService(&service.InviteDeps{
		Invites: inviteStore, Workspaces: workspaceSvc, Members: memberships, Users: userStore,
		Mailer: inviteMailer, Limiter: ratelimit.NewRedisStore(rdb), Audit: auditStore, Tx: transactor,
		Notifications: notifications, Access: vaultAccess,
	})
	accessMail := mock.NewAccessRequestMailer()
	requestSvc := service.NewAccessRequestService(&service.AccessRequestDeps{
		Requests: postgres.NewAccessRequestStore(dbPool), Access: vaultAccess, Workspaces: workspaceSvc,
		Mailer: accessMail, Audit: auditStore, Tx: transactor, Notifications: notifications,
	})
	// Google sign-in (Slice 4.6) against a fake OpenID provider.
	// The listener comes first: the provider needs its own URL (its
	// issuer) before it serves anything.
	oidcListener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("integration harness: fake oidc listener: %v", err)
	}
	fakeGoogle, err := fakeoidc.New("http://"+oidcListener.Addr().String(), testGoogleClientID, testGoogleClientSecret)
	if err != nil {
		log.Fatalf("integration harness: fake oidc: %v", err)
	}
	oidcServer := &httptest.Server{Listener: oidcListener, Config: &http.Server{Handler: fakeGoogle, ReadHeaderTimeout: 5 * time.Second}}
	oidcServer.Start()
	// GitHub (Slice 4.7) against a fake of its OAuth app flow and API.
	githubListener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("integration harness: fake github listener: %v", err)
	}
	fakeGitHub := fakegithub.New("http://"+githubListener.Addr().String(), testGitHubClientID, testGitHubClientSecret)
	githubServer := &httptest.Server{Listener: githubListener, Config: &http.Server{Handler: fakeGitHub, ReadHeaderTimeout: 5 * time.Second}}
	githubServer.Start()
	fakeOIDC, oidcURL := startFakeOIDC(testOIDCClientID, testOIDCClientSecret)
	oauthSvc := service.NewOAuthService(&service.OAuthDeps{
		Providers: map[string]service.OAuthProvider{
			service.ProviderGoogle: oauth.NewOIDC(&oauth.Config{
				Issuer: oidcServer.URL, ClientID: testGoogleClientID, ClientSecret: testGoogleClientSecret,
				RedirectURL: testGoogleRedirectURL,
			}),
			service.ProviderGitHub: oauth.NewGitHub(&oauth.GitHubConfig{
				URL: githubServer.URL, APIURL: fakeGitHub.APIURL(), ClientID: testGitHubClientID,
				ClientSecret: testGitHubClientSecret, RedirectURL: testGitHubRedirectURL,
			}),
			service.ProviderOIDC: oauth.NewOIDC(&oauth.Config{
				Issuer: oidcURL, ClientID: testOIDCClientID, ClientSecret: testOIDCClientSecret,
				RedirectURL: testOIDCRedirectURL,
			}),
		},
		Flows: oauth.NewFlows(rdb), Accounts: postgres.NewOAuthStore(dbPool), Users: userStore,
		Tx: transactor, Emails: accountEmails, Log: logger, Signup: signup, SSO: sso,
	})
	exportDir, err := os.MkdirTemp("", "vaultly-exports-")
	if err != nil {
		log.Fatalf("integration harness: export dir: %v", err)
	}
	exportFiles, err := export.NewLocalStorage(exportDir)
	if err != nil {
		log.Fatalf("integration harness: export storage: %v", err)
	}
	exportQueue := &exportQueueStub{}
	exportSvc := service.NewVaultExportService(&service.VaultExportDeps{
		Store: postgres.NewVaultExportStore(dbPool), Vaults: vaultStore, IPs: workspaceSvc, Audit: auditStore, Tx: transactor,
		Queue: exportQueue, Storage: exportFiles, Keys: secretCipher, Log: logger,
	})
	memberSvc := service.NewMemberService(&service.MemberDeps{
		Workspaces: workspaceSvc, Members: memberships, Links: shareLinks, Invites: inviteStore, Grants: grants, Passwords: userSvc, Audit: auditStore, Tx: transactor,
		SavedFilters:  postgres.NewSavedFilterStore(dbPool),
		Notifications: notifications, Mailer: roleMail, Log: logger,
	})
	// Account self-service (Slice 7.2).
	accountSvc := service.NewAccountService(&service.AccountDeps{
		Users: userStore, Accounts: postgres.NewAccountStore(dbPool), Workspaces: postgres.NewWorkspaceStore(dbPool),
		Members: memberSvc, Links: shareLinks, Sessions: sessions, Emails: accountEmails, Hasher: hasher,
		Audit: auditStore, Tx: transactor, Signup: signup, Log: logger,
	})
	adminSettings := handler.InstanceSettings(cfg, "test")
	handlers := router.Handlers{
		Live:          handler.NewLiveHandler(hub, live.NewLimiter(rdb, 100), zap.NewNop()),
		Account:       handler.NewAccountHandler(accountSvc, userHandler),
		Sessions:      handler.NewSessionListHandler(sessionListSvc),
		Notifications: handler.NewNotificationHandler(notifications),
		Instance:      handler.NewInstanceHandler(signup, handler.PublicSettings{ShareLinks: true, TrashDays: 30, IdleMinutes: 15}),
		OAuth:         handler.NewOAuthHandler(oauthSvc, userHandler, cfg, logger).WithPasskeys(passkeySvc.Available()),
		Health:        healthHandler,
		User:          userHandler,
		TwoFactor:     twoFactorHandler,
		Passkeys:      handler.NewPasskeyHandler(passkeySvc, twoFactorHandler),
		Reverify:      handler.NewReverifyHandler(reverifySvc),
		Workspace:     handler.NewWorkspaceHandler(workspaceSvc, thirtyDays),
		Vault:         handler.NewVaultHandler(service.NewVaultService(vaultStore, auditStore, transactor, notifications)),
		Access:        handler.NewVaultAccessHandler(vaultAccess),
		Trash:         handler.NewTrashHandler(service.NewTrashService(postgres.NewTrashDeleteStore(dbPool), transactor)),
		Requests:      handler.NewAccessRequestHandler(requestSvc),
		Dashboard:     handler.NewDashboardHandler(service.NewDashboardService(postgres.NewDashboardStore(dbPool), shareSvc, requestSvc, service.NewAuditService(auditLog))),
		Secret:        secretHandler,
		Version:       handler.NewSecretVersionHandler(secretSvc, secretHandler),
		Audit:         handler.NewAuditHandler(service.NewAuditService(auditLog), logger),
		Share:         handler.NewShareHandler(shareSvc, logger),
		Favorites:     handler.NewFavoriteHandler(service.NewFavoriteService(postgres.NewFavoriteStore(dbPool))),
		SecretRequests: handler.NewSecretRequestHandler(service.NewSecretRequestService(&service.SecretRequestDeps{
			Requests: postgres.NewSecretRequestStore(dbPool), Secrets: secretSvc, Vaults: vaultStore, Audit: auditStore,
			Tx: transactor, Notify: notifications, Mailer: receivedMail, Log: logger,
		})),
		Groups: handler.NewGroupHandler(service.NewGroupService(&service.GroupDeps{
			Groups: postgres.NewGroupStore(dbPool), Vaults: vaultStore, Members: memberships, Links: shareLinks, Audit: auditStore, Tx: transactor,
		})),
		SavedFilter: handler.NewSavedFilterHandler(service.NewSavedFilterService(postgres.NewSavedFilterStore(dbPool), vaultStore, transactor)),
		Invite:      handler.NewInviteHandler(inviteSvc),
		Export:      handler.NewVaultExportHandler(exportSvc, exportFiles, logger),
		Import:      handler.NewImportHandler(secretSvc, service.NewVaultService(vaultStore, auditStore, transactor, notifications), logger),
		Member:      handler.NewMemberHandler(memberSvc),
		// The admin area (Slice 9.3): its store on the app's pool, as in
		// production.
		Admin: handler.NewAdminHandler(newInstanceAdmin(dbPool, userStore, auditStore, sessions, accountEmails, notifications, userSvc, transactor, logger), userSvc,
			&adminSettings, func() jobs.Health { return jobs.ReadHealth(asynq.NewInspectorFromRedisClient(rdb)) }, logger),
		ServiceAccounts: handler.NewServiceAccountHandler(
			service.NewServiceAccountService(serviceAccounts, transactor, auditStore),
		),
		// Webhooks (Slice 10.2): the tests' receivers are on the loopback.
		Webhooks: handler.NewWebhookHandler(service.NewWebhookService(&service.WebhookDeps{
			Store: postgres.NewWebhookStore(dbPool), Sealer: secretCipher, Policy: loopbackOnly, AllowHTTP: true,
			Tx: transactor, Audit: auditStore,
		})),
		DeviceLogin: handler.NewDeviceLoginHandler(
			service.NewDeviceLoginService(devicelogin.NewRedisStore(rdb)), userHandler, userSvc, cfg.AppWebURL,
		),
	}
	apiMetrics := metrics.NewAPI("test", dbPool, middleware.LimitScopes())
	mw := router.Middleware{
		Observe: middleware.Observe(apiMetrics),
		Auth:    authMiddleware, Workspace: middleware.RequireWorkspace(workspaceSvc, zap.NewNop()),
		Verified:   middleware.RequireVerifiedEmail(userStore, zap.NewNop()),
		Reverified: middleware.RequireRecentVerification(reverifySvc, zap.NewNop()),

		ManagerTwoFactor:     middleware.RequireManagerTwoFactor(userStore, zap.NewNop()),
		ManagerTwoFactorPath: middleware.RequireManagerTwoFactorForPath(workspaceSvc, userStore, zap.NewNop()),
		OwnerTwoFactor:       middleware.RequireOwnerTwoFactor(userStore, zap.NewNop()),
	}

	// buildRouter assembles the real router over this stack with a real
	// Redis-backed auth rate limiter. Access logger is a nop. enableDocs=false
	// keeps the surface minimal.
	setup := func(handlers *router.Handlers, scope string, authLimit, userLimit int) http.Handler {
		store := ratelimit.NewRedisStore(rdb)
		limits := router.RateLimits{
			Auth: middleware.RateLimit(store, scope, authLimit, time.Minute, zap.NewNop()),
			User: middleware.UserRateLimit(store, scope+"-user", userLimit, time.Minute, zap.NewNop()),
			// Service tokens get the same budget, counted apart (Slice 8.1).
			Token:         middleware.ServiceTokenRateLimit(store, scope+"-token", userLimit, time.Minute, zap.NewNop()),
			Health:        middleware.UserRateLimit(store, scope+"-health", middleware.HealthChecksPerMinute, time.Minute, zap.NewNop()),
			TokenFailures: middleware.NewFailureBudget(store, scope+"-token-fail", authLimit, time.Minute, zap.NewNop()),
		}
		r, err := router.Setup(
			handlers, mw, limits, zap.NewNop(), zap.NewNop(),
			config.DefaultTrustedProxies, []string{"https://example.com"}, false,
		)
		if err != nil {
			log.Fatalf("integration harness: router setup: %v", err)
		}
		return r
	}
	buildRouter := func(scope string, authLimit, userLimit int) http.Handler {
		return setup(&handlers, scope, authLimit, userLimit)
	}

	return &testApp{
		metrics: apiMetrics,
		liveInstance: func(h *live.Hub, streams int) http.Handler {
			other := handlers
			other.Live = handler.NewLiveHandler(h, live.NewLimiter(rdb, streams), zap.NewNop()).WithHeartbeat(200 * time.Millisecond)
			return setup(&other, "live", 100_000, 100_000)
		},
		rdb:    rdb,
		signup: signup,
		// The suite's server: every auth request still runs through the real
		// limiter (and gets its headers), with a budget no test reaches.
		// TestAuthRateLimit_* builds its own tight-limit server via buildRouter.
		// It also records the routes the CLI calls (openapi_test.go).
		server:         httptest.NewServer(cliRoutes.wrap(buildRouter("auth", 100_000, 100_000))),
		buildRouter:    buildRouter,
		pool:           pool,
		redis:          rdb,
		db:             sqlc.New(dbPool),
		logs:           logs,
		mail:           mailer,
		cooldown:       cooldown,
		invites:        inviteMailer,
		accessMail:     accessMail,
		vaultAccess:    vaultAccess,
		expiryMail:     expiryMail,
		shareMail:      shareMail,
		receivedMail:   receivedMail,
		secretExpiry:   secretExpiry,
		expiryWarnMail: expiryWarnMail,
		notifications:  notifications,
		roleMail:       roleMail,
		client:         &http.Client{Timeout: 30 * time.Second},
		jwtPriv:        privB64,
		jwtPub:         pubB64,
		cipher:         secretCipher,
		masterKeys:     masterKeys,
		exportFiles:    exportFiles,
		exportQueue:    exportQueue,
		google:         fakeGoogle,
		googleSrv:      oidcServer,
		github:         fakeGitHub,
		oidc:           fakeOIDC,
		oidcURL:        oidcURL,
		sso:            sso,
		githubSrv:      githubServer,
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
			r.AddCookie(&http.Cookie{Name: cookie.RefreshCookieName, Value: token}) //nolint:gosec // test-only cookie over loopback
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
	header     http.Header
}

// refreshCookie returns the vaultly_refresh Set-Cookie cookie, or nil if the
// response did not set (or clear) it.
func (r response) refreshCookie() *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == cookie.RefreshCookieName {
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
		header:     resp.Header,
	}
}

// resetTables makes each test hermetic by clearing the user-facing tables after
// the test runs. It registers a t.Cleanup (so a failing or panicking test still
// resets the schema) and the next test starts from a clean slate. CASCADE
// follows the user_id FKs on the three child tables; all four are listed
// explicitly for clarity. Call it as the first line of any test that writes.
//
// A fresh context is used instead of t.Context because the test's context is
// already canceled by the time Cleanup functions run.
func (a *testApp) resetTables(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { a.truncateAll(t) })
}

// truncateAll empties the tables now. resetTables does it after a test;
// a test that needs an empty instance (no users) calls it first too.
func (a *testApp) truncateAll(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// audit_logs is append-only (ADR-035): resets go through its one
	// deliberate door, vaultly.audit_purge, set for this transaction only.
	_, err := a.pool.Exec(ctx, `BEGIN;
SET LOCAL vaultly.audit_purge = 'on';
TRUNCATE audit_logs, share_links, secret_versions, secrets, vault_memberships, access_requests, vaults, workspace_invites, workspace_memberships, workspaces, users, refresh_tokens, password_resets, email_verification_tokens, revoked_access_tokens RESTART IDENTITY CASCADE;
COMMIT;`)
	require.NoError(t, err)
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

// decodeError unmarshals the envelope's error field, failing the test if the
// body carries a success envelope instead. Returns the code and message so
// callers assert the wire contract exactly instead of substring-matching JSON.
func decodeError(t *testing.T, body []byte) (code, message string) {
	t.Helper()
	var env struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	if env.Error == nil {
		t.Fatalf("expected an error envelope but got success: %s", body)
	}
	return env.Error.Code, env.Error.Message
}

// requireErrorCode decodes the error envelope and asserts the exact code,
// replacing the substring-on-raw-JSON checks that could match coincidentally.
func requireErrorCode(t *testing.T, body []byte, want string) {
	t.Helper()
	code, _ := decodeError(t, body)
	require.Equalf(t, want, code, "error code (want %q): %s", want, body)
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

// markVerified verifies email's account directly, as following the emailed
// link would: workspaces need a verified email (Slice 4.1).
func (a *testApp) markVerified(t *testing.T, email string) {
	t.Helper()
	tag, err := a.pool.Exec(t.Context(),
		`UPDATE users SET email_verified_at = now() WHERE email = $1 AND email_verified_at IS NULL`, email)
	require.NoError(t, err)
	require.EqualValues(t, 1, tag.RowsAffected(), "verify %s", email)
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
	var ch dto.MFAChallengeResponse
	decodeData(t, res.body, &ch)
	if ch.MFARequired {
		// A person with a second factor (giveSecondFactor): finish with an
		// emailed code.
		var userID string
		require.NoError(t, a.pool.QueryRow(t.Context(), `SELECT id::text FROM users WHERE email = $1`, email).Scan(&userID))
		code := a.emailCodeFor(t, userID, email, func() response {
			return a.do(t, http.MethodPost, "/api/v1/auth/2fa/email/send", map[string]string{"mfaToken": ch.MFAToken})
		})
		res = a.secondStep(t, ch.MFAToken, code)
		require.Equalf(t, http.StatusOK, res.statusCode, "second step: %s", res.body)
	}
	var out dto.LoginResponse
	decodeData(t, res.body, &out)

	if c := res.refreshCookie(); c != nil {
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
	row, err := a.db.GetRefreshTokenByHash(t.Context(), hash)
	require.NoError(t, err)
	return row
}

// pastReuseGrace backdates a rotated token's rotation beyond the reuse grace
// window (ADR-037), so presenting it again is a replay rather than a
// concurrent refresh, without the test sleeping.
func (a *testApp) pastReuseGrace(t *testing.T, plainRefreshToken string) {
	t.Helper()
	hash, err := opaquetoken.Hash(plainRefreshToken)
	require.NoError(t, err)
	_, err = a.pool.Exec(t.Context(),
		`UPDATE refresh_tokens SET rotated_at = rotated_at - interval '1 minute' WHERE token_hash = $1`, hash)
	require.NoError(t, err)
}

// expiredAccessToken mints a JWT signed with the same keypair the server
// validates with (and the same issuer), but already past its exp — so the auth
// middleware rejects it on the exp claim without the test waiting out the TTL.
// userID is a real registered user's id; validation fails on exp before the
// subject is ever read.
func (a *testApp) expiredAccessToken(t *testing.T, userID uuid.UUID) string {
	t.Helper()
	mgr, err := jwt.NewManager(jwt.ManagerConfig{
		PrivateKey: a.jwtPriv,
		PublicKey:  a.jwtPub,
		Issuer:     testJWTIssuer,
		AccessTTL:  -time.Minute,
	})
	require.NoError(t, err)
	tok, err := mgr.GenerateAccessToken(userID, nil)
	require.NoError(t, err)
	return tok
}

// expireRefreshToken flips the stored row's expires_at into the past so the
// refresh service's ExpiresAt.Before(time.Now()) check rejects it — exercising
// the expired-refresh path over HTTP without waiting out the TTL.
func (a *testApp) expireRefreshToken(t *testing.T, plainRefreshToken string) {
	t.Helper()
	hash, err := opaquetoken.Hash(plainRefreshToken)
	require.NoError(t, err)
	_, err = a.pool.Exec(t.Context(),
		`UPDATE refresh_tokens SET expires_at = NOW() - INTERVAL '1 minute' WHERE token_hash = $1`, hash)
	require.NoError(t, err)
}

// mailCount is the number of account emails sent so far; pass it to
// tokensSince to see only what a request sent.
func (a *testApp) mailCount() int {
	return len(a.mail.Sent())
}

// tokensSince returns the token of every kind email sent since index since
// (see mailCount). The enumeration-safety tests assert it stays empty for an
// unknown email (no email = no oracle).
func (a *testApp) tokensSince(since int, kind service.AccountEmailKind) []string {
	var tokens []string
	sent := a.mail.Sent()[since:]
	for i := range sent {
		if sent[i].Kind == kind {
			tokens = append(tokens, sent[i].Token)
		}
	}
	return tokens
}

// requestAccountToken posts {"email": email} to path, asserts the
// enumeration-safe 200, and returns the token the resulting kind email
// carried. The per-account cooldown is cleared first so repeated requests
// in one test each send.
func (a *testApp) requestAccountToken(t *testing.T, path, email string, kind service.AccountEmailKind) string {
	t.Helper()
	a.cooldown.Clear()
	since := a.mailCount()
	res := a.do(t, http.MethodPost, path, map[string]string{"email": email})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s: %s", path, res.body)
	tokens := a.tokensSince(since, kind)
	require.Lenf(t, tokens, 1, "%s must send exactly one %s email", path, kind)
	return tokens[0]
}

// requestResetToken triggers the password-reset flow for email and returns
// the emailed reset token.
func (a *testApp) requestResetToken(t *testing.T, email string) string {
	t.Helper()
	return a.requestAccountToken(t, "/api/v1/auth/password-reset/request", email, service.AccountEmailPasswordReset)
}

// requestVerifyToken triggers the email-verification flow for email and
// returns the emailed token.
func (a *testApp) requestVerifyToken(t *testing.T, email string) string {
	t.Helper()
	return a.requestAccountToken(t, "/api/v1/auth/email-verification/request", email, service.AccountEmailVerify)
}

// exportQueueStub records the export builds the API queues (Slice 6.6).
type exportQueueStub struct {
	mu  sync.Mutex
	ids []uuid.UUID
}

func (q *exportQueueStub) EnqueueVaultExport(_ context.Context, id uuid.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ids = append(q.ids, id)
	return nil
}

func (q *exportQueueStub) last() (uuid.UUID, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.ids) == 0 {
		return uuid.Nil, false
	}
	return q.ids[len(q.ids)-1], true
}

// newInstanceAdmin builds the admin area's service as cmd/api does.
func newInstanceAdmin(db *database.Pool, users service.UserStore, audit service.AuditRecorder, sessions *service.SessionRevoker,
	emails *service.AccountEmails, notifications *service.NotificationService, verification service.VerificationResender, tx service.Transactor, logger *zap.Logger,
) *service.InstanceAdminService {
	store := postgres.NewInstanceAdminStore(db)
	return service.NewInstanceAdminService(&service.InstanceAdminDeps{
		Users: users, Store: store, Sessions: sessions, Verification: verification, Tx: tx,
		TwoFactor: service.NewTwoFactorResetService(&service.TwoFactorResetDeps{
			Users: users, Store: store, Workspaces: postgres.NewWorkspaceStore(db), Sessions: sessions, Audit: audit, Tx: tx, Emails: emails, Log: logger,
			Notifications: notifications,
		}),
	})
}

// startFakeOIDC serves a fake OpenID Connect provider for one client, and
// returns it with its URL (its issuer). It runs until the process exits.
func startFakeOIDC(clientID, secret string) (provider *fakeoidc.Provider, issuer string) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("integration harness: fake oidc listener: %v", err)
	}
	provider, err = fakeoidc.New("http://"+listener.Addr().String(), clientID, secret)
	if err != nil {
		log.Fatalf("integration harness: fake oidc: %v", err)
	}
	srv := &httptest.Server{Listener: listener, Config: &http.Server{Handler: provider, ReadHeaderTimeout: 5 * time.Second}}
	srv.Start()
	return provider, srv.URL
}
