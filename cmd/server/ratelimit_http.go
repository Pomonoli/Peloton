package main

import (
	"net/http"
	"strings"

	"github.com/opencairn-org/cairn-core/internal/adapter/primary/rest"
)

// rateLimitMiddleware bounds the request rate per caller across the API surface
// — a coarse abuse/accidental-DoS cap (a runaway client, a tight retry loop).
// It is NOT per-endpoint fairness; it's a safety ceiling.
//
// All requests from a resolved client IP share a budget. Health/readiness
// probes and webhooks (which have their own stricter per-IP limiter) are exempt.
func rateLimitMiddleware(limiter *ipRateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rateLimitExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !limiter.allow(rest.ClientIP(r)) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func rateLimitExempt(path string) bool {
	switch path {
	case "/healthz", "/readyz", "/metrics":
		return true
	}
	// Webhooks carry their own per-IP limiter and must accept provider bursts.
	return strings.HasPrefix(path, "/webhooks/")
}
