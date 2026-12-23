package handler

import (
	"net/http"

	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/pkg/response"
)

// writeServiceError answers with the canonical mapping of a service error
// (httperr.FromService) and logs it only when it's a server fault: client
// errors are expected and would only add noise.
func writeServiceError(w http.ResponseWriter, log *zap.Logger, err error, msg string, fields ...zap.Field) {
	appErr := httperr.FromService(err, msg)
	if appErr.HTTPStatus >= http.StatusInternalServerError {
		log.Error(msg, append(fields, zap.Error(err), middleware.RequestIDField(w))...)
	}
	response.Error(w, appErr)
}
