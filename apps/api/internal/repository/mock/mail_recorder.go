package mock

import "sync"

// mailRecorder records emails of type T instead of queueing them; to reads
// an email's recipient.
type mailRecorder[T any] struct {
	mu   sync.Mutex
	sent []T
	to   func(*T) string
}

func (r *mailRecorder[T]) record(e *T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, *e)
}

// To returns every email sent to `to`, oldest first.
func (r *mailRecorder[T]) To(to string) []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []T
	for i := range r.sent {
		if r.to(&r.sent[i]) == to {
			out = append(out, r.sent[i])
		}
	}
	return out
}
