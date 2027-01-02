package netutil

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

// Official Cloudflare Edge IPv4 & IPv6 CIDR blocks (https://www.cloudflare.com/ips/).
// Forwarding headers (CF-Connecting-IP / True-Client-IP / X-Forwarded-*) from public peers
// are trusted ONLY when the immediate TCP peer belongs to these official Cloudflare ranges
// or operator-configured TRUSTED_PROXIES CIDRs, defeating direct-to-origin IP spoofing.
var cloudflarePrefixes = mustParsePrefixes([]string{
	// IPv4
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	// IPv6
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
})

var (
	extraMu              sync.RWMutex
	extraTrustedPrefixes []netip.Prefix
)

func mustParsePrefixes(cidrs []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, raw := range cidrs {
		out = append(out, netip.MustParsePrefix(raw))
	}
	return out
}

// ConfigureTrustedProxies parses a comma-separated list of additional trusted proxy IPs or CIDRs
// (e.g. "203.0.113.10,198.51.100.0/24") and installs them atomically. Passing an empty string clears custom entries.
func ConfigureTrustedProxies(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		extraMu.Lock()
		extraTrustedPrefixes = nil
		extraMu.Unlock()
		return nil
	}
	parts := strings.Split(trimmed, ",")
	parsed := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		if strings.Contains(token, "/") {
			pfx, err := netip.ParsePrefix(token)
			if err != nil {
				return fmt.Errorf("invalid TRUSTED_PROXIES CIDR %q: %w", token, err)
			}
			parsed = append(parsed, pfx.Masked())
		} else {
			addr, err := parseCleanAddr(token)
			if err != nil {
				return fmt.Errorf("invalid TRUSTED_PROXIES IP %q: %w", token, err)
			}
			parsed = append(parsed, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	extraMu.Lock()
	extraTrustedPrefixes = parsed
	extraMu.Unlock()
	return nil
}

func parseCleanAddr(raw string) (netip.Addr, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, fmt.Errorf("empty address")
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.Trim(s, "[]")
	if zoneIdx := strings.IndexByte(s, '%'); zoneIdx > 0 {
		s = s[:zoneIdx]
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, err
	}
	return addr.Unmap(), nil
}

// ParsePeerAddr extracts the raw host token and normalized unmapped netip.Addr from an http.Request.RemoteAddr.
func ParsePeerAddr(remoteAddr string) (rawHost string, addr netip.Addr, valid bool) {
	s := strings.TrimSpace(remoteAddr)
	if s == "" {
		return "", netip.Addr{}, false
	}
	rawHost = s
	if h, _, err := net.SplitHostPort(s); err == nil {
		rawHost = h
	}
	parsed, err := parseCleanAddr(rawHost)
	if err != nil {
		return strings.Trim(rawHost, "[]"), netip.Addr{}, false
	}
	return parsed.String(), parsed, true
}

// IsCloudflareAddr reports whether addr belongs to Cloudflare's official IPv4/IPv6 edge networks.
func IsCloudflareAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	u := addr.Unmap()
	for _, pfx := range cloudflarePrefixes {
		if pfx.Contains(u) {
			return true
		}
	}
	return false
}

// IsLocalOrCustomProxyAddr reports whether addr is loopback, RFC1918 private, link-local,
// or matches an operator-configured TRUSTED_PROXIES prefix.
func IsLocalOrCustomProxyAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	u := addr.Unmap()
	if u.IsLoopback() || u.IsPrivate() || u.IsLinkLocalUnicast() {
		return true
	}
	extraMu.RLock()
	extras := extraTrustedPrefixes
	extraMu.RUnlock()
	for _, pfx := range extras {
		if pfx.Contains(u) {
			return true
		}
	}
	return false
}

// IsTrustedProxyAddr reports whether addr is a trusted reverse proxy or Cloudflare edge node.
func IsTrustedProxyAddr(addr netip.Addr) bool {
	return IsLocalOrCustomProxyAddr(addr) || IsCloudflareAddr(addr)
}

// IsTrustedProxyPeer reports whether remoteAddr (from http.Request.RemoteAddr) belongs to
// loopback, private LAN, Cloudflare official edge CIDRs, or configured TRUSTED_PROXIES.
func IsTrustedProxyPeer(remoteAddr string) bool {
	rawHost, addr, ok := ParsePeerAddr(remoteAddr)
	if rawHost == "" {
		return true
	}
	if !ok {
		return false
	}
	return IsTrustedProxyAddr(addr)
}

// ClientIP extracts a spoof-proof, normalized client IP address from r:
//   - Direct untrusted public peers: ignores all forwarded headers and returns the TCP peer IP.
//   - Direct Cloudflare edge peers (or custom TRUSTED_PROXIES with CF headers): prioritizes
//     CF-Connecting-IP (which Cloudflare overwrites unconditionally, unlike client-appended X-Forwarded-For),
//     falling back to True-Client-IP and X-Forwarded-For.
//   - Local/private reverse proxies (Nginx/Caddy/Docker bridge): trusts CF-Connecting-IP when consistent
//     with X-Forwarded-For or Cloudflare hops, otherwise extracts X-Forwarded-For / X-Real-IP.
func ClientIP(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	rawHost, peerAddr, hasPeerIP := ParsePeerAddr(r.RemoteAddr)
	if hasPeerIP && !IsTrustedProxyAddr(peerAddr) {
		return peerAddr.String()
	}
	if !hasPeerIP && rawHost != "" {
		return rawHost
	}

	isCFPeer := hasPeerIP && IsCloudflareAddr(peerAddr)

	// 1. Direct Cloudflare edge peer: CF-Connecting-IP is authoritative and immune to client XFF prefix spoofing.
	if isCFPeer {
		if cfAddr, err := parseCleanAddr(r.Header.Get("CF-Connecting-IP")); err == nil {
			return cfAddr.String()
		}
		if tcAddr, err := parseCleanAddr(r.Header.Get("True-Client-IP")); err == nil {
			return tcAddr.String()
		}
		if xff := extractRightmostUntrustedXFF(r.Header.Get("X-Forwarded-For")); xff != "" {
			return xff
		}
		return peerAddr.String()
	}

	// 2. Local / private reverse proxy (or synthetic empty RemoteAddr in unit tests):
	//    Support Cloudflare -> local proxy/Docker NAT -> DropRelay as well as standard Nginx/Caddy XFF.
	xffRaw := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if cfRaw := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfRaw != "" {
		if cfAddr, err := parseCleanAddr(cfRaw); err == nil {
			if xffRaw == "" || xffContainsCloudflareOrMatches(xffRaw, cfAddr) {
				return cfAddr.String()
			}
		}
	}

	if xffRaw != "" {
		for _, part := range strings.Split(xffRaw, ",") {
			token := strings.TrimSpace(part)
			if token == "" {
				continue
			}
			if addr, err := parseCleanAddr(token); err == nil {
				return addr.String()
			}
			return token
		}
	}

	if xrip := strings.TrimSpace(r.Header.Get("X-Real-IP")); xrip != "" {
		if addr, err := parseCleanAddr(xrip); err == nil {
			return addr.String()
		}
		return xrip
	}

	if hasPeerIP {
		return peerAddr.String()
	}
	if rawHost == "" {
		return "unknown"
	}
	return rawHost
}

func extractRightmostUntrustedXFF(xffRaw string) string {
	if strings.TrimSpace(xffRaw) == "" {
		return ""
	}
	parts := strings.Split(xffRaw, ",")
	var firstValid string
	for i := len(parts) - 1; i >= 0; i-- {
		addr, err := parseCleanAddr(parts[i])
		if err != nil {
			continue
		}
		if firstValid == "" {
			firstValid = addr.String()
		}
		if !IsTrustedProxyAddr(addr) {
			return addr.String()
		}
	}
	return firstValid
}

func xffContainsCloudflareOrMatches(xffRaw string, cfAddr netip.Addr) bool {
	for _, part := range strings.Split(xffRaw, ",") {
		addr, err := parseCleanAddr(part)
		if err != nil {
			continue
		}
		if addr == cfAddr || IsCloudflareAddr(addr) {
			return true
		}
	}
	return false
}

// ForwardedProto returns "https" or "http" from X-Forwarded-Proto or Cloudflare's Cf-Visitor header
// ONLY when r.RemoteAddr is a trusted proxy (including official Cloudflare edge nodes).
// Returns "" when untrusted or unspecified.
func ForwardedProto(r *http.Request) string {
	if r == nil || !IsTrustedProxyPeer(r.RemoteAddr) {
		return ""
	}
	if xfp := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); xfp == "https" || xfp == "http" {
		return xfp
	}
	if cfv := strings.ToLower(r.Header.Get("Cf-Visitor")); cfv != "" {
		if strings.Contains(cfv, `"https"`) {
			return "https"
		}
		if strings.Contains(cfv, `"http"`) {
			return "http"
		}
	}
	return ""
}
