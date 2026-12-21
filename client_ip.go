package izengo

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
)

const cloudflareHeader = "CF-Connecting-IP"

var defaultTrustedProxies = []string{
	"127.0.0.0/8",
	"::1/128",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"fc00::/7",
}

var (
	clientIPMu            sync.Mutex
	clientIPTrusted       []*net.IPNet
	clientIPTrustedLoaded bool
	clientIPTrustCF       *bool
)

// ResetClientIP clears memoized trusted-proxy configuration.
func ResetClientIP() {
	clientIPMu.Lock()
	defer clientIPMu.Unlock()
	clientIPTrusted = nil
	clientIPTrustedLoaded = false
	clientIPTrustCF = nil
}

func trustedProxies() []*net.IPNet {
	clientIPMu.Lock()
	defer clientIPMu.Unlock()
	if clientIPTrustedLoaded {
		return clientIPTrusted
	}
	clientIPTrustedLoaded = true
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if raw == "" {
		raw = strings.Join(defaultTrustedProxies, ",")
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		_, network, err := net.ParseCIDR(part)
		if err != nil {
			continue
		}
		clientIPTrusted = append(clientIPTrusted, network)
	}
	return clientIPTrusted
}

func trustCloudflare() bool {
	clientIPMu.Lock()
	defer clientIPMu.Unlock()
	if clientIPTrustCF != nil {
		return *clientIPTrustCF
	}
	v := os.Getenv("TRUST_CLOUDFLARE") == "1"
	clientIPTrustCF = &v
	return v
}

func isTrustedIP(ip string) bool {
	addr := net.ParseIP(strings.TrimSpace(ip))
	if addr == nil {
		return false
	}
	for _, network := range trustedProxies() {
		if network.Contains(addr) {
			return true
		}
	}
	return false
}

func presence(value string) string {
	return strings.TrimSpace(value)
}

func remotePeer(r *http.Request) string {
	peer := presence(r.RemoteAddr)
	if peer == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(peer); err == nil {
		return host
	}
	return peer
}

func forwardedFor(r *http.Request) []string {
	if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
		var out []string
		for _, header := range values {
			for _, part := range strings.Split(header, ",") {
				if p := strings.TrimSpace(part); p != "" {
					out = append(out, p)
				}
			}
		}
		return out
	}
	if values := r.Header.Values("Forwarded"); len(values) > 0 {
		var out []string
		for _, header := range values {
			for _, entry := range strings.Split(header, ",") {
				for _, kv := range strings.Split(entry, ";") {
					key, value, ok := strings.Cut(strings.TrimSpace(kv), "=")
					if !ok || !strings.EqualFold(strings.TrimSpace(key), "for") {
						continue
					}
					v := strings.Trim(strings.TrimSpace(value), "\"")
					if strings.HasPrefix(v, "[") {
						if end := strings.Index(v, "]"); end > 0 {
							v = v[1:end]
						}
					} else if host, _, err := net.SplitHostPort(v); err == nil {
						v = host
					}
					if v != "" && !strings.EqualFold(v, "unknown") {
						out = append(out, v)
					}
				}
			}
		}
		return out
	}
	return nil
}

// ClientIP resolves the real client IP behind reverse proxies, honoring
// CF-Connecting-IP when Cloudflare is trusted and walking Forwarded /
// X-Forwarded-For from the right behind trusted proxies.
func ClientIP(r *http.Request) string {
	peer := remotePeer(r)

	if (trustCloudflare() || isTrustedIP(peer)) && presence(r.Header.Get(cloudflareHeader)) != "" {
		return presence(r.Header.Get(cloudflareHeader))
	}
	if !isTrustedIP(peer) {
		return peer
	}
	forwarded := forwardedFor(r)
	for i := len(forwarded) - 1; i >= 0; i-- {
		ip := forwarded[i]
		if !isTrustedIP(ip) {
			return ip
		}
	}
	if len(forwarded) > 0 {
		return forwarded[0]
	}
	return peer
}
