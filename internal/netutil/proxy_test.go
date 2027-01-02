package netutil

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP_CloudflareAndAntiSpoofing(t *testing.T) {
	t.Cleanup(func() {
		_ = ConfigureTrustedProxies("")
	})

	// 1. Direct Cloudflare IPv4 edge peer prioritizes CF-Connecting-IP over forged client X-Forwarded-For prefix.
	reqCFv4 := httptest.NewRequest(http.MethodGet, "http://www.denlu.top/api/stats", nil)
	reqCFv4.RemoteAddr = "172.70.142.25:44120" // Official Cloudflare 172.64.0.0/13 edge IP
	reqCFv4.Header.Set("CF-Connecting-IP", "203.0.113.88")
	reqCFv4.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.88")
	reqCFv4.Header.Set("X-Forwarded-Proto", "https")
	if got := ClientIP(reqCFv4); got != "203.0.113.88" {
		t.Fatalf("Cloudflare IPv4 edge expected CF-Connecting-IP 203.0.113.88, got %q", got)
	}
	if proto := ForwardedProto(reqCFv4); proto != "https" {
		t.Fatalf("Cloudflare IPv4 edge expected ForwardedProto https, got %q", proto)
	}

	// 2. Dual-stack IPv4-mapped IPv6 Cloudflare peer ([::ffff:104.21.7.148]:52310) + Cf-Visitor header.
	reqCFMapped := httptest.NewRequest(http.MethodGet, "http://www.denlu.top/pan", nil)
	reqCFMapped.RemoteAddr = "[::ffff:104.21.7.148]:52310"
	reqCFMapped.Header.Set("CF-Connecting-IP", "2001:db8:abcd:12::5")
	reqCFMapped.Header.Set("Cf-Visitor", `{"scheme":"https"}`)
	if got := ClientIP(reqCFMapped); got != "2001:db8:abcd:12::5" {
		t.Fatalf("Dual-stack Cloudflare peer expected 2001:db8:abcd:12::5, got %q", got)
	}
	if proto := ForwardedProto(reqCFMapped); proto != "https" {
		t.Fatalf("Cf-Visitor header from Cloudflare peer expected https, got %q", proto)
	}

	// 3. Native Cloudflare IPv6 edge peer (2606:4700::/32).
	reqCFv6 := httptest.NewRequest(http.MethodGet, "http://www.denlu.top/api/stats", nil)
	reqCFv6.RemoteAddr = "[2606:4700:3034::6815:794]:39100"
	reqCFv6.Header.Set("CF-Connecting-IP", "198.51.100.19")
	if got := ClientIP(reqCFv6); got != "198.51.100.19" {
		t.Fatalf("Cloudflare IPv6 edge expected 198.51.100.19, got %q", got)
	}

	// 4. Direct untrusted public IP attempting to spoof CF-Connecting-IP, X-Forwarded-For, X-Real-IP, and Cf-Visitor MUST be blocked.
	reqSpoof := httptest.NewRequest(http.MethodGet, "http://154.88.65.173:8090/api/stats", nil)
	reqSpoof.RemoteAddr = "198.51.100.42:50123"
	reqSpoof.Header.Set("CF-Connecting-IP", "1.2.3.4")
	reqSpoof.Header.Set("True-Client-IP", "1.2.3.4")
	reqSpoof.Header.Set("X-Forwarded-For", "1.2.3.4")
	reqSpoof.Header.Set("X-Real-IP", "1.2.3.4")
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	reqSpoof.Header.Set("Cf-Visitor", `{"scheme":"https"}`)
	if got := ClientIP(reqSpoof); got != "198.51.100.42" {
		t.Fatalf("Untrusted public peer spoofed ClientIP: got %q, want 198.51.100.42", got)
	}
	if proto := ForwardedProto(reqSpoof); proto != "" {
		t.Fatalf("Untrusted public peer spoofed ForwardedProto: got %q, want empty", proto)
	}

	// 5. Local reverse proxy / Docker bridge (172.22.0.1) forwarding Cloudflare request.
	reqLocalCF := httptest.NewRequest(http.MethodGet, "http://www.denlu.top/api/stats", nil)
	reqLocalCF.RemoteAddr = "172.22.0.1:48002"
	reqLocalCF.Header.Set("CF-Connecting-IP", "203.0.113.77")
	reqLocalCF.Header.Set("X-Forwarded-For", "203.0.113.77, 172.70.90.12")
	if got := ClientIP(reqLocalCF); got != "203.0.113.77" {
		t.Fatalf("Local proxy with Cloudflare hop expected 203.0.113.77, got %q", got)
	}

	// 6. Custom TRUSTED_PROXIES CIDR configuration.
	if err := ConfigureTrustedProxies("198.51.100.0/24"); err != nil {
		t.Fatalf("ConfigureTrustedProxies: %v", err)
	}
	if got := ClientIP(reqSpoof); got != "1.2.3.4" {
		t.Fatalf("Custom TRUSTED_PROXIES CIDR expected 1.2.3.4, got %q", got)
	}
}
