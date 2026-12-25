package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestSet(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	set := func(stdin string, args ...string) int {
		h.api.writes = nil
		h.app.Stdin = strings.NewReader(stdin)
		return h.run(t, append([]string{"set"}, args...)...)
	}
	for _, tc := range []struct {
		name, stdin string
		args        []string
		code        int
		write, says string
	}{
		{"one field", "s3cret\n", []string{"prod/prod db", "password"}, 0, `PATCH /vaults/v1/secrets/s1 {"setFields":{"password":"s3cret"}}`, "version 4"},
		{"only the last line break goes", "a\nb\n\n", []string{"Prod/s1", "notes"}, 0, `PATCH /vaults/v1/secrets/s1 {"setFields":{"notes":"a\nb\n"}}`, "version 4"},
		{"a new one", "k", []string{"Prod/New", "key", "--create", "api_key"}, 0, `POST /vaults/v1/secrets {"fields":{"key":"k"},"label":"New","type":"api_key"}`, "Created"},
		{"--create with one that's there", "k", []string{"Prod/Stripe", "key", "--create=api_key"}, 0, `PATCH /vaults/v1/secrets/s2 {"setFields":{"key":"k"}}`, "Set key"},
		{"not there", "k", []string{"Prod/New", "key"}, 1, "", "no secret"},
		{"no such vault", "k", []string{"Nope/New", "key", "--create", "api_key"}, 1, "", "vault"},
		{"nothing piped in", "\n", []string{"Prod/Stripe", "key"}, 1, "", "empty"},
		{"too long", strings.Repeat("x", maxValue+1), []string{"Prod/Stripe", "key"}, 1, "", "too long"},
		{"a value as an argument", "", []string{"Prod/Stripe", "key", "sk_live"}, 2, "", "Usage"},
		{"no field", "k", []string{"Prod/Stripe"}, 2, "", "Usage"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code := set(tc.stdin, tc.args...); code != tc.code {
				t.Fatalf("exit %d: %s", code, h.errOut)
			}
			var want []string
			if tc.write != "" {
				want = []string{tc.write}
			}
			if !slices.Equal(h.api.writes, want) {
				t.Errorf("sent %q", h.api.writes)
			}
			if said := h.out.String() + h.errOut.String(); !strings.Contains(said, tc.says) || strings.Contains(said, "s3cret") {
				t.Errorf("said %q", said)
			}
		})
	}
}

func TestSet_AsksAtATerminal(t *testing.T) {
	h := newHarness(t)
	h.signIn(t)
	typed, failure := "typed", error(nil)
	h.app.ReadHidden = func() (string, error) { return typed, failure }
	if code := h.run(t, "set", "Prod/Stripe", "key", "--json"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errOut)
	}
	if len(h.api.writes) != 1 || !strings.Contains(h.api.writes[0], `"typed"`) {
		t.Errorf("sent %q", h.api.writes)
	}
	if out := h.out.String(); !strings.Contains(out, `"version": 4`) || strings.Contains(out, "typed") {
		t.Errorf("printed %q", out)
	}
	failure = errors.New("closed")
	if code := h.run(t, "set", "Prod/Stripe", "key"); code != 1 || len(h.api.writes) != 1 {
		t.Errorf("exit %d, sent %q", code, h.api.writes)
	}
}
