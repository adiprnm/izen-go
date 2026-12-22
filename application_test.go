package izengo

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildAppTestApp(t *testing.T) (*Application, *bytes.Buffer) {
	t.Helper()
	root := setupTestRoot(t)
	app := New(Config{Name: "App", Root: root})
	var logBuf bytes.Buffer
	app.SetLogger(log.New(&logBuf, "", 0))
	app.Handle("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello"))
	})
	app.Handle("GET /session", func(w http.ResponseWriter, r *http.Request) {
		SessionData(r)["seen"] = true
		_, _ = w.Write([]byte("signed in"))
	})
	app.Handle("GET /rotate", func(w http.ResponseWriter, r *http.Request) {
		data := SessionData(r)
		data["keep"] = "yes"
		data["drop"] = "no"
		app.RotateSession(r, "keep")
		drop := "nil"
		if v, ok := SessionData(r)["drop"]; ok && v != nil {
			drop = v.(string)
		}
		_, _ = w.Write([]byte(SessionData(r)["keep"].(string) + "/" + drop))
	})
	app.Handle("GET /cache", func(w http.ResponseWriter, r *http.Request) {
		first := RequestCacheFetch(r.Context(), "k", func() any { return "v1" })
		second := RequestCacheFetch(r.Context(), "k", func() any { return "v2" })
		_, _ = w.Write([]byte(first.(string) + "-" + second.(string)))
	})
	app.Handle("GET /boom", func(w http.ResponseWriter, r *http.Request) {
		panic("kaboom")
	})
	app.Handle("PUT /widgets", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("put")) })
	app.Handle("PATCH /widgets", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("patch")) })
	app.Handle("DELETE /widgets", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("delete")) })
	app.Handle("GET /setflash", func(w http.ResponseWriter, r *http.Request) {
		FlashSet(r, "notice", "saved")
		_, _ = w.Write([]byte("ok"))
	})
	app.Handle("GET /getflash", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(FlashGet(r)["notice"].(string)))
	})
	return app, &logBuf
}

func doRequest(app *Application, method, target string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

func TestApplicationRootAndHealthAndUp(t *testing.T) {
	app, _ := buildAppTestApp(t)
	rec := doRequest(app, http.MethodGet, "/", nil, nil)
	if rec.Code != 200 || rec.Body.String() != "hello" {
		t.Fatalf("root = %d %q", rec.Code, rec.Body.String())
	}
	rec = doRequest(app, http.MethodGet, "/up", nil, nil)
	if rec.Code != 200 || rec.Body.String() != "ok\n" {
		t.Fatalf("up = %d %q", rec.Code, rec.Body.String())
	}
	if _, err := DB().Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT)"); err != nil {
		t.Fatal(err)
	}
	app.Handle("GET /health", app.HealthHandler)
	rec = doRequest(app, http.MethodGet, "/health", nil, nil)
	if rec.Code != 200 {
		t.Fatalf("health status = %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["database"] != "ok" {
		t.Fatalf("unexpected health body: %v", body)
	}
}

func TestApplicationSessionFlashAndRotate(t *testing.T) {
	app, _ := buildAppTestApp(t)
	rec := doRequest(app, http.MethodGet, "/session", nil, nil)
	cookies := rec.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "app_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected app_session cookie, got %v", cookies)
	}
	rec = doRequest(app, http.MethodGet, "/rotate", nil, map[string]string{"Cookie": sessionCookie.Name + "=" + sessionCookie.Value})
	if rec.Body.String() != "yes/nil" {
		t.Fatalf("rotate = %q", rec.Body.String())
	}

	rec = doRequest(app, http.MethodGet, "/setflash", nil, nil)
	var flashCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "app_session" {
			flashCookie = c
		}
	}
	if flashCookie == nil {
		t.Fatal("expected flash session cookie")
	}
	rec = doRequest(app, http.MethodGet, "/getflash", nil, map[string]string{"Cookie": flashCookie.Name + "=" + flashCookie.Value})
	if rec.Body.String() != "saved" {
		t.Fatalf("flash = %q", rec.Body.String())
	}
}

func TestApplicationVerbsAndMethodOverride(t *testing.T) {
	app, _ := buildAppTestApp(t)
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := doRequest(app, method, "/widgets", nil, nil)
		if rec.Body.String() != strings.ToLower(method) {
			t.Fatalf("%s -> %d %q", method, rec.Code, rec.Body.String())
		}
	}
	for _, override := range []string{"put", "delete"} {
		form := url.Values{"_method": {override}}
		rec := doRequest(app, http.MethodPost, "/widgets", strings.NewReader(form.Encode()),
			map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if rec.Body.String() != override {
			t.Fatalf("override %s -> %d %q", override, rec.Code, rec.Body.String())
		}
	}
}

func TestApplicationSecurityHeadersAndErrors(t *testing.T) {
	root := setupTestRoot(t)
	app := New(Config{Name: "App", Root: root})
	app.SetLogger(log.New(io.Discard, "", 0))
	app.Handle("GET /boom", func(w http.ResponseWriter, r *http.Request) { panic("kaboom") })

	rec := doRequest(app, http.MethodGet, "/nope", nil, nil)
	if rec.Code != 404 || rec.Body.String() != "" {
		t.Fatalf("404 = %d %q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("X-Frame-Options") != "DENY" ||
		rec.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}

	errorDir := filepath.Join(root, "app", "errors")
	if err := os.MkdirAll(errorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(errorDir, "not_found.html"), []byte("not found here"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doRequest(app, http.MethodGet, "/nope", nil, nil)
	if rec.Code != 404 || rec.Body.String() != "not found here" {
		t.Fatalf("custom 404 = %d %q", rec.Code, rec.Body.String())
	}
	rec = doRequest(app, http.MethodGet, "/boom", nil, nil)
	if rec.Code != 500 {
		t.Fatalf("boom = %d", rec.Code)
	}
}

func TestApplicationCacheAndAccessLog(t *testing.T) {
	app, logBuf := buildAppTestApp(t)
	rec := doRequest(app, http.MethodGet, "/cache", nil, nil)
	if rec.Body.String() != "v1-v1" {
		t.Fatalf("cache = %q", rec.Body.String())
	}
	// Outside a request the cache always computes.
	a := RequestCacheFetch(t.Context(), "k", func() any { return 1 })
	b := RequestCacheFetch(t.Context(), "k", func() any { return 2 })
	if a != 1 || b != 2 {
		t.Fatalf("outside cache = %v %v", a, b)
	}

	if logBuf.Len() != 0 {
		t.Fatalf("access log should be off by default: %q", logBuf.String())
	}
	t.Setenv("IZEN_ACCESS_LOG", "1")
	doRequest(app, http.MethodGet, "/", nil, nil)
	if !strings.Contains(logBuf.String(), "[izen] GET / 200") {
		t.Fatalf("expected access log, got %q", logBuf.String())
	}
	logBuf.Reset()
	doRequest(app, http.MethodGet, "/assets/application.css", nil, nil)
	if logBuf.Len() != 0 {
		t.Fatalf("static paths should be quiet: %q", logBuf.String())
	}
}

func TestApplicationCachesParsedTemplates(t *testing.T) {
	root := setupTestRoot(t)
	appDir := filepath.Join(root, "app", "products")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app", "layout.html"), []byte("<main>{{template \"content\" .}}</main>"), 0o644); err != nil {
		t.Fatal(err)
	}
	viewPath := filepath.Join(appDir, "index.html")
	if err := os.WriteFile(viewPath, []byte("<h1>{{.title}}</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := New(Config{Name: "App", Root: root})
	out1, err := app.renderView("products/index", map[string]any{"title": "One"})
	if err != nil || out1 != "<main><h1>One</h1></main>" {
		t.Fatalf("first render = %q, %v", out1, err)
	}
	out2, err := app.renderView("products/index", map[string]any{"title": "Two"})
	if err != nil || out2 != "<main><h1>Two</h1></main>" {
		t.Fatalf("second render = %q, %v", out2, err)
	}
	app.templateMu.RLock()
	cached := len(app.templates)
	app.templateMu.RUnlock()
	if cached != 1 {
		t.Fatalf("cached templates = %d, want 1", cached)
	}
	if err := os.WriteFile(viewPath, []byte("<h1>{{.title}}!</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	touched := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(viewPath, touched, touched); err != nil {
		t.Fatal(err)
	}
	out3, err := app.renderView("products/index", map[string]any{"title": "Three"})
	if err != nil || out3 != "<main><h1>Three!</h1></main>" {
		t.Fatalf("render after edit = %q, %v", out3, err)
	}
	app.templateMu.RLock()
	cached = len(app.templates)
	app.templateMu.RUnlock()
	if cached != 2 {
		t.Fatalf("cached templates after edit = %d, want 2", cached)
	}
}

func TestApplicationStorageStaticAndRender(t *testing.T) {
	root := setupTestRoot(t)
	uploads := filepath.Join(root, "storage", "uploads")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads, "hello.txt"), []byte("file!"), 0o644); err != nil {
		t.Fatal(err)
	}
	appDir := filepath.Join(root, "app", "products")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app", "layout.html"), []byte("<main>{{template \"content\" .}}</main>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app", "products", "index.html"), []byte("<h1>{{.title}}</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := New(Config{Name: "App", Root: root})
	app.SetLogger(log.New(io.Discard, "", 0))
	rec := doRequest(app, http.MethodGet, "/uploads/hello.txt", nil, nil)
	if rec.Code != 200 || rec.Body.String() != "file!" {
		t.Fatalf("static = %d %q", rec.Code, rec.Body.String())
	}
	app.Handle("GET /products", func(w http.ResponseWriter, r *http.Request) {
		if err := app.Render(w, r, "products/index", map[string]any{"title": "Products"}); err != nil {
			http.Error(w, err.Error(), 500)
		}
	})
	rec = doRequest(app, http.MethodGet, "/products", nil, nil)
	if rec.Code != 200 || rec.Body.String() != "<main><h1>Products</h1></main>" {
		t.Fatalf("render = %d %q", rec.Code, rec.Body.String())
	}
}
