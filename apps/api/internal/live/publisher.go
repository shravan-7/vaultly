package live

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/service"
)

const (
	backlog        = 1024
	publishTimeout = 5 * time.Second
)

// Publisher sends events to Redis from its own goroutine, so a slow or
// missing Redis never holds up the request that changed something. It
// satisfies service.LivePublisher.
type Publisher struct {
	rdb *redis.Client
	log *zap.Logger

	mu    sync.Mutex
	queue []*service.LiveEvent
	wake  chan struct{}
}

// NewPublisher returns a publisher; Run it for events to leave.
func NewPublisher(rdb *redis.Client, log *zap.Logger) *Publisher {
	return &Publisher{rdb: rdb, log: log, wake: make(chan struct{}, 1)}
}

// Publish queues an event, or drops it if Redis is that far behind: the
// pages' polling makes up for it. Not one that ends streams, though.
func (p *Publisher) Publish(e *service.LiveEvent) {
	p.mu.Lock()
	full := len(p.queue) >= backlog && !e.Close
	if !full {
		p.queue = append(p.queue, e)
	}
	p.mu.Unlock()
	if full {
		p.log.Warn("live updates: too many events waiting, dropped one")
		return
	}
	select {
	case p.wake <- struct{}{}:
	default: // already awake
	}
}

func (p *Publisher) take() []*service.LiveEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	events := p.queue
	p.queue = nil
	return events
}

// Run sends events in order until ctx ends, then those still queued.
func (p *Publisher) Run(ctx context.Context) {
	for {
		select {
		case <-p.wake:
		case <-ctx.Done():
		}
		ended := ctx.Err() != nil
		for _, e := range p.take() {
			if !p.send(ctx, e) && ctx.Err() != nil {
				return
			}
		}
		if ended {
			return
		}
	}
}

// send outlives ctx: what was queued before the end still leaves.
func (p *Publisher) send(ctx context.Context, e *service.LiveEvent) bool {
	payload, err := json.Marshal(e)
	if err != nil {
		p.log.Error("live updates: encode event", zap.Error(err))
		return true
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishTimeout)
	defer cancel()
	if err := p.rdb.Publish(ctx, channel, payload).Err(); err != nil {
		p.log.Warn("live updates: publish", zap.Error(err))
		return false
	}
	return true
}
