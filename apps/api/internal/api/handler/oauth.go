package handler

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// OAuthService is the consumer-owned port for provider sign-in.
// *service.OAuthService satisfies it.
type OAuthService interface {
	Providers() []string
	StartSignIn(ctx context.Context, provider, binding, next string) (string, error)
	StartLink(ctx context.Context, userID uuid.UUID, provider, binding string) (string, error)
	StartReverify(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID, provider, binding, next string) (string, error)
	Callback(ctx context.Context, cb *service.OAuthCallback) (service.OAuthOutcome, error)
	Complete(ctx context.Context, code, binding string) (service.User, error)
	SignInMethods(ctx context.Context, userID uuid.UUID) (service.SignInMethods, error)
	Unlink(ctx context.Context, userID uuid.UUID, provider string) error
}

// Web app pages the browser lands on after the provider.
const (
	oauthSignInPage   = "/signin"
	oauthCompletePage = "/oauth/"
	oauthSettingsPage = "/settings/security"
	providerParam     = "provider"
)

// OAuthHandler serves provider sign-in, linking, unlinking and
// re-verification (Slices 4.6, 4.7; ADR-053, ADR-054). The start and
// callback are browser navigations, so they answer with redirects (errors
// included, as ?oauth_error= on a web page); the rest are API calls.
type OAuthHandler struct {
	svc     OAuthService
	users   *UserHandler
	binding *cookie.OAuthBinding
	webURL  string
	log     *zap.Logger
}

// NewOAuthHandler returns an OAuthHandler. users signs in the account a
// hand-off names, two-factor included.
func NewOAuthHandler(svc OAuthService, users *UserHandler, cfg *config.Config, log *zap.Logger) *OAuthHandler {
	return &OAuthHandler{
		svc:     svc,
		users:   users,
		binding: cookie.NewOAuthBinding(cfg.AppEnv),
		webURL:  strings.TrimRight(cfg.AppWebURL, "/"),
		log:     log,
	}
}

// Providers handles GET /auth/oauth/providers: the providers that are on.
func (h *OAuthHandler) Providers(w http.ResponseWriter, _ *http.Request) {
	response.Success(w, http.StatusOK, dto.OAuthProvidersResponse{Providers: h.svc.Providers()})
}

// Start handles GET /auth/oauth/{provider}: sends the browser to the
// provider to sign in or sign up. ?next= is where the web app goes
// afterwards.
func (h *OAuthHandler) Start(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, providerParam)
	binding, err := h.ensureBinding(w, r)
	if err != nil {
		h.redirectError(w, r, provider, service.OAuthModeSignIn, "", err)
		return
	}
	authURL, err := h.svc.StartSignIn(r.Context(), provider, binding, r.URL.Query().Get("next"))
	if err != nil {
		h.redirectError(w, r, provider, service.OAuthModeSignIn, "", err)
		return
	}
	redirect(w, r, authURL)
}

// Callback handles GET /auth/oauth/{provider}/callback, where the provider
// sends the browser back. A sign-in goes on to the web app with a
// single-use hand-off code in the URL fragment, which never reaches a
// server log or a Referer header; a link lands on the security settings,
// and a re-verification back where it started.
func (h *OAuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, providerParam)
	q := r.URL.Query()
	out, err := h.svc.Callback(r.Context(), &service.OAuthCallback{
		Provider:      provider,
		State:         q.Get("state"),
		Code:          q.Get("code"),
		ProviderError: q.Get("error"),
		Binding:       h.binding.Get(r),
	})
	if err != nil {
		h.redirectError(w, r, provider, out.Mode, out.Next, err)
		return
	}
	switch out.Mode {
	case service.OAuthModeLink:
		redirect(w, r, h.webURL+oauthSettingsPage+"?linked="+url.QueryEscape(provider))
	case service.OAuthModeReverify:
		redirect(w, r, h.webURL+withQuery(reverifyLanding(out.Next), "reverified", provider))
	default:
		fragment := url.Values{"code": {out.Handoff}}
		if out.Next != "" {
			fragment.Set("next", out.Next)
		}
		redirect(w, r, h.webURL+oauthCompletePage+url.PathEscape(provider)+"#"+fragment.Encode())
	}
}

// Complete handles POST /auth/oauth/complete: the web app redeems the
// hand-off, in the browser that started the flow, for a session, or for a
// two-factor challenge exactly as after a password (Slice 4.2).
func (h *OAuthHandler) Complete(w http.ResponseWriter, r *http.Request) {
	var req dto.OAuthCompleteRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.svc.Complete(r.Context(), req.Code, h.binding.Get(r))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to sign in."))
		return
	}
	h.users.signIn(w, r, &user)
}

// SignInMethods handles GET /auth/oauth/accounts: whether the account has a
// password, and its linked identities.
func (h *OAuthHandler) SignInMethods(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	methods, err := h.svc.SignInMethods(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to load sign-in methods."))
		return
	}
	accounts := make([]dto.LinkedAccountResponse, 0, len(methods.Accounts))
	for i := range methods.Accounts {
		a := &methods.Accounts[i]
		accounts = append(accounts, dto.LinkedAccountResponse{Provider: a.Provider, Email: a.Email, LinkedAt: formatTime(a.CreatedAt)})
	}
	response.Success(w, http.StatusOK, dto.SignInMethodsResponse{HasPassword: methods.HasPassword, Accounts: accounts})
}

// Link handles POST /auth/oauth/{provider}/link: the signed-in user links
// a provider. It answers with the URL to send the browser to; the callback
// makes the link. Needs recent re-verification (Slice 4.4).
func (h *OAuthHandler) Link(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	binding, err := h.ensureBinding(w, r)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to start linking."))
		return
	}
	authURL, err := h.svc.StartLink(r.Context(), userID, chi.URLParam(r, providerParam), binding)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to start linking."))
		return
	}
	response.Success(w, http.StatusOK, dto.OAuthLinkResponse{URL: authURL})
}

// Reverify handles POST /auth/oauth/{provider}/reverify: an account
// without a password confirms it's its owner (ADR-051) by signing in at a
// linked provider. It answers with the URL to send the browser to; the
// callback marks this session and returns to next.
func (h *OAuthHandler) Reverify(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.OAuthReverifyRequest
	if !bindJSON(w, r, &req) {
		return
	}
	binding, err := h.ensureBinding(w, r)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to start confirming it's you."))
		return
	}
	authURL, err := h.svc.StartReverify(r.Context(), userID, middleware.RefreshTokenIDFromContext(r.Context()),
		chi.URLParam(r, providerParam), binding, req.Next)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to start confirming it's you."))
		return
	}
	response.Success(w, http.StatusOK, dto.OAuthLinkResponse{URL: authURL})
}

// Unlink handles DELETE /auth/oauth/{provider}. Refused when it would
// leave no way in. Needs recent re-verification (Slice 4.4).
func (h *OAuthHandler) Unlink(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.Unlink(r.Context(), userID, chi.URLParam(r, providerParam)); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to unlink."))
		return
	}
	response.Success(w, http.StatusOK, map[string]any{messageKey: "Unlinked."})
}

// ensureBinding returns this browser's binding, setting a new one if it
// has none. An existing one is kept, so two flows started in two tabs both
// finish.
func (h *OAuthHandler) ensureBinding(w http.ResponseWriter, r *http.Request) (string, error) {
	binding := h.binding.Get(r)
	if !validBinding(binding) {
		var err error
		if binding, err = service.RandomToken(); err != nil {
			return "", err
		}
	}
	h.binding.Set(w, binding, service.OAuthFlowTTL)
	return binding, nil
}

// validBinding reports whether v looks like a binding RandomToken made.
func validBinding(v string) bool {
	if len(v) != 43 {
		return false
	}
	for _, c := range v {
		if !isBase64URL(c) {
			return false
		}
	}
	return true
}

func isBase64URL(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

// oauthErrorCodes names each flow error for the web page that shows it.
var oauthErrorCodes = []struct {
	err  error
	code string
}{
	{service.ErrOAuthUnavailable, "unavailable"},
	{service.ErrOAuthUnknownProvider, "unavailable"},
	{service.ErrOAuthFlowInvalid, "expired"},
	{service.ErrOAuthCanceled, "canceled"},
	{service.ErrOAuthEmailUnverified, "email_unverified"},
	{service.ErrOAuthAccountExists, "account_exists"},
	{service.ErrOAuthIdentityTaken, "identity_taken"},
	{service.ErrOAuthAlreadyLinked, "already_linked"},
	{service.ErrOAuthWrongAccount, "wrong_account"},
	{service.ErrOAuthFailed, "failed"},
}

// redirectError sends the browser to the page for mode with the error's
// code and the provider: sign-in errors to the sign-in page, link errors
// to the settings, re-verification errors back where it started.
func (h *OAuthHandler) redirectError(w http.ResponseWriter, r *http.Request, provider string, mode service.OAuthMode, next string, err error) {
	code := "failed"
	known := false
	for i := range oauthErrorCodes {
		if errors.Is(err, oauthErrorCodes[i].err) {
			code, known = oauthErrorCodes[i].code, true
			break
		}
	}
	if !known {
		h.log.Error("oauth sign-in failed", zap.String("provider", provider), zap.Error(err))
	}
	page := oauthSignInPage
	switch mode {
	case service.OAuthModeLink:
		page = oauthSettingsPage
	case service.OAuthModeReverify:
		page = reverifyLanding(next)
	case service.OAuthModeSignIn:
	}
	target := withQuery(page, "oauth_error", code)
	if _, known := knownProviders[provider]; known {
		target = withQuery(target, providerParam, provider)
	}
	redirect(w, r, h.webURL+target)
}

// knownProviders are the provider names echoed back to the web app; any
// other path segment isn't.
var knownProviders = map[string]struct{}{service.ProviderGoogle: {}, service.ProviderGitHub: {}}

// reverifyLanding is where a re-verification returns: the page it started
// on (a same-site path the service checked), else the security settings.
func reverifyLanding(next string) string {
	if next == "" {
		return oauthSettingsPage
	}
	return next
}

// withQuery adds key=value to path's query.
func withQuery(path, key, value string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + url.QueryEscape(key) + "=" + url.QueryEscape(value)
}

// redirect answers 302 to target, uncached. Targets are the configured
// web origin's own pages, or the provider's authorization URL; never
// anything from the request.
func redirect(w http.ResponseWriter, r *http.Request, target string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: see above; next= only ever lands in the fragment, after SafeNextPath
}
