package http

import (
	"sync"
	"time"
)

type rateLimiter struct {
	capacity int
	refill   time.Duration
	mu       sync.Mutex
	buckets  map[string]*bucket
}

type bucket struct {
	remaining  int
	lastRefill time.Time
}

func NewRateLimiter(perMinute int) *rateLimiter {
	return &rateLimiter{
		capacity: perMinute,
		refill:   time.Minute,
		buckets:  make(map[string]*bucket),
	}
}

func (r *rateLimiter) allow(tenantID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	b, ok := r.buckets[tenantID]
	if !ok {
		b = &bucket{remaining: r.capacity, lastRefill: time.Now()}
		r.buckets[tenantID] = b
	}

	if time.Since(b.lastRefill) >= r.refill {
		b.remaining = r.capacity
		b.lastRefill = time.Now()
	}

	if b.remaining <= 0 {
		return false
	}
	b.remaining--
	return true
}
