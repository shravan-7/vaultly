package handler

import (
	"errors"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sampleDTO mirrors the shape of the real auth DTOs so the test exercises the
// same validator tags (required, email, min, max) the handlers rely on.
type sampleDTO struct {
	Email    string `validate:"required,email"`
	Password string `validate:"required,min=12,max=128"`
}

func TestValidationDetails_FieldRuleFailures(t *testing.T) {
	v := validator.New()
	err := v.Struct(sampleDTO{Email: "not-an-email", Password: "short"})
	require.Error(t, err, "the sample must actually fail validation")

	details := validationDetails(err)
	assert.NotEmpty(t, details, "validator failures must yield per-field details")
	for _, d := range details {
		assert.NotEmpty(t, d.Field, "every validator detail has a field")
		assert.NotEmpty(t, d.Message, "every validator detail has a message")
	}

	// The Password min message must read as a length rule, not leak the raw tag.
	var pwd fieldError
	for _, d := range details {
		if d.Field == "Password" {
			pwd = d
		}
	}
	assert.Contains(t, pwd.Message, "12")
	assert.Contains(t, pwd.Message, "characters")
}

func TestValidationDetails_NonValidatorErrorFallsBack(t *testing.T) {
	// A non-validator error (e.g. malformed JSON) has no per-field information,
	// so it collapses to a single generic detail — never an empty `details`.
	details := validationDetails(errors.New("unexpected end of JSON input"))
	if assert.Len(t, details, 1) {
		assert.Empty(t, details[0].Field)
		assert.NotEmpty(t, details[0].Message)
	}
}
