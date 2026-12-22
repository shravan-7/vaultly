package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Audit streaming and retention (Slice 10.4, ADR-076). The database queues
// every audit entry in the entry's own transaction; the worker sends them to
// the operator's collector in order, and forgets one only once the collector
// has it. So a collector that is down gets everything later, and may get an
// entry twice: its id tells.

const (
	auditStreamPoll    = 2 * time.Second
	auditStreamBatch   = 200
	auditStreamTimeout = 45 * time.Second
	auditStreamMaxWait = time.Minute
	// auditStreamCheck is how often a streaming worker makes sure that
	// queueing is still on; one that doesn't stream, that it's still off.
	// The second is rarer, so two workers configured differently don't fill
	// the instance audit log.
	auditStreamCheck    = time.Minute
	auditStreamOffCheck = time.Hour
	// auditStreamLate is when entries waiting are worth a warning.
	auditStreamLate = 5 * time.Minute
	// auditPurgeBatch is how many entries one call deletes, each call in its
	// own transaction and with its own record in the instance audit log.
	auditPurgeBatch = 100_000
)

// MinAuditRetention is the shortest retention the purge accepts; the
// database function refuses less too.
const MinAuditRetention = 30 * 24 * time.Hour

// ErrAuditRetentionTooShort means a retention under 30 days.
var ErrAuditRetentionTooShort = errors.New("audit retention must be at least 30 days")

// AuditStreamEntry is one audit entry as the collector gets it. Workspace is
// null for the instance's own log, and Actor for the system.
type AuditStreamEntry struct {
	ID        string          `json:"id"`
	Timestamp time.Time       `json:"timestamp"`
	Action    string          `json:"action"`
	Source    string          `json:"source"`
	Workspace *AuditNamed     `json:"workspace"`
	Actor     *AuditNamed     `json:"actor"`
	Resource  *AuditResource  `json:"resource"`
	IPAddress string          `json:"ipAddress,omitempty"`
	UserAgent string          `json:"userAgent,omitempty"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
}

// Sources of an entry: a workspace's audit log, or the instance's.
const (
	AuditSourceWorkspace = "workspace"
	AuditSourceInstance  = "instance"
)

// AuditNamed is a workspace or an actor. ID is empty for an actor without an
// account.
type AuditNamed struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// AuditResource is what an entry is about.
type AuditResource struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Label string `json:"label,omitempty"`
}

// QueuedAuditEntry is an entry and its place in the queue.
type QueuedAuditEntry struct {
	QueueID     int64
	Instance    bool
	WorkspaceID *uuid.UUID
	Workspace   string
	Entry       AuditEntry
}

func (q *QueuedAuditEntry) streamed() AuditStreamEntry {
	e := &q.Entry
	out := AuditStreamEntry{
		ID: e.ID.String(), Timestamp: e.CreatedAt.UTC(), Action: e.Action, Source: AuditSourceWorkspace,
		IPAddress: e.IPAddress, UserAgent: e.UserAgent, Metadata: e.Metadata,
	}
	if q.Instance {
		out.Source = AuditSourceInstance
	}
	if q.WorkspaceID != nil {
		out.Workspace = &AuditNamed{ID: q.WorkspaceID.String(), Name: q.Workspace}
	}
	if e.ActorID != nil {
		out.Actor = &AuditNamed{ID: e.ActorID.String(), Name: e.ActorEmail}
	} else if e.ActorEmail != "" && e.ActorEmail != systemActor {
		out.Actor = &AuditNamed{Name: e.ActorEmail}
	}
	if e.ResourceID != nil || e.ResourceLabel != "" {
		out.Resource = &AuditResource{Type: e.ResourceType, Label: e.ResourceLabel}
		if e.ResourceID != nil {
			out.Resource.ID = e.ResourceID.String()
		}
	}
	return out
}

// AuditSink sends entries to the collector. Nil means it has them all; on an
// error they're sent again.
type AuditSink interface {
	Send(ctx context.Context, entries []AuditStreamEntry) error
}

// AuditStreamStore is the queue, tx-aware.
type AuditStreamStore interface {
	// SetStreaming turns queueing on or off, and returns whether that
	// changed it; off forgets what was queued.
	SetStreaming(ctx context.Context, on bool) (changed bool, err error)
	// WaitingSince is when the oldest entry still queued was made, now
	// without one.
	WaitingSince(ctx context.Context) (time.Time, error)
	// TryLock is false while another worker is sending. Held until the
	// transaction ends.
	TryLock(ctx context.Context) (bool, error)
	Next(ctx context.Context, limit int) ([]QueuedAuditEntry, error)
	Sent(ctx context.Context, queueIDs []int64) error
}

// AuditStreamer sends the audit log to the operator's collector.
type AuditStreamer struct {
	store AuditStreamStore
	tx    Transactor
	sink  AuditSink
	log   *zap.Logger
}

// NewAuditStreamer returns a streamer; a nil sink means streaming is off.
func NewAuditStreamer(store AuditStreamStore, tx Transactor, sink AuditSink, log *zap.Logger) *AuditStreamer {
	return &AuditStreamer{store: store, tx: tx, sink: sink, log: log}
}

// Run turns queueing on or off, then sends entries as they come until ctx
// ends. After a failure it waits 1 second, then twice as long each time, up
// to a minute.
func (s *AuditStreamer) Run(ctx context.Context) {
	poll, every := auditStreamPoll, auditStreamCheck
	if s.sink == nil {
		poll, every = auditStreamOffCheck, auditStreamOffCheck
	}
	var wait time.Duration
	var checked time.Time
	for ctx.Err() == nil {
		n, err := s.step(ctx, &checked, every)
		if err == nil && n == auditStreamBatch {
			wait = 0
			continue
		}
		pause := poll
		if err != nil && ctx.Err() == nil {
			wait = min(max(2*wait, time.Second), auditStreamMaxWait)
			pause = max(wait, auditStreamPoll)
			s.log.Error("audit stream: will try again", zap.Duration("in", pause), zap.Error(err))
		} else {
			wait = 0
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

// step checks the switch if that's due, then sends.
func (s *AuditStreamer) step(ctx context.Context, checked *time.Time, every time.Duration) (int, error) {
	if checked.IsZero() || time.Since(*checked) >= every {
		if err := s.check(ctx, !checked.IsZero()); err != nil {
			return 0, err
		}
		*checked = time.Now()
	}
	if s.sink == nil {
		return 0, nil
	}
	return s.SendNext(ctx)
}

// check sets queueing as configured, and says so if something else had
// changed it since this worker started: anyone with the app's database
// credentials can. It also says when entries have waited long, as they do
// while something else holds the stream's lock.
func (s *AuditStreamer) check(ctx context.Context, again bool) error {
	changed, err := s.Start(ctx)
	if err != nil {
		return err
	}
	if changed && again {
		s.log.Error("audit stream: something else had switched it; set it back. Entries made meanwhile aren't streamed",
			zap.Bool("streaming", s.sink != nil))
	}
	if s.sink == nil {
		return nil
	}
	oldest, err := s.store.WaitingSince(ctx)
	if err != nil {
		return err
	}
	if late := time.Since(oldest); late > auditStreamLate {
		s.log.Warn("audit stream: entries are waiting", zap.Duration("oldest", late))
	}
	return nil
}

// Start tells the database whether to queue entries, and returns whether
// that changed anything.
func (s *AuditStreamer) Start(ctx context.Context) (bool, error) {
	return s.store.SetStreaming(ctx, s.sink != nil)
}

// SendNext sends the next entries, oldest first, and returns how many. Zero
// also when another worker is sending. Ending ctx ends the sending, but what
// the collector already took is still forgotten, not sent again.
func (s *AuditStreamer) SendNext(ctx context.Context) (int, error) {
	sendCtx, cancelSend := context.WithTimeout(ctx, auditStreamTimeout)
	defer cancelSend()
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditStreamTimeout+5*time.Second)
	defer cancel()
	sent := 0
	err := s.tx.RunInTx(txCtx, func(ctx context.Context) error {
		mine, err := s.store.TryLock(ctx)
		if err != nil || !mine {
			return err
		}
		queued, err := s.store.Next(ctx, auditStreamBatch)
		if err != nil || len(queued) == 0 {
			return err
		}
		entries, ids := make([]AuditStreamEntry, len(queued)), make([]int64, len(queued))
		for i := range queued {
			entries[i], ids[i] = queued[i].streamed(), queued[i].QueueID
		}
		if err := s.sink.Send(sendCtx, entries); err != nil {
			return err
		}
		sent = len(queued)
		return s.store.Sent(ctx, ids)
	})
	if err != nil {
		return 0, err
	}
	return sent, nil
}

// AuditPurgeStore deletes up to batch entries older than olderThan and
// returns how many it deleted.
type AuditPurgeStore interface {
	PurgeAuditLogs(ctx context.Context, olderThan time.Duration, batch int) (int, error)
}

// AuditPurgeService deletes audit entries past the operator's retention.
type AuditPurgeService struct {
	store     AuditPurgeStore
	retention time.Duration
	log       *zap.Logger
}

// NewAuditPurgeService returns a purge keeping entries for retention.
func NewAuditPurgeService(store AuditPurgeStore, retention time.Duration, log *zap.Logger) (*AuditPurgeService, error) {
	if retention < MinAuditRetention {
		return nil, ErrAuditRetentionTooShort
	}
	return &AuditPurgeService{store: store, retention: retention, log: log}, nil
}

// PurgeAuditLogs deletes, batch by batch, every entry older than the
// retention. A failure keeps what earlier batches deleted.
func (s *AuditPurgeService) PurgeAuditLogs(ctx context.Context) error {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := s.store.PurgeAuditLogs(ctx, s.retention, auditPurgeBatch)
		total += n
		if err != nil {
			s.log.Error("audit retention failed", zap.Int("entries_purged", total), zap.Error(err))
			return err
		}
		if n < auditPurgeBatch {
			break
		}
	}
	s.log.Info("purged audit entries", zap.Int("entries", total), zap.Duration("retention", s.retention))
	return nil
}
