package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// tokenManagerStub satisfies handler.TokenManager (TokenIssuer +
// middleware.TokenValidator) with canned outcomes — no crypto. It records
// calls so tests can assert the handler actually crossed the seam.
type tokenManagerStub struct {
	accessToken string
	issueErr    error
	claims      *jwt.Claims
	validateErr error

	issueCalled    bool
	validateCalled bool
}

func (s *tokenManagerStub) GenerateAccessToken(_ uuid.UUID, _ *uuid.UUID) (string, error) {
	s.issueCalled = true
	return s.accessToken, s.issueErr
}

func (s *tokenManagerStub) ValidateToken(string) (*jwt.Claims, error) {
	s.validateCalled = true
	return s.claims, s.validateErr
}

// newServiceStack wires real services over in-memory stores — the same harness
// the service tests use. The handler depends on consumer-owned service ports
// (handler.UserService / RefreshService); the real *service.UserService /
// *RefreshTokenService satisfy them structurally, so the real service logic
// runs and only the JWT seam is stubbed.
func newServiceStack(t *testing.T, accessStore *mock.AccessTokenStore) (*service.UserService, *service.RefreshTokenService, *service.AccessTokenService, *service.SessionRevoker) {
	t.Helper()
	return newServiceStackWithMail(t, accessStore, mock.NewAccountMailer(), mock.NewEmailCooldown())
}

// newServiceStackWithMail is newServiceStack over the given fake mailer and
// cooldown, for tests that read or pace the account emails.
func newServiceStackWithMail(t *testing.T, accessStore *mock.AccessTokenStore, mailer *mock.AccountMailer, cooldown *mock.EmailCooldown) (*service.UserService, *service.RefreshTokenService, *service.AccessTokenService, *service.SessionRevoker) {
	t.Helper()
	users := mock.NewUserStore()
	refreshStore := mock.NewRefreshTokenStore().WithUsers(users)
	accessSvc := service.NewAccessTokenService(accessStore, zap.NewNop())
	sessions := service.NewSessionRevoker(refreshStore, accessSvc, mock.NewTransactor())
	refreshSvc := service.NewRefreshTokenService(refreshStore, mock.NewTransactor(), sessions, nil)
	hasher := password.NewHasher(password.DefaultParams())
	tokens := mock.NewSingleUseTokenStore()
	emails := service.NewAccountEmails(tokens, mailer, cooldown, zap.NewNop())
	userSvc := service.NewUserService(users, tokens, sessions, service.NewLoginGuard(mock.NewLoginThrottle(), 5, 15*time.Minute, zap.NewNop()), hasher, mock.NewTransactor(), emails, zap.NewNop())
	return userSvc, refreshSvc, accessSvc, sessions
}

func newHandler(t *testing.T, tm *tokenManagerStub) (*handler.UserHandler, *service.UserService) {
	t.Helper()
	return newHandlerFor(t, tm, config.AppEnvDevelopment, zap.NewNop())
}

// newHandlerFor is newHandler with an explicit APP_ENV and logger, for tests
// whose behavior depends on the environment (e.g. the dev-only token log).
func newHandlerFor(t *testing.T, tm *tokenManagerStub, appEnv string, log *zap.Logger) (*handler.UserHandler, *service.UserService) {
	t.Helper()
	return buildHandler(t, tm, appEnv, log, mock.NewAccessTokenStore())
}

// buildHandler wires a handler over real services and the given in-memory
// access-token store, so Logout tests can inspect the denylist.
func buildHandler(t *testing.T, tm *tokenManagerStub, appEnv string, log *zap.Logger, accessStore *mock.AccessTokenStore) (*handler.UserHandler, *service.UserService) {
	t.Helper()
	userSvc, refreshSvc, accessSvc, sessions := newServiceStack(t, accessStore)
	return handler.NewUserHandler(userSvc, refreshSvc, accessSvc, sessions, tm, &config.Config{
		AppEnv:        appEnv,
		JWTRefreshTTL: 7 * 24 * time.Hour,
	}, log), userSvc
}

// liveAccessClaims returns claims shaped like a real access token: identity,
// session id, jti, iat, and exp. Logout needs the jti and exp to revoke it.
func liveAccessClaims(userID, jti uuid.UUID) *jwt.Claims {
	rti := uuid.New()
	c := jwt.NewClaims(userID, &rti)
	c.ID = jti.String()
	c.IssuedAt = gojwt.NewNumericDate(time.Now())
	c.ExpiresAt = gojwt.NewNumericDate(time.Now().Add(15 * time.Minute))
	return c
}

// postLogout runs POST /logout with a bearer token through h.
func postLogout(h *handler.UserHandler) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Post("/logout", h.Logout)
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/logout", nil)
	req.Header.Set("Authorization", "Bearer some-token")
	r.ServeHTTP(w, req)
	return w
}

// Logout revokes the presented access token by jti, so it stops working now
// rather than at its exp (#45).
func TestUserHandler_Logout_RevokesAccessToken(t *testing.T) {
	jti := uuid.New()
	store := mock.NewAccessTokenStore()
	h, _ := buildHandler(t, &tokenManagerStub{claims: liveAccessClaims(uuid.New(), jti)},
		config.AppEnvDevelopment, zap.NewNop(), store)

	w := postLogout(h)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.True(t, store.Denylisted(jti), "logout must denylist the access token's jti")
}

// If the access token cannot be revoked, Logout must not claim success: the
// token would still be live. The refresh cookie is still cleared so the
// browser drops the session.
func TestUserHandler_Logout_RevokeFailure_Returns500AndClearsCookie(t *testing.T) {
	store := mock.NewAccessTokenStore()
	store.Err = errors.New("store down")
	h, _ := buildHandler(t, &tokenManagerStub{claims: liveAccessClaims(uuid.New(), uuid.New())},
		config.AppEnvDevelopment, zap.NewNop(), store)

	w := postLogout(h)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	var cleared bool
	for _, c := range w.Result().Cookies() {
		if c.Name == cookie.RefreshCookieName && c.MaxAge == -1 {
			cleared = true
		}
	}
	assert.True(t, cleared, "refresh cookie should be cleared even when the access revoke fails")
}

func TestUserHandler_Login_IssuesTokenViaSeam(t *testing.T) {
	tm := &tokenManagerStub{accessToken: "stub-access-token"}
	h, userSvc := newHandler(t, tm)

	// Seed a user so the real UserService.Login can authenticate.
	_, err := userSvc.RegisterUser(context.Background(), "login@example.com", "Password123!", "Login User")
	require.NoError(t, err)

	r := chi.NewRouter()
	r.Post("/login", h.Login)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/login", strings.NewReader(`{"email":"login@example.com","password":"Password123!"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	// The access token came from the stubbed TokenManager — the seam works.
	assert.Contains(t, w.Body.String(), "stub-access-token")
	assert.True(t, tm.issueCalled, "Login must issue through the TokenManager seam")

	var cookieSet bool
	for _, c := range w.Result().Cookies() {
		if c.Name == cookie.RefreshCookieName {
			cookieSet = true
		}
	}
	assert.True(t, cookieSet, "refresh cookie should be set on login")
}

func TestUserHandler_Logout_ValidatesViaSeamAndClearsCookie(t *testing.T) {
	rti := uuid.New()
	tm := &tokenManagerStub{claims: jwt.NewClaims(uuid.New(), &rti)}
	h, _ := newHandler(t, tm)

	r := chi.NewRouter()
	r.Post("/logout", h.Logout)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/logout", nil)
	req.Header.Set("Authorization", "Bearer some-token")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, tm.validateCalled, "Logout must validate through the TokenManager seam")

	var cleared bool
	for _, c := range w.Result().Cookies() {
		if c.Name == cookie.RefreshCookieName && c.MaxAge == -1 {
			cleared = true
		}
	}
	assert.True(t, cleared, "refresh cookie should be cleared on logout")
}

// RequestPasswordReset must NOT return the reset token in the body — doing so
// would let anyone who can trigger the request take over the account. The token
// leaves only inside the sealed email; the body carries just the
// enumeration-safe message (identical to the unknown-email branch).
func TestUserHandler_RequestPasswordReset_DoesNotLeakToken(t *testing.T) {
	h, userSvc := newHandler(t, &tokenManagerStub{})

	_, err := userSvc.RegisterUser(context.Background(), "reset@example.com", "Password123!", "Reset User")
	require.NoError(t, err)

	r := chi.NewRouter()
	r.Post("/password-reset/request", h.RequestPasswordReset)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/password-reset/request",
		strings.NewReader(`{"email":"reset@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "password reset link has been sent")
	assert.NotContains(t, body, "resetToken", "response must not include the reset token")
	assert.NotContains(t, body, "expiresAt", "response must not include the token expiry")
}

// RequestPasswordReset must not reveal whether an email belongs to an account:
// an unknown address gets the same 200 + enumeration-safe message as a known
// one (service.RequestPasswordReset returns nil for unknown emails), with
// no token and no error body. This characterizes the not-found path so the
// delegation to the service method stays behavior-preserving.
func TestUserHandler_RequestPasswordReset_UnknownEmail_IsEnumerationSafe(t *testing.T) {
	h, _ := newHandler(t, &tokenManagerStub{})

	r := chi.NewRouter()
	r.Post("/password-reset/request", h.RequestPasswordReset)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/password-reset/request",
		strings.NewReader(`{"email":"no-such-user@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "password reset link has been sent")
	assert.NotContains(t, body, "token", "unknown email must not leak any token")
}

// RequestEmailVerification must NOT return the verification token in the body.
func TestUserHandler_RequestEmailVerification_DoesNotLeakToken(t *testing.T) {
	h, userSvc := newHandler(t, &tokenManagerStub{})

	_, err := userSvc.RegisterUser(context.Background(), "verify@example.com", "Password123!", "Verify User")
	require.NoError(t, err)

	r := chi.NewRouter()
	r.Post("/email-verification/request", h.RequestEmailVerification)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/email-verification/request",
		strings.NewReader(`{"email":"verify@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "verification link has been sent")
	assert.NotContains(t, body, "verifyToken", "response must not include the verification token")
	assert.NotContains(t, body, "expiresAt", "response must not include the token expiry")
}

// RequestEmailVerification must not reveal whether an email belongs to an
// account (#44): known and unknown addresses get a byte-identical response
// (status + body), as RequestPasswordReset does. The endpoint used to answer an
// unknown email with 404 "No account found with this email.", which let any
// unauthenticated caller enumerate accounts.
func TestUserHandler_RequestEmailVerification_IsEnumerationSafe(t *testing.T) {
	h, userSvc := newHandler(t, &tokenManagerStub{})

	_, err := userSvc.RegisterUser(context.Background(), "known@example.com", "Password123!", "Known User")
	require.NoError(t, err)

	r := chi.NewRouter()
	r.Post("/email-verification/request", h.RequestEmailVerification)

	send := func(email string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/email-verification/request",
			strings.NewReader(`{"email":"`+email+`"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}

	known := send("known@example.com")
	unknown := send("no-such-user@example.com")

	require.Equal(t, http.StatusOK, known.Code, known.Body.String())
	assert.Equal(t, known.Code, unknown.Code, "status must not reveal whether the account exists")
	assert.Equal(t, known.Body.String(), unknown.Body.String(), "body must not reveal whether the account exists")
}

// No log line may carry a reset or verification token, in any environment
// (#23, ADR-040). The observer captures at debug level, the worst case: the
// API's level can be flipped to debug at runtime via SIGHUP.
func TestUserHandler_AccountEmailRequests_NeverLogTokens(t *testing.T) {
	endpoints := []struct {
		name, path string
		route      func(h *handler.UserHandler) http.HandlerFunc
	}{
		{"password reset", "/password-reset/request", func(h *handler.UserHandler) http.HandlerFunc { return h.RequestPasswordReset }},
		{"email verification", "/email-verification/request", func(h *handler.UserHandler) http.HandlerFunc { return h.RequestEmailVerification }},
	}
	for _, ep := range endpoints {
		for _, appEnv := range []string{config.AppEnvDevelopment, config.AppEnvStaging, config.AppEnvProduction} {
			t.Run(ep.name+"/"+appEnv, func(t *testing.T) {
				core, logs := observer.New(zap.DebugLevel)
				h, userSvc := newHandlerFor(t, &tokenManagerStub{}, appEnv, zap.New(core))

				_, err := userSvc.RegisterUser(context.Background(), "log@example.com", "Password123!", "Log User")
				require.NoError(t, err)

				r := chi.NewRouter()
				r.Post(ep.path, ep.route(h))
				w := httptest.NewRecorder()
				req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, ep.path,
					strings.NewReader(`{"email":"log@example.com"}`))
				req.Header.Set("Content-Type", "application/json")
				r.ServeHTTP(w, req)
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())

				for _, e := range logs.All() {
					assert.NotContains(t, e.ContextMap(), "token", "no log line may carry a token")
				}
			})
		}
	}
}

// postResend runs POST /email-verification/resend through h as userID.
func postResend(h *handler.UserHandler, userID uuid.UUID) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Post("/email-verification/resend", h.ResendEmailVerification)
	w := httptest.NewRecorder()
	ctx := middleware.WithUserID(context.Background(), userID)
	r.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/email-verification/resend", nil))
	return w
}

// Resend answers 202 and sends; inside the cooldown it answers 429 with
// Retry-After; once verified it answers 409 (Slice 2.1).
func TestUserHandler_ResendEmailVerification(t *testing.T) {
	mailer, cooldown := mock.NewAccountMailer(), mock.NewEmailCooldown()
	userSvc, refreshSvc, accessSvc, sessions := newServiceStackWithMail(t, mock.NewAccessTokenStore(), mailer, cooldown)
	h := handler.NewUserHandler(userSvc, refreshSvc, accessSvc, sessions, &tokenManagerStub{},
		&config.Config{AppEnv: config.AppEnvDevelopment, JWTRefreshTTL: time.Hour}, zap.NewNop())

	user, err := userSvc.RegisterUser(context.Background(), "resend@example.com", "Password123!", "Resend User")
	require.NoError(t, err)

	// Registration's email started the cooldown.
	w := postResend(h, user.ID)
	require.Equal(t, http.StatusTooManyRequests, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "rate_limit_exceeded")
	assert.Equal(t, "60", w.Header().Get("Retry-After"))

	cooldown.Clear()
	w = postResend(h, user.ID)
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	assert.NotContains(t, w.Body.String(), "token")
	sent, ok := mailer.Last(service.AccountEmailVerify, user.Email)
	require.True(t, ok)

	_, err = userSvc.VerifyEmail(context.Background(), sent.Token)
	require.NoError(t, err)
	cooldown.Clear()
	w = postResend(h, user.ID)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())

	w = postResend(h, uuid.New())
	assert.Equal(t, http.StatusNotFound, w.Code, "an unknown user id is a 404, not a send")
}

// postLogoutAll runs POST /logout-all through h as userID (the auth middleware
// would have put the user id on the context).
func postLogoutAll(h *handler.UserHandler, userID uuid.UUID) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Post("/logout-all", h.LogoutAll)
	w := httptest.NewRecorder()
	ctx := middleware.WithUserID(context.Background(), userID)
	r.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/logout-all", nil))
	return w
}

// "Sign out everywhere" ends every session (ADR-025): the user's access tokens
// issued so far are rejected and the refresh cookie is cleared.
func TestUserHandler_LogoutAll_EndsEverySession(t *testing.T) {
	store := mock.NewAccessTokenStore()
	h, _ := buildHandler(t, &tokenManagerStub{}, config.AppEnvDevelopment, zap.NewNop(), store)
	userID := uuid.New()
	issuedBefore := time.Now().Add(-2 * time.Second).Truncate(time.Second)

	w := postLogoutAll(h, userID)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	check, err := store.Check(context.Background(), uuid.New(), userID, issuedBefore, nil)
	require.NoError(t, err)
	assert.True(t, check.Revoked, "every access token issued before must be cut off")

	var cleared bool
	for _, c := range w.Result().Cookies() {
		if c.Name == cookie.RefreshCookieName && c.MaxAge == -1 {
			cleared = true
		}
	}
	assert.True(t, cleared, "this browser's refresh cookie must be cleared")
}

// If revocation fails, nothing was revoked (one transaction), so LogoutAll must
// not claim success and must keep the still-valid cookie.
func TestUserHandler_LogoutAll_Failure_Returns500AndKeepsCookie(t *testing.T) {
	store := mock.NewAccessTokenStore()
	store.Err = errors.New("store down")
	h, _ := buildHandler(t, &tokenManagerStub{}, config.AppEnvDevelopment, zap.NewNop(), store)

	w := postLogoutAll(h, uuid.New())

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Empty(t, w.Result().Cookies(), "the session is still valid, so the cookie stays")
}
