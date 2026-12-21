package izengo

import (
	"net/http"
	"strconv"
)

// Controller is the base for HTTP controllers on top of an Application.
type Controller struct {
	App *Application
}

// NewController builds a Controller bound to app.
func NewController(app *Application) *Controller {
	return &Controller{App: app}
}

// Render renders a view inside the layout (pass "-" to skip the layout).
func (c *Controller) Render(w http.ResponseWriter, r *http.Request, view string, locals map[string]any, layout ...string) error {
	return c.App.Render(w, r, view, locals, layout...)
}

// Redirect sends the client to target.
func (c *Controller) Redirect(w http.ResponseWriter, r *http.Request, target string, status ...int) {
	code := http.StatusFound
	if len(status) > 0 {
		code = status[0]
	}
	http.Redirect(w, r, target, code)
}

// Flash stores a flash message for the next request.
func (c *Controller) Flash(r *http.Request, key string, message any) {
	FlashSet(r, key, message)
}

// FlashNow stores a flash message for the current request.
func (c *Controller) FlashNow(r *http.Request, key string, message any) {
	FlashNow(r, key, message)
}

// NotFound writes a plain 404 response.
func (c *Controller) NotFound(w http.ResponseWriter, message ...string) {
	body := "Not found"
	if len(message) > 0 {
		body = message[0]
	}
	http.Error(w, body, http.StatusNotFound)
}

// PathInt parses an integer path parameter (e.g. {id}).
func PathInt(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(r.PathValue(name), 10, 64)
}

// FormMap returns form values as map[string]any (plus multipart file values
// can be read with r.FormFile).
func FormMap(r *http.Request) map[string]any {
	_ = r.ParseForm()
	out := make(map[string]any, len(r.PostForm))
	for key, values := range r.PostForm {
		if len(values) > 0 {
			out[key] = values[0]
		}
	}
	for key, values := range r.URL.Query() {
		if _, exists := out[key]; !exists && len(values) > 0 {
			out[key] = values[0]
		}
	}
	return out
}
