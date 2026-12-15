// Package fixedwindow counts events per key in fixed, in-memory time windows.
// A restart clears every window; callers use it to slow online guessing, not
// as a durable quota.
package fixedwindow

import (
	"sync"
	"time"
)

// purgeThreshold bounds memory without a background goroutine: once this many
// keys are tracked, the next Add drops every expired window.
const purgeThreshold = 1024

// Counter is safe for concurrent use.
type Counter struct {
	mu      sync.Mutex
	window  time.Duration
	entries map[string]*entry
	now     func() time.Time
}

type entry struct {
	start time.Time
	count int
}

// New returns a counter with the given window length. A nil now uses time.Now.
func New(window time.Duration, now func() time.Time) *Counter {
	if now == nil {
		now = time.Now
	}
	return &Counter{window: window, entries: map[string]*entry{}, now: now}
}

// Count returns the events recorded for key in its current window.
func (c *Counter) Count(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || c.now().Sub(e.start) >= c.window {
		return 0
	}
	return e.count
}

// Add records one event for key and returns the count in its current window.
func (c *Counter) Add(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.entries) >= purgeThreshold {
		for k, e := range c.entries {
			if now.Sub(e.start) >= c.window {
				delete(c.entries, k)
			}
		}
	}
	e, ok := c.entries[key]
	if !ok || now.Sub(e.start) >= c.window {
		e = &entry{start: now}
		c.entries[key] = e
	}
	e.count++
	return e.count
}

// Reset forgets every event recorded for key.
func (c *Counter) Reset(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}
