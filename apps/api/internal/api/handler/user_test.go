package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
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
// the service tests use. The handler takes concrete *service types, so the real
// service logic runs and only the JWT seam is stubbed.
func newServiceStack(t *testing.T) (*service.UserService, *service.RefreshTokenService) {
	t.Helper()
	refreshSvc := service.NewRefreshTokenService(mock.NewRefreshTokenStore(), mock.NewTransactor())
	return service.NewUserService(mock.NewUserStore(), mock.NewSingleUseTokenStore(), refreshSvc), refreshSvc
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
	tm := &tokenManagerStub{claims: &jwt.Claims{UserID: uuid.New(), RefreshTokenID: &rti}}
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
