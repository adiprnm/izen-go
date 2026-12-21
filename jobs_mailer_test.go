package izengo

import (
	"sync"
	"testing"
	"time"
)

func TestSchedulerRegistrationAndRunOnce(t *testing.T) {
	setupTestRoot(t)
	SchedulerReset()
	t.Cleanup(SchedulerReset)

	task := SchedulerEvery(10, "", func() {})
	if task.Seconds != 10 || task.Name != "every:1" || task.Kind != "every" {
		t.Fatalf("task = %#v", task)
	}
	named := SchedulerEvery(10, "cleanup", func() {})
	if named.Name != "cleanup" {
		t.Fatalf("named = %q", named.Name)
	}
	cron := SchedulerCron("0 2 * * *", "", func() {})
	if cron.Kind != "cron" || len(cron.Fields) != 5 || cron.Fields[1] != "2" {
		t.Fatalf("cron = %#v", cron)
	}
	SchedulerReset()
	SchedulerReset()

	var runs []string
	SchedulerEvery(10, "", func() { runs = append(runs, "a") })
	SchedulerEvery(10, "", func() { runs = append(runs, "b") })
	results := SchedulerRunOnce()
	if len(runs) != 2 || runs[0] != "a" || runs[1] != "b" {
		t.Fatalf("runs = %v", runs)
	}
	if results[0].Name != "every:1" || results[1].Name != "every:2" {
		t.Fatalf("results = %#v", results)
	}
}

func TestSchedulerTickDue(t *testing.T) {
	setupTestRoot(t)
	sched := NewScheduler(false, SchedulerPollSeconds*time.Second)
	runs := 0
	sched.Every(300, "", func() { runs++ })
	now := time.Now()
	sched.Tick(now)
	sched.Tick(now.Add(10 * time.Second))
	if runs != 0 {
		t.Fatalf("ran early: %d", runs)
	}
	sched.Tick(now.Add(301 * time.Second))
	if runs != 1 {
		t.Fatalf("runs = %d want 1", runs)
	}
	sched.Tick(now.Add(310 * time.Second))
	if runs != 1 {
		t.Fatalf("runs = %d still want 1", runs)
	}
	sched.Tick(now.Add(602 * time.Second))
	if runs != 2 {
		t.Fatalf("runs = %d want 2", runs)
	}
}

func TestSchedulerFailureDoesNotStopOthers(t *testing.T) {
	setupTestRoot(t)
	sched := NewScheduler(false, SchedulerPollSeconds*time.Second)
	okRan := false
	sched.Every(10, "", func() { panic("boom") })
	sched.Every(10, "", func() { okRan = true })
	results := sched.RunOnce()
	if !okRan {
		t.Fatal("second task did not run")
	}
	if results[0].Error == nil {
		t.Fatalf("first result should carry error: %#v", results[0])
	}
}

func TestSchedulerStartEnabled(t *testing.T) {
	setupTestRoot(t)
	SchedulerReset()
	t.Cleanup(SchedulerReset)
	SchedulerEvery(10, "", func() {})
	if SchedulerStart() || SchedulerStarted() {
		t.Fatal("start should be a no-op when disabled")
	}
	t.Setenv("SCHEDULER", "1")
	if SchedulerEnabled() {
		t.Fatal("test env must stay disabled")
	}
	t.Setenv("APP_ENV", "production")
	if !SchedulerEnabled() {
		t.Fatal("production + SCHEDULER=1 should be enabled")
	}
	if !SchedulerStart() || !SchedulerStarted() {
		t.Fatal("start should run when enabled")
	}
	SchedulerStop()
}

func TestSchedulerAutostartBackground(t *testing.T) {
	setupTestRoot(t)
	ran := make(chan struct{}, 1)
	sched := NewScheduler(true, 10*time.Millisecond)
	sched.In(0, "", func() { ran <- struct{}{} })
	defer sched.Shutdown()
	if !sched.Running() {
		t.Fatal("autostart should run")
	}
	select {
	case <-ran:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for background task")
	}
}

func TestNextCronTime(t *testing.T) {
	from := time.Date(2026, 1, 1, 1, 30, 0, 0, time.UTC)
	next := NextCronTime([]string{"0", "2", "*", "*", "*"}, from)
	want := time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %v, want %v", next, want)
	}
}

func TestJobsRunInlineAndAsync(t *testing.T) {
	setupTestRoot(t)
	if !JobsInline() {
		t.Fatal("JOBS_INLINE=1 should enable inline jobs")
	}
	var runs []string
	JobRun(func() { runs = append(runs, "block") })
	_ = PerformNow(JobFunc(func() error { runs = append(runs, "now"); return nil }))
	PerformLater(JobFunc(func() error { runs = append(runs, "later"); return nil }))
	if len(runs) != 3 || runs[0] != "block" || runs[2] != "later" {
		t.Fatalf("inline runs = %v", runs)
	}
	t.Setenv("JOBS_INLINE", "")
	SetJobsInline(false)
	defer SetJobsInline(false)
	done := make(chan struct{}, 1)
	JobRun(func() { done <- struct{}{} })
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("async job did not run")
	}
}

type JobFunc func() error

func (f JobFunc) Perform() error { return f() }

func TestBatcherInlineBufferMaxAndRegistry(t *testing.T) {
	var mu sync.Mutex
	var batches [][]any
	collector := func(batch []any) error {
		mu.Lock()
		batches = append(batches, append([]any(nil), batch...))
		mu.Unlock()
		return nil
	}
	inline := NewBatcher(collector, BatcherOptions{Inline: true})
	_ = inline.Push("a")
	_ = inline.Push("b")
	if len(batches) != 2 || len(batches[0]) != 1 || batches[0][0] != "a" {
		t.Fatalf("inline batches = %#v", batches)
	}
	if inline.Size() != 0 {
		t.Fatal("inline batcher buffer should be empty")
	}

	batches = nil
	writer := NewBatcher(collector)
	defer writer.Close()
	_ = writer.Push("a")
	_ = writer.Push("b")
	if len(batches) != 0 || writer.Size() != 2 {
		t.Fatalf("before flush batches=%d size=%d", len(batches), writer.Size())
	}
	_ = writer.Flush()
	if len(batches) != 1 || len(batches[0]) != 2 || batches[0][0] != "a" || batches[0][1] != "b" {
		t.Fatalf("after flush batches = %#v", batches)
	}
	if writer.Size() != 0 {
		t.Fatal("buffer should be empty after flush")
	}

	batches = nil
	early := NewBatcher(collector, BatcherOptions{MaxSize: 2})
	defer early.Close()
	_ = early.Push("a")
	if len(batches) != 0 {
		t.Fatal("should not flush before max size")
	}
	_ = early.Push("b")
	if len(batches) != 1 || len(batches[0]) != 2 {
		t.Fatalf("max size flush = %#v", batches)
	}

	batches = nil
	reg := NewBatcher(collector)
	defer reg.Close()
	_ = reg.Push("x")
	FlushAll()
	if len(batches) != 1 || batches[0][0] != "x" {
		t.Fatalf("flush all = %#v", batches)
	}

	done := make(chan struct{}, 1)
	background := NewBatcher(func(batch []any) error {
		done <- struct{}{}
		return nil
	}, BatcherOptions{Interval: 20 * time.Millisecond})
	defer background.Close()
	_ = background.Push("a")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("background flush did not run")
	}
}

func TestMailerHelpersAndDelivery(t *testing.T) {
	setupTestRoot(t)
	prevMethod := MailDeliveryMethod
	MailDeliveryMethod = "test"
	TestDeliveries = nil
	t.Cleanup(func() { MailDeliveryMethod = prevMethod; TestDeliveries = nil })

	msg := BuildEmail(EmailTemplate{Subject: "Hi {{name}}", Body: "Hello {{name}} {{missing}}"},
		"a@example.com", map[string]string{"name": "Adi"}, nil, "")
	if msg.Subject != "Hi Adi" || msg.Body != "Hello Adi {{missing}}" || msg.From != "noreply@example.com" {
		t.Fatalf("msg = %#v", msg)
	}
	subjectOverride := BuildEmail(EmailTemplate{Subject: "Hi {{name}}", Body: "B"},
		"a@example.com", map[string]string{"name": "Adi"}, map[string]string{"name": "Admin"}, "x@y.z")
	if subjectOverride.Subject != "Hi Admin" {
		t.Fatalf("subject override = %q", subjectOverride.Subject)
	}
	if err := DeliverNow(msg); err != nil {
		t.Fatal(err)
	}
	if len(TestDeliveries) != 1 || TestDeliveries[0].To != "a@example.com" {
		t.Fatalf("deliveries = %#v", TestDeliveries)
	}
	_ = DeliverLater(msg)
	if len(TestDeliveries) != 2 {
		t.Fatalf("deliver later count = %d", len(TestDeliveries))
	}
	if MailerDefaultFrom() != "noreply@example.com" || MailerSMTPAddress("") != "localhost" || MailerSMTPPort(nil) != 587 {
		t.Fatal("mailer defaults mismatch")
	}
	cipher, err := Encrypt("secret-key")
	if err != nil {
		t.Fatal(err)
	}
	if MailerDecrypted(cipher) != "secret-key" || MailerDecrypted("plain") != "plain" {
		t.Fatal("MailerDecrypted mismatch")
	}
	if got := EscapeHTML(`<a href="x">&</a>`); got != "&lt;a href=&quot;x&quot;&gt;&amp;&lt;/a&gt;" {
		t.Fatalf("escape = %q", got)
	}
}
