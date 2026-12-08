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
	flow := &OAuthFlow{Binding: bindingHash(binding)}
	require.NoError(t, checkCallback(flow, &OAuthCallback{Binding: binding, Code: "c"}))
	require.ErrorIs(t, checkCallback(flow, &OAuthCallback{Binding: "another", Code: "c"}), ErrOAuthFlowInvalid)
	require.ErrorIs(t, checkCallback(flow, &OAuthCallback{Code: "c"}), ErrOAuthFlowInvalid)
	require.ErrorIs(t, checkCallback(&OAuthFlow{}, &OAuthCallback{Code: "c"}), ErrOAuthFlowInvalid)
	require.ErrorIs(t, checkCallback(flow, &OAuthCallback{Binding: binding, ProviderError: "access_denied"}), ErrOAuthCanceled)
	require.ErrorIs(t, checkCallback(flow, &OAuthCallback{Binding: binding, ProviderError: "server_error"}), ErrOAuthFailed)
	require.ErrorIs(t, checkCallback(flow, &OAuthCallback{Binding: binding}), ErrOAuthFailed)
}

func TestOAuthService_Disabled(t *testing.T) {
	s := NewOAuthService(&OAuthDeps{})
	assert.False(t, s.Enabled())
	_, err := s.StartSignIn(t.Context(), "b", "")
	require.ErrorIs(t, err, ErrOAuthUnavailable)
	_, err = s.Callback(t.Context(), &OAuthCallback{State: "s"})
	require.ErrorIs(t, err, ErrOAuthUnavailable)
}
