package webterm

import (
	"sync"
	"time"
)

// attemptLimiter is a per-source token bucket for WebSocket upgrade
// attempts. State is bounded even when the app is behind a public proxy.
type attemptLimiter struct {
	mu       sync.Mutex
	perMin   float64
	buckets  map[string]*attemptBucket
	lastGC   time.Time
	now      func() time.Time
	maxHosts int
}

type attemptBucket struct {
	tokens float64
	last   time.Time
}

func newAttemptLimiter(perMinute int, now func() time.Time) *attemptLimiter {
	if now == nil {
		now = time.Now
	}
	return &attemptLimiter{
		perMin:   float64(perMinute),
		buckets:  make(map[string]*attemptBucket),
		lastGC:   now(),
		now:      now,
		maxHosts: 1024,
	}
}

func (l *attemptLimiter) allow(source string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[source]
	if b == nil {
		if now.Sub(l.lastGC) >= time.Minute {
			l.gc(now)
		}
		if len(l.buckets) >= l.maxHosts {
			return false
		}
		b = &attemptBucket{tokens: l.perMin, last: now}
		l.buckets[source] = b
	}
	b.tokens += now.Sub(b.last).Minutes() * l.perMin
	if b.tokens > l.perMin {
		b.tokens = l.perMin
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *attemptLimiter) gc(now time.Time) {
	for key, b := range l.buckets {
		if now.Sub(b.last) >= time.Minute {
			delete(l.buckets, key)
		}
	}
	l.lastGC = now
}
