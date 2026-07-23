package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/logger"
)

// TestMain installs a no-op logger so handler paths that log (the debug token
// logs on password-reset / email-verification) don't nil-deref the package-level
// *zap.Logger, which is only initialized in real binaries via logger.Initialize.
func TestMain(m *testing.M) {
	logger.Logger = zap.NewNop()
	os.Exit(m.Run())
}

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
// the service tests use. The handler takes concrete *service types, so the real
// service logic runs and only the JWT seam is stubbed.
func newServiceStack(t *testing.T) (*service.UserService, *service.RefreshTokenService) {
	t.Helper()
	refreshSvc := service.NewRefreshTokenService(mock.NewRefreshTokenStore(), mock.NewTransactor())
	hasher := password.NewHasher(password.DefaultParams())
	return service.NewUserService(mock.NewUserStore(), mock.NewSingleUseTokenStore(), refreshSvc, hasher, mock.NewTransactor()), refreshSvc
}

func newHandler(t *testing.T, tm *tokenManagerStub) (*handler.UserHandler, *service.UserService) {
	t.Helper()
	userSvc, refreshSvc := newServiceStack(t)
	return handler.NewUserHandler(userSvc, refreshSvc, tm, &config.Config{
		AppEnv:        "development",
		JWTRefreshTTL: 7 * 24 * time.Hour,
	}), userSvc
}

func TestUserHandler_Login_IssuesTokenViaSeam(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tm := &tokenManagerStub{accessToken: "stub-access-token"}
	h, userSvc := newHandler(t, tm)

	// Seed a user so the real UserService.Login can authenticate.
	_, err := userSvc.RegisterUser(context.Background(), "login@example.com", "Password123!", "Login User")
	require.NoError(t, err)

	r := gin.New()
	r.POST("/login", h.Login)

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
		if c.Name == "vaultly_refresh" {
			cookieSet = true
		}
	}
	assert.True(t, cookieSet, "refresh cookie should be set on login")
}

func TestUserHandler_Logout_ValidatesViaSeamAndClearsCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rti := uuid.New()
	tm := &tokenManagerStub{claims: jwt.NewClaims(uuid.New(), &rti)}
	h, _ := newHandler(t, tm)

	r := gin.New()
	r.POST("/logout", h.Logout)

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/logout", nil)
	req.Header.Set("Authorization", "Bearer some-token")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, tm.validateCalled, "Logout must validate through the TokenManager seam")

	var cleared bool
	for _, c := range w.Result().Cookies() {
		if c.Name == "vaultly_refresh" && c.MaxAge == -1 {
			cleared = true
		}
	}
	assert.True(t, cleared, "refresh cookie should be cleared on logout")
}

// RequestPasswordReset must NOT return the reset token in the body — doing so
// would let anyone who can trigger the request take over the account. The token
// lives only in the debug log now; the body carries just the enumeration-safe
// message (identical to the unknown-email branch).
func TestUserHandler_RequestPasswordReset_DoesNotLeakToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, userSvc := newHandler(t, &tokenManagerStub{})

	_, err := userSvc.RegisterUser(context.Background(), "reset@example.com", "Password123!", "Reset User")
	require.NoError(t, err)

	r := gin.New()
	r.POST("/password-reset/request", h.RequestPasswordReset)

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

// RequestEmailVerification must NOT return the verification token in the body.
func TestUserHandler_RequestEmailVerification_DoesNotLeakToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, userSvc := newHandler(t, &tokenManagerStub{})

	_, err := userSvc.RegisterUser(context.Background(), "verify@example.com", "Password123!", "Verify User")
	require.NoError(t, err)

	r := gin.New()
	r.POST("/email-verification/request", h.RequestEmailVerification)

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
