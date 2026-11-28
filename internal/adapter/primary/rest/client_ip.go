package rest

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type clientIPKey struct{}

// WithTrustedProxies resolves the closest untrusted address in the forwarding
// chain for requests that arrived from a configured proxy.
func WithTrustedProxies(trusted []netip.Prefix, next http.Handler) http.Handler {
	if len(trusted) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := peerIP(r.RemoteAddr)
		if trustedIP(trusted, ip) {
			forwarded := r.Header.Values("X-Forwarded-For")
			if len(forwarded) == 0 {
				forwarded = r.Header.Values("X-Real-IP")
			}
			ip = forwardedClientIP(forwarded, trusted, ip)
			r = r.WithContext(context.WithValue(r.Context(), clientIPKey{}, ip.String()))
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP returns the canonical address for rate limiting and audit.
func ClientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(clientIPKey{}).(string); ok {
		return ip
	}
	if ip := peerIP(r.RemoteAddr); ip.IsValid() {
		return ip.String()
	}
	return ""
}

func peerIP(remote string) netip.Addr {
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	ip, _ := netip.ParseAddr(remote)
	return ip.Unmap().WithZone("")
}

func trustedIP(trusted []netip.Prefix, ip netip.Addr) bool {
	for _, prefix := range trusted {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func forwardedClientIP(values []string, trusted []netip.Prefix, peer netip.Addr) netip.Addr {
	for i := len(values) - 1; i >= 0; i-- {
		hops := strings.Split(values[i], ",")
		for j := len(hops) - 1; j >= 0; j-- {
			hop, err := netip.ParseAddr(strings.TrimSpace(hops[j]))
			if err != nil || hop.Zone() != "" {
				return peer
			}
			peer = hop.Unmap()
			if !trustedIP(trusted, peer) {
				return peer
			}
		}
	}
	return peer
}
