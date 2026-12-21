package izengo

import (
	"os"
	"path/filepath"
)

// Root is the host application root: where config/, migrations/, app/ and
// storage/ live. It defaults to the current working directory.
var appRoot string

// SetRoot configures the host application root. An empty path resets it to
// the current working directory.
func SetRoot(path string) {
	if path == "" {
		appRoot = ""
		return
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	appRoot = path
}

// Root returns the configured application root (or the working directory).
func Root() string {
	if appRoot != "" {
		return appRoot
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}
