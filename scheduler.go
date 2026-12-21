package izengo

import (
	"fmt"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	SchedulerPollSeconds = 10
	schedulerSearchLimit = 366 * 24 * 60
)

// ScheduledTask is one registered entry.
type ScheduledTask struct {
	Kind    string // "every", "cron", "in"
	Seconds int
	Fields  []string
	Name    string
	nextAt  *time.Time
	fn      func()
}

// Tasks returns a snapshot of registered tasks.
func (s *Scheduler) Tasks() []*ScheduledTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*ScheduledTask, len(s.tasks))
	copy(out, s.tasks)
	return out
}

// SchedulerResult is the outcome of running one entry.
type SchedulerResult struct {
	Name     string
	Duration time.Duration
	Error    error
}

// Scheduler runs periodic work on a single background goroutine.
type Scheduler struct {
	mu        sync.Mutex
	tasks     []*ScheduledTask
	running   bool
	autostart bool
	poll      time.Duration
	stopCh    chan struct{}
}

var (
	schedulerMu      sync.Mutex
	defaultScheduler *Scheduler
)

// NewScheduler builds a Scheduler. A new instance starts itself on the first
// registration unless autostart is false.
func NewScheduler(autostart bool, poll time.Duration) *Scheduler {
	if poll <= 0 {
		poll = SchedulerPollSeconds * time.Second
	}
	return &Scheduler{autostart: autostart, poll: poll}
}

func defaultSched() *Scheduler {
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	if defaultScheduler == nil {
		defaultScheduler = NewScheduler(false, SchedulerPollSeconds*time.Second)
	}
	return defaultScheduler
}

// SchedulerEvery registers a repeating entry on the shared scheduler.
func SchedulerEvery(interval any, name string, fn func()) *ScheduledTask {
	return defaultSched().Every(interval, name, fn)
}

// SchedulerCron registers a cron entry on the shared scheduler.
func SchedulerCron(expression, name string, fn func()) *ScheduledTask {
	return defaultSched().Cron(expression, name, fn)
}

// SchedulerIn registers a one-shot entry on the shared scheduler.
func SchedulerIn(interval any, name string, fn func()) *ScheduledTask {
	return defaultSched().In(interval, name, fn)
}

// SchedulerTasks returns the shared scheduler's tasks.
func SchedulerTasks() []*ScheduledTask { return defaultSched().Tasks() }

// SchedulerStarted reports whether the shared scheduler is running.
func SchedulerStarted() bool { return defaultSched().Running() }

// SchedulerEnabled reports whether SCHEDULER=1 and APP_ENV != test.
func SchedulerEnabled() bool {
	return os.Getenv("SCHEDULER") == "1" && DBEnv() != "test"
}

// SchedulerStart starts the shared scheduler when enabled; returns false
// otherwise.
func SchedulerStart() bool {
	s := defaultSched()
	if s.Running() {
		return true
	}
	if !SchedulerEnabled() {
		return false
	}
	s.Start()
	return true
}

// SchedulerStartForce starts the shared scheduler regardless of SCHEDULER.
func SchedulerStartForce() {
	defaultSched().Start()
}

// SchedulerStop shuts the shared scheduler down.
func SchedulerStop() { defaultSched().Shutdown() }

// SchedulerReset stops the shared scheduler and forgets its entries.
func SchedulerReset() {
	schedulerMu.Lock()
	old := defaultScheduler
	defaultScheduler = nil
	schedulerMu.Unlock()
	if old != nil {
		old.Shutdown()
	}
}

// SchedulerTick runs due entries on the shared scheduler.
func SchedulerTick(now ...time.Time) []SchedulerResult {
	return defaultSched().Tick(now...)
}

// SchedulerRunOnce runs every entry once on the shared scheduler.
func SchedulerRunOnce(now ...time.Time) []SchedulerResult {
	return defaultSched().RunOnce(now...)
}

// Every registers a repeating entry (seconds, or a string/number).
func (s *Scheduler) Every(interval any, name string, fn func()) *ScheduledTask {
	seconds := parseInterval(interval)
	next := time.Now().Add(time.Duration(seconds) * time.Second)
	return s.add(&ScheduledTask{Kind: "every", Seconds: seconds, fn: fn, Name: name, nextAt: &next})
}

// Cron registers a cron entry (standard five-field expression, UTC).
func (s *Scheduler) Cron(expression, name string, fn func()) *ScheduledTask {
	fields := strings.Fields(expression)
	next := nextCronTime(fields, time.Now())
	return s.add(&ScheduledTask{Kind: "cron", Fields: fields, fn: fn, Name: name, nextAt: &next})
}

// In registers a one-shot entry that runs once interval seconds from now.
func (s *Scheduler) In(interval any, name string, fn func()) *ScheduledTask {
	seconds := parseInterval(interval)
	next := time.Now().Add(time.Duration(seconds) * time.Second)
	return s.add(&ScheduledTask{Kind: "in", fn: fn, Name: name, nextAt: &next})
}

func (s *Scheduler) add(task *ScheduledTask) *ScheduledTask {
	s.mu.Lock()
	if task.nextAt == nil {
		next := nextCronTime(task.Fields, time.Now())
		task.nextAt = &next
	}
	if task.Name == "" {
		task.Name = fmt.Sprintf("%s:%d", task.Kind, len(s.tasks)+1)
	}
	s.tasks = append(s.tasks, task)
	autostart := s.autostart
	s.mu.Unlock()
	if autostart {
		s.Start()
	}
	return task
}

// Running reports whether the background goroutine is active.
func (s *Scheduler) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Start starts the background goroutine. Idempotent.
func (s *Scheduler) Start() *Scheduler {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return s
	}
	s.running = true
	stop := make(chan struct{})
	s.stopCh = stop
	poll := s.poll
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.Tick()
			}
		}
	}()
	return s
}

// Shutdown stops the background goroutine. Safe when not running.
func (s *Scheduler) Shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.running = false
	if s.stopCh != nil {
		close(s.stopCh)
		s.stopCh = nil
	}
}

// Tick runs entries that are due at now in the current goroutine.
func (s *Scheduler) Tick(now ...time.Time) []SchedulerResult {
	ref := time.Now()
	if len(now) > 0 {
		ref = now[0]
	}
	var due []*ScheduledTask
	s.mu.Lock()
	for _, task := range s.tasks {
		if task.nextAt == nil || task.nextAt.After(ref) {
			continue
		}
		due = append(due, task)
		switch task.Kind {
		case "in":
			task.nextAt = nil
		case "every":
			next := ref.Add(time.Duration(task.Seconds) * time.Second)
			task.nextAt = &next
		default:
			next := nextCronTime(task.Fields, ref)
			task.nextAt = &next
		}
	}
	s.mu.Unlock()

	results := make([]SchedulerResult, 0, len(due))
	for _, task := range due {
		results = append(results, runScheduledTask(task))
	}
	return results
}

// RunOnce runs every entry once, due or not.
func (s *Scheduler) RunOnce(now ...time.Time) []SchedulerResult {
	s.mu.Lock()
	tasks := append([]*ScheduledTask(nil), s.tasks...)
	s.mu.Unlock()
	results := make([]SchedulerResult, 0, len(tasks))
	for _, task := range tasks {
		results = append(results, runScheduledTask(task))
	}
	return results
}

func runScheduledTask(task *ScheduledTask) (result SchedulerResult) {
	started := time.Now()
	result.Name = task.Name
	defer func() {
		if rec := recover(); rec != nil {
			result.Duration = time.Since(started)
			result.Error = fmt.Errorf("%v", rec)
			_, _ = fmt.Fprintf(os.Stderr, "[izen] scheduler %s failed in %dms: %v\n", task.Name, result.Duration.Milliseconds(), rec)
			stack := strings.Split(string(debug.Stack()), "\n")
			if len(stack) > 5 {
				stack = stack[:5]
			}
			_, _ = fmt.Fprintln(os.Stderr, strings.Join(stack, "\n"))
		}
	}()
	task.fn()
	result.Duration = time.Since(started)
	_, _ = fmt.Fprintf(os.Stderr, "[izen] scheduler %s ok in %dms\n", task.Name, result.Duration.Milliseconds())
	return result
}

func parseInterval(interval any) int {
	switch v := interval.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case time.Duration:
		return int(v.Seconds())
	case string:
		// Mirror Ruby's String#to_i: leading digits, otherwise 0.
		s := strings.TrimSpace(v)
		end := 0
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		if end == 0 {
			return 0
		}
		n, _ := strconv.Atoi(s[:end])
		return n
	default:
		return 60
	}
}

// NextCronTime returns the next UTC minute matching a five-field expression.
func NextCronTime(fields []string, from time.Time) time.Time {
	return nextCronTime(fields, from)
}

func nextCronTime(fields []string, from time.Time) time.Time {
	if len(fields) < 5 {
		return from.Add(60 * time.Second)
	}
	from = from.UTC()
	t := time.Date(from.Year(), from.Month(), from.Day(), from.Hour(), from.Minute(), 0, 0, time.UTC).Add(time.Minute)
	limit := t.Add(schedulerSearchLimit * time.Minute)
	for t.Before(limit) {
		if fieldMatch(fields[0], t.Minute()) &&
			fieldMatch(fields[1], t.Hour()) &&
			fieldMatch(fields[2], t.Day()) &&
			fieldMatch(fields[3], int(t.Month())) &&
			fieldMatch(fields[4], int(t.Weekday())) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return from.Add(24 * time.Hour)
}

func fieldMatch(field string, value int) bool {
	if field == "*" {
		return true
	}
	for _, part := range strings.Split(field, ",") {
		base := part
		step := 1
		if strings.Contains(part, "/") {
			pieces := strings.SplitN(part, "/", 2)
			base = pieces[0]
			if n, err := strconv.Atoi(pieces[1]); err == nil && n > 0 {
				step = n
			}
		}
		if base == "*" {
			if value%step == 0 {
				return true
			}
		} else if strings.Contains(base, "-") {
			ends := strings.SplitN(base, "-", 2)
			first, err1 := strconv.Atoi(ends[0])
			last, err2 := strconv.Atoi(ends[1])
			if err1 == nil && err2 == nil && value >= first && value <= last && (value-first)%step == 0 {
				return true
			}
		} else if n, err := strconv.Atoi(base); err == nil && n == value {
			return true
		}
	}
	return false
}
