package jobs

import (
	"sort"
	"time"

	"github.com/hibiken/asynq"
)

// Job health for the admin area (Slice 9.3, ADR-071), read from Redis the
// way the worker's queues keep it: whether a worker is running, each
// queue's backlog and today's failures, and when each scheduled job last
// ran and runs next. No task's payload.

// Inspector is what Health reads; *asynq.Inspector satisfies it.
type Inspector interface {
	Queues() ([]string, error)
	GetQueueInfo(queue string) (*asynq.QueueInfo, error)
	Servers() ([]*asynq.ServerInfo, error)
	SchedulerEntries() ([]*asynq.SchedulerEntry, error)
}

// Health is the worker's state as an admin sees it.
type Health struct {
	Workers   []WorkerHealth
	Queues    []QueueHealth
	Schedules []ScheduleHealth
	// Error is why it couldn't be read (Redis unreachable), if it couldn't.
	Error string
}

// WorkerHealth is one running worker process.
type WorkerHealth struct {
	Started     time.Time
	Status      string
	Concurrency int
	Busy        int
}

// QueueHealth is one queue: its backlog, and today's counts.
type QueueHealth struct {
	Name      string
	Pending   int
	Active    int
	Scheduled int
	Retry     int
	// Archived tasks failed every retry and won't run again.
	Archived       int
	ProcessedToday int
	FailedToday    int
	Latency        time.Duration
	Paused         bool
}

// ScheduleHealth is one periodic job.
type ScheduleHealth struct {
	Task string
	Spec string
	Next time.Time
	// Prev is zero if it hasn't run since the worker started.
	Prev time.Time
}

// ReadHealth reads the worker's health. A failure is reported in Health.Error
// rather than returned: the rest of the admin page still shows.
func ReadHealth(in Inspector) Health {
	var h Health
	servers, err := in.Servers()
	if err != nil {
		return Health{Error: "the job queue (Redis) can't be read"}
	}
	for _, s := range servers {
		h.Workers = append(h.Workers, WorkerHealth{Started: s.Started, Status: s.Status, Concurrency: s.Concurrency, Busy: len(s.ActiveWorkers)})
	}
	names, err := in.Queues()
	if err != nil {
		return Health{Error: "the job queue (Redis) can't be read"}
	}
	sort.Strings(names)
	for _, name := range names {
		q, qErr := in.GetQueueInfo(name)
		if qErr != nil {
			continue
		}
		h.Queues = append(h.Queues, QueueHealth{
			Name: name, Pending: q.Pending, Active: q.Active, Scheduled: q.Scheduled, Retry: q.Retry,
			Archived: q.Archived, ProcessedToday: q.Processed, FailedToday: q.Failed, Latency: q.Latency, Paused: q.Paused,
		})
	}
	entries, err := in.SchedulerEntries()
	if err == nil {
		for _, e := range entries {
			task := ""
			if e.Task != nil {
				task = e.Task.Type()
			}
			h.Schedules = append(h.Schedules, ScheduleHealth{Task: task, Spec: e.Spec, Next: e.Next, Prev: e.Prev})
		}
		sort.Slice(h.Schedules, func(i, j int) bool { return h.Schedules[i].Task < h.Schedules[j].Task })
	}
	return h
}
