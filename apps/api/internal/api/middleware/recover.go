package middleware

import (
	"errors"
	"fmt"
	"net/http"

	chimw "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// Recover answers a request whose handler panics with the usual 500 and logs
// the panic, with its stack, like any other error. Mount it inside the access
// log, so the request is logged too.
func Recover(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				// Aborts the connection on purpose: net/http's to handle.
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				// The logger adds the stack, which still has the panic's.
				log.Error("panic while answering a request",
					zap.String("panic", fmt.Sprint(v)), RequestIDField(w))
				if ww.Status() == 0 {
					response.Error(ww, apperrors.New(apperrors.ErrInternal, "Something went wrong.", http.StatusInternalServerError))
				}
			}()
			next.ServeHTTP(ww, r)
		})
	}
}
