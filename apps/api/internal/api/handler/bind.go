package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// validate is the package-level validator. It reads the DTOs' `validate:` tags,
// and its tag-name function makes FieldError.Field() report the JSON field
// name clients see, not the Go field name.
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

var errTrailingData = errors.New("data after the JSON value")

// tooLarge reports whether reading a body stopped at its limit.
func tooLarge(err error) bool {
	return errors.As(err, new(*http.MaxBytesError))
}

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
	// 64 KiB fields.
	return bindJSONUpTo(w, r, dst, maxJSONBodyBytes)
}

// bindJSONUpTo is bindJSON with its own cap, for the one body that carries
// a whole file (an import).
func bindJSONUpTo(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(dst)
	if err == nil {
		// One value and no more: what follows would be ignored otherwise.
		if _, more := dec.Token(); !errors.Is(more, io.EOF) {
			err = errTrailingData
			if tooLarge(more) {
				err = more
			}
		}
	}
	if tooLarge(err) {
		response.Error(w, apperrors.New(apperrors.ErrRequestTooLarge,
			fmt.Sprintf("The request is too large: the limit is %d KiB.", limit>>10), http.StatusRequestEntityTooLarge))
		return false
	}
	if err != nil {
		response.ValidationError(w, validationDetails(err))
		return false
	}
	if err := validate.Struct(dst); err != nil {
		response.ValidationError(w, validationDetails(err))
		return false
	}
	return true
}
