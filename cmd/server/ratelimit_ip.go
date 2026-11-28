package main

import (
	"sync"
	"time"
)

const (
	ipBucketLimit = 4096
	ipBucketIdle  = 10 * time.Minute
	ipBucketSweep = time.Minute
)

// ipRateLimiter is a bounded, per-instance token bucket keyed by client IP.
type ipRateLimiter struct {
	nextSweep time.Time
	mu        sync.Mutex
	buckets   map[string]*ipBucket
	capacity  float64 // max tokens (burst)
	refill    float64 // tokens added per second
	now       func() time.Time
}

type ipBucket struct {
	tokens float64
	last   time.Time
}

// newIPRateLimiter allows `perMinute` requests/min per IP with a burst up to
// `perMinute` (full bucket). now may be nil (uses time.Now).
func newIPRateLimiter(perMinute float64, now func() time.Time) *ipRateLimiter {
	if now == nil {
		now = time.Now
	}
	return &ipRateLimiter{
		buckets:  make(map[string]*ipBucket),
		capacity: perMinute,
		refill:   perMinute / 60.0,
		now:      now,
	}
}

// allow consumes one token for ip, returning false when the bucket is empty.
func (l *ipRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextSweep) {
		for k, v := range l.buckets {
			if now.Sub(v.last) >= ipBucketIdle {
				delete(l.buckets, k)
			}
		}
		l.nextSweep = now.Add(ipBucketSweep)
	}
	b, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) >= ipBucketLimit {
			return false
		}
		l.buckets[ip] = &ipBucket{tokens: l.capacity - 1, last: now}
		return true
	}
	// Refill based on elapsed time, cap at capacity.
	b.tokens += now.Sub(b.last).Seconds() * l.refill
	if b.tokens > l.capacity {
		b.tokens = l.capacity
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
