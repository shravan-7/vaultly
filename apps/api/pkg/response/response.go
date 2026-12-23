package response

import (
	"encoding/json"
	"net/http"

	"github.com/shravan-7/vaultly/pkg/apperrors"
)

// Envelope is the standard response format for all API endpoints.
//
// Data carries `omitempty` so error responses (which set only Error) don't emit
// a misleading `"data":null` — a present-but-null data field reads as "the
// operation returned null," which is wrong for an error. Success responses
// always set Data, so this only trims the error path.
type Envelope struct {
	Data  interface{} `json:"data,omitempty"`
	Meta  interface{} `json:"meta,omitempty"`
	Error *ErrorBody  `json:"error,omitempty"`
}

// ErrorBody is the error portion of the response envelope.
type ErrorBody struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Field   string      `json:"field,omitempty"`
	Details interface{} `json:"details,omitempty"`
}

// Meta is used for pagination metadata
type Meta struct {
	Page       int    `json:"page,omitempty"`
	PerPage    int    `json:"perPage,omitempty"`
	Total      int    `json:"total,omitempty"`
	NextCursor string `json:"nextCursor,omitempty"`
	HasMore    bool   `json:"hasMore,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// internalErrBody is the fallback body written when the primary marshal fails.
// It is computed once at init (panicking if it can't marshal — impossible, since
// it holds only string fields) so the fallback path performs no further
// marshaling, whose discarded error would trip errcheck's check-blank.
var internalErrBody = func() []byte {
	b, err := json.Marshal(Envelope{Error: &ErrorBody{
		Code:    string(apperrors.ErrInternal),
		Message: "Failed to encode response.",
	}})
	if err != nil {
		panic(err)
	}
	return b
}()

// writeJSON marshals the envelope and writes it with the given status. It uses
// json.Marshal (not json.NewEncoder) so the body has no trailing newline —
// matching the byte output of the previous gin c.JSON path. The Content-Type is
// the same gin set ("application/json; charset=utf-8").
func writeJSON(w http.ResponseWriter, code int, body Envelope) {
	jsonBytes, err := json.Marshal(body)
	if err != nil {
		// The envelope holds a non-marshalable value — unreachable for our DTOs
		// (strings/bools/time only). Gin panicked here; degrade to a 500 with the
		// pre-encoded fallback body instead.
		code = http.StatusInternalServerError
		jsonBytes = internalErrBody
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	// A write failure here means the client disconnected or the connection broke;
	// there is nothing to do with the error, so it is intentionally ignored.
	_, _ = w.Write(jsonBytes) //nolint:errcheck // response-body write failure is not actionable
}

// Success sends a successful response with data
func Success(w http.ResponseWriter, code int, data interface{}) {
	writeJSON(w, code, Envelope{
		Data: data,
	})
}

// SuccessWithMeta sends a successful response with data and metadata
func SuccessWithMeta(w http.ResponseWriter, code int, data, meta interface{}) {
	writeJSON(w, code, Envelope{
		Data: data,
		Meta: meta,
	})
}

// Error sends an error response derived from an *apperrors.AppError carrier.
// The carrier's HTTPStatus, Code, and Message shape the envelope; Field is
// included when set. This is the primary error-response path — callers produce
// the carrier via internal/api/httperr (for service errors) or the apperrors
// constructors directly (for handler/middleware-detected errors).
// response.ValidationError is the one exception: it writes the envelope directly
// because binding-error Details don't fit AppError (see ADR-016).
func Error(w http.ResponseWriter, err *apperrors.AppError) {
	body := &ErrorBody{
		Code:    string(err.Code),
		Message: err.Message,
	}
	if err.Field != "" {
		body.Field = err.Field
	}
	if err.HTTPStatus >= http.StatusInternalServerError && err.Err != nil {
		recordCause(w, err.Err)
	}
	writeJSON(w, err.HTTPStatus, Envelope{Error: body})
}

// CauseRecorder is a ResponseWriter that wants to know why a request failed.
// The client is only told that it did; the request log says why.
type CauseRecorder interface {
	RecordCause(err error)
}

// recordCause tells the CauseRecorder that w is or wraps, if any.
func recordCause(w http.ResponseWriter, err error) {
	for w != nil {
		if c, ok := w.(CauseRecorder); ok {
			c.RecordCause(err)
			return
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return
		}
		w = u.Unwrap()
	}
}

// ValidationError sends a validation error with details
func ValidationError(w http.ResponseWriter, details interface{}) {
	writeJSON(w, http.StatusBadRequest, Envelope{
		Error: &ErrorBody{
			Code:    string(apperrors.ErrValidation),
			Message: "Request validation failed.",
			Details: details,
		},
	})
}
