package izengo

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// SSEWriter streams Server-Sent Events through an HTTP response.
// NewSSEWriter flushes the response headers immediately and every write is
// followed by a flush.
type SSEWriter struct {
	writer     http.ResponseWriter
	controller *http.ResponseController
}

// NewSSEWriter prepares the SSE headers and flushes them to the client.
func NewSSEWriter(w http.ResponseWriter) (*SSEWriter, error) {
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	w.WriteHeader(http.StatusOK)
	if err := controller.Flush(); err != nil {
		return nil, fmt.Errorf("sse: %w", err)
	}
	return &SSEWriter{writer: w, controller: controller}, nil
}

// WriteEvent writes one JSON payload as an SSE event. An empty event name
// sends an unnamed message handled by EventSource.onmessage.
func (s *SSEWriter) WriteEvent(event string, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if event != "" {
		if _, err := fmt.Fprintf(s.writer, "event: %s\n", event); err != nil {
			return err
		}
	}
	for _, line := range strings.Split(string(encoded), "\n") {
		if _, err := fmt.Fprintf(s.writer, "data: %s\n", line); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(s.writer, "\n"); err != nil {
		return err
	}
	return s.Flush()
}

// WriteData writes plain text data lines and flushes them.
func (s *SSEWriter) WriteData(data string) error {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	for _, line := range strings.Split(data, "\n") {
		if _, err := fmt.Fprintf(s.writer, "data: %s\n", line); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(s.writer, "\n"); err != nil {
		return err
	}
	return s.Flush()
}

// WriteComment writes an SSE comment line (usually a keep-alive heartbeat).
func (s *SSEWriter) WriteComment(comment string) error {
	comment = strings.ReplaceAll(comment, "\r\n", "\n")
	for _, line := range strings.Split(comment, "\n") {
		if _, err := fmt.Fprintf(s.writer, ": %s\n", line); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(s.writer, "\n"); err != nil {
		return err
	}
	return s.Flush()
}

// Flush flushes any pending bytes through the underlying controller.
func (s *SSEWriter) Flush() error {
	return s.controller.Flush()
}
