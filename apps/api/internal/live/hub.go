// Package live carries live updates (Slice 10.5, ADR-077) from whatever
// changed something, through Redis pub/sub, to the browsers' streams on
// every API instance.
package live

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/service"
)

const (
	channel = "vaultly:live"
	// idle is how long the subscription may be silent before it's checked,
	// so a dead connection is noticed within twice that.
	idle = 5 * time.Second
	// retryAfter is the wait before subscribing again.
	retryAfter = time.Second
	// rememberCloses covers the time from a request's first check to its
	// stream being registered.
	rememberCloses = time.Minute
)

// ErrUnavailable: this instance can't hear events now, or is stopping. A
// stream then would miss what it's for, being told to end included.
var ErrUnavailable = errors.New("live updates are unavailable")

// ErrAccessChanged: the caller's access changed while the stream was being
// opened, so its checks no longer count.
var ErrAccessChanged = errors.New("access changed while the stream was opening")

// Stream is one browser's subscription.
type Stream struct {
	user, workspace uuid.UUID
	manager         bool
	wake            chan struct{} // holds one: something is in topics
	closed          chan struct{}

	mu     sync.Mutex
	topics []string
}

// Wake receives when there are topics to Take.
func (s *Stream) Wake() <-chan struct{} { return s.wake }

// Closed is closed when the stream must end.
func (s *Stream) Closed() <-chan struct{} { return s.closed }

// Take returns what changed since the last call, each topic once. A slow
// reader costs no memory: topics merge until it's back.
func (s *Stream) Take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.topics
	s.topics = nil
	return out
}

func (s *Stream) add(topics []string) {
	if len(topics) == 0 {
		return
	}
	s.mu.Lock()
	for _, t := range topics {
		if !slices.Contains(s.topics, t) {
			s.topics = append(s.topics, t)
		}
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Stream) concerns(e *service.LiveEvent) bool {
	if e.Workspace != nil && *e.Workspace != s.workspace {
		return false
	}
	return len(e.Users) == 0 || slices.Contains(e.Users, s.user)
}

type pastClose struct {
	at    time.Time
	event service.LiveEvent
}

// Hub hands the events of one Redis subscription to this instance's streams.
type Hub struct {
	rdb *redis.Client
	log *zap.Logger

	mu       sync.Mutex
	up       bool // subscribed
	stopping bool
	streams  map[*Stream]struct{}
	closes   []pastClose
}

// NewHub returns a hub; Run it for events to arrive.
func NewHub(rdb *redis.Client, log *zap.Logger) *Hub {
	return &Hub{rdb: rdb, log: log, streams: map[*Stream]struct{}{}}
}

// Open registers a stream for a user in a workspace. since is when the
// request came in, before its checks: a close since then refuses it.
func (h *Hub) Open(user, workspace uuid.UUID, manager bool, since time.Time) (*Stream, error) {
	s := &Stream{user: user, workspace: workspace, manager: manager, wake: make(chan struct{}, 1), closed: make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.up || h.stopping {
		return nil, ErrUnavailable
	}
	for i := range h.closes {
		if !h.closes[i].at.Before(since) && s.concerns(&h.closes[i].event) {
			return nil, ErrAccessChanged
		}
	}
	h.streams[s] = struct{}{}
	return s, nil
}

// Remove forgets a stream that ended.
func (h *Hub) Remove(s *Stream) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams, s)
}

// Shutdown ends every stream and opens no more: http.Server.Shutdown waits
// for them otherwise.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopping = true
	h.endAll()
}

// endAll needs h.mu.
func (h *Hub) endAll() {
	for s := range h.streams {
		close(s.closed)
		delete(h.streams, s)
	}
}

// Run subscribes and hands out events until ctx ends. Without Redis no
// stream stays open, as none could be told to end.
func (h *Hub) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := h.listen(ctx)
		h.mu.Lock()
		wasUp := h.up
		h.up = false
		h.endAll()
		h.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if wasUp {
			h.log.Warn("live updates: lost Redis, subscribing again", zap.Error(err))
		}
		select {
		case <-ctx.Done():
		case <-time.After(retryAfter):
		}
	}
}

func (h *Hub) listen(ctx context.Context) error {
	sub := h.rdb.Subscribe(ctx, channel)
	defer sub.Close() //nolint:errcheck // a new one is made
	// A read under way doesn't heed ctx: closing ends it.
	defer context.AfterFunc(ctx, func() { sub.Close() })() //nolint:errcheck // to end it
	if _, err := sub.Receive(ctx); err != nil {
		return err
	}
	h.mu.Lock()
	h.up = true
	h.mu.Unlock()
	asked := false
	for {
		msg, err := sub.ReceiveTimeout(ctx, idle)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if isTimeout(err) && !asked {
			if pingErr := sub.Ping(ctx); pingErr != nil {
				return pingErr
			}
			asked = true
			continue
		}
		if err != nil {
			return err
		}
		asked = false
		if m, ok := msg.(*redis.Message); ok {
			h.dispatch(m.Payload)
		}
	}
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout() && !errors.Is(err, context.DeadlineExceeded)
}

func (h *Hub) dispatch(payload string) {
	var e service.LiveEvent
	if err := json.Unmarshal([]byte(payload), &e); err != nil {
		h.log.Warn("live updates: unreadable event", zap.Error(err))
		return
	}
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.Close {
		h.closes = slices.DeleteFunc(h.closes, func(c pastClose) bool { return now.Sub(c.at) > rememberCloses })
		h.closes = append(h.closes, pastClose{at: now, event: e})
	}
	for s := range h.streams {
		if !s.concerns(&e) {
			continue
		}
		if e.Close {
			close(s.closed)
			delete(h.streams, s)
			continue
		}
		s.add(e.Topics)
		if s.manager {
			s.add(e.ManagerTopics)
		}
	}
}
