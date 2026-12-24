package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWeakPassword(t *testing.T) {
	for p, weak := range map[string]bool{
		"":                             false, // nothing to judge
		"kV9$xT2m":                     true,  // short
		"aaaaaaaaaaaaaaaaaaaa":         true,
		"121212121212":                 true,
		"Password2026!":                true,
		"P@ssw0rd2026":                 true,
		"billing-db-2026":              true, // the label
		"deploybot!!99":                true, // the username
		"hG7#pQ2vLm9z":                 false,
		"correct horse battery staple": false,
		"9f8e7d6c5b4a39281706f5e4d3c2": false,
	} {
		assert.Equal(t, weak, weakPassword(p, "Billing DB", "deploybot"), p)
	}
}
