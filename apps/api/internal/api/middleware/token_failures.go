package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// maxBlockedClients bounds the in-process list of over-budget clients;
// past it, expired entries are pruned before another is added.
const maxBlockedClients = 4096

// FailureBudget limits how many refused service tokens each client IP may
// present per window (Slice 8.1, ADR-065). Only refusals count, so jobs
// sharing an egress IP never spend each other's budget; working tokens
// are limited per token instead. Refusals are counted in the shared store,
// and an IP over budget is remembered in process until its window resets,
// so its further guesses are refused before any hashing or lookup.
type FailureBudget struct {
	store  RateLimitStore
	scope  string
	limit  int
	window time.Duration
	log    *zap.Logger

	mu      sync.Mutex
	blocked map[string]time.Time // client key → when its window resets
}

// NewFailureBudget returns a budget of limit refusals per window per IP.
func NewFailureBudget(store RateLimitStore, scope string, limit int, window time.Duration, log *zap.Logger) *FailureBudget {
	return &FailureBudget{store: store, scope: scope, limit: limit, window: window, log: log, blocked: map[string]time.Time{}}
}

// refuseIfBlocked writes a 429 and reports true while r's client is over
// budget. A nil budget never refuses.
func (b *FailureBudget) refuseIfBlocked(w http.ResponseWriter, r *http.Request) bool {
	if b == nil {
		return false
	}
	key := rateLimitClientKey(ClientIPFromContext(r.Context()))
	b.mu.Lock()
	until, ok := b.blocked[key]
	if ok && !time.Now().Before(until) {
		delete(b.blocked, key)
		ok = false
	}
	b.mu.Unlock()
	if !ok {
		return false
	}
	tooMany(w, until)
	return true
}

// fail records a refused token from r's client. Over budget, it writes the
// 429 and reports true; otherwise the caller writes its 401. A store error
// counts nothing (fail open, as RateLimit does).
func (b *FailureBudget) fail(w http.ResponseWriter, r *http.Request) bool {
	if b == nil {
		return false
	}
	key := rateLimitClientKey(ClientIPFromContext(r.Context()))
	count, resetAt, err := b.store.Hit(r.Context(), b.scope+":"+key, b.window)
	if err != nil {
		b.log.Warn("token failure budget not enforced", zap.String("scope", b.scope), zap.Error(err))
		return false
	}
	if count <= int64(b.limit) {
		return false
	}
	b.mu.Lock()
	if len(b.blocked) >= maxBlockedClients {
		now := time.Now()
		for k, until := range b.blocked {
			if !now.Before(until) {
				delete(b.blocked, k)
			}
		}
	}
	if len(b.blocked) < maxBlockedClients {
		b.blocked[key] = resetAt
	}
	b.mu.Unlock()
	tooMany(w, resetAt)
	return true
}

// tooMany writes the 429 with Retry-After, as RateLimit does.
func tooMany(w http.ResponseWriter, resetAt time.Time) {
	retryAfter := max(int64(math.Ceil(time.Until(resetAt).Seconds())), 1)
	w.Header().Set("Retry-After", strconv.FormatInt(retryAfter, 10))
	response.Error(w, apperrors.New(apperrors.ErrRateLimitExceeded,
		"Too many requests. Please try again later.", http.StatusTooManyRequests))
}
