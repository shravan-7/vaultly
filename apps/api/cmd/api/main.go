package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/api/router"
	"github.com/shravan-7/vaultly/internal/background"
	"github.com/shravan-7/vaultly/internal/buildinfo"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/devicelogin"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/healthcheck"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/live"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/metrics"
	"github.com/shravan-7/vaultly/internal/mfachallenge"
	"github.com/shravan-7/vaultly/internal/oauth"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/ratelimit"
	"github.com/shravan-7/vaultly/internal/refreshsuccessor"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/shareunlock"
	"github.com/shravan-7/vaultly/internal/tracing"
	"github.com/shravan-7/vaultly/internal/webhook"
	"github.com/shravan-7/vaultly/pkg/logger"
)

func main() {
	// The Compose health check (Slice 6.3): the image has no shell or curl,
	// so the binary probes its own /readyz.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probeReady())
	}
	serve()
}

// serve runs the API until SIGINT or SIGTERM.
func serve() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Root app logger + dedicated HTTP access logger, sharing one AtomicLevel so
	// a runtime level change (SIGHUP) applies to both.
	// pkg/logger holds no global, so nothing can nil-deref before this point and
	// every log site declares its dependency explicitly. Both are built before
	// the Sync defers are registered, so an init failure can os.Exit without
	// tripping gocritic's exitAfterDefer. The var is named zapLog (not log)
	// because gocritic treats a `log.Fatal` call as stdlib log.Fatal.
	zapLog, accessLogger, atom, err := newLoggers(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize loggers: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync(zapLog)
	defer logger.Sync(accessLogger)
	logger.ToggleDebugOnHUP(atom, zapLog)

	zapLog.Info("starting vaultly api",
		zap.String("env", cfg.AppEnv),
		zap.Int("port", cfg.AppPort),
	)

	stopTracing, err := tracing.Start(context.Background(), "vaultly-api", buildinfo.Version, zapLog)
	if err != nil {
		zapLog.Fatal("failed to set up tracing", zap.Error(err))
	}
	defer stopTracing()

	// Postgres is the system of record; Redis backs the shared rate-limit
	// counters (ADR-026). Both must be reachable at startup.
	db := mustConnectDatabase(cfg, zapLog)
	defer db.Close()
	rdb := mustConnectRedis(cfg, zapLog)
	defer closeRedis(rdb, zapLog)

	// Wire up dependencies: Database → Stores → Services → Handler. The narrow
	// stores, the refresh and access-token services, and the transactional user
	// service are assembled in newServices; a single Transactor serves every
	// multi-write operation — refresh-token rotation and the password-reset
	// cascade (ADR-019).
	// Emails are queued for the worker (ADR-040); the API never sends one.
	redisOpt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		zapLog.Fatal("invalid REDIS_URL", zap.Error(err))
	}
	queue := asynq.NewClient(redisOpt)
	defer closeQueue(queue, zapLog)

	// Live updates (Slice 10.5, ADR-077): what changes is published to
	// Redis, and the hub hands it to this instance's streams.
	updates := live.NewPublisher(rdb.Client, zapLog)
	hub := live.NewHub(rdb.Client, zapLog)
	defer background.Start(updates.Run, hub.Run)()

	svcs := newServices(db, rdb, queue, updates, cfg, zapLog)
	svcs.exports = newVaultExports(db, queue, svcs.recorder, cfg, zapLog)

	// Initialize JWT manager for token generation. newJWTManager narrows config
	// to just the fields the signer uses (see its doc comment).
	jwtManager, err := newJWTManager(cfg)
	if err != nil {
		zapLog.Fatal("failed to initialize JWT manager", zap.Error(err))
	}

	handlers := newHandlers(&svcs, db, rdb, jwtManager, cfg, zapLog)
	handlers.Live = handler.NewLiveHandler(hub, live.NewLimiter(rdb.Client, cfg.RateLimitStreams), zapLog)
	mw := newMiddleware(&svcs, db, jwtManager, zapLog)
	counts := metrics.NewAPI(buildinfo.Version, db, middleware.LimitScopes())
	mw.Observe = middleware.Observe(counts)
	stopMetrics, err := metrics.Serve(cfg.APIMetricsAddr, counts.Handler(), zapLog)
	if err != nil {
		zapLog.Fatal("failed to serve metrics", zap.Error(err))
	}
	defer stopMetrics()

	// Setup router. Trusted-proxy configuration (loopback-only by default) fails
	// fast here — a malformed TRUSTED_PROXIES entry is a startup error, not a
	// silent trust-everyone / trust-no-one fallback. See ADR-020. The final flag
	// enables the /docs Swagger UI everywhere except production, where the
	// endpoint surface should not be exposed.
	r, err := router.Setup(&handlers, mw, newRateLimits(cfg, rdb, zapLog), zapLog, accessLogger, cfg.TrustedProxies, cfg.CORSAllowedOrigins, !cfg.IsProduction())
	if err != nil {
		zapLog.Fatal("failed to set up router", zap.Error(err))
	}

	srv, err := newServer(cfg, r, zapLog)
	if err != nil {
		zapLog.Fatal("failed to set up the server", zap.Error(err))
	}
	srv.RegisterOnShutdown(hub.Shutdown)
	runServer(srv, zapLog)
}

// newServer builds the HTTP server, with limits on what a slow or idle client
// can hold on to.
func newServer(cfg *config.Config, h http.Handler, log *zap.Logger) (*http.Server, error) {
	// What net/http itself has to say, such as a client's broken connection.
	errorLog, err := zap.NewStdLogAt(log, zap.WarnLevel)
	if err != nil {
		return nil, fmt.Errorf("server log: %w", err)
	}
	return &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.AppPort),
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		// Longer than a proxy keeps a connection it may reuse.
		IdleTimeout:    3 * time.Minute,
		MaxHeaderBytes: 64 << 10,
		ErrorLog:       errorLog,
	}, nil
}

// runServer serves until the process is told to stop, then finishes the
// requests under way.
func runServer(srv *http.Server, zapLog *zap.Logger) {
	// Start server in a goroutine
	go func() {
		zapLog.Info("server listening", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zapLog.Fatal("server failed to start", zap.Error(err))
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	zapLog.Info("shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		zapLog.Error("server forced to shutdown", zap.Error(err))
	}

	zapLog.Info("server exited")
}

// newHandlers builds the HTTP handlers. The health handler takes the DB pool
// and Redis so /readyz can ping both; /healthz stays dependency-free.
func newHandlers(svcs *services, db *database.Pool, rdb *database.Redis, jwtManager *jwt.Manager, cfg *config.Config, log *zap.Logger) router.Handlers {
	settings := handler.InstanceSettings(cfg, buildinfo.Version)
	secretHandler := handler.NewSecretHandler(svcs.secrets, log)
	userHandler := handler.NewUserHandler(svcs.user, svcs.refresh, svcs.accessTokens, svcs.sessions, jwtManager, cfg, log).
		WithTwoFactor(svcs.twoFactor).WithSignInNotices(svcs.sessionList)
	twoFactorHandler := handler.NewTwoFactorHandler(svcs.twoFactor, userHandler)
	return router.Handlers{
		Health: handler.NewHealthHandler(db, rdb),
		Instance: handler.NewInstanceHandler(svcs.signup, handler.PublicSettings{
			ShareLinks: cfg.ShareLinksEnabled, TrashDays: cfg.TrashRetentionDays, IdleMinutes: cfg.IdleSignOutMinutes,
		}),
		User:           userHandler,
		TwoFactor:      twoFactorHandler,
		Passkeys:       handler.NewPasskeyHandler(svcs.passkeys, twoFactorHandler),
		Reverify:       handler.NewReverifyHandler(svcs.reverify),
		OAuth:          handler.NewOAuthHandler(svcs.oauth, userHandler, cfg, log).WithPasskeys(svcs.passkeys.Available()),
		Workspace:      handler.NewWorkspaceHandler(svcs.workspaces, time.Duration(cfg.TrashRetentionDays)*24*time.Hour),
		Vault:          handler.NewVaultHandler(svcs.vaults),
		Access:         handler.NewVaultAccessHandler(svcs.vaultAccess),
		Trash:          handler.NewTrashHandler(svcs.trash),
		Requests:       handler.NewAccessRequestHandler(svcs.requests),
		Secret:         secretHandler,
		Version:        handler.NewSecretVersionHandler(svcs.secrets, secretHandler),
		Audit:          handler.NewAuditHandler(svcs.audit, log),
		Share:          handler.NewShareHandler(svcs.shares, log),
		SavedFilter:    handler.NewSavedFilterHandler(svcs.savedFilters),
		Favorites:      handler.NewFavoriteHandler(service.NewFavoriteService(postgres.NewFavoriteStore(db))),
		Groups:         handler.NewGroupHandler(svcs.groups),
		SecretRequests: handler.NewSecretRequestHandler(svcs.secretRequests),
		Invite:         handler.NewInviteHandler(svcs.invites),
		Member:         handler.NewMemberHandler(svcs.members),
		Account:        handler.NewAccountHandler(svcs.accounts, userHandler),
		Sessions:       handler.NewSessionListHandler(svcs.sessionList),
		Notifications:  handler.NewNotificationHandler(svcs.notifications),
		// The dashboard counts through the pages' own listings (Slice 7.5).
		Dashboard: handler.NewDashboardHandler(service.NewDashboardService(postgres.NewDashboardStore(db), svcs.shares, svcs.requests, svcs.audit)),
		Export:    newExportHandler(svcs.exports, log),
		Import:    handler.NewImportHandler(svcs.secrets, svcs.vaults, log),
		// The admin area (Slice 9.3, ADR-071). Job health is read from the
		// worker's queues in Redis, through the API's own client.
		Admin: handler.NewAdminHandler(svcs.admin, svcs.user, &settings,
			func() jobs.Health { return jobs.ReadHealth(asynq.NewInspectorFromRedisClient(rdb.Client)) }, log),
		// Service accounts and their tokens (Slice 8.1, ADR-065).
		ServiceAccounts: handler.NewServiceAccountHandler(service.NewServiceAccountService(
			postgres.NewServiceAccountStore(db), postgres.NewTransactor(db), svcs.recorder,
		)),
		// Webhooks (Slice 10.2, ADR-074); the worker sends them.
		Webhooks: handler.NewWebhookHandler(service.NewWebhookService(&service.WebhookDeps{
			Store: postgres.NewWebhookStore(db), Sealer: newCipher(cfg, log),
			Policy: webhook.Policy{Allowed: cfg.WebhookAllowedNetworks}, AllowHTTP: len(cfg.WebhookAllowedNetworks) > 0,
			Tx: postgres.NewTransactor(db), Audit: svcs.recorder,
		})),
		// The CLI's browser sign-in (Slice 8.2, ADR-066).
		DeviceLogin: handler.NewDeviceLoginHandler(
			service.NewDeviceLoginService(devicelogin.NewRedisStore(rdb.Client)), userHandler, svcs.user, cfg.AppWebURL,
		),
	}
}

// newInstanceAdmin builds the admin area's service (Slice 9.3). Its store
// writes the instance audit log only through the owner's function, so it
// runs on the app's pool like everything else here.
func newInstanceAdmin(db *database.Pool, users service.UserStore, workspaces service.WorkspaceStore, audit service.AuditRecorder,
	sessions *service.SessionRevoker, emails *service.AccountEmails, notifications *service.NotificationService, verification service.VerificationResender,
	tx service.Transactor, log *zap.Logger,
) *service.InstanceAdminService {
	store := postgres.NewInstanceAdminStore(db)
	return service.NewInstanceAdminService(&service.InstanceAdminDeps{
		Users: users, Store: store, Sessions: sessions, Verification: verification, Tx: tx,
		TwoFactor: service.NewTwoFactorResetService(&service.TwoFactorResetDeps{
			Users: users, Store: store, Workspaces: workspaces, Sessions: sessions, Audit: audit, Tx: tx, Emails: emails, Log: log,
			Notifications: notifications,
		}),
	})
}

// newExportHandler serves exports; local files only with local storage.
func newExportHandler(e vaultExports, log *zap.Logger) *handler.VaultExportHandler {
	if e.files == nil {
		return handler.NewVaultExportHandler(e.svc, nil, log)
	}
	return handler.NewVaultExportHandler(e.svc, e.files, log)
}

func mustConnectDatabase(cfg *config.Config, log *zap.Logger) *database.Pool {
	db, err := database.NewPool(
		context.Background(),
		cfg.DatabaseURL,
		cfg.DatabaseMaxOpenConns,
		time.Duration(cfg.DatabaseConnMaxLifetime)*time.Minute,
	)
	if err != nil {
		log.Fatal("failed to connect to database", zap.Error(err))
	}
	log.Info("database connection established")
	return db
}

// mustConnectRedis connects to REDIS_URL or exits. Like the database, Redis
// must be reachable at startup: a bad URL or password fails here, not on the
// first rate-limited request.
func mustConnectRedis(cfg *config.Config, log *zap.Logger) *database.Redis {
	rdb, err := database.NewRedis(context.Background(), cfg.RedisURL, cfg.RedisMaxRetries, cfg.RedisPoolSize)
	if err != nil {
		log.Fatal("failed to connect to redis", zap.Error(err))
	}
	log.Info("redis connection established")
	return rdb
}

// newRateLimits builds the route-group limiters, counted in Redis so every API
// instance enforces the same limits. While Redis is unreachable they count in
// process instead, so the limits degrade to per-instance rather than
// disappearing (ADR-026).
//   - Auth: per client IP, RATE_LIMIT_AUTH_RPM on the unauthenticated auth
//     endpoints (ADR-026).
//   - User: per authenticated user, RATE_LIMIT_USER_RPM, the same for everyone
//     (ADR-028, ADR-056).
//   - Token: per service account token, RATE_LIMIT_TOKEN_RPM (Slice 8.1).
//   - TokenFailures: per client IP, RATE_LIMIT_TOKEN_FAIL_RPM refused
//     service tokens (bad, revoked or expired); over it, every token from
//     that IP is refused before any lookup until the minute ends, so
//     guessing can't turn into unbounded database work. Working tokens
//     never spend it.
func newRateLimits(cfg *config.Config, rdb *database.Redis, log *zap.Logger) router.RateLimits {
	store := ratelimit.NewFallbackStore(ratelimit.NewRedisStore(rdb.Client), ratelimit.NewMemoryStore(), log)
	return router.RateLimits{
		Auth:          middleware.RateLimit(store, middleware.LimitAuth, cfg.RateLimitAuthRPM, time.Minute, log),
		User:          middleware.UserRateLimit(store, middleware.LimitUser, cfg.RateLimitUserRPM, time.Minute, log),
		Token:         middleware.ServiceTokenRateLimit(store, middleware.LimitToken, cfg.RateLimitTokenRPM, time.Minute, log),
		Health:        middleware.UserRateLimit(store, middleware.LimitHealth, middleware.HealthChecksPerMinute, time.Minute, log),
		TokenFailures: middleware.NewFailureBudget(store, middleware.LimitTokenFailures, cfg.RateLimitTokenFailRPM, time.Minute, log),
	}
}

// closeQueue closes the task queue client at shutdown, logging (not failing
// on) an error.
func closeQueue(queue *asynq.Client, log *zap.Logger) {
	if err := queue.Close(); err != nil {
		log.Warn("failed to close task queue client", zap.Error(err))
	}
}

// closeRedis closes the Redis client at shutdown, logging (not failing on) an
// error.
func closeRedis(rdb *database.Redis, log *zap.Logger) {
	if err := rdb.Close(); err != nil {
		log.Warn("failed to close redis", zap.Error(err))
	}
}

// newLoggers builds the root app logger and the dedicated HTTP access logger
// from config, sharing one AtomicLevel. The access logger renders a compact
// positional line in dev and structured (sampled) JSON in prod (see
// pkg/logger.NewAccessLogger); it is separate from the root logger because the
// dev access line uses a different encoder, which zap fixes at core
// construction. The returned atom lets the caller change both loggers' level at
// runtime.
func newLoggers(cfg *config.Config) (root, access *zap.Logger, atom *zap.AtomicLevel, err error) {
	color := logger.ShouldColor(cfg.IsProduction())
	root, atom, err = logger.Initialize(&logger.Config{Environment: cfg.AppEnv, Level: cfg.LogLevel, Color: color})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("root logger: %w", err)
	}
	access, err = logger.NewAccessLogger(&logger.Config{Environment: cfg.AppEnv, Level: cfg.LogLevel, Color: color}, atom)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("access logger: %w", err)
	}
	return root, access, atom, nil
}

// services groups the domain services main wires into the handler and the
// auth middleware.
type services struct {
	// recorder writes the audit log and publishes live updates.
	recorder       service.AuditRecorder
	user           *service.UserService
	signup         *service.SignupPolicy
	refresh        *service.RefreshTokenService
	accessTokens   *service.AccessTokenService
	sessions       *service.SessionRevoker
	workspaces     *service.WorkspaceService
	vaults         *service.VaultService
	secrets        *service.SecretService
	audit          *service.AuditService
	shares         *service.ShareService
	savedFilters   *service.SavedFilterService
	groups         *service.GroupService
	secretRequests *service.SecretRequestService
	invites        *service.InviteService
	members        *service.MemberService
	accounts       *service.AccountService
	sessionList    *service.SessionListService
	vaultAccess    *service.VaultAccessService
	trash          *service.TrashService
	requests       *service.AccessRequestService
	twoFactor      *service.TwoFactorService
	passkeys       *service.PasskeyService
	reverify       *service.ReverifyService
	oauth          *service.OAuthService
	admin          *service.InstanceAdminService
	exports        vaultExports
	// notifications is the notification center (Slice 10.1).
	notifications *service.NotificationService
}

// vaultExports is the export service and, with local storage, the files
// the API serves (Slice 6.6).
type vaultExports struct {
	svc   *service.VaultExportService
	files *export.LocalStorage
}

// newVaultExports wires vault exports: the API asks for them (the worker
// builds them) and hands out download links. Exits on a storage error.
func newVaultExports(db *database.Pool, queue mail.Enqueuer, recorder service.AuditRecorder, cfg *config.Config, log *zap.Logger) vaultExports {
	storage, files, err := newExportStorage(cfg)
	if err != nil {
		log.Fatal("failed to set up export storage", zap.Error(err))
	}
	ring, err := cfg.MasterKeyRing()
	if err != nil {
		log.Fatal("failed to initialize the master key ring", zap.Error(err))
	}
	svc := service.NewVaultExportService(&service.VaultExportDeps{
		Store: postgres.NewVaultExportStore(db), Vaults: postgres.NewVaultStore(db), Audit: recorder,
		IPs: service.NewWorkspaceService(postgres.NewWorkspaceStore(db), postgres.NewMembershipStore(db), recorder, postgres.NewTransactor(db)),
		Tx:  postgres.NewTransactor(db), Queue: jobs.ExportQueue{Client: queue}, Storage: storage, Keys: ring, Log: log,
	})
	return vaultExports{svc: svc, files: files}
}

// newExportStorage builds EXPORT_STORAGE's driver (the worker uses the
// same settings).
func newExportStorage(cfg *config.Config) (export.Storage, *export.LocalStorage, error) {
	storage, files, err := export.NewStorage(cfg.ExportStorage, cfg.ExportDir, &export.S3Config{
		Bucket: cfg.S3Bucket, Region: cfg.S3Region, Endpoint: cfg.S3Endpoint,
		AccessKeyID: cfg.S3AccessKeyID, SecretKey: cfg.S3SecretKey, UsePathStyle: cfg.S3UsePathStyle,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("export storage: %w", err)
	}
	return storage, files, nil
}

// newPasskeys wires passkeys (Slice 12.2), bound to APP_WEB_URL's host.
func newPasskeys(db *database.Pool, rdb *database.Redis, twoFactor *service.TwoFactorService, sso *service.SSOPolicy, cfg *config.Config, log *zap.Logger) *service.PasskeyService {
	passkeys, err := service.NewPasskeyService(&service.PasskeyDeps{
		WebURL: cfg.AppWebURL, Store: postgres.NewPasskeyStore(db), Ceremonies: mfachallenge.NewPasskeyCeremonies(rdb.Client),
		TwoFactor: twoFactor, SSO: sso, Log: log,
	})
	if err != nil {
		log.Fatal("failed to set up passkeys", zap.Error(err))
	}
	if !passkeys.Available() {
		log.Info("passkeys are off: APP_WEB_URL is an IP address, and browsers only offer them to a host name")
	}
	return passkeys
}

// newSignupPolicy decides who may create an account (ADR-056), for password
// registration and social sign-up alike, holding new accounts and sign-ins
// to single sign-on when it's required (ADR-072); both are set on users.
func newSignupPolicy(db *database.Pool, tx service.Transactor, cfg *config.Config, users *service.UserService) *service.SignupPolicy {
	signup := service.NewSignupPolicy(postgres.NewSignupStore(db), tx, service.SignupRules{
		Mode: cfg.SignupMode, Domains: cfg.SignupAllowedDomains,
	})
	sso := service.NewSSOPolicy(postgres.NewOAuthStore(db), cfg.SSORequired)
	signup.SetSSO(sso)
	users.SetSignupPolicy(signup)
	users.SetSSOPolicy(sso)
	return signup
}

// newSecretRequests is the service that asks people for secrets (ADR-092).
func newSecretRequests(db *database.Pool, secrets *service.SecretService, audit service.AuditRecorder, tx service.Transactor, notify *service.NotificationService, mailer service.SecretReceivedMailer, cfg *config.Config, log *zap.Logger) *service.SecretRequestService {
	return service.NewSecretRequestService(&service.SecretRequestDeps{
		Requests: postgres.NewSecretRequestStore(db), Secrets: secrets, Vaults: postgres.NewVaultStore(db), Audit: audit,
		Tx: tx, Notify: notify, Mailer: mailer, Log: log, Disabled: !cfg.ShareLinksEnabled,
	})
}

// newGroups returns the group service (ADR-090).
func newGroups(db *database.Pool, audit service.AuditRecorder, tx service.Transactor) *service.GroupService {
	return service.NewGroupService(&service.GroupDeps{
		Groups: postgres.NewGroupStore(db), Vaults: postgres.NewVaultStore(db), Members: postgres.NewMembershipStore(db),
		Links: postgres.NewShareLinkStore(db), Audit: audit, Tx: tx,
	})
}

// newServices wires the four narrow stores into the refresh, access-token,
// session-revocation, and user services over a single Transactor. The
// Transactor backs every multi-write operation: refresh-token rotation
// (ADR-017), the transactional password-reset cascade (ADR-019), and ending
// all of a user's sessions (ADR-025), which joins the reset transaction when
// called from it.
func newServices(db *database.Pool, rdb *database.Redis, queue mail.Enqueuer, updates service.LivePublisher, cfg *config.Config, log *zap.Logger) services {
	userStore := postgres.NewUserStore(db)
	refreshTokenStore := postgres.NewRefreshTokenStore(db)
	singleUseTokenStore := postgres.NewSingleUseTokenStore(db)
	transactor := postgres.NewTransactor(db)

	accessTokenService := service.NewAccessTokenService(postgres.NewAccessTokenStore(db), log).WithLive(updates)
	sessionRevoker := service.NewSessionRevoker(refreshTokenStore, accessTokenService, transactor).WithEmailChanges(postgres.NewAccountStore(db))
	refreshService := service.NewRefreshTokenService(refreshTokenStore, transactor, sessionRevoker, refreshsuccessor.NewRedisStore(rdb.Client))
	loginGuard := service.NewLoginGuard(ratelimit.NewRedisLoginThrottle(rdb.Client), cfg.LoginMaxFailedAttempts,
		time.Duration(cfg.LoginLockoutMinutes)*time.Minute, log)
	cipher := newCipher(cfg, log)
	outbox := mail.NewOutbox(queue, cipher, cfg.AppWebURL)
	accountEmails := service.NewAccountEmails(singleUseTokenStore, outbox, ratelimit.NewRedisCooldown(rdb.Client), log)
	userService := service.NewUserService(userStore, singleUseTokenStore, sessionRevoker, loginGuard, newPasswordHasher(cfg), transactor, accountEmails, log)
	signup := newSignupPolicy(db, transactor, cfg, userService)
	vaultStore := postgres.NewVaultStore(db)
	auditStore := service.NewLiveAudit(postgres.NewAuditStore(db), updates)
	secretStore, memberships, workspaceStore := postgres.NewSecretStore(db), postgres.NewMembershipStore(db), postgres.NewWorkspaceStore(db)
	workspaces := service.NewWorkspaceService(workspaceStore, memberships, auditStore, transactor)
	notifications := service.NewNotificationService(postgres.NewNotificationStore(db), log).WithLive(updates)
	shareLinks, invites, grants := postgres.NewShareLinkStore(db), postgres.NewInviteStore(db), postgres.NewVaultGrantStore(db)
	secrets := service.NewSecretService(secretStore, vaultStore, cipher, transactor, auditStore)
	vaultAccess := service.NewVaultAccessService(&service.VaultAccessDeps{
		Vaults: vaultStore, Members: memberships, Grants: grants, Links: shareLinks, Audit: auditStore, Tx: transactor, Invites: invites,
	})
	twoFactor := service.NewTwoFactorService(&service.TwoFactorDeps{
		Store: postgres.NewTwoFactorStore(db), Users: userStore, Passwords: userService, Sealer: cipher,
		Challenges: mfachallenge.NewRedisStore(rdb.Client), EmailCodes: mfachallenge.NewEmailCodes(rdb.Client), Guard: loginGuard, Sessions: sessionRevoker,
		Emails: accountEmails, Managers: memberships, Tx: transactor, Log: log,
	})
	members := service.NewMemberService(&service.MemberDeps{
		Workspaces: workspaces, Members: memberships, Links: shareLinks, Invites: invites, Grants: grants,
		SavedFilters: postgres.NewSavedFilterStore(db), Passwords: userService, Audit: auditStore, Tx: transactor,
		Notifications: notifications, Mailer: outbox, Log: log,
	})
	return services{
		recorder:      auditStore,
		notifications: notifications,
		oauth: service.NewOAuthService(&service.OAuthDeps{
			Providers: newOAuthProviders(cfg), Flows: oauth.NewFlows(rdb.Client), Accounts: postgres.NewOAuthStore(db),
			Users: userStore, Tx: transactor, Emails: accountEmails, Log: log, Signup: signup, SSO: signup.SSO(),
		}),
		signup:       signup,
		sessionList:  service.NewSessionListService(postgres.NewSessionListStore(db), refreshService, accountEmails, transactor, log).WithLive(updates),
		admin:        newInstanceAdmin(db, userStore, workspaceStore, auditStore, sessionRevoker, accountEmails, notifications, userService, transactor, log),
		twoFactor:    twoFactor,
		passkeys:     newPasskeys(db, rdb, twoFactor, signup.SSO(), cfg, log),
		reverify:     service.NewReverifyService(refreshService, mfachallenge.NewReverifyMarks(rdb.Client), twoFactor),
		user:         userService,
		refresh:      refreshService,
		accessTokens: accessTokenService,
		sessions:     sessionRevoker,
		workspaces:   workspaces,
		invites: service.NewInviteService(&service.InviteDeps{
			Invites: invites, Workspaces: workspaces, Members: memberships, Users: userStore,
			Mailer: outbox, Limiter: ratelimit.NewRedisStore(rdb.Client), Audit: auditStore, Tx: transactor,
			TTL: time.Duration(cfg.EmailInviteTTLHours) * time.Hour, Notifications: notifications,
			Access: vaultAccess,
		}),
		members: members, vaultAccess: vaultAccess, trash: service.NewTrashService(postgres.NewTrashDeleteStore(db), transactor), secrets: secrets,
		accounts: service.NewAccountService(&service.AccountDeps{
			Users: userStore, Accounts: postgres.NewAccountStore(db), Workspaces: workspaceStore, Members: members,
			Links: shareLinks, Sessions: sessionRevoker, Emails: accountEmails, Hasher: newPasswordHasher(cfg),
			Audit: auditStore, Tx: transactor, Signup: signup, Log: log,
		}),
		requests: service.NewAccessRequestService(&service.AccessRequestDeps{
			Requests: postgres.NewAccessRequestStore(db), Access: vaultAccess, Workspaces: workspaces,
			Mailer: outbox, Audit: auditStore, Tx: transactor, Log: log, Notifications: notifications,
		}),
		vaults:         service.NewVaultService(vaultStore, auditStore, transactor, notifications),
		secretRequests: newSecretRequests(db, secrets, auditStore, transactor, notifications, outbox, cfg, log),
		audit:          service.NewAuditService(postgres.NewAuditStore(db)),
		groups:         newGroups(db, auditStore, transactor),
		savedFilters:   service.NewSavedFilterService(postgres.NewSavedFilterStore(db), vaultStore, transactor),
		shares: service.NewShareService(&service.ShareDeps{
			Links: shareLinks, Secrets: secretStore, Vaults: vaultStore, Cipher: cipher,
			Unlocks: shareunlock.NewRedisStore(rdb.Client), Throttle: ratelimit.NewRedisLoginThrottle(rdb.Client),
			Audit: auditStore, Tx: transactor, Mailer: outbox, Log: log, Disabled: !cfg.ShareLinksEnabled,
		}),
	}
}

// newCipher is the master key ring. The key was validated at config load
// (SECURITY.md §2.2). It also seals queued emails, so their links never sit
// in Redis in plaintext (ADR-040).
func newCipher(cfg *config.Config, log *zap.Logger) *crypto.KeyRing {
	cipher, err := cfg.MasterKeyRing()
	if err != nil {
		log.Fatal("failed to initialize secret encryption", zap.Error(err))
	}
	return cipher
}

// newJWTManager builds the JWT manager from config, handing it only the fields
// it uses — the RSA keypair, the issuer bound on both mint and validate, and
// the access-token TTL — rather than the whole *config.Config. The signer can
// therefore never reach unrelated secrets such as the vault master key or the
// database URL. Mirrors newPasswordHasher as the config→component seam.
// newOAuthProviders returns the configured sign-in providers: Google
// (Slice 4.6), GitHub (Slice 4.7) and the operator's OpenID Connect
// provider (Slice 9.4), each when its client is set.
func newOAuthProviders(cfg *config.Config) map[string]service.OAuthProvider {
	providers := map[string]service.OAuthProvider{}
	if cfg.GoogleEnabled() {
		providers[service.ProviderGoogle] = oauth.NewOIDC(&oauth.Config{
			Issuer: cfg.GoogleIssuerURL, ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret,
			RedirectURL: cfg.GoogleRedirectURL, Prompt: "select_account",
		})
	}
	if cfg.OIDCEnabled() {
		providers[service.ProviderOIDC] = oauth.NewOIDC(&oauth.Config{
			Issuer: cfg.OIDCIssuerURL, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			RedirectURL: cfg.OIDCRedirectURL, TrustEmail: cfg.OIDCTrustEmail,
		})
	}
	if cfg.GitHubEnabled() {
		providers[service.ProviderGitHub] = oauth.NewGitHub(&oauth.GitHubConfig{
			URL: cfg.GitHubURL, APIURL: cfg.GitHubAPIURL, ClientID: cfg.GitHubClientID,
			ClientSecret: cfg.GitHubClientSecret, RedirectURL: cfg.GitHubRedirectURL,
		})
	}
	return providers
}

func newJWTManager(cfg *config.Config) (*jwt.Manager, error) {
	return jwt.NewManager(jwt.ManagerConfig{
		PrivateKey: cfg.JWTPrivateKey,
		PublicKey:  cfg.JWTPublicKey,
		Issuer:     cfg.JWTIssuer,
		AccessTTL:  cfg.JWTAccessTTL,
	})
}

// newPasswordHasher builds the Argon2id password hasher from config-driven
// cost parameters (OWASP defaults via config). Salt and key lengths are fixed
// and not exposed. See ADR-018.
func newPasswordHasher(cfg *config.Config) *password.Hasher {
	// Salt and key lengths are fixed (not config-tunable); read them once from
	// the OWASP defaults instead of constructing DefaultParams twice.
	defaults := password.DefaultParams()
	return password.NewHasher(password.Params{
		Memory:      cfg.Argon2MemoryKiB,
		Iterations:  cfg.Argon2Iterations,
		Parallelism: cfg.Argon2Parallelism,
		SaltLength:  defaults.SaltLength,
		KeyLength:   defaults.KeyLength,
	})
}

// newMiddleware builds the request-scoped checks the router mounts: the
// token, the workspace, a verified email, two-factor for owners and admins,
// and recent re-verification.
func newMiddleware(svcs *services, db *database.Pool, jwtManager *jwt.Manager, zapLog *zap.Logger) router.Middleware {
	users := postgres.NewUserStore(db)
	return router.Middleware{
		// The auth middleware checks every signature-valid token against the
		// revocation store, so logout and password change take effect
		// immediately (ADR-024).
		// Service accounts' tokens are taken on the workspace routes they
		// may use (Slice 8.1, ADR-065).
		Auth: middleware.NewAuthMiddleware(jwtManager, svcs.accessTokens).
			WithServiceTokens(service.NewServiceTokenAuthenticator(postgres.NewServiceAccountStore(db))),
		// Workspace-scoped routes are authorized against the owner (ADR-030).
		Workspace: middleware.RequireWorkspace(svcs.workspaces, zapLog),
		// Workspaces need a verified email (Slice 4.1, ADR-048).
		Verified: middleware.RequireVerifiedEmail(users, zapLog),
		// Sensitive actions need recent re-verification (Slice 4.4, ADR-051).
		Reverified: middleware.RequireRecentVerification(svcs.reverify, zapLog),
		// Owners and admins need a second factor (Slice 4.5, ADR-052).
		ManagerTwoFactor:     middleware.RequireManagerTwoFactor(users, zapLog),
		ManagerTwoFactorPath: middleware.RequireManagerTwoFactorForPath(svcs.workspaces, users, zapLog),
		OwnerTwoFactor:       middleware.RequireOwnerTwoFactor(users, zapLog),
	}
}

// probeReady runs `api healthcheck`: GET /readyz on this container's API
// (APP_PORT), without loading the rest of the config.
func probeReady() int {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	return healthcheck.Main("http://127.0.0.1:" + port + "/readyz")
}
