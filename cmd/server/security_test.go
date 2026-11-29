package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/opencairn-org/cairn-core/internal/adapter/primary/rest"
)

func TestSafeRedirect(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "/",
		"/activities/1?tab=map":  "/activities/1?tab=map",
		"/":                      "/",
		"//evil.example":         "/",
		"/\\evil.example":        "/",
		"/a\\b":                  "/",
		"/\t/evil.example":       "/",
		"/x\r\nSet-Cookie: a=b":  "/",
		"https://evil.example/":  "/",
		"evil.example":           "/",
		"javascript:alert(1)":    "/",
		"/ok/../still-local?a=b": "/ok/../still-local?a=b",
	} {
		if got := safeRedirect(in); got != want {
			t.Errorf("safeRedirect(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCookieSecure(t *testing.T) {
	t.Cleanup(func() { secureCookiesAlways = false })
	plain := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
	proxied := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
	proxied.Header.Set("X-Forwarded-Proto", "HTTPS")
	direct := httptest.NewRequest(http.MethodGet, "https://localhost/", nil)
	direct.TLS = &tls.ConnectionState{}

	secureCookiesAlways = false
	if cookieSecure(plain) || cookieSecure(proxied) || !cookieSecure(direct) {
		t.Error("dev mode: Secure must follow the request scheme")
	}
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}
	rest.WithTrustedProxies(trusted, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if !cookieSecure(r) {
			t.Error("trusted HTTPS must set Secure")
		}
	})).ServeHTTP(httptest.NewRecorder(), proxied)
	secureCookiesAlways = true
	if !cookieSecure(plain) {
		t.Error("https public URL: Secure must be set even on a plain-http request")
	}

	rec := httptest.NewRecorder()
	setSessionCookie(rec, plain, "tok", time.Now().Add(time.Hour))
	if c := rec.Result().Cookies(); len(c) != 1 || !c[0].Secure || !c[0].HttpOnly {
		t.Errorf("session cookie = %+v", c)
	}
}

func TestForwardedHTTPSAndPrivateCacheHeaders(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")}
	h := rest.WithTrustedProxies(trusted, securityHeaders(http.NotFoundHandler()))
	for _, tc := range []struct {
		peer   string
		proto  []string
		secure bool
	}{
		{"192.0.2.1:12345", []string{"HTTPS"}, true},
		{"192.0.2.1:12345", []string{"https", "http"}, false},
		{"192.0.2.2:12345", []string{"https"}, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/activities", nil)
		r.RemoteAddr = tc.peer
		r.Header["X-Forwarded-Proto"] = tc.proto
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := w.Header().Get("Strict-Transport-Security") != ""; got != tc.secure {
			t.Errorf("peer %s, protocol %v: HSTS = %t, want %t", tc.peer, tc.proto, got, tc.secure)
		}
		if got := w.Header().Get("Cache-Control"); got != "private, no-store" {
			t.Errorf("Cache-Control = %q", got)
		}
	}
}

func TestAppendQuery(t *testing.T) {
	got := appendQuery("https://app.example/cb?keep=1", map[string]string{"code": "c", "state": "", "error": "e r"})
	if got != "https://app.example/cb?code=c&error=e+r&keep=1" {
		t.Errorf("appendQuery = %q", got)
	}
}
