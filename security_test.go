package izengo

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSanitizerAllowList(t *testing.T) {
	cases := []struct{ in, want string }{
		{`<p><strong>Bold</strong> and <em>italic</em> and <u>under</u></p>`, `<p><strong>Bold</strong> and <em>italic</em> and <u>under</u></p>`},
		{`hello<script>alert('xss')</script>world`, `helloworld`},
		{`<p onclick="alert(1)">hi</p>`, `<p>hi</p>`},
		{`<a href="javascript:alert(1)">x</a>`, `<a>x</a>`},
		{`<a href="https://example.com" title="ok">x</a>`, `<a href="https://example.com" title="ok">x</a>`},
		{`<iframe>hi</iframe>`, ``},
		{`<custom-tag>hi</custom-tag>`, `hi`},
		{``, ``},
	}
	for _, c := range cases {
		if got := Sanitize(c.in); got != c.want {
			t.Fatalf("Sanitize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Sanitize("<a href=\"java\tscript:alert(1)\">x</a>"); strings.Contains(got, "script:") {
		t.Fatalf("obfuscated js url not blocked: %q", got)
	}
}

func TestSlugGenerateAndUnique(t *testing.T) {
	if got := SlugGenerate("Kaos Polos L!"); got != "kaos-polos-l" {
		t.Fatalf("slug = %q", got)
	}
	if got := SlugGenerate("!!!"); got != "item" {
		t.Fatalf("empty slug = %q", got)
	}
	if got := SlugUnique("Kaos", []string{"kaos", "kaos-2"}, ""); got != "kaos-3" {
		t.Fatalf("unique = %q", got)
	}
	if got := SlugUnique("Kaos", []string{"kaos", "kaos-2"}, "kaos"); got != "kaos" {
		t.Fatalf("unique ignore = %q", got)
	}
}

func TestSessionCodec(t *testing.T) {
	setupTestRoot(t)
	encoded, err := SessionEncode(map[string]any{"cart": map[string]any{"1": 2}})
	if err != nil {
		t.Fatal(err)
	}
	decoded := SessionDecode(encoded)
	if decoded["cart"] == nil {
		t.Fatalf("decode = %#v", decoded)
	}
	tampered := "a" + encoded[1:]
	if encoded[0] == 'a' {
		tampered = "b" + encoded[1:]
	}
	if len(SessionDecode(tampered)) != 0 {
		t.Fatal("tampered payload should be rejected")
	}
	if len(SessionDecode("not-a-cookie")) != 0 {
		t.Fatal("garbage should decode empty")
	}
}

func TestSessionPersistedSecret(t *testing.T) {
	root := setupTestRoot(t)
	t.Setenv("SESSION_SECRET", "")
	SessionReset()
	secret := SessionSecret()
	if secret == "" {
		t.Fatal("expected generated secret")
	}
	raw, err := os.ReadFile(filepath.Join(root, "storage", "session_secret"))
	if err != nil || strings.TrimSpace(string(raw)) != secret {
		t.Fatalf("persisted secret = %q err %v", string(raw), err)
	}
	SessionReset()
	if SessionSecret() != secret {
		t.Fatal("secret should be stable across resets")
	}
}

func clientIPRequest(remote, xff, forwarded, cf string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remote + ":1234"
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	if forwarded != "" {
		req.Header.Set("Forwarded", forwarded)
	}
	if cf != "" {
		req.Header.Set("CF-Connecting-IP", cf)
	}
	return req
}

func TestClientIPResolution(t *testing.T) {
	setupTestRoot(t)
	if got := ClientIP(clientIPRequest("203.0.113.7", "1.2.3.4", "", "")); got != "203.0.113.7" {
		t.Fatalf("public peer = %q", got)
	}
	if got := ClientIP(clientIPRequest("198.51.100.9", "10.0.0.1, 203.0.113.5", "", "")); got != "198.51.100.9" {
		t.Fatalf("forged forwarded = %q", got)
	}
	if got := ClientIP(clientIPRequest("172.18.0.5", "203.0.113.9, 172.18.0.5", "", "")); got != "203.0.113.9" {
		t.Fatalf("trusted proxy walk = %q", got)
	}
	if got := ClientIP(clientIPRequest("10.0.0.1", "203.0.113.9, 198.51.100.1, 10.0.0.1", "", "")); got != "198.51.100.1" {
		t.Fatalf("rightmost untrusted = %q", got)
	}
	t.Setenv("TRUST_CLOUDFLARE", "1")
	ResetClientIP()
	if got := ClientIP(clientIPRequest("104.16.0.1", "203.0.113.9, 104.16.0.1", "", "203.0.113.9")); got != "203.0.113.9" {
		t.Fatalf("cloudflare trusted = %q", got)
	}
	ResetClientIP()
	t.Setenv("TRUST_CLOUDFLARE", "")
	if got := ClientIP(clientIPRequest("104.16.0.1", "", "", "203.0.113.9")); got != "104.16.0.1" {
		t.Fatalf("cloudflare untrusted = %q", got)
	}
	t.Setenv("TRUSTED_PROXIES", "104.16.0.0/12")
	ResetClientIP()
	if got := ClientIP(clientIPRequest("104.16.0.1", "", "", "203.0.113.9")); got != "203.0.113.9" {
		t.Fatalf("cloudflare trusted peer = %q", got)
	}
	t.Setenv("TRUSTED_PROXIES", "198.51.100.0/24")
	ResetClientIP()
	if got := ClientIP(clientIPRequest("198.51.100.10", "203.0.113.9, 198.51.100.10", "", "")); got != "203.0.113.9" {
		t.Fatalf("env trusted proxies = %q", got)
	}
	t.Setenv("TRUSTED_PROXIES", "")
	ResetClientIP()
	if got := ClientIP(clientIPRequest("10.0.0.1", "", "for=203.0.113.9;proto=https, for=10.0.0.1", "")); got != "203.0.113.9" {
		t.Fatalf("forwarded header = %q", got)
	}
}

func TestRateLimitFixedWindow(t *testing.T) {
	setupTestDB(t)
	if err := RateLimitEnsureTable(); err != nil {
		t.Fatal(err)
	}
	ok, err := RateLimitAllow("k", 3, 60*time.Second)
	if err != nil || !ok {
		t.Fatalf("first = %v %v", ok, err)
	}
	_, _ = RateLimitAllow("k", 3, 60*time.Second)
	_, _ = RateLimitAllow("k", 3, 60*time.Second)
	if ok, _ := RateLimitAllow("k", 3, 60*time.Second); ok {
		t.Fatal("fourth hit should be denied")
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_ = RateLimitClear("w")
	if ok, _ := RateLimitAllow("w", 1, 60*time.Second, now); !ok {
		t.Fatal("window first should pass")
	}
	if ok, _ := RateLimitAllow("w", 1, 60*time.Second, now.Add(time.Second)); ok {
		t.Fatal("window second should fail")
	}
	if ok, _ := RateLimitAllow("w", 1, 60*time.Second, now.Add(61*time.Second)); !ok {
		t.Fatal("new window should pass")
	}
	if ok, _ := RateLimitAllow("other", 1, 60*time.Second); !ok {
		t.Fatal("keys should be independent")
	}
	_ = RateLimitClear("k")
	if count, _ := RateLimitCount("k"); count != 0 {
		t.Fatalf("count after clear = %d", count)
	}
}

func TestEncryptorRoundtrip(t *testing.T) {
	setupTestRoot(t)
	first, err := Encrypt("super-secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(first, "super-secret") {
		t.Fatal("ciphertext leaks plaintext")
	}
	plain, err := Decrypt(first)
	if err != nil || plain != "super-secret" {
		t.Fatalf("decrypt = %q %v", plain, err)
	}
	second, _ := Encrypt("super-secret")
	if second == first {
		t.Fatal("fresh salt/iv should change ciphertext")
	}
}

var _ sync.Mutex // keep sync imported for future concurrency tests
