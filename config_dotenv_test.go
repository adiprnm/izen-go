package izengo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadYAMLWithERBEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "storage.yml")
	content := `production:
  service: s3
  bucket: "<%= ENV["TEST_BUCKET"] %>"
  region: "<%= ENV.fetch("TEST_REGION", "auto") %>"
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_BUCKET", "my-bucket")
	_ = os.Unsetenv("TEST_REGION")

	parsed, err := LoadYAML(path)
	if err != nil {
		t.Fatal(err)
	}
	prod := parsed["production"].(map[string]any)
	if prod["bucket"] != "my-bucket" || prod["region"] != "auto" {
		t.Fatalf("unexpected config: %#v", prod)
	}

	bad := filepath.Join(dir, "bad.yml")
	if err := os.WriteFile(bad, []byte("a: \"<%= RUBY_CODE %>\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadYAML(bad); err == nil || !strings.Contains(err.Error(), "could not parse") {
		t.Fatalf("expected parse error, got %v", err)
	}
}

func TestDotenvParseAndLoad(t *testing.T) {
	key, value, ok := ParseDotenvLine(`  FOO="bar baz"  `)
	if !ok || key != "FOO" || value != "bar baz" {
		t.Fatalf("parse = %q %q %v", key, value, ok)
	}
	if _, _, ok := ParseDotenvLine("# comment"); ok {
		t.Fatal("comment should not parse")
	}
	if _, _, ok := ParseDotenvLine("NOEQUALS"); ok {
		t.Fatal("line without = should not parse")
	}
	if k, v, ok := ParseDotenvLine("SINGLE='x'"); !ok || k != "SINGLE" || v != "x" {
		t.Fatalf("single quote parse = %q %q %v", k, v, ok)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("DOTENV_A=1\nDOTENV_B='two words'\n# c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Setenv("DOTENV_A", "existing"); err != nil {
		t.Fatal(err)
	}
	_ = os.Unsetenv("DOTENV_B")
	t.Cleanup(func() { _ = os.Unsetenv("DOTENV_A"); _ = os.Unsetenv("DOTENV_B") })
	if err := DotenvLoad(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("DOTENV_A"); got != "existing" {
		t.Fatalf("existing env overwritten: %q", got)
	}
	if got := os.Getenv("DOTENV_B"); got != "two words" {
		t.Fatalf("DOTENV_B = %q", got)
	}
}
