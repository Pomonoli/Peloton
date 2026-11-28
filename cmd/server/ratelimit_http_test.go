package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestRateLimitUsesClientAddress(t *testing.T) {
	now := time.Now()
	limiter := newIPRateLimiter(1, func() time.Time { return now })
	handler := rateLimitMiddleware(limiter, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		remote, cookie string
		want           int
	}{
		{"192.0.2.1:1001", "", http.StatusNoContent},
		{"192.0.2.1:1002", "opaque-session", http.StatusTooManyRequests},
		{"192.0.2.2:1001", "", http.StatusNoContent},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.RemoteAddr = tc.remote
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: tc.cookie})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("address %s: status = %d, want %d", tc.remote, w.Code, tc.want)
		}
	}
}

func TestRateLimiterBoundsAndReclaimsBuckets(t *testing.T) {
	now := time.Now()
	limiter := newIPRateLimiter(2, func() time.Time { return now })
	for i := range ipBucketLimit {
		if !limiter.allow(strconv.Itoa(i)) {
			t.Fatalf("rejected bucket %d within capacity", i)
		}
	}
	if limiter.allow("additional") || len(limiter.buckets) != ipBucketLimit {
		t.Fatal("limiter exceeded capacity")
	}
	if !limiter.allow("0") {
		t.Fatal("existing bucket could not use its remaining token")
	}
	now = now.Add(ipBucketIdle)
	if !limiter.allow("additional") || len(limiter.buckets) != 1 {
		t.Fatal("limiter did not reclaim idle buckets")
	}
}
