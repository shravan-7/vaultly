package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"

	chimw "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// HeaderRequestID names a request in its response, the request log and the
// errors logged for it, so one leads to the others.
const HeaderRequestID = "X-Request-Id"

// maxRequestIDLen bounds an id a client or proxy sends.
const maxRequestIDLen = 128

// RequestID gives each request an id and returns it in X-Request-Id: the one a
// proxy in front of the API sent, if it's plain, or a random one.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(HeaderRequestID)
		if !plainRequestID(id) {
			var b [12]byte
			_, _ = rand.Read(b[:]) // never fails (crypto/rand)
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set(HeaderRequestID, id)
		// chi's key, so its GetReqID reads it.
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chimw.RequestIDKey, id)))
	})
}

// plainRequestID reports whether a sent id can be used as it is. It ends up in
// logs and in a header.
func plainRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for _, c := range []byte(id) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '-', c == '_', c == '.', c == ':', c == '/', c == '=', c == '+':
		default:
			return false
		}
	}
	return true
}

// RequestIDField is the request's id for an error logged while it's answered.
// It's read from the response, which every place that answers has.
func RequestIDField(w http.ResponseWriter) zap.Field {
	return zap.String("request_id", w.Header().Get(HeaderRequestID))
}
