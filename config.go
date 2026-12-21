package izengo

import (
	"os"
	"path/filepath"
)

// Config holds paths resolved against a single host application root.
type Config struct {
	Root string
}

// DefaultConfig resolves the root to the current working directory.
func DefaultConfig() Config {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return Config{Root: wd}
}

// Path joins elements onto the configured application root.
func (c Config) Path(elem ...string) string {
	parts := append([]string{c.Root}, elem...)
	return filepath.Join(parts...)
}
