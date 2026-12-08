package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSafeNextPath(t *testing.T) {
	cases := map[string]string{
		"/invite?token=abc":                    "/invite?token=abc",
		"/dashboard":                           "/dashboard",
		"":                                     "",
		"dashboard":                            "",
		"//evil.example":                       "",
		"/\\evil.example":                      "",
		"https://evil.test":                    "",
		"/a\r\nb":                              "",
		"/" + string(make([]byte, maxNextLen)): "",
	}
	for in, want := range cases {
		assert.Equal(t, want, SafeNextPath(in), "%q", in)
	}
}

func TestCheckCallback(t *testing.T) {
	binding := "browser-binding"
	flow := &OAuthFlow{Provider: ProviderGoogle, Binding: bindingHash(binding)}
	cb := func(c OAuthCallback) *OAuthCallback {
		if c.Provider == "" {
			c.Provider = ProviderGoogle
		}
		return &c
	}
	require.NoError(t, checkCallback(flow, cb(OAuthCallback{Binding: binding, Code: "c"})))
	require.ErrorIs(t, checkCallback(flow, cb(OAuthCallback{Provider: ProviderGitHub, Binding: binding, Code: "c"})), ErrOAuthFlowInvalid,
		"another provider's callback")
	require.ErrorIs(t, checkCallback(flow, cb(OAuthCallback{Binding: "another", Code: "c"})), ErrOAuthFlowInvalid)
	require.ErrorIs(t, checkCallback(flow, cb(OAuthCallback{Code: "c"})), ErrOAuthFlowInvalid)
	require.ErrorIs(t, checkCallback(&OAuthFlow{Provider: ProviderGoogle}, cb(OAuthCallback{Code: "c"})), ErrOAuthFlowInvalid)
	require.ErrorIs(t, checkCallback(flow, cb(OAuthCallback{Binding: binding, ProviderError: "access_denied"})), ErrOAuthCanceled)
	require.ErrorIs(t, checkCallback(flow, cb(OAuthCallback{Binding: binding, ProviderError: "server_error"})), ErrOAuthFailed)
	require.ErrorIs(t, checkCallback(flow, cb(OAuthCallback{Binding: binding})), ErrOAuthFailed)
}

func TestOAuthService_ProvidersOff(t *testing.T) {
	s := NewOAuthService(&OAuthDeps{})
	assert.Empty(t, s.Providers())
	_, err := s.StartSignIn(t.Context(), ProviderGoogle, "b", "")
	require.ErrorIs(t, err, ErrOAuthUnavailable)
	_, err = s.StartSignIn(t.Context(), "myspace", "b", "")
	require.ErrorIs(t, err, ErrOAuthUnknownProvider)
	_, err = s.Callback(t.Context(), &OAuthCallback{Provider: ProviderGitHub, State: "s"})
	require.ErrorIs(t, err, ErrOAuthUnavailable)
	require.ErrorIs(t, s.Unlink(t.Context(), [16]byte{}, "myspace"), ErrOAuthUnknownProvider)
}
