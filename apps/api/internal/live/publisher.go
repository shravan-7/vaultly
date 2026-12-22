package live

import (
	"context"
	"encoding/json"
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
	rdb   *redis.Client
	log   *zap.Logger
	queue chan *service.LiveEvent
}

// NewPublisher returns a publisher; Run it for events to leave.
func NewPublisher(rdb *redis.Client, log *zap.Logger) *Publisher {
	return &Publisher{rdb: rdb, log: log, queue: make(chan *service.LiveEvent, backlog)}
}

// Publish queues an event, or drops it if Redis is that far behind.
func (p *Publisher) Publish(e *service.LiveEvent) {
	select {
	case p.queue <- e:
	default:
		p.log.Warn("live updates: too many events waiting, dropped one")
	}
}

// Run sends events in order until ctx ends, then those still queued.
func (p *Publisher) Run(ctx context.Context) {
	for {
		select {
		case e := <-p.queue:
			p.send(ctx, e)
		case <-ctx.Done():
			for {
				select {
				case e := <-p.queue:
					if !p.send(ctx, e) {
						return
					}
				default:
					return
				}
			}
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
