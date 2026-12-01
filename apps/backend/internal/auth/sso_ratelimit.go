package auth

import "time"

// ssoInitiateLimiter is a bounded fixed-window counter under the attempt lock.
// Keys beyond capacity share one bucket instead of evicting active clients.
type ssoInitiateLimiter struct {
	window   time.Duration
	expires  time.Time
	counts   map[string]int
	capacity int
	max      int
	overflow int
}

func newSSOInitiateLimiter() ssoInitiateLimiter {
	return ssoInitiateLimiter{
		window: loginRateWindow, counts: make(map[string]int), capacity: ssoAttemptLimit, max: loginRateAttempts,
	}
}

func (l *ssoInitiateLimiter) allow(key string, now time.Time) bool {
	if !now.Before(l.expires) {
		clear(l.counts)
		l.overflow = 0
		l.expires = now.Add(l.window)
	}
	count, exists := l.counts[key]
	if !exists && len(l.counts) >= l.capacity {
		if l.overflow >= l.max {
			return false
		}
		l.overflow++
		return true
	}
	if count >= l.max {
		return false
	}
	l.counts[key] = count + 1
	return true
}
