package handler

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/shravan-7/vaultly/pkg/response"
)

// fieldError is one entry in a validation response's `details` array. The
// shape — `{field, message}` — is the contract documented for clients
// (apps/web types/api/common.ts: ApiError.details). Every validation failure
// MUST be serialized this way; handlers must never pass gin's raw error string
// as `details`, or clients that call `.map()` on it crash (a string has no
// `.map`).
type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// bindJSON decodes the request body into dst and, on failure, writes a 400 with
// structured field-level details and returns false (the caller then `return`s).
// On success it returns true. Centralizing bind + error-response here keeps the
// handlers terse and guarantees every endpoint emits the documented error
// envelope rather than a raw validator string.
func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		response.ValidationError(c, validationDetails(err))
		return false
	}
	return true
}

// validationDetails turns a gin binding error into structured, client-safe
// field errors. Validator rule failures become one entry per field; anything
// else (malformed JSON, a wrong field type) collapses to a single generic
// detail, since it has no per-field information to surface.
func validationDetails(err error) []fieldError {
	var valErrs validator.ValidationErrors
	if errors.As(err, &valErrs) {
		out := make([]fieldError, len(valErrs))
		for i, fe := range valErrs {
			out[i] = fieldError{Field: fe.Field(), Message: validationMessage(fe)}
		}
		return out
	}

	return []fieldError{{Field: "", Message: "Request body is invalid or malformed."}}
}

// validationMessage renders a single validator.FieldError into a human-readable
// message. Messages omit the field name on purpose: clients render the error as
// `field: message`, so the field is already the subject (e.g. "Password: must
// be at least 12 characters"). It covers the tags the DTOs use (required,
// email, min, max, …) and falls back to a generic "failed '<tag>' validation"
// so an unhandled tag is still intelligible rather than empty.
func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "email":
		return "must be a valid email address"
	case "min":
		return fmt.Sprintf("must be at least %s%s", fe.Param(), countSuffix(fe))
	case "max":
		return fmt.Sprintf("must be at most %s%s", fe.Param(), countSuffix(fe))
	case "len":
		return fmt.Sprintf("must be exactly %s%s", fe.Param(), countSuffix(fe))
	case "oneof":
		return fmt.Sprintf("must be one of: %s", strings.ReplaceAll(fe.Param(), " ", ", "))
	default:
		return fmt.Sprintf("failed '%s' validation", fe.Tag())
	}
}

// countSuffix returns " characters" when the constrained value is a string and
// "" otherwise, so min/max on a string field reads "at least 12 characters"
// while a numeric field would read "at least 12".
func countSuffix(fe validator.FieldError) string {
	if fe.Kind() == reflect.String {
		return " characters"
	}
	return ""
}
