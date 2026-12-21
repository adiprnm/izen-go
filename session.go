package izengo

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	sessionMu     sync.Mutex
	sessionSecret string
)

// SessionReset drops the memoized signing key (tests / env changes).
func SessionReset() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	sessionSecret = ""
}

// SessionSecret resolves the signing key: SESSION_SECRET env var, then a key
// persisted at storage/session_secret, then a random per-process key.
func SessionSecret() string {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if sessionSecret != "" {
		return sessionSecret
	}
	if value := os.Getenv("SESSION_SECRET"); value != "" {
		sessionSecret = value
		return sessionSecret
	}
	if value := persistedSessionSecret(); value != "" {
		sessionSecret = value
		return sessionSecret
	}
	buf := make([]byte, 64)
	_, _ = rand.Read(buf)
	sessionSecret = hex.EncodeToString(buf)
	return sessionSecret
}

func persistedSessionSecret() string {
	path := filepath.Join(Root(), "storage", "session_secret")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return ""
	}
	if raw, err := os.ReadFile(path); err == nil {
		value := strings.TrimSpace(string(raw))
		if value != "" {
			return value
		}
	}
	buf := make([]byte, 64)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	value := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		return ""
	}
	_ = os.Chmod(path, 0o600)
	return value
}

// SessionEncode signs a session map into a cookie value.
func SessionEncode(hash map[string]any) (string, error) {
	raw, err := json.Marshal(hash)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	sig := base64.RawURLEncoding.EncodeToString(sessionHMAC(payload))
	return payload + "." + sig, nil
}

// SessionDecode verifies and decodes a cookie value. Invalid values return an
// empty map.
func SessionDecode(value string) map[string]any {
	payload, signature, ok := strings.Cut(value, ".")
	if !ok || payload == "" || signature == "" {
		return map[string]any{}
	}
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return map[string]any{}
	}
	if !hmac.Equal(sig, sessionHMAC(payload)) {
		return map[string]any{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return map[string]any{}
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed == nil {
		return map[string]any{}
	}
	return parsed
}

func sessionHMAC(payload string) []byte {
	mac := hmac.New(sha256.New, []byte(SessionSecret()))
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}
