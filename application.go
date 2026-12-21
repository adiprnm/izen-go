package izengo

import "net/http"

// Application is the base HTTP application for a host app.
type Application struct {
	Config Config
	Mux    *http.ServeMux
}

// New builds an Application rooted at cfg (or the working directory when empty).
func New(cfg Config) *Application {
	if cfg.Root == "" {
		cfg = DefaultConfig()
	}
	app := &Application{Config: cfg, Mux: http.NewServeMux()}
	app.Mux.HandleFunc("GET /up", app.health)
	return app
}

// Handle registers a handler on the application mux.
func (a *Application) Handle(pattern string, handler http.HandlerFunc) {
	a.Mux.HandleFunc(pattern, handler)
}

// ServeHTTP makes Application an http.Handler.
func (a *Application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.Mux.ServeHTTP(w, r)
}

func (a *Application) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
