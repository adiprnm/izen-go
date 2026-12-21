package izengo

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	app := New(Config{Root: t.TempDir()})
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/up", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != "ok\n" {
		t.Fatalf("body = %q, want %q", got, "ok\n")
	}
}

func TestConfigPath(t *testing.T) {
	cfg := Config{Root: "/srv/app"}
	if got, want := cfg.Path("storage", "app.db"), "/srv/app/storage/app.db"; got != want {
		t.Fatalf("Path = %q, want %q", got, want)
	}
}

func TestContractValidate(t *testing.T) {
	c := NewContract()
	errs := c.Validate(map[string]any{"name": ""}, map[string]Rule{
		"name": func(v any) string {
			if s, _ := v.(string); s == "" {
				return "is required"
			}
			return ""
		},
	})
	if errs.Valid() || errs["name"] != "is required" {
		t.Fatalf("unexpected errors: %#v", errs)
	}
}
