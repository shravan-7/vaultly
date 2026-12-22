package metrics

import (
	"slices"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// PoolStatter is a database pool; *pgxpool.Pool satisfies it.
type PoolStatter interface {
	Stat() *pgxpool.Stat
}

// poolCollector reads the pool's own counts at each scrape.
type poolCollector struct{ db PoolStatter }

func newPoolCollector(db PoolStatter) *poolCollector { return &poolCollector{db: db} }

var (
	descDBConns         = prometheus.NewDesc(nameDBConns, "Database connections open, by state (in_use, idle or opening).", []string{labelState}, nil)
	descDBMaxConns      = prometheus.NewDesc(nameDBMaxConns, "The most database connections this process may open (DATABASE_MAX_OPEN_CONNS).", nil, nil)
	descDBAcquires      = prometheus.NewDesc(nameDBAcquires, "Times a database connection was taken from the pool.", nil, nil)
	descDBAcquireWaits  = prometheus.NewDesc(nameDBAcquireWaits, "Times taking a database connection had to wait for one to be freed or opened.", nil, nil)
	descDBAcquireWaited = prometheus.NewDesc(nameDBAcquireWaited, "Seconds spent taking database connections from the pool.", nil, nil)
)

// Describe implements prometheus.Collector.
func (*poolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{descDBConns, descDBMaxConns, descDBAcquires, descDBAcquireWaits, descDBAcquireWaited} {
		ch <- d
	}
}

// Collect implements prometheus.Collector.
func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.db.Stat()
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	counter := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}
	gauge(descDBConns, float64(s.AcquiredConns()), "in_use")
	gauge(descDBConns, float64(s.IdleConns()), "idle")
	gauge(descDBConns, float64(s.ConstructingConns()), "opening")
	gauge(descDBMaxConns, float64(s.MaxConns()))
	counter(descDBAcquires, float64(s.AcquireCount()))
	counter(descDBAcquireWaits, float64(s.EmptyAcquireCount()))
	counter(descDBAcquireWaited, s.AcquireDuration().Seconds())
}

// QueueInspector reads a job queue; *asynq.Inspector satisfies it.
type QueueInspector interface {
	Queues() ([]string, error)
	GetQueueInfo(queue string) (*asynq.QueueInfo, error)
}

// queueCollector reads the job queues from Redis at each scrape. Every
// worker reports the same queues: take one's (max), don't add them up.
type queueCollector struct {
	in    QueueInspector
	names []string
}

var (
	descQueueUp      = prometheus.NewDesc(nameQueueUp, "1 if the job queues could be read from Redis for this scrape, 0 if not.", nil, nil)
	descQueueTasks   = prometheus.NewDesc(nameQueueTasks, "Tasks in each job queue, by state. Archived ones failed every retry.", []string{labelQueue, labelState}, nil)
	descQueueLatency = prometheus.NewDesc(nameQueueLatency, "How long the oldest pending task of each job queue has waited.", []string{labelQueue}, nil)
)

// Describe implements prometheus.Collector.
func (*queueCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- descQueueUp
	ch <- descQueueTasks
	ch <- descQueueLatency
}

// Collect implements prometheus.Collector. Without Redis it says only that
// the queues couldn't be read: the rest of the scrape still counts.
func (c *queueCollector) Collect(ch chan<- prometheus.Metric) {
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	known, err := c.in.Queues()
	if err != nil {
		gauge(descQueueUp, 0)
		return
	}
	for _, name := range c.names {
		q := &asynq.QueueInfo{} // what a queue nothing was ever put on holds
		if slices.Contains(known, name) {
			if q, err = c.in.GetQueueInfo(name); err != nil {
				gauge(descQueueUp, 0)
				return
			}
		}
		gauge(descQueueTasks, float64(q.Pending), name, "pending")
		gauge(descQueueTasks, float64(q.Active), name, "active")
		gauge(descQueueTasks, float64(q.Scheduled), name, "scheduled")
		gauge(descQueueTasks, float64(q.Retry), name, "retry")
		gauge(descQueueTasks, float64(q.Archived), name, "archived")
		gauge(descQueueLatency, q.Latency.Seconds(), name)
	}
	gauge(descQueueUp, 1)
}
