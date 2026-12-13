package middleware

import (
	"net/http"
	"strings"

	"github.com/shravan-7/vaultly/internal/service"
)

// maxUserAgentLen bounds the user agent kept for audit records.
const maxUserAgentLen = 512

// RequestInfo records where the request came from (the trusted client IP
// RealIP resolved, and the user agent) on the context, for audit records
// (ADR-035). Mount it after RealIP.
func RequestInfo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua := r.UserAgent()
		if len(ua) > maxUserAgentLen {
			ua = ua[:maxUserAgentLen]
		}
		// A cut can split a multi-byte character, and Postgres refuses
		// invalid UTF-8 in TEXT.
		ua = strings.ToValidUTF8(ua, "")
		// A cut can split a multi-byte character, and Postgres refuses
		// invalid UTF-8 in TEXT.
		ua = strings.ToValidUTF8(ua, "")
		ctx := service.WithRequestInfo(r.Context(), service.RequestInfo{
			IP:        ClientIPFromContext(r.Context()),
			UserAgent: ua,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
