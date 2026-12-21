package izengo

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

// Job is implemented by background work units.
type Job interface {
	Perform() error
}

var (
	jobsInline atomic.Bool
	jobsQueue  = make(chan func(), 1024)
	jobsOnce   sync.Once
)

// SetJobsInline forces all jobs to run synchronously.
func SetJobsInline(inline bool) { jobsInline.Store(inline) }

// JobsInline reports whether jobs run inline (JOBS_INLINE=1 or SetJobsInline).
func JobsInline() bool {
	return jobsInline.Load() || os.Getenv("JOBS_INLINE") == "1"
}

// JobRun enqueues fn on the shared worker (or runs it inline).
func JobRun(fn func()) {
	if JobsInline() {
		fn()
		return
	}
	ensureJobWorker()
	jobsQueue <- fn
}

// Enqueue is an alias of JobRun.
func Enqueue(fn func()) { JobRun(fn) }

// PerformNow runs job in the current goroutine.
func PerformNow(job Job) error {
	if job == nil {
		return errors.New("nil job")
	}
	return job.Perform()
}

// PerformLater enqueues job.Perform on the shared worker.
func PerformLater(job Job) {
	if job == nil {
		return
	}
	JobRun(func() { _ = job.Perform() })
}

func ensureJobWorker() {
	jobsOnce.Do(func() {
		go func() {
			for fn := range jobsQueue {
				func() {
					defer func() {
						if rec := recover(); rec != nil {
							stack := fmt.Sprintf("%v", rec)
							_ = stack
							_, _ = fmt.Fprintf(os.Stderr, "[Job] %v\n%s\n", rec, firstLines(debug.Stack(), 5))
						}
					}()
					fn()
				}()
			}
		}()
	})
}

func firstLines(data []byte, n int) string {
	lines := 0
	for i, b := range data {
		if b == '\n' {
			lines++
			if lines >= n {
				return string(data[:i])
			}
		}
	}
	return string(data)
}
