package router

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/api/swagger"
	"github.com/shravan-7/vaultly/internal/tracing"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/logger"
	"github.com/shravan-7/vaultly/pkg/response"
)

// errReverifyUnwired: Setup was given no re-verification gate or handler.
var errReverifyUnwired = errors.New("router: the re-verification gate and handler are required")

// errManagerTwoFactorUnwired: Setup was given no two-factor gate for owners
// and admins.
var errManagerTwoFactorUnwired = errors.New("router: the owner and admin two-factor gates are required")

// RateLimits holds the rate-limiting middleware for each route group.
type RateLimits struct {
	// Auth wraps the unauthenticated auth endpoints: a per-client-IP budget
	// (middleware.RateLimit; ADR-026).
	Auth func(http.Handler) http.Handler
	// User wraps the authenticated endpoints: a per-user budget
	// (middleware.UserRateLimit; ADR-028).
	User func(http.Handler) http.Handler
	// Token is each service token's budget (Slice 8.1); nil uses User.
	Token func(http.Handler) http.Handler
	// Health is each person's budget of secret health checks, which decrypt
	// every secret they can open (ADR-089); nil leaves only User's.
	Health func(http.Handler) http.Handler
	// TokenFailures is each client IP's budget of refused service tokens
	// (Slice 8.1); nil skips it.
	TokenFailures *middleware.FailureBudget
}

// Handlers bundles the HTTP handlers the router mounts.
type Handlers struct {
	Health *handler.HealthHandler
	User   *handler.UserHandler
	// TwoFactor serves /auth/2fa (Slice 4.2).
	TwoFactor *handler.TwoFactorHandler
	// Passkeys serves /auth/passkeys and /auth/2fa/passkey (Slice 12.2);
	// nil leaves them unmounted.
	Passkeys *handler.PasskeyHandler
	// DeviceLogin serves /auth/device, the CLI's browser sign-in (Slice
	// 8.2); nil leaves it unmounted.
	DeviceLogin *handler.DeviceLoginHandler
	// Reverify serves POST /auth/reverify (Slice 4.4).
	Reverify *handler.ReverifyHandler
	// OAuth serves /auth/oauth: provider sign-in, linking, unlinking and
	// re-verification (Slices 4.6, 4.7). Nil mounts none of it.
	OAuth       *handler.OAuthHandler
	Workspace   *handler.WorkspaceHandler
	Vault       *handler.VaultHandler
	Access      *handler.VaultAccessHandler
	Trash       *handler.TrashHandler
	Requests    *handler.AccessRequestHandler
	Secret      *handler.SecretHandler
	Version     *handler.SecretVersionHandler
	Audit       *handler.AuditHandler
	Share       *handler.ShareHandler
	SavedFilter *handler.SavedFilterHandler
	Groups      *handler.GroupHandler
	Favorites   *handler.FavoriteHandler
	// SecretRequests asks people for secrets (ADR-092).
	SecretRequests *handler.SecretRequestHandler
	// Export serves vault exports (Slice 6.6); nil turns the routes off.
	Export *handler.VaultExportHandler
	// Import serves imports into a vault (Slice 9.1).
	Import *handler.ImportHandler
	// Admin serves the admin area, /admin (Slice 9.3, ADR-071).
	Admin  *handler.AdminHandler
	Invite *handler.InviteHandler
	Member *handler.MemberHandler
	// Account serves account self-service (Slice 7.2).
	Account *handler.AccountHandler
	// Sessions serves the caller's active sessions (Slice 7.3).
	Sessions *handler.SessionListHandler
	// Notifications serves the notification center (Slice 10.1).
	Notifications *handler.NotificationHandler
	// Instance serves GET /instance: signup mode and setup (ADR-056).
	Instance *handler.InstanceHandler
	// Dashboard serves the dashboard's counts (Slice 7.5).
	Dashboard *handler.DashboardHandler
	// ServiceAccounts serves /service-accounts (Slice 8.1); nil leaves the
	// routes unmounted.
	ServiceAccounts *handler.ServiceAccountHandler
	// Webhooks serves /webhooks (Slice 10.2); nil leaves it unmounted.
	Webhooks *handler.WebhookHandler
	// Live serves GET /events (Slice 10.5); nil leaves it unmounted.
	Live *handler.LiveHandler
}

// Middleware bundles the request-scoped middleware the router mounts.
type Middleware struct {
	// Auth validates the bearer token (RequireAuth).
	Auth *middleware.AuthMiddleware
	// Workspace verifies X-Workspace-ID on workspace-scoped routes
	// (middleware.RequireWorkspace; ADR-030).
	Workspace func(http.Handler) http.Handler
	// Verified lets only users with a verified email through
	// (middleware.RequireVerifiedEmail; Slice 4.1). Nil passes everyone.
	Verified func(http.Handler) http.Handler
	// Reverified guards sensitive actions: the session must have
	// re-verified recently (middleware.RequireRecentVerification; Slice
	// 4.4, ADR-051). Required: Setup fails without it.
	Reverified func(http.Handler) http.Handler
	// ManagerTwoFactor and ManagerTwoFactorPath stop owners and admins
	// without a second factor at their workspace's routes, header-scoped
	// and /workspaces/{id} (middleware.RequireManagerTwoFactor*; Slice
	// 4.5, ADR-052). Required: Setup fails without them.
	ManagerTwoFactor     func(http.Handler) http.Handler
	ManagerTwoFactorPath func(http.Handler) http.Handler
	// OwnerTwoFactor is the same for restoring a deleted workspace
	// (middleware.RequireOwnerTwoFactor).
	OwnerTwoFactor func(http.Handler) http.Handler
	// Observe counts and traces every request (middleware.Observe; Slice
	// 11.1). Nil does neither.
	Observe func(http.Handler) http.Handler
}

// gates are the per-route checks after sign-in, in the order they run:
// a verified email, two-factor for owners and admins, then recent
// re-verification for sensitive actions.
type gates struct {
	verified, managerTwoFactor, managerTwoFactorPath, ownerTwoFactor, reverified func(http.Handler) http.Handler
}

// useBase mounts what every request goes through, and the answers for those no
// route takes.
func useBase(r chi.Router, observe func(http.Handler) http.Handler, trusted []netip.Prefix, log, accessLogger *zap.Logger, corsAllowedOrigins []string) {
	// Middleware chain (ARCHITECTURE.md §3): give each request an id, resolve
	// the trusted client IP, log the request, recover from panics, then enforce
	// CORS. RealIP runs outer to accessLog so the logger reads the resolved IP
	// from the request context, and before the auth handlers so
	// ClientIPFromContext is always populated. Counting and logging go around
	// Recover, so they see a panic's 500 too.
	r.Use(orPass(observe))
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP(trusted))
	// Client IP and user agent for audit records (after RealIP; ADR-035).
	r.Use(middleware.RequestInfo)
	r.Use(accessLog(accessLogger))
	r.Use(middleware.Recover(log))
	r.Use(middleware.CORS(corsAllowedOrigins))
	// Before the routes, which take these over from here.
	r.NotFound(notFound)
	r.MethodNotAllowed(methodNotAllowed(r))
}

// Setup configures all routes for the API server and returns the assembled
// http.Handler (a chi.Router). trustedProxies is the list of IPs/CIDRs allowed
// to set X-Forwarded-For (loopback-only by default); a bad entry fails fast
// here rather than silently trusting no one — or everyone (ADR-020).
// corsAllowedOrigins is the allowlist the CORS middleware enforces (localhost
// dev origins by default). accessLogger drives the per-request access log — in
// dev it renders a compact positional line, in prod structured JSON; build it
// with logger.NewAccessLogger. log gets everything else, such as a panic.
// limits holds the rate limiters for the route
// groups (ADR-026, ADR-028).
func Setup(h *Handlers, mw Middleware, limits RateLimits, log, accessLogger *zap.Logger, trustedProxies, corsAllowedOrigins []string, enableDocs bool) (http.Handler, error) {
	// The re-verification gate fails closed: a missing one would let every
	// sensitive action through unasked (Slice 4.4).
	if mw.Reverified == nil || h.Reverify == nil {
		return nil, errReverifyUnwired
	}
	if mw.ManagerTwoFactor == nil || mw.ManagerTwoFactorPath == nil || mw.OwnerTwoFactor == nil {
		return nil, errManagerTwoFactorUnwired
	}
	// A malformed TRUSTED_PROXIES is a startup error (ADR-020).
	trusted, err := middleware.ParseTrustedProxies(trustedProxies)
	if err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	r := chi.NewRouter()

	useBase(r, mw.Observe, trusted, log, accessLogger, corsAllowedOrigins)

	// Health endpoints (no auth required): /healthz is a dependency-free liveness
	// probe; /readyz pings the datastore and withholds traffic when it is down.
	r.Get("/healthz", h.Health.GetHealth)
	r.Get("/readyz", h.Health.GetReady)

	// API docs (dev + staging only). Disabled in production via enableDocs
	// (= !cfg.IsProduction() at the call site) so the endpoint surface is not
	// exposed publicly. /docs serves a static Swagger UI shell that loads
	// swagger-ui-bundle from a CDN and points it at the embedded OpenAPI spec
	// at /docs/openapi.yaml — no Go swagger library is used.
	if enableDocs {
		docs := swagger.NewHandler()
		r.Get("/docs", docs.UI)
		r.Get("/docs/openapi.yaml", docs.Spec)
	}

	g := gates{
		verified:             orPass(mw.Verified),
		managerTwoFactor:     mw.ManagerTwoFactor,
		managerTwoFactorPath: mw.ManagerTwoFactorPath,
		ownerTwoFactor:       mw.OwnerTwoFactor,
		reverified:           mw.Reverified,
	}

	// API v1 routes
	r.Route("/api/v1", func(r chi.Router) {
		// Nothing the API returns may be cached (Slice 7.1).
		r.Use(middleware.NoStore)

		// All but the live stream, which stays open, has to end (Deadline).
		r.Group(func(r chi.Router) {
			r.Use(middleware.Deadline(middleware.RequestDeadline))

			// Auth routes (no auth required for login/register/refresh)
			r.Route("/auth", func(r chi.Router) { mountAuth(r, h, mw, limits, g) })

			mountPublic(r, h, limits)

			// Protected routes (auth required)
			r.Group(func(r chi.Router) {
				r.Use(mw.Auth.RequireAuth())
				// Per-user budget (ADR-028). After RequireAuth, so it keys on
				// the authenticated user, not the IP.
				r.Use(limits.User)
				r.Get("/users/me", h.User.GetMe)
				mountAccount(r, h.Account, g.reverified)
				if h.Admin != nil {
					r.Route("/admin", func(r chi.Router) { mountAdmin(r, h.Admin, g.reverified) })
				}
				mountSessions(r, h.Sessions)
				mountNotifications(r, h.Notifications)
				// Sign out everywhere (ADR-025). Behind auth, unlike /auth/logout,
				// so the caller is identified by a valid, non-revoked token.
				r.Post("/auth/logout-all", h.User.LogoutAll)
				// A fresh verification link for the signed-in user, paced to one a
				// minute (Slice 2.1, ADR-040).
				r.Post("/auth/email-verification/resend", h.User.ResendEmailVerification)
				// Two-factor settings (Slice 4.2, ADR-049).
				r.Get("/auth/2fa", h.TwoFactor.Status)
				r.Post("/auth/2fa/totp/setup", h.TwoFactor.SetupTOTP)
				r.Post("/auth/2fa/totp/enable", h.TwoFactor.EnableTOTP)
				r.Post("/auth/2fa/totp/disable", h.TwoFactor.DisableTOTP)
				r.Post("/auth/2fa/backup-codes", h.TwoFactor.RegenerateBackupCodes)
				// Email codes (Slice 4.3, ADR-050).
				r.Post("/auth/2fa/email/setup", h.TwoFactor.StartEmailOTP)
				r.Post("/auth/2fa/email/enable", h.TwoFactor.EnableEmailOTP)
				r.Post("/auth/2fa/email/disable", h.TwoFactor.DisableEmailOTP)
				r.Post("/auth/2fa/email/code", h.TwoFactor.SendConfirmCode)
				// Re-verification before sensitive actions (Slice 4.4, ADR-051).
				r.Post("/auth/reverify", h.Reverify.Reverify)
				// The invitee's side (Slice 2.5): the token is in the body.
				r.Post("/invites/inspect", h.Invite.Inspect)
				r.Post("/invites/accept", h.Invite.Accept)

				// Workspace management (Slice 1.2). The workspace comes from the
				// path: these routes manage workspaces rather than act in one.
				// All but the list need a verified email (Slice 4.1, ADR-048).
				r.Route("/workspaces", func(r chi.Router) { mountWorkspaces(r, h, g) })
			})

			mountWorkspaceGroup(r, h, mw, limits, g)

			// Ping endpoint for testing
			r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
				response.Success(w, http.StatusOK, map[string]any{"message": "pong"})
			})
		})
		mountLive(r, h.Live, mw, limits, g)
	})

	return r, nil
}

// mountWorkspaceGroup mounts the workspace-scoped routes: a person's JWT or
// a service account's token (Slice 8.1, ADR-065), each under its own
// budget; a verified email (Slice 4.1), then X-Workspace-ID is verified once
// here, and handlers read the workspace only from the context (SECURITY.md
// §8, layer 2).
func mountWorkspaceGroup(r chi.Router, h *Handlers, mw Middleware, limits RateLimits, g gates) {
	r.Group(func(r chi.Router) {
		r.Use(mw.Auth.RequireAuthOrServiceToken(limits.TokenFailures))
		r.Use(middleware.ByPrincipal(limits.User, orDefault(limits.Token, limits.User)))
		r.Use(g.verified)
		r.Use(mw.Workspace)
		// Owners and admins need a second factor (Slice 4.5).
		r.Use(g.managerTwoFactor)
		mountWorkspaceScoped(r, h, g.reverified, orDefault(limits.Health, noLimit))
	})
}

func noLimit(next http.Handler) http.Handler { return next }

// mountLive mounts the live updates of the current workspace (Slice 10.5,
// ADR-077), behind the checks of any workspace route, for people only. The
// time is noted first: access that changes while they run refuses the stream.
func mountLive(r chi.Router, h *handler.LiveHandler, mw Middleware, limits RateLimits, g gates) {
	if h == nil {
		return
	}
	r.With(middleware.NoteStart, mw.Auth.RequireAuth(), limits.User, g.verified, mw.Workspace, g.managerTwoFactor).
		Get("/events", h.Stream)
}

// mountPublic mounts the endpoints that need no account, under the per-IP
// budget like the other unauthenticated endpoints.
func mountPublic(r chi.Router, h *Handlers, limits RateLimits) {
	r.Group(func(r chi.Router) {
		r.Use(limits.Auth)
		// What the sign-up page needs to know (ADR-056).
		if h.Instance != nil {
			r.Get("/instance", h.Instance.Get)
		}
		// An export's file, by its signed link (Slice 6.6; local storage).
		if h.Export != nil {
			r.Get("/exports/{exportId}/file", h.Export.File)
		}
		// Public share links (Slice 1.8, ADR-006); unlock attempts are also
		// throttled per link.
		// The token travels in X-Share-Token (ADR-086). In the path, a proxy's
		// log can keep it; that form stays for links' older clients.
		r.Get("/share", h.Share.Get)
		r.Post("/share/unlock", h.Share.Unlock)
		r.Get("/share/{token}", h.Share.Get)
		r.Post("/share/{token}/unlock", h.Share.Unlock)
		// Sending a secret someone asked for (ADR-092): the same header.
		r.Get("/secret-request", h.SecretRequests.Inspect)
		r.Post("/secret-request", h.SecretRequests.Answer)
	})
}

// mountAuth mounts /auth: the routes that need no session, and Google
// sign-in.
func mountAuth(r chi.Router, h *Handlers, mw Middleware, limits RateLimits, g gates) {
	mountPublicAuth(r, h, limits)
	if h.OAuth != nil {
		mountOAuth(r, h.OAuth, limits, chi.Chain(mw.Auth.RequireAuth(), limits.User), g.reverified)
	}
	if h.Passkeys != nil {
		mountPasskeys(r, h.Passkeys, limits, chi.Chain(mw.Auth.RequireAuth(), limits.User), g.reverified)
	}
	if h.DeviceLogin != nil {
		mountDeviceLogin(r, h.DeviceLogin, limits, chi.Chain(mw.Auth.RequireAuth(), limits.User), g.reverified)
	}
}

// mountPasskeys mounts passkey sign-in, the passkey second step, and the
// signed-in person's passkeys (Slice 12.2, ADR-082). Signing in shares the
// per-IP budget of the other unauthenticated entry points. Adding one adds a
// way in and removing one may turn two-factor off, so both need a recent
// re-verification (ADR-051).
func mountPasskeys(r chi.Router, h *handler.PasskeyHandler, limits RateLimits, signedIn chi.Middlewares, reverified func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(limits.Auth)
		r.Post("/passkeys/signin/begin", h.BeginSignIn)
		r.Post("/passkeys/signin/finish", h.FinishSignIn)
		r.Post("/2fa/passkey/begin", h.BeginSecondStep)
		r.Post("/2fa/passkey/verify", h.FinishSecondStep)
	})
	r.Group(func(r chi.Router) {
		r.Use(signedIn...)
		r.Get("/passkeys", h.List)
		r.With(reverified).Post("/passkeys/register/begin", h.BeginRegistration)
		r.With(reverified).Post("/passkeys/register/finish", h.FinishRegistration)
		r.Patch("/passkeys/{id}", h.Rename)
		r.With(reverified).Delete("/passkeys/{id}", h.Remove)
		r.Post("/passkeys/confirm/begin", h.BeginConfirm)
		r.Post("/passkeys/confirm/finish", h.FinishConfirm)
	})
}

// mountDeviceLogin mounts /auth/device (Slice 8.2, ADR-066). Starting one
// shares the per-IP budget of the other unauthenticated entry points.
// Polling needs the 256-bit device code and is paced by the flow itself
// (slow_down), so it gets the larger per-user budget, which keys an
// unauthenticated caller by IP. Seeing and deciding a request is for a
// signed-in person; approving signs a new device in, so it needs a recent
// re-verification (ADR-051).
func mountDeviceLogin(r chi.Router, h *handler.DeviceLoginHandler, limits RateLimits, signedIn chi.Middlewares, reverified func(http.Handler) http.Handler) {
	r.With(limits.Auth).Post("/device", h.Start)
	r.With(limits.User).Post("/device/token", h.Token)
	r.Group(func(r chi.Router) {
		r.Use(signedIn...)
		r.Get("/device/{code}", h.Show)
		r.With(reverified).Post("/device/{code}/approve", h.Approve)
		r.Post("/device/{code}/deny", h.Deny)
	})
}

// mountAccount mounts account self-service (Slice 7.2, ADR-062). The name
// is not sensitive; the password, the email and deleting the account are,
// so they need a recent re-verification (ADR-051).
func mountAccount(r chi.Router, a *handler.AccountHandler, reverified func(http.Handler) http.Handler) {
	r.Patch("/users/me", a.UpdateProfile)
	r.With(reverified).Post("/users/me/password", a.ChangePassword)
	r.With(reverified).Post("/users/me/email", a.RequestEmailChange)
	r.With(reverified).Delete("/users/me", a.Delete)
}

// mountAdmin mounts the admin area (Slice 9.3, ADR-071): people only, an
// enabled instance admin with two-factor on. What changes an account needs
// a recent re-verification, as resetting someone's two-factor did for the
// operator (ADR-064).
func mountAdmin(r chi.Router, a *handler.AdminHandler, reverified func(http.Handler) http.Handler) {
	r.Use(a.RequireAdmin)
	r.Get("/users", a.ListUsers)
	r.Get("/settings", a.Settings)
	r.Get("/audit", a.Audit)
	r.Post("/users/{id}/verification", a.ResendVerification)
	r.Group(func(r chi.Router) {
		r.Use(reverified)
		r.Post("/users/{id}/disable", a.Disable)
		r.Post("/users/{id}/enable", a.Enable)
		r.Post("/users/{id}/two-factor-reset", a.ResetTwoFactor)
		r.Put("/users/{id}/admin", a.Promote)
		r.Delete("/users/{id}/admin", a.Demote)
	})
}

// mountSessions mounts the caller's active sessions (Slice 7.3, ADR-063).
// Signing sessions out protects the account, so it needs no
// re-verification.
func mountSessions(r chi.Router, s *handler.SessionListHandler) {
	r.Get("/users/me/sessions", s.List)
	r.Post("/users/me/sessions/sign-out-others", s.SignOutOthers)
	r.Delete("/users/me/sessions/{id}", s.SignOut)
	r.Put("/users/me/preferences", s.SetPreferences)
}

// mountNotifications mounts the caller's notification center (Slice 10.1,
// ADR-073), across all their workspaces, if there is one.
func mountNotifications(r chi.Router, n *handler.NotificationHandler) {
	if n == nil {
		return
	}
	r.Get("/users/me/notifications", n.List)
	r.Post("/users/me/notifications/read-all", n.MarkAllRead)
	r.Post("/users/me/notifications/{id}/read", n.MarkRead)
	r.Get("/users/me/notification-preferences", n.Preferences)
	r.Put("/users/me/notification-preferences", n.SetPreference)
}

// mountPublicAuth mounts the /auth routes that need no session: signing in
// (with its two-factor step), refreshing, and the emailed-token flows.
func mountPublicAuth(r chi.Router, h *Handlers, limits RateLimits) {
	// Session maintenance: not rate limited. Each needs a 256-bit
	// refresh token or a valid access token, so there is nothing to
	// guess, and the web client refreshes on every page load.
	r.Post("/refresh", h.User.Refresh)
	r.Post("/logout", h.User.Logout)

	// Unauthenticated entry points: credential guessing, account
	// probing, and email bombing all go through these, so they share
	// one per-client-IP budget (RATE_LIMIT_AUTH_RPM; ADR-026).
	r.Group(func(r chi.Router) {
		r.Use(limits.Auth)
		r.Post("/register", h.User.Register)
		r.Post("/login", h.User.Login)

		// Password reset routes (no auth required)
		r.Post("/password-reset/request", h.User.RequestPasswordReset)
		r.Post("/password-reset/confirm", h.User.ResetPassword)

		// Email verification routes (no auth required)
		r.Post("/email-verification/request", h.User.RequestEmailVerification)
		r.Post("/verify-email", h.User.VerifyEmail)
		// The link sent to a new address (Slice 7.2): the token is the
		// proof, so it works from any device.
		r.Post("/email-change/confirm", h.Account.ConfirmEmailChange)

		// The second sign-in step (Slice 4.2): a challenge from a
		// correct password, plus a code.
		r.Post("/2fa/verify", h.TwoFactor.Verify)
		// A code by email for that step (Slice 4.3).
		r.Post("/2fa/email/send", h.TwoFactor.SendSignInCode)
	})
}

// mountOAuth mounts /auth/oauth (Slice 4.6, ADR-053). Signing in with
// Google shares the per-IP budget of the other unauthenticated entry
// points; listing providers doesn't, since every sign-in page asks.
// Linking and unlinking are for a signed-in user, and need recent
// re-verification (Slice 4.4). They're mounted here rather than with the
// other signed-in routes so each path lives in one router.
func mountOAuth(r chi.Router, h *handler.OAuthHandler, limits RateLimits, signedIn chi.Middlewares, reverified func(http.Handler) http.Handler) {
	r.Get("/oauth/providers", h.Providers)
	r.Group(func(r chi.Router) {
		r.Use(limits.Auth)
		r.Get("/oauth/{provider}", h.Start)
		r.Get("/oauth/{provider}/callback", h.Callback)
		r.Post("/oauth/complete", h.Complete)
	})
	r.Group(func(r chi.Router) {
		r.Use(signedIn...)
		r.Get("/oauth/accounts", h.SignInMethods)
		r.With(reverified).Post("/oauth/{provider}/link", h.Link)
		r.With(reverified).Delete("/oauth/{provider}", h.Unlink)
	})
}

// mountWorkspaces mounts /workspaces: managing workspaces, their members and
// their invitations. The workspace comes from the path.
func mountWorkspaces(r chi.Router, h *Handlers, g gates) {
	// Listing your workspaces stays open while unverified: it's how the app
	// learns there's nothing to show yet.
	r.Get("/", h.Workspace.List)
	r.Group(func(r chi.Router) {
		r.Use(g.verified)
		mountWorkspaceManagement(r, h, g)
	})
}

// mountWorkspaceManagement mounts the /workspaces routes that create or act
// on a workspace. Owners and admins need a second factor to act on theirs
// (Slice 4.5), though anyone can still leave one; deleting a workspace and
// handing it over also need recent re-verification (Slice 4.4).
func mountWorkspaceManagement(r chi.Router, h *Handlers, g gates) {
	r.Post("/", h.Workspace.Create)
	// The trash (ADR-085). Restoring takes what deleting does: a second
	// factor and recent re-verification.
	r.Get("/deleted", h.Workspace.Deleted)
	r.With(g.ownerTwoFactor, g.reverified).Post("/{id}/restore", h.Workspace.Restore)
	r.Route("/{id}", func(r chi.Router) {
		r.Post("/leave", h.Member.Leave)
		r.Group(func(r chi.Router) {
			r.Use(g.managerTwoFactorPath)
			r.Get("/", h.Workspace.Get)
			r.Patch("/", h.Workspace.Update)
			r.With(g.reverified).Delete("/", h.Workspace.Delete)
			// Where it may be used from (Slice 12.3, ADR-083). Widening it
			// opens a door, so it needs recent re-verification.
			r.Get("/ip-allowlist", h.Workspace.IPAllowlist)
			r.With(g.reverified).Put("/ip-allowlist", h.Workspace.SetIPAllowlist)
			// Any member sees who else is in the workspace (Slice 2.3).
			r.Get("/members", h.Workspace.Members)
			// Managing them (Slice 2.6): change a role or remove someone.
			r.Patch("/members/{uid}/role", h.Member.ChangeRole)
			r.Delete("/members/{uid}", h.Member.Remove)
			// Hand the workspace to an admin (Slice 2.7): owner only, with password.
			r.With(g.reverified).Post("/transfer", h.Member.Transfer)
			// Invitations, for those who manage members (Slice 2.5).
			r.Get("/invites", h.Invite.List)
			r.Post("/invites", h.Invite.Create)
			r.Post("/invites/{inviteId}/resend", h.Invite.Resend)
			r.Delete("/invites/{inviteId}", h.Invite.Cancel)
		})
	})
}

// mountWorkspaceScoped mounts the routes that act inside the verified
// workspace: vaults, and the secrets inside them (values only on
// ?reveal=true or ?field=). The CSV exports need recent re-verification
// (Slice 4.4).
//
// A service account's token (Slice 8.1, ADR-065) may use only the routes
// mounted outside middleware.PeopleOnly: listing vaults and secrets,
// reading and writing secrets, their versions, tags and search. Everything
// else, and any route added later unless it is put there on purpose, is
// for people. The services check the token's permissions as well.
func mountWorkspaceScoped(r chi.Router, h *Handlers, reverified, healthLimit func(http.Handler) http.Handler) {
	// Tags in use across the workspace, for autocomplete (Slice 1.6).
	r.Get("/tags", h.Secret.Tags)
	// Search across every vault you can open (Slice 5.4).
	r.Get("/secrets/search", h.Secret.Search)
	// What's wrong with the values in them (ADR-089).
	r.With(middleware.PeopleOnly, healthLimit).Get("/secrets/health", h.Secret.Health)
	// Where a secret is now, whichever vault it was in.
	r.Get("/secrets/{sid}", h.Secret.Find)

	r.Group(func(r chi.Router) {
		r.Use(middleware.PeopleOnly)
		mountPeopleScoped(r, h, reverified)
	})

	r.Route("/vaults", func(r chi.Router) {
		r.Get("/", h.Vault.List)
		r.Get("/{id}", h.Vault.Get)
		r.Group(func(r chi.Router) {
			r.Use(middleware.PeopleOnly)
			mountVaultManagement(r, h, reverified)
		})

		r.Route("/{id}/secrets", func(r chi.Router) {
			r.Get("/", h.Secret.List)
			r.Post("/", h.Secret.Create)
			r.Get("/{sid}", h.Secret.Get)
			r.Patch("/{sid}", h.Secret.Update)
			// Version history (Slice 1.5): copy-on-restore, labels.
			r.Get("/{sid}/versions", h.Version.List)
			r.Get("/{sid}/versions/{vid}", h.Version.Get)

			r.Group(func(r chi.Router) {
				r.Use(middleware.PeopleOnly)
				r.Post("/bulk", h.Secret.Bulk)
				r.Get("/{sid}/outline", h.Secret.Outline)
				r.Delete("/{sid}", h.Secret.Delete)
				r.Post("/{sid}/restore", h.Secret.Restore)
				r.Post("/{sid}/extend", h.Secret.Extend)
				r.Post("/{sid}/share", h.Share.Create)
				r.Get("/{sid}/versions/compare", h.Version.Compare)
				r.Post("/{sid}/versions/{vid}/restore", h.Version.Restore)
				r.Get("/{sid}/versions/{vid}/restore-preview", h.Version.RestorePreview)
				r.Patch("/{sid}/versions/{vid}/label", h.Version.SetLabel)
			})
		})
	})
}

// mountFavorites mounts your favorites, and what you opened last (ADR-091).
func mountFavorites(r chi.Router, h *Handlers) {
	r.Get("/secrets/at-hand", h.Favorites.AtHand)
	r.Put("/secrets/{sid}/favorite", h.Favorites.Add)
	r.Delete("/secrets/{sid}/favorite", h.Favorites.Remove)
}

// mountLinks mounts the links that work without an account: what they're for,
// and ending them.
func mountLinks(r chi.Router, h *Handlers) {
	// Asking someone for a secret (ADR-092).
	r.Post("/vaults/{id}/secret-requests", h.SecretRequests.Create)
	r.Get("/secret-requests", h.SecretRequests.List)
	r.Delete("/secret-requests/{id}", h.SecretRequests.Withdraw)

	// Share link management (Slice 1.8).
	r.Get("/share-links", h.Share.List)
	r.Get("/share-links/{id}", h.Share.Detail)
	r.Get("/share-links/{id}/views", h.Share.Views)
	r.Delete("/share-links/{id}", h.Share.Revoke)
}

// mountDashboard registers what the dashboard shows (Slice 7.5, ADR-093 to 095).
func mountDashboard(r chi.Router, h *Handlers) {
	r.Get("/dashboard", h.Dashboard.Get)
	r.Get("/dashboard/attention", h.Dashboard.Attention)
	r.Get("/dashboard/activity", h.Dashboard.Activity)
	r.Get("/dashboard/upcoming", h.Dashboard.Upcoming)
	r.Get("/dashboard/insights", h.Dashboard.Insights)
}

// mountPeopleScoped mounts the workspace routes only people use.
func mountPeopleScoped(r chi.Router, h *Handlers, reverified func(http.Handler) http.Handler) {
	mountDashboard(r, h)

	// The append-only audit log (Slice 1.7).
	r.Get("/audit-logs", h.Audit.List)
	r.Get("/audit-logs/actors", h.Audit.Actors)
	r.Get("/audit-logs/actors/{id}/secrets", h.Audit.KnownSecrets)
	r.Post("/audit-logs/actors/{id}/secrets/{sid}/done", h.Audit.MarkChanged)
	r.With(reverified).Get("/audit-logs/export", h.Audit.Export)

	// Out of the trash for good, before the nightly purge (ADR-098).
	r.With(reverified).Post("/trash/delete", h.Trash.Delete)

	// Access review (Slice 3.4): the workspace's grants (owners and admins)
	// and your own.
	r.Get("/vault-access", h.Access.Overview)
	r.Post("/vault-access", h.Access.GrantMany)
	r.Get("/vault-access/mine", h.Access.Mine)
	r.With(reverified).Get("/vault-access/export", h.Access.Export)

	// Groups (ADR-090): people who get the same vaults.
	r.Get("/groups", h.Groups.List)
	r.Post("/groups", h.Groups.Create)
	r.Get("/groups/{id}", h.Groups.Get)
	r.Patch("/groups/{id}", h.Groups.Rename)
	r.Delete("/groups/{id}", h.Groups.Delete)
	r.Put("/groups/{id}/members/{userId}", h.Groups.AddMember)
	r.Delete("/groups/{id}/members/{userId}", h.Groups.RemoveMember)
	r.Put("/groups/{id}/vaults/{vaultId}", h.Groups.AddVault)
	r.Delete("/groups/{id}/vaults/{vaultId}", h.Groups.RemoveVault)

	// Access requests (Slice 3.2, ADR-045).
	r.Get("/access-requests", h.Requests.List)
	r.Post("/access-requests", h.Requests.Create)
	r.Post("/access-requests/{id}/approve", h.Requests.Approve)
	r.Post("/access-requests/{id}/reject", h.Requests.Reject)
	r.Post("/access-requests/{id}/withdraw", h.Requests.Withdraw)

	// Saved filters: private to their owner (Slice 5.5).
	r.Get("/saved-filters", h.SavedFilter.List)
	r.Post("/saved-filters", h.SavedFilter.Create)
	r.Patch("/saved-filters/{id}", h.SavedFilter.Update)
	r.Delete("/saved-filters/{id}", h.SavedFilter.Delete)

	mountFavorites(r, h)

	// Secrets about to expire, across the vaults you can open (Slice 5.3).
	r.Get("/secrets/expiring", h.Secret.Expiring)

	mountLinks(r, h)

	// Service accounts (Slice 8.1, ADR-065): owners and admins. A new
	// token is a credential, so minting one needs recent re-verification.
	if h.ServiceAccounts != nil {
		r.Get("/service-accounts", h.ServiceAccounts.List)
		r.Post("/service-accounts", h.ServiceAccounts.Create)
		r.Get("/service-accounts/{id}", h.ServiceAccounts.Get)
		r.Patch("/service-accounts/{id}", h.ServiceAccounts.Update)
		r.Delete("/service-accounts/{id}", h.ServiceAccounts.Delete)
		r.With(reverified).Post("/service-accounts/{id}/tokens", h.ServiceAccounts.CreateToken)
		r.Delete("/service-accounts/{id}/tokens/{tokenId}", h.ServiceAccounts.RevokeToken)
	}

	// Webhooks (Slice 10.2, ADR-074): owners and admins. Choosing where a
	// workspace's events go is like exporting its audit log, so it needs
	// recent re-verification.
	if h.Webhooks != nil {
		r.Get("/webhooks", h.Webhooks.List)
		r.With(reverified).Post("/webhooks", h.Webhooks.Create)
		r.Get("/webhooks/{id}", h.Webhooks.Get)
		r.With(reverified).Patch("/webhooks/{id}", h.Webhooks.Update)
		r.Delete("/webhooks/{id}", h.Webhooks.Delete)
		r.With(reverified).Post("/webhooks/{id}/rotate-secret", h.Webhooks.RotateSecret)
		r.Post("/webhooks/{id}/test", h.Webhooks.Test)
		r.Post("/webhooks/{id}/deliveries/{deliveryId}/redeliver", h.Webhooks.Redeliver)
	}
}

// mountVaultManagement mounts the /vaults routes only people use.
func mountVaultManagement(r chi.Router, h *Handlers, reverified func(http.Handler) http.Handler) {
	r.Post("/", h.Vault.Create)
	r.Patch("/{id}", h.Vault.Update)
	r.Delete("/{id}", h.Vault.Delete)
	// The vaults in the trash, and out of it again (ADR-085).
	r.Get("/deleted", h.Vault.Deleted)
	r.Post("/{id}/restore", h.Vault.Restore)
	// Your own pinned vaults (ADR-096).
	r.Put("/{id}/pin", h.Vault.Pin)
	r.Delete("/{id}/pin", h.Vault.Unpin)

	// Who can open the vault (Slice 3.1, ADR-044): owners and admins.
	r.Get("/{id}/access", h.Access.List)
	r.Post("/{id}/access", h.Access.Grant)
	r.Patch("/{id}/access/{userId}", h.Access.Change)
	r.Delete("/{id}/access/{userId}", h.Access.Revoke)

	// Exports (Slice 6.6, ADR-060): asking for one needs recent
	// re-verification, like the CSV exports.
	if h.Export != nil {
		r.Get("/{id}/exports", h.Export.List)
		r.With(reverified).Post("/{id}/exports", h.Export.Create)
		r.Post("/{id}/exports/{exportId}/link", h.Export.Link)
	}

	// Imports (Slice 9.1, ADR-070): a file read in memory, previewed, then
	// imported in one transaction; needs edit_secrets on the vault.
	r.Post("/{id}/imports/preview", h.Import.Preview)
	r.Post("/{id}/imports", h.Import.Create)
}

// notFound answers a path that isn't there.
func notFound(w http.ResponseWriter, _ *http.Request) {
	response.Error(w, apperrors.NotFound("There's nothing at this address."))
}

// methodNotAllowed answers a path that's there for other methods, and names
// them in Allow, as HTTP asks.
func methodNotAllowed(routes chi.Routes) http.HandlerFunc {
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	return func(w http.ResponseWriter, r *http.Request) {
		for _, m := range methods {
			if routes.Match(chi.NewRouteContext(), m, r.URL.Path) {
				w.Header().Add("Allow", m)
			}
		}
		response.Error(w, apperrors.New(apperrors.ErrMethodNotAllowed,
			"This address doesn't support "+r.Method+".", http.StatusMethodNotAllowed))
	}
}

// accessLog returns net/http middleware that logs each request via zap: at
// info level, a server's fault (5xx) at error, and a health check at debug
// unless it fails, as they come every few seconds. A 5xx has its cause, as
// "error". It relies on RequestID and
// middleware.RealIP running before it so the request id and resolved client IP
// are populated on the context. chi's WrapResponseWriter captures the status
// code and bytes written, which a plain http.ResponseWriter does not expose —
// that is the only chi-specific piece, kept here in the router package so the
// middleware package stays pure net/http.
func accessLog(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			failed := &causeWriter{ResponseWriter: ww}
			next.ServeHTTP(failed, r)
			fields := []zap.Field{
				zap.String(logger.AccessFieldMethod, r.Method),
				zap.String(logger.AccessFieldPath, loggedPath(r.URL.Path)),
				zap.Int(logger.AccessFieldStatus, ww.Status()),
				zap.Int(logger.AccessFieldBytes, ww.BytesWritten()),
				zap.Duration(logger.AccessFieldDuration, time.Since(start)),
				zap.String(logger.AccessFieldRequestID, chimw.GetReqID(r.Context())),
				zap.String(logger.AccessFieldClientIP, middleware.ClientIPFromContext(r.Context())),
			}
			if id := tracing.ID(r.Context()); id != "" {
				fields = append(fields, zap.String("trace_id", id))
			}
			level := accessLevel(r.URL.Path, ww.Status())
			if failed.cause != nil {
				fields = append(fields, zap.Error(failed.cause))
				// The client went away, and what was being done for it stopped.
				if errors.Is(failed.cause, context.Canceled) && r.Context().Err() != nil {
					level = zapcore.InfoLevel
				}
			}
			log.Log(level, "http request", fields...)
		})
	}
}

// causeWriter keeps why a request failed, for the request log: handlers
// answer with response.Error, which leaves it out of the answer.
type causeWriter struct {
	http.ResponseWriter
	cause error
}

func (w *causeWriter) RecordCause(err error) { w.cause = err }

// Unwrap lets http.ResponseController reach what w wraps, to flush it.
func (w *causeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func accessLevel(path string, status int) zapcore.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return zapcore.ErrorLevel
	case path == "/healthz" || path == "/readyz":
		return zapcore.DebugLevel
	default:
		return zapcore.InfoLevel
	}
}

// loggedPath is the request path as written to the access log. A share link's
// token is a bearer credential (only its hash is stored, ADR-036), so the
// segment after "/share/" is redacted: anyone reading logs could otherwise
// redeem the link.
func loggedPath(path string) string {
	segments := strings.Split(path, "/")
	for i := 0; i < len(segments)-1; i++ {
		if segments[i] == "share" && segments[i+1] != "" && segments[i+1] != "unlock" {
			segments[i+1] = redactedSegment
		}
	}
	return strings.Join(segments, "/")
}

const redactedSegment = "[redacted]"

// orDefault is mw, or fallback when mw is nil.
func orDefault(mw, fallback func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	if mw == nil {
		return fallback
	}
	return mw
}

// orPass is mw, or a middleware that passes everything if it's nil.
func orPass(mw func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	if mw == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return mw
}
