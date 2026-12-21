package izengo

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPClientAllMethods(t *testing.T) {
	var seen struct {
		method, path, query, contentType, accept, auth, body string
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		seen = struct{ method, path, query, contentType, accept, auth, body string }{
			method: r.Method, path: r.URL.Path, query: r.URL.RawQuery,
			contentType: r.Header.Get("Content-Type"), accept: r.Header.Get("Accept"),
			auth: r.Header.Get("Authorization"), body: string(raw),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := NewHTTP(5, 5, map[string]string{"Authorization": "Bearer token"})
	resp, err := client.Post(server.URL+"/api", HTTPRequestOptions{
		Params: map[string][]string{"q": {"x"}},
		JSON:   map[string]any{"a": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if seen.method != "POST" || seen.path != "/api" || seen.query != "q=x" ||
		seen.contentType != "application/json" || seen.accept != "application/json" ||
		seen.auth != "Bearer token" || seen.body != `{"a":1}` {
		t.Fatalf("seen = %#v", seen)
	}

	for _, verb := range []string{"get", "head", "put", "patch", "delete", "options", "trace"} {
		var err error
		if verb == "put" || verb == "patch" {
			_, err = client.Request(verb, server.URL+"/raw", HTTPRequestOptions{Body: "raw-body"})
		} else {
			_, err = client.Request(verb, server.URL+"/raw", HTTPRequestOptions{})
		}
		if err != nil {
			t.Fatalf("%s failed: %v", verb, err)
		}
	}
	if _, err := client.Request("brew", server.URL, HTTPRequestOptions{}); err == nil {
		t.Fatal("unsupported method should error")
	}
	if resp, err := HTTPGet(server.URL, HTTPRequestOptions{}); err != nil || resp.StatusCode != 200 {
		t.Fatalf("HTTPGet = %v %v", resp, err)
	} else {
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		var parsed map[string]any
		if json.Unmarshal(raw, &parsed) != nil || parsed["ok"] != true {
			t.Fatalf("body = %q", raw)
		}
	}
	_ = strings.TrimSpace
	_ = time.Second
}
