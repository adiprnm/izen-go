package izengo

import "net/http"

// Controller is the base for HTTP controllers on top of an Application.
type Controller struct {
	App *Application
}

// Render writes a minimal HTML response. Template rendering comes later.
func (c *Controller) Render(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
