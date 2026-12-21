package izengo

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// DotenvLoad reads KEY=VALUE pairs from path into the process environment
// without overwriting variables that are already set. An empty path means
// <root>/.env. Missing files are ignored.
func DotenvLoad(path string) error {
	if path == "" {
		path = filepath.Join(Root(), ".env")
	}
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, ok := ParseDotenvLine(scanner.Text())
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

// ParseDotenvLine parses a single dotenv line into key and value.
func ParseDotenvLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	key, value, found := strings.Cut(line, "=")
	if !found {
		return "", "", false
	}
	return strings.TrimSpace(key), unquoteDotenv(strings.TrimSpace(value)), true
}

func unquoteDotenv(value string) string {
	if len(value) >= 2 {
		if (strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"")) ||
			(strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'")) {
			return value[1 : len(value)-1]
		}
	}
	return value
}
