package izengo

import (
	"fmt"
	"os"
	"sync"
	"time"
)

const (
	BatcherDefaultInterval = 2 * time.Second
	BatcherDefaultMaxSize  = 500
)

// BatcherOptions configures a Batcher.
type BatcherOptions struct {
	Interval time.Duration
	MaxSize  int
	Inline   bool
}

var (
	batcherRegistryMu sync.Mutex
	batcherRegistry   []*Batcher
)

// FlushAll persists every registered batcher's pending items.
func FlushAll() {
	batcherRegistryMu.Lock()
	batchers := append([]*Batcher(nil), batcherRegistry...)
	batcherRegistryMu.Unlock()
	for _, b := range batchers {
		_ = b.Flush()
	}
}

// Batcher is a write-behind buffer: items collect in memory and persist in
// batches from a background worker.
type Batcher struct {
	Interval time.Duration
	MaxSize  int
	Inline   bool
	Perform  func(batch []any) error

	mu      sync.Mutex
	buffer  []any
	started bool
	stopCh  chan struct{}
}

// NewBatcher builds and registers a Batcher.
func NewBatcher(perform func(batch []any) error, opts ...BatcherOptions) *Batcher {
	options := BatcherOptions{Interval: BatcherDefaultInterval, MaxSize: BatcherDefaultMaxSize}
	if len(opts) > 0 {
		options = opts[0]
		if options.Interval <= 0 {
			options.Interval = BatcherDefaultInterval
		}
		if options.MaxSize <= 0 {
			options.MaxSize = BatcherDefaultMaxSize
		}
	}
	b := &Batcher{
		Interval: options.Interval,
		MaxSize:  options.MaxSize,
		Inline:   options.Inline,
		Perform:  perform,
		stopCh:   make(chan struct{}),
	}
	batcherRegistryMu.Lock()
	batcherRegistry = append(batcherRegistry, b)
	batcherRegistryMu.Unlock()
	return b
}

func (b *Batcher) inline() bool {
	return b.Inline || os.Getenv("BATCHERS_INLINE") == "1"
}

// Push adds an item and returns immediately (or performs it inline).
func (b *Batcher) Push(item any) error {
	if b.Perform == nil {
		return fmt.Errorf("batcher perform is not configured")
	}
	if b.inline() {
		return b.Perform([]any{item})
	}
	b.mu.Lock()
	b.buffer = append(b.buffer, item)
	size := len(b.buffer)
	b.ensureWorkerLocked()
	maxSize := b.MaxSize
	b.mu.Unlock()
	if size >= maxSize {
		return b.Flush()
	}
	return nil
}

// Flush persists everything buffered right now.
func (b *Batcher) Flush() error {
	b.mu.Lock()
	rows := b.buffer
	b.buffer = nil
	b.mu.Unlock()
	if len(rows) == 0 || b.Perform == nil {
		return nil
	}
	err := b.Perform(rows)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "[izen] batcher flush failed: %v\n", err)
	}
	return err
}

// Size returns the number of pending items.
func (b *Batcher) Size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.buffer)
}

// Close stops the background worker.
func (b *Batcher) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.started {
		close(b.stopCh)
		b.started = false
	}
}

func (b *Batcher) ensureWorkerLocked() {
	if b.started {
		return
	}
	b.started = true
	stop := b.stopCh
	interval := b.Interval
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				_ = b.Flush()
			}
		}
	}()
}
