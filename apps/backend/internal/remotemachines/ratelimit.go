package remotemachines

import (
	"sync"
	"time"
)

const (
	maxRejectsPerAddress = 10
	maxRejectsPerCode    = 30
	limiterPurgeSize     = 1024
)

// claimLimiter counts rejected claims in fixed one-minute windows per source
// address and per link code. Accepted claims never count, so machines behind
// one NAT can enroll concurrently. The window is per process and in memory.
type claimLimiter struct {
	mu         sync.Mutex
	window     time.Duration
	maxAddress int
	maxCode    int
	entries    map[string]*limiterWindow
	now        func() time.Time
}

type limiterWindow struct {
	start time.Time
	count int
}

func newClaimLimiter(window time.Duration, maxAddress, maxCode int) *claimLimiter {
	return &claimLimiter{window: window, maxAddress: maxAddress, maxCode: maxCode, entries: map[string]*limiterWindow{}, now: time.Now}
}

func addressKey(address string) string { return "a:" + address }
func codeKey(code string) string       { return "c:" + code }

// blocked reports whether either key has exhausted its window.
func (l *claimLimiter) blocked(address, code string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	return l.exhausted(addressKey(address), l.maxAddress, now) || l.exhausted(codeKey(code), l.maxCode, now)
}

func (l *claimLimiter) exhausted(key string, limit int, now time.Time) bool {
	w, ok := l.entries[key]
	return ok && now.Sub(w.start) < l.window && w.count >= limit
}

// reject records one rejected claim for both keys.
func (l *claimLimiter) reject(address, code string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.entries) >= limiterPurgeSize {
		for key, w := range l.entries {
			if now.Sub(w.start) >= l.window {
				delete(l.entries, key)
			}
		}
	}
	for _, key := range []string{addressKey(address), codeKey(code)} {
		w, ok := l.entries[key]
		if !ok || now.Sub(w.start) >= l.window {
			l.entries[key] = &limiterWindow{start: now, count: 1}
			continue
		}
		w.count++
	}
}
