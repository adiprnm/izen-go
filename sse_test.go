package izengo

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type streamingRecorder struct {
	header       http.Header
	status       int
	headerWrites int
	body         bytes.Buffer
	flushSizes   []int
}

func newStreamingRecorder() *streamingRecorder {
	return &streamingRecorder{header: make(http.Header)}
}

func (r *streamingRecorder) Header() http.Header { return r.header }

func (r *streamingRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
		r.headerWrites++
	}
}

func (r *streamingRecorder) Write(payload []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(payload)
}

func (r *streamingRecorder) Flush() {
	r.flushSizes = append(r.flushSizes, r.body.Len())
}

func TestApplicationFlushesStreamedResponses(t *testing.T) {
	root := setupTestRoot(t)
	app := New(Config{Name: "App", Root: root})
	app.Handle("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		SessionData(r)["stream"] = "yes"
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "flusher missing", http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprint(w, "data: one\n\n")
		flusher.Flush()
		_, _ = fmt.Fprint(w, "data: two\n\n")
		flusher.Flush()
	})

	recorder := newStreamingRecorder()
	app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/stream", nil))

	if recorder.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.status)
	}
	if recorder.headerWrites != 1 {
		t.Fatalf("header writes = %d, want 1", recorder.headerWrites)
	}
	if got := recorder.body.String(); got != "data: one\n\ndata: two\n\n" {
		t.Fatalf("body = %q", got)
	}
	if len(recorder.flushSizes) != 2 {
		t.Fatalf("flushes = %v, want 2 flushes", recorder.flushSizes)
	}
	if recorder.flushSizes[0] != len("data: one\n\n") || recorder.flushSizes[1] != len("data: one\n\ndata: two\n\n") {
		t.Fatalf("flush sizes = %v", recorder.flushSizes)
	}
	if got := recorder.header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := recorder.header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("security header missing: %q", got)
	}
	if got := recorder.header.Get("Set-Cookie"); !strings.Contains(got, "app_session=") {
		t.Fatalf("session cookie missing before flush: %q", got)
	}
}

func TestSSEWriterStreamsEvents(t *testing.T) {
	root := setupTestRoot(t)
	app := New(Config{Name: "App", Root: root})
	app.Handle("GET /events", func(w http.ResponseWriter, r *http.Request) {
		sse, err := NewSSEWriter(w)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = sse.WriteEvent("progress", map[string]any{"progress": 50})
		_ = sse.WriteComment("ping")
		_ = sse.WriteData("plain line")
	})

	recorder := newStreamingRecorder()
	app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/events", nil))

	if recorder.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.status)
	}
	if got := recorder.header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := recorder.header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if len(recorder.flushSizes) < 4 {
		t.Fatalf("flushes = %v, want headers + 3 writes", recorder.flushSizes)
	}
	if recorder.flushSizes[0] != 0 {
		t.Fatalf("first flush = %d, want 0 (headers only)", recorder.flushSizes[0])
	}
	wantBody := "event: progress\ndata: {\"progress\":50}\n\n: ping\n\ndata: plain line\n\n"
	if got := recorder.body.String(); got != wantBody {
		t.Fatalf("body = %q, want %q", got, wantBody)
	}
}

type nonFlushingWriter struct {
	header http.Header
}

func (w *nonFlushingWriter) Header() http.Header               { return w.header }
func (w *nonFlushingWriter) Write(payload []byte) (int, error) { return len(payload), nil }
func (w *nonFlushingWriter) WriteHeader(code int)              {}

func TestNewSSEWriterRequiresFlusher(t *testing.T) {
	writer := &nonFlushingWriter{header: make(http.Header)}
	if _, err := NewSSEWriter(writer); err == nil {
		t.Fatal("expected an error for a writer without flush support")
	}
}
