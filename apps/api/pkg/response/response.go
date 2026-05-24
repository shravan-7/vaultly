package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Envelope is the standard response format for all API endpoints
type Envelope struct {
	Data  interface{} `json:"data"`
	Meta  interface{} `json:"meta,omitempty"`
	Error *Error      `json:"error,omitempty"`
}

// Error represents an error response
type Error struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Field   string      `json:"field,omitempty"`
	Details interface{} `json:"details,omitempty"`
}

// Meta is used for pagination metadata
type Meta struct {
	Page       int    `json:"page,omitempty"`
	PerPage    int    `json:"per_page,omitempty"`
	Total      int    `json:"total,omitempty"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// Success sends a successful response with data
func Success(c *gin.Context, code int, data interface{}) {
	c.JSON(code, Envelope{
		Data: data,
	})
}

// SuccessWithMeta sends a successful response with data and metadata
func SuccessWithMeta(c *gin.Context, code int, data interface{}, meta interface{}) {
	c.JSON(code, Envelope{
		Data: data,
		Meta: meta,
	})
}

// SendError sends an error response
func SendError(c *gin.Context, code int, errCode string, message string) {
	c.JSON(code, Envelope{
		Error: &Error{
			Code:    errCode,
			Message: message,
		},
	})
}

// ErrorWithField sends an error response with field information
func ErrorWithField(c *gin.Context, code int, errCode string, message string, field string) {
	c.JSON(code, Envelope{
		Error: &Error{
			Code:    errCode,
			Message: message,
			Field:   field,
		},
	})
}

// ValidationError sends a validation error with details
func ValidationError(c *gin.Context, details interface{}) {
	c.JSON(http.StatusBadRequest, Envelope{
		Error: &Error{
			Code:    "validation_error",
			Message: "Request validation failed.",
			Details: details,
		},
	})
}
