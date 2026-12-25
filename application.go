package izengo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

var quietPaths = []string{"/assets/", "/vendor/", "/uploads/", "/favicon"}

var snakeCaseRe = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// Application is the base HTTP application for a host app. It wires security
// headers, signed-cookie sessions, flash, method override, per-request cache,
// friendly error pages, optional access logging, static storage serving and
// helper methods such as Health and RateLimit.
type Application struct {
	Config   Config
	Mux      *http.ServeMux
	logger   *log.Logger
	custom   *log.Logger
	Views    string
	NotFound func(http.ResponseWriter, *http.Request)
	Error    func(http.ResponseWriter, *http.Request, any)

	templateMu sync.RWMutex
	templates  map[templateKey]*template.Template
}

// templateKey identifies one parsed layout/view pair. File metadata is part of
// the key so edits to templates are picked up without a restart.
type templateKey struct {
	viewPath    string
	layoutPath  string
	viewModTime int64
	viewSize    int64
	layoutMod   int64
	layoutSize  int64
}

// New builds an Application rooted at cfg (or the working directory when empty).
func New(cfg Config) *Application {
	if cfg.Root == "" {
		cfg.Root = Root()
	}
	app := &Application{Config: cfg, Mux: http.NewServeMux()}
	app.Mux.HandleFunc("GET /up", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	return app
}

// SessionKey derives the signed-cookie name from Config.Name (App -> app_session).
func (a *Application) SessionKey() string {
	base := snakeCaseRe.ReplaceAllString(a.Config.Name, "${1}_${2}")
	base = strings.ToLower(base)
	if base == "" {
		base = "izen"
	}
	return base + "_session"
}

// ViewsDir returns the directory holding views (app/ under the app root).
func (a *Application) ViewsDir() string {
	if a.Views != "" {
		return a.Views
	}
	return filepath.Join(a.Config.Root, "app")
}

// Handle registers a handler on the application mux.
func (a *Application) Handle(pattern string, handler http.HandlerFunc) {
	a.Mux.HandleFunc(pattern, handler)
}

// Get registers a GET route for path.
func (a *Application) Get(path string, handler http.HandlerFunc) {
	a.Mux.HandleFunc("GET "+path, handler)
}

// Post registers a POST route for path.
func (a *Application) Post(path string, handler http.HandlerFunc) {
	a.Mux.HandleFunc("POST "+path, handler)
}

// Put registers a PUT route for path.
func (a *Application) Put(path string, handler http.HandlerFunc) {
	a.Mux.HandleFunc("PUT "+path, handler)
}

// Patch registers a PATCH route for path.
func (a *Application) Patch(path string, handler http.HandlerFunc) {
	a.Mux.HandleFunc("PATCH "+path, handler)
}

// Delete registers a DELETE route for path.
func (a *Application) Delete(path string, handler http.HandlerFunc) {
	a.Mux.HandleFunc("DELETE "+path, handler)
}

// Logger returns the application logger (or a custom one when set).
func (a *Application) Logger() *log.Logger {
	if a.custom != nil {
		return a.custom
	}
	if a.logger == nil {
		a.logger = log.New(os.Stdout, "", 0)
	}
	return a.logger
}

// SetLogger overrides the application logger.
func (a *Application) SetLogger(l *log.Logger) { a.custom = l }

func (a *Application) info(format string, args ...any) {
	if a.custom == nil && Env("APP_ENV", "development") == "test" {
		return
	}
	a.Logger().Printf(format, args...)
}

// ServeHTTP implements http.Handler.
func (a *Application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	bw := newBufferedResponseWriter(w)
	origMethod, origPath := r.Method, r.URL.Path
	bw.onFirstFlush = func() {
		a.finalizeSession(bw, r)
		bw.sessionFinalized = true
	}

	defer func() {
		if rec := recover(); rec != nil {
			a.logPanic(r, rec)
			if !bw.committed {
				bw.reset(http.StatusInternalServerError)
				if a.Error != nil {
					a.Error(bw, r, rec)
				}
				if page := a.renderErrorPage(r); page != "" {
					bw.Header().Set("Content-Type", "text/html; charset=utf-8")
					_, _ = bw.Write([]byte(page))
				}
				bw.status = http.StatusInternalServerError
				bw.wroteHeader = true
			}
		}
		status := bw.status
		if status == 0 {
			status = http.StatusOK
			bw.status = status
		}
		if !bw.sessionFinalized {
			a.finalizeSession(bw, r)
			bw.sessionFinalized = true
		}
		a.logAccess(r, origMethod, origPath, status, started)
		if bw.committed {
			if origMethod != http.MethodHead && bw.buf.Len() > 0 {
				_, _ = w.Write(bw.buf.Bytes())
			}
			return
		}
		for name, values := range bw.header {
			for _, v := range values {
				w.Header().Add(name, v)
			}
		}
		w.WriteHeader(status)
		if origMethod != http.MethodHead {
			_, _ = w.Write(bw.buf.Bytes())
		}
	}()

	// Security headers are stamped on every response, including error pages.
	bw.Header().Set("X-Content-Type-Options", "nosniff")
	bw.Header().Set("X-Frame-Options", "DENY")
	bw.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

	// Form method override: POST + _method (or X-HTTP-Method-Override).
	if r.Method == http.MethodPost {
		override := strings.ToUpper(strings.TrimSpace(r.Header.Get("X-HTTP-Method-Override")))
		if override == "" {
			_ = r.ParseForm()
			override = strings.ToUpper(strings.TrimSpace(r.PostFormValue("_method")))
		}
		if override == http.MethodPut || override == http.MethodPatch || override == http.MethodDelete {
			r.Method = override
		}
	}

	// Request-scoped cache and signed-cookie session/flash state.
	ctx := RequestCacheBegin(r.Context())
	state := a.loadSessionState(r)
	ctx = context.WithValue(ctx, sessionCtxKey{}, state)
	r = r.WithContext(ctx)

	if served := a.serveStorage(bw, r); served {
		return
	}

	a.Mux.ServeHTTP(bw, r)
	if bw.status == http.StatusNotFound && bw.buf.String() == "404 page not found\n" {
		bw.reset(http.StatusNotFound)
		bw.Header().Set("X-Content-Type-Options", "nosniff")
		if a.NotFound != nil {
			a.NotFound(bw, r)
			return
		}
		page := a.renderNotFoundPage(r)
		if page != "" {
			bw.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = bw.Write([]byte(page))
		} else {
			bw.Header().Del("Content-Type")
			bw.Header().Del("Content-Length")
		}
	}
}

func (a *Application) serveStorage(w *bufferedResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	prefix := StoragePublicURL()
	if prefix == "" || !strings.HasPrefix(prefix, "/") {
		return false
	}
	dir := StoragePublicDir()
	if dir == "" {
		return false
	}
	if !strings.HasPrefix(r.URL.Path, prefix+"/") {
		return false
	}
	rel := strings.TrimLeft(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if rel == "" || strings.Contains(rel, "..") {
		return false
	}
	full := filepath.Join(dir, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return false
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return false
	}
	ct := mime.TypeByExtension(filepath.Ext(full))
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(raw)
	return true
}

func (a *Application) logAccess(r *http.Request, method, path string, status int, started time.Time) {
	if os.Getenv("IZEN_ACCESS_LOG") != "1" {
		return
	}
	for _, prefix := range quietPaths {
		if strings.HasPrefix(path, prefix) {
			return
		}
	}
	duration := float64(time.Since(started).Microseconds()) / 1000.0
	a.info("[izen] %s %s %d %.1fms", method, path, status, duration)
}

func (a *Application) logPanic(r *http.Request, rec any) {
	stack := strings.Split(string(debug.Stack()), "\n")
	if len(stack) > 15 {
		stack = stack[:15]
	}
	a.Logger().Printf("[error] %s %s -> %T: %v\n%s", r.Method, r.URL.Path, rec, rec, strings.Join(stack, "\n"))
}

func (a *Application) viewFileInfo(name string) (string, os.FileInfo, bool) {
	base := a.ViewsDir()
	for _, ext := range []string{".html", ".tmpl"} {
		p := filepath.Join(base, filepath.FromSlash(name)+ext)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, info, true
		}
	}
	return "", nil, false
}

func (a *Application) viewFile(name string) string {
	path, _, ok := a.viewFileInfo(name)
	if !ok {
		return ""
	}
	return path
}

// ViewExists reports whether a template exists under the views directory.
func (a *Application) ViewExists(name string) bool {
	return a.viewFile(name) != ""
}

// Render renders a view inside the layout (app/layout.html by default). Pass
// layout "-" or "" to render without a layout.
func (a *Application) Render(w http.ResponseWriter, r *http.Request, view string, locals map[string]any, layout ...string) error {
	body, err := a.renderView(view, locals, layout...)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = w.Write([]byte(body))
	return err
}

// RenderString renders a view and returns the HTML string.
func (a *Application) RenderString(r *http.Request, view string, locals map[string]any, layout ...string) (string, error) {
	return a.renderView(view, locals, layout...)
}

func (a *Application) cachedTemplate(key templateKey, build func() (*template.Template, error)) (*template.Template, error) {
	a.templateMu.RLock()
	tmpl := a.templates[key]
	a.templateMu.RUnlock()
	if tmpl != nil {
		return tmpl, nil
	}
	tmpl, err := build()
	if err != nil {
		return nil, err
	}
	a.templateMu.Lock()
	if existing := a.templates[key]; existing != nil {
		tmpl = existing
	} else {
		if a.templates == nil {
			a.templates = make(map[templateKey]*template.Template)
		}
		a.templates[key] = tmpl
	}
	a.templateMu.Unlock()
	return tmpl, nil
}

func (a *Application) renderView(view string, locals map[string]any, layout ...string) (string, error) {
	viewPath, viewInfo, ok := a.viewFileInfo(view)
	if !ok {
		return "", fmt.Errorf("view not found: %s", view)
	}
	if locals == nil {
		locals = map[string]any{}
	}

	layoutName := "layout"
	useLayout := true
	if len(layout) > 0 {
		layoutName = layout[0]
		if layoutName == "" || layoutName == "-" {
			useLayout = false
		}
	}

	key := templateKey{
		viewPath:    viewPath,
		viewModTime: viewInfo.ModTime().UnixNano(),
		viewSize:    viewInfo.Size(),
	}
	var layoutPath string
	if useLayout {
		var layoutInfo os.FileInfo
		layoutPath, layoutInfo, ok = a.viewFileInfo(layoutName)
		if !ok {
			return "", fmt.Errorf("layout not found: %s", layoutName)
		}
		key.layoutPath = layoutPath
		key.layoutMod = layoutInfo.ModTime().UnixNano()
		key.layoutSize = layoutInfo.Size()
	}

	tmpl, err := a.cachedTemplate(key, func() (*template.Template, error) {
		viewSrc, err := os.ReadFile(viewPath)
		if err != nil {
			return nil, err
		}
		if !useLayout {
			return template.New("view").Parse(string(viewSrc))
		}
		layoutSrc, err := os.ReadFile(layoutPath)
		if err != nil {
			return nil, err
		}
		parsed, err := template.New("layout").Parse(string(layoutSrc))
		if err != nil {
			return nil, err
		}
		if _, err := parsed.New("content").Parse(string(viewSrc)); err != nil {
			return nil, err
		}
		return parsed, nil
	})
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, locals); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (a *Application) renderNotFoundPage(r *http.Request) string {
	if !a.ViewExists("errors/not_found") {
		return ""
	}
	page, err := a.renderView("errors/not_found", nil, "-")
	if err != nil {
		return ""
	}
	return page
}

func (a *Application) renderErrorPage(r *http.Request) string {
	if !a.ViewExists("errors/error") {
		return ""
	}
	page, err := a.renderView("errors/error", nil, "-")
	if err != nil {
		return ""
	}
	return page
}

// HealthHandler writes the JSON health probe (200 when healthy, 503 otherwise).
func (a *Application) HealthHandler(w http.ResponseWriter, _ *http.Request) {
	result := Health()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	status := http.StatusOK
	if result["status"] != "ok" {
		status = http.StatusServiceUnavailable
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}

// ClientIP returns the real client IP behind proxies.
func (a *Application) ClientIP(r *http.Request) string {
	return ClientIP(r)
}

// RateLimitOptions configures Application.RateLimit.
type RateLimitOptions struct {
	Limit  int
	Window time.Duration
	// By scopes the key: nil means the client IP (default), false means no
	// scope, and a string/other value uses its string form.
	By      any
	Message string
}

// RateLimit enforces a database-backed fixed-window limit. It returns true
// when allowed; when denied it writes 429 + Retry-After and returns false.
func (a *Application) RateLimit(w http.ResponseWriter, r *http.Request, key string, opts RateLimitOptions) bool {
	if opts.Limit <= 0 {
		opts.Limit = 60
	}
	if opts.Window <= 0 {
		opts.Window = 60 * time.Second
	}
	if opts.Message == "" {
		opts.Message = "Too Many Requests"
	}
	var scope string
	switch by := opts.By.(type) {
	case nil:
		scope = a.ClientIP(r)
	case bool:
		if by {
			scope = a.ClientIP(r)
		}
	default:
		scope = fmt.Sprint(by)
	}
	full := key
	if scope != "" {
		full = key + ":" + scope
	}
	allowed, err := RateLimitAllow(full, opts.Limit, opts.Window)
	if err != nil {
		a.Logger().Printf("[error] rate limit -> %v", err)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Internal Server Error"))
		return false
	}
	if allowed {
		return true
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Retry-After", fmt.Sprintf("%d", int(opts.Window.Seconds())))
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte(opts.Message))
	return false
}

// RotateSession clears the current session and starts a fresh one, keeping
// only the listed keys.
func (a *Application) RotateSession(r *http.Request, preserve ...string) map[string]any {
	state, _ := r.Context().Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return map[string]any{}
	}
	kept := map[string]any{}
	for _, key := range preserve {
		if v, ok := state.data[key]; ok {
			kept[key] = v
		}
	}
	state.data = kept
	return state.data
}

type sessionCtxKey struct{}

type sessionState struct {
	data map[string]any
	now  map[string]any
}

func (a *Application) loadSessionState(r *http.Request) *sessionState {
	data := map[string]any{}
	if cookie, err := r.Cookie(a.SessionKey()); err == nil && cookie.Value != "" {
		data = SessionDecode(cookie.Value)
	}
	now := map[string]any{}
	if flash, ok := data["_flash"].(map[string]any); ok {
		for k, v := range flash {
			now[k] = v
		}
		delete(data, "_flash")
	}
	return &sessionState{data: data, now: now}
}

func (a *Application) finalizeSession(bw *bufferedResponseWriter, r *http.Request) {
	state, _ := r.Context().Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return
	}
	_, hadCookie := r.Cookie(a.SessionKey())
	if len(state.data) > 0 {
		encoded, err := SessionEncode(state.data)
		if err != nil {
			return
		}
		cookie := &http.Cookie{
			Name:     a.SessionKey(),
			Value:    encoded,
			Path:     "/",
			MaxAge:   30 * 24 * 60 * 60,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   r.TLS != nil,
		}
		bw.Header().Add("Set-Cookie", cookie.String())
	} else if hadCookie == nil {
		cookie := &http.Cookie{
			Name:     a.SessionKey(),
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   r.TLS != nil,
		}
		bw.Header().Add("Set-Cookie", cookie.String())
	}
}

// SessionData returns the current request's session map.
func SessionData(r *http.Request) map[string]any {
	state, _ := r.Context().Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return map[string]any{}
	}
	return state.data
}

// FlashSet stores a flash message for the next request.
func FlashSet(r *http.Request, key string, message any) {
	state, _ := r.Context().Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return
	}
	flash, ok := state.data["_flash"].(map[string]any)
	if !ok {
		flash = map[string]any{}
		state.data["_flash"] = flash
	}
	flash[key] = message
}

// FlashNow stores a flash message available only in the current request.
func FlashNow(r *http.Request, key string, message any) {
	state, _ := r.Context().Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return
	}
	state.now[key] = message
}

// FlashGet returns flash messages available in the current request.
func FlashGet(r *http.Request) map[string]any {
	state, _ := r.Context().Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(state.now))
	for k, v := range state.now {
		out[k] = v
	}
	return out
}

// SessionDataFromContext returns session data from ctx (handlers that only
// carry a context).
func SessionDataFromContext(ctx context.Context) map[string]any {
	state, _ := ctx.Value(sessionCtxKey{}).(*sessionState)
	if state == nil {
		return map[string]any{}
	}
	return state.data
}

type bufferedResponseWriter struct {
	header           http.Header
	status           int
	wroteHeader      bool
	buf              bytes.Buffer
	underlying       http.ResponseWriter
	committed        bool
	sessionFinalized bool
	onFirstFlush     func()
}

func newBufferedResponseWriter(writer http.ResponseWriter) *bufferedResponseWriter {
	return &bufferedResponseWriter{header: make(http.Header), underlying: writer}
}

func (b *bufferedResponseWriter) Header() http.Header { return b.header }

func (b *bufferedResponseWriter) WriteHeader(code int) {
	if !b.wroteHeader {
		b.status = code
		b.wroteHeader = true
	}
}

func (b *bufferedResponseWriter) Write(p []byte) (int, error) {
	if !b.wroteHeader {
		b.WriteHeader(http.StatusOK)
	}
	return b.buf.Write(p)
}

func (b *bufferedResponseWriter) reset(status int) {
	b.buf.Reset()
	b.status = status
	b.wroteHeader = true
}

// Flush commits headers and streams buffered bytes through the underlying
// writer. Once flushed, responses bypass the end-of-request buffer.
func (b *bufferedResponseWriter) Flush() {
	_ = b.FlushError()
}

// FlushError is the error-returning form used by http.ResponseController.
func (b *bufferedResponseWriter) FlushError() error {
	if !b.committed {
		if b.onFirstFlush != nil {
			b.onFirstFlush()
			b.onFirstFlush = nil
		}
		if !b.wroteHeader {
			b.WriteHeader(http.StatusOK)
		}
		b.committed = true
		for name, values := range b.header {
			for _, value := range values {
				b.underlying.Header().Add(name, value)
			}
		}
		b.underlying.WriteHeader(b.status)
	}
	if b.buf.Len() > 0 {
		if _, err := b.underlying.Write(b.buf.Bytes()); err != nil {
			return err
		}
		b.buf.Reset()
	}
	return http.NewResponseController(b.underlying).Flush()
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (b *bufferedResponseWriter) Unwrap() http.ResponseWriter { return b.underlying }

var (
	_ io.Writer                       = (*bufferedResponseWriter)(nil)
	_ http.Flusher                    = (*bufferedResponseWriter)(nil)
	_ interface{ FlushError() error } = (*bufferedResponseWriter)(nil)
)
