package middleware

import (
	"net/http"
	"strings"
)

// CORS returns net/http middleware that handles Cross-Origin Resource Sharing
// against the given allowedOrigins. The set is parsed once at startup (in
// config.Load) and passed in here, so a request never re-reads the environment.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			// Vary by Origin whenever a request carries one. With credentials
			// enabled (Allow-Credentials: true) and a dynamic Allow-Origin that
			// echoes the request Origin, a shared cache must distinguish
			// responses per Origin or it can serve one caller's credentialed
			// CORS response to a different caller. Add (not Set) so any existing
			// Vary value is preserved.
			if origin != "" {
				w.Header().Add("Vary", "Origin")
			}

			// Check if the origin is allowed
			if isAllowedOrigin(origin, allowedOrigins) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, X-Workspace-ID, X-Share-Token, X-Share-Unlock")
				// Retry-After and the X-RateLimit-* headers are exposed so the web app
				// can say how long to wait after a 429 (PRD §17).
				w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Type, Retry-After, "+HeaderRequestID+", "+HeaderRateLimitLimit+", "+HeaderRateLimitRemaining+", "+HeaderRateLimitReset)
				w.Header().Set("Access-Control-Max-Age", "86400")
			}

			// Handle preflight requests
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// isAllowedOrigin checks if the origin is in the allowed list.
// When credentials are enabled (Access-Control-Allow-Credentials: true),
// browsers reject wildcard origins. We reject "*" to prevent misconfiguration.
func isAllowedOrigin(origin string, allowedOrigins []string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range allowedOrigins {
		trimmed := strings.TrimSpace(allowed)
		// Reject wildcard - it's incompatible with credentials mode
		if trimmed == "*" {
			continue
		}
		if trimmed == origin {
			return true
		}
	}
	return false
}
