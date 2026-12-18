package middleware

import "net/http"

// NoStore marks every response as uncacheable (Slice 7.1). API responses
// carry secret values, tokens and codes, and a browser or a shared proxy
// must never keep one: setting it for the whole API, rather than handler by
// handler, means a new endpoint can't forget it. It's set before the
// handler runs, so a handler can still choose differently.
func NoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
