// Package background runs short tasks after the answer to a request, in the
// process: the e-mails of the API (ADR 0030). The tasks live in memory only:
// one that is waiting when the process dies is lost. Work that must survive
// goes through River (ADR 0010).
package background

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// taskTimeout bounds each task, so that none holds a worker forever.
const taskTimeout = time.Minute

type task struct {
	name string
	run  func(context.Context) error
}

// Queue runs tasks on a fixed number of workers. Both its workers and the
// tasks that wait are bounded: a burst of requests cannot exhaust the memory
// nor the connections of the service.
type Queue struct {
	logger *slog.Logger
	tasks  chan task
	// ctx is the parent of the context of every task; cancel cuts them.
	ctx     context.Context
	cancel  context.CancelFunc
	workers sync.WaitGroup

	// mu orders Add and Close: nothing is sent on a closed channel.
	mu     sync.Mutex
	closed bool
}

// NewQueue starts workers goroutines, which run the tasks added, and lets at
// most waiting tasks wait for one. The caller must Close it.
func NewQueue(workers, waiting int, logger *slog.Logger) *Queue {
	ctx, cancel := context.WithCancel(context.Background())
	q := &Queue{logger: logger, tasks: make(chan task, waiting), ctx: ctx, cancel: cancel}
	for range workers {
		q.workers.Add(1)
		go q.work()
	}
	return q
}

// Add gives a task to the workers and returns at once. The error of the task
// is logged under name. When too many tasks wait, or once the queue is
// closed, the task is dropped, and logged.
func (q *Queue) Add(name string, run func(context.Context) error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		q.logger.Warn("background task dropped: the service is stopping", slog.String("task", name))
		return
	}
	select {
	case q.tasks <- task{name: name, run: run}:
	default:
		q.logger.Warn("background task dropped: too many are waiting", slog.String("task", name))
	}
}

// Close refuses new tasks and waits for the others, the waiting ones
// included, for at most timeout. It then cancels those that remain, and
// returns once they have ended.
func (q *Queue) Close(timeout time.Duration) {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		close(q.tasks)
	}
	q.mu.Unlock()
	cut := time.AfterFunc(timeout, q.cancel)
	defer cut.Stop()
	q.workers.Wait()
	q.cancel()
}

func (q *Queue) work() {
	defer q.workers.Done()
	for t := range q.tasks {
		q.run(t)
	}
}

func (q *Queue) run(t task) {
	ctx, cancel := context.WithTimeout(q.ctx, taskTimeout)
	defer cancel()
	if err := t.run(ctx); err != nil {
		q.logger.Error("background task failed", slog.String("task", t.name), slog.Any("error", err))
	}
}
