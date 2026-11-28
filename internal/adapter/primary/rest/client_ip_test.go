package rest

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIPUsesConfiguredProxyChain(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8::/32")}
	for _, tc := range []struct {
		name, peer string
		forwarded  []string
		realIP     string
		want       string
	}{
		{"direct connection", "[::ffff:198.51.100.2]:12345", []string{"203.0.113.1"}, "", "198.51.100.2"},
		{"multiple proxy hops", "192.0.2.10:12345", []string{"198.51.100.2, 203.0.113.1", "2001:db8::5"}, "", "203.0.113.1"},
		{"fallback header", "192.0.2.10:12345", nil, "203.0.113.1", "203.0.113.1"},
		{"malformed forwarding", "192.0.2.10:12345", []string{"unknown"}, "203.0.113.1", "192.0.2.10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.peer
			for _, value := range tc.forwarded {
				r.Header.Add("X-Forwarded-For", value)
			}
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}
			h := WithTrustedProxies(trusted, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if got := ClientIP(r); got != tc.want {
					t.Errorf("ClientIP = %q, want %q", got, tc.want)
				}
				if r.RemoteAddr != tc.peer {
					t.Errorf("socket peer = %q, want %q", r.RemoteAddr, tc.peer)
				}
			}))
			h.ServeHTTP(httptest.NewRecorder(), r)
		})
	}
}
