package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/live"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

const (
	liveHeartbeat = 25 * time.Second
	// liveLifetime ends a stream now and then even if nothing says to, so
	// every check a request goes through is made again.
	liveLifetime = 5 * time.Minute
	// liveGather waits for what one action changes, to send it as one event.
	liveGather       = 150 * time.Millisecond
	liveWriteTimeout = 10 * time.Second
)

// LiveStreams registers streams. *live.Hub satisfies it.
type LiveStreams interface {
	Open(user, workspace uuid.UUID, manager bool, since time.Time) (*live.Stream, error)
	Remove(s *live.Stream)
}

// LiveLimit counts a user's streams. *live.Limiter satisfies it.
type LiveLimit interface {
	Hold(ctx context.Context, user, id uuid.UUID) (bool, error)
	Release(ctx context.Context, user, id uuid.UUID) error
}

// LiveHandler serves GET /events: live updates as server-sent events (Slice
// 10.5, ADR-077).
type LiveHandler struct {
	streams LiveStreams
	limit   LiveLimit
	beat    time.Duration
	log     *zap.Logger
}

// NewLiveHandler creates a LiveHandler.
func NewLiveHandler(streams LiveStreams, limit LiveLimit, log *zap.Logger) *LiveHandler {
	return &LiveHandler{streams: streams, limit: limit, beat: liveHeartbeat, log: log}
}

// WithHeartbeat changes how often a stream shows it's alive and checks that
// it still may be. For tests.
func (h *LiveHandler) WithHeartbeat(d time.Duration) *LiveHandler {
	h.beat = d
	return h
}

// Stream sends an event whenever something the caller's pages may show has
// changed, until their access changes, their token expires or a few minutes
// have passed.
func (h *LiveHandler) Stream(w http.ResponseWriter, r *http.Request) {
	// The first write waits for an unread body, on a connection whose read
	// deadline is put off and before the stream counts itself.
	if r.ContentLength != 0 {
		response.Error(w, apperrors.BadRequest("A stream request has no body."))
		return
	}
	ctx := r.Context()
	userID, err := middleware.UserIDFromContext(ctx)
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Authentication required"))
		return
	}
	scope, err := middleware.WorkspaceScopeFromContext(ctx)
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Failed to open the stream."))
		return
	}

	id := uuid.New()
	free, err := h.limit.Hold(ctx, userID, id)
	if err != nil {
		h.unavailable(w, err)
		return
	}
	if !free {
		middleware.NoteLimit(ctx, middleware.LimitStreams)
		response.Error(w, apperrors.New(apperrors.ErrTooManyStreams, "Too many live connections. Close some tabs.", http.StatusTooManyRequests))
		return
	}
	defer func() {
		if relErr := h.limit.Release(context.WithoutCancel(ctx), userID, id); relErr != nil {
			h.log.Warn("live updates: release stream", zap.Error(relErr)) // it stops counting by itself
		}
	}()
	s, err := h.streams.Open(userID, scope.ID, scope.Role.Can(service.PermViewAudit), middleware.StartedAt(ctx))
	if err != nil {
		h.unavailable(w, err)
		return
	}
	defer h.streams.Remove(s)

	h.serve(w, r, s, id, userID)
}

// serve opens the response of a counted, registered stream and sends until
// it ends.
func (h *LiveHandler) serve(w http.ResponseWriter, r *http.Request, s *live.Stream, id, userID uuid.UUID) {
	ctx := r.Context()
	// The id spreads the ends of streams opened together, as after a restart.
	life := liveLifetime + time.Duration(id[0])*time.Minute/256
	if exp, ok := middleware.TokenExpiryFromContext(ctx); ok {
		life = min(life, time.Until(exp))
	}
	out := &eventWriter{w: w, rc: http.NewResponseController(w)}
	// The server's deadlines are for ordinary requests.
	if err := out.rc.SetReadDeadline(time.Now().Add(life + liveWriteTimeout)); err != nil {
		h.unavailable(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	// no-transform and X-Accel-Buffering: proxies pass each event on at once.
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	if out.write("event: ready\ndata: {}\n\n") != nil {
		return
	}
	h.send(ctx, s, out, life, func() bool {
		ok, holdErr := h.limit.Hold(ctx, userID, id)
		if !ok || holdErr != nil {
			return false
		}
		// Signed out or removed by something that publishes nothing, such as
		// an operator's command, or while Redis lost the event.
		allowed, checkErr := middleware.StillAllowed(ctx)
		return allowed && checkErr == nil
	})
}

// send writes events until the stream ends, after life at most. renew keeps
// it counted, and says whether it may go on.
func (h *LiveHandler) send(ctx context.Context, s *live.Stream, out *eventWriter, life time.Duration, renew func() bool) {
	end := time.NewTimer(life)
	defer end.Stop()
	beat := time.NewTicker(h.beat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.Closed():
			return
		case <-end.C:
			return
		case <-beat.C:
			if !renew() || out.write(": still here\n\n") != nil {
				return
			}
		case <-s.Wake():
			time.Sleep(liveGather)
			// Closed meanwhile: the browser loads everything once it's back,
			// and hears first whether it still may.
			if isClosed(s.Closed()) {
				return
			}
			if out.topics(s.Take()) != nil {
				return
			}
		}
	}
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func (h *LiveHandler) unavailable(w http.ResponseWriter, err error) {
	if !errors.Is(err, live.ErrUnavailable) && !errors.Is(err, live.ErrAccessChanged) {
		h.log.Warn("live updates: open stream", zap.Error(err))
	}
	response.Error(w, apperrors.New(apperrors.ErrLiveUnavailable, "Live updates are unavailable. The app checks for changes by itself.", http.StatusServiceUnavailable))
}

// eventWriter writes server-sent events, each flushed and within its own
// deadline.
type eventWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func (e *eventWriter) write(s string) error {
	if err := e.rc.SetWriteDeadline(time.Now().Add(liveWriteTimeout)); err != nil {
		return err
	}
	if _, err := e.w.Write([]byte(s)); err != nil {
		return err
	}
	return e.rc.Flush()
}

func (e *eventWriter) topics(topics []string) error {
	if len(topics) == 0 {
		return nil
	}
	data, err := json.Marshal(map[string][]string{"topics": topics})
	if err != nil {
		return err
	}
	return e.write("event: change\ndata: " + string(data) + "\n\n")
}
