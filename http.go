package izengo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var httpMethods = []string{"get", "head", "post", "put", "patch", "delete", "options", "trace"}

const (
	DefaultOpenTimeout = 30
	DefaultReadTimeout = 60
)

// HTTPRequestOptions configures one request.
type HTTPRequestOptions struct {
	Headers map[string]string
	Params  url.Values
	Body    any // string, []byte or io.Reader
	JSON    any
}

// HTTP is a small HTTP client supporting every HTTP method.
type HTTP struct {
	OpenTimeout time.Duration
	ReadTimeout time.Duration
	Headers     map[string]string
}

// NewHTTP builds a client with the given timeouts (seconds; zero uses defaults).
func NewHTTP(openTimeout, readTimeout int, headers map[string]string) *HTTP {
	if openTimeout <= 0 {
		openTimeout = DefaultOpenTimeout
	}
	if readTimeout <= 0 {
		readTimeout = DefaultReadTimeout
	}
	return &HTTP{
		OpenTimeout: time.Duration(openTimeout) * time.Second,
		ReadTimeout: time.Duration(readTimeout) * time.Second,
		Headers:     headers,
	}
}

// Request performs a request with the given verb.
func (h *HTTP) Request(verb, rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	verb = strings.ToUpper(verb)
	valid := false
	for _, m := range httpMethods {
		if strings.EqualFold(m, verb) {
			valid = true
			break
		}
	}
	if !valid {
		return nil, fmt.Errorf("unsupported HTTP method: %s", strings.ToLower(verb))
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if len(options.Params) > 0 {
		q := u.Query()
		for k, values := range options.Params {
			for _, v := range values {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}

	var body io.Reader
	if options.JSON != nil {
		raw, err := json.Marshal(options.JSON)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	} else {
		switch b := options.Body.(type) {
		case nil:
		case string:
			body = strings.NewReader(b)
		case []byte:
			body = bytes.NewReader(b)
		case io.Reader:
			body = b
		default:
			return nil, fmt.Errorf("unsupported body type %T", options.Body)
		}
	}

	req, err := http.NewRequest(verb, u.String(), body)
	if err != nil {
		return nil, err
	}
	for name, value := range h.Headers {
		req.Header.Set(name, value)
	}
	for name, value := range options.Headers {
		req.Header.Set(name, value)
	}
	if options.JSON != nil {
		if req.Header.Get("Content-Type") == "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if req.Header.Get("Accept") == "" {
			req.Header.Set("Accept", "application/json")
		}
	}

	transport := &http.Transport{
		ResponseHeaderTimeout: h.ReadTimeout,
	}
	client := &http.Client{Transport: transport, Timeout: h.OpenTimeout + h.ReadTimeout}
	return client.Do(req)
}

// Get performs a GET request.
func (h *HTTP) Get(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("get", rawURL, options)
}

// Head performs a HEAD request.
func (h *HTTP) Head(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("head", rawURL, options)
}

// Post performs a POST request.
func (h *HTTP) Post(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("post", rawURL, options)
}

// Put performs a PUT request.
func (h *HTTP) Put(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("put", rawURL, options)
}

// Patch performs a PATCH request.
func (h *HTTP) Patch(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("patch", rawURL, options)
}

// Delete performs a DELETE request.
func (h *HTTP) Delete(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("delete", rawURL, options)
}

// Options performs an OPTIONS request.
func (h *HTTP) Options(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("options", rawURL, options)
}

// Trace performs a TRACE request.
func (h *HTTP) Trace(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return h.Request("trace", rawURL, options)
}

// HTTPDo performs a request with default timeouts.
func HTTPDo(verb, rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return NewHTTP(0, 0, nil).Request(verb, rawURL, options)
}

// HTTPGet is shorthand for HTTPDo("get", ...).
func HTTPGet(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("get", rawURL, options)
}

// HTTPPost is shorthand for HTTPDo("post", ...).
func HTTPPost(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("post", rawURL, options)
}

// HTTPPut is shorthand for HTTPDo("put", ...).
func HTTPPut(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("put", rawURL, options)
}

// HTTPPatch is shorthand for HTTPDo("patch", ...).
func HTTPPatch(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("patch", rawURL, options)
}

// HTTPDelete is shorthand for HTTPDo("delete", ...).
func HTTPDelete(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("delete", rawURL, options)
}

// HTTPHead is shorthand for HTTPDo("head", ...).
func HTTPHead(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("head", rawURL, options)
}

// HTTPOptions is shorthand for HTTPDo("options", ...).
func HTTPOptions(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("options", rawURL, options)
}

// HTTPTrace is shorthand for HTTPDo("trace", ...).
func HTTPTrace(rawURL string, options HTTPRequestOptions) (*http.Response, error) {
	return HTTPDo("trace", rawURL, options)
}
