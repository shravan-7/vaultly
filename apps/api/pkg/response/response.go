package response

import (
	"net/http"

	"github.com/gin-gonic/gin"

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

// Success sends a successful response with data
func Success(c *gin.Context, code int, data interface{}) {
	c.JSON(code, Envelope{
		Data: data,
	})
}

// SuccessWithMeta sends a successful response with data and metadata
func SuccessWithMeta(c *gin.Context, code int, data, meta interface{}) {
	c.JSON(code, Envelope{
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
func Error(c *gin.Context, err *apperrors.AppError) {
	body := &ErrorBody{
		Code:    string(err.Code),
		Message: err.Message,
	}
	if err.Field != "" {
		body.Field = err.Field
	}
	c.JSON(err.HTTPStatus, Envelope{Error: body})
}

// ValidationError sends a validation error with details
func ValidationError(c *gin.Context, details interface{}) {
	c.JSON(http.StatusBadRequest, Envelope{
		Error: &ErrorBody{
			Code:    string(apperrors.ErrValidation),
			Message: "Request validation failed.",
			Details: details,
		},
	})
}
