package izengo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConfigError is returned when a YAML config file cannot be loaded.
type ConfigError struct {
	Path string
	Err  error
}

func (e *ConfigError) Error() string {
	return fmt.Sprintf("could not parse %s: %v", e.Path, e.Err)
}

func (e *ConfigError) Unwrap() error { return e.Err }

var (
	erbExprPattern  = regexp.MustCompile(`<%=\s*(.*?)\s*%>`)
	envIndexPattern = regexp.MustCompile(`\AENV\[\s*["']([^"']+)["']\s*\]\z`)
	envFetchPattern = regexp.MustCompile(`\AENV\.fetch\(\s*["']([^"']+)["']\s*(?:,\s*["']([^"']*)["']\s*)?\)\z`)
)

// LoadYAML reads a YAML file with the small ERB subset Izen config files use
// (ENV["KEY"] and ENV.fetch("KEY", "default")) and decodes it into a map.
func LoadYAML(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, &ConfigError{Path: path, Err: err}
	}
	rendered, err := renderConfigTemplate(string(raw))
	if err != nil {
		return nil, &ConfigError{Path: path, Err: err}
	}
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(rendered), &parsed); err != nil {
		return nil, &ConfigError{Path: path, Err: err}
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	return parsed, nil
}

func renderConfigTemplate(text string) (string, error) {
	var firstErr error
	out := erbExprPattern.ReplaceAllStringFunc(text, func(match string) string {
		if firstErr != nil {
			return ""
		}
		expr := strings.TrimSpace(erbExprPattern.FindStringSubmatch(match)[1])
		val, err := evalEnvExpr(expr)
		if err != nil {
			firstErr = err
			return ""
		}
		return val
	})
	if firstErr != nil {
		return "", firstErr
	}
	return out, nil
}

func evalEnvExpr(expr string) (string, error) {
	if m := envIndexPattern.FindStringSubmatch(expr); m != nil {
		return os.Getenv(m[1]), nil
	}
	if m := envFetchPattern.FindStringSubmatch(expr); m != nil {
		if v, ok := os.LookupEnv(m[1]); ok {
			return v, nil
		}
		if strings.Contains(expr, ",") {
			return m[2], nil
		}
		return "", fmt.Errorf("ENV.fetch: %s is not set", m[1])
	}
	return "", errors.New("unsupported config expression: " + expr)
}

// ConfigPath finds candidates under root, e.g. config/database.yaml then
// config/database.yml.
func findConfigFile(root string, names ...string) (string, error) {
	var candidates []string
	for _, name := range names {
		candidates = append(candidates, filepath.Join(root, name))
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("missing config (looked in %s)", strings.Join(candidates, ", "))
}

// Config holds paths resolved against a single host application root.
type Config struct {
	Root string
	Name string
}

// DefaultConfig resolves the root to the application root (or working dir).
func DefaultConfig() Config {
	return Config{Root: Root()}
}

// Path joins elements onto the configured application root.
func (c Config) Path(elem ...string) string {
	base := c.Root
	if base == "" {
		base = Root()
	}
	parts := append([]string{base}, elem...)
	return filepath.Join(parts...)
}
