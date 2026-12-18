package middleware

import (
	"context"
	"net/http"

	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// serviceTokenKey carries the service token a request authenticated with
// (Slice 8.1, ADR-065).
type serviceTokenKey struct{}

// WithServiceToken returns ctx carrying the request's service token.
func WithServiceToken(ctx context.Context, id service.ServiceTokenIdentity) context.Context {
	return context.WithValue(ctx, serviceTokenKey{}, id)
}

// ServiceTokenFromContext returns the request's service token, if it used
// one.
func ServiceTokenFromContext(ctx context.Context) (service.ServiceTokenIdentity, bool) {
	id, ok := ctx.Value(serviceTokenKey{}).(service.ServiceTokenIdentity)
	return id, ok
}

// PeopleOnly refuses a request made with a service token (403). Routes that
// take a token wrap everything a token may not use in it, on top of the
// permission check every service makes, so a new route is closed to tokens
// unless it is mounted outside it on purpose.
func PeopleOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := ServiceTokenFromContext(r.Context()); ok {
			response.Error(w, apperrors.Forbidden("Service account tokens can't use this endpoint."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ByPrincipal sends a request made with a service token through tokens and
// any other through people: tokens have their own rate limit (ADR-065).
func ByPrincipal(people, tokens func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		forPeople, forTokens := people(next), tokens(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := ServiceTokenFromContext(r.Context()); ok {
				forTokens.ServeHTTP(w, r)
				return
			}
			forPeople.ServeHTTP(w, r)
		})
	}
}
