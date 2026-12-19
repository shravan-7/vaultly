package handler

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/shravan-7/vaultly/pkg/response"
)

// validate is the package-level validator. Gin previously drove validation
// through ShouldBindJSON, which did two things our net/http path must replicate:
// (1) it read the `binding:` struct tag, and (2) it registered a tag-name
// function so FieldError.Field() reports the JSON field name (not the Go field
// name). The DTOs were re-tagged to `validate:`, which validator reads by
// default, and RegisterTagNameFunc restores the JSON-name behavior — so the
// validation error output (field names as clients see them) is byte-identical.
var validate = func() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		return name
	})
	return v
}()

// maxJSONBodyBytes bounds request bodies read by bindJSON (1 MiB).
const maxJSONBodyBytes = 1 << 20

// bindJSON decodes the request body into dst, validates it, and on failure
// writes a 400 with structured field-level details and returns false (the caller
// then `return`s). On success it returns true. It is the net/http replacement
// for gin's ShouldBindJSON, reusing the same validationDetails/validationMessage
// rendering so the wire shape of validation errors is unchanged. A malformed
// body (bad JSON, wrong type) yields a single generic detail; a validator
// failure yields one entry per field. Unexported because every caller lives in
// the handler package.
func bindJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	// Cap every JSON body: the largest legitimate one is a secret with a few
	// 64 KiB fields. A bigger body fails to decode like any malformed one.
	return bindJSONUpTo(w, r, dst, maxJSONBodyBytes)
}

// bindJSONUpTo is bindJSON with its own cap, for the one body that carries
// a whole file (an import).
func bindJSONUpTo(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		response.ValidationError(w, validationDetails(err))
		return false
	}
	if err := validate.Struct(dst); err != nil {
		response.ValidationError(w, validationDetails(err))
		return false
	}
	return true
}
