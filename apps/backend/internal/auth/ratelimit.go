package auth

import (
	"time"

	"github.com/kandev/kandev/internal/common/fixedwindow"
)

// loginLimiter is a fixed-window rate limiter keyed by an opaque string
// (IP + lowercase email). It exists to slow online password guessing; it is
// intentionally in-memory — a restart clearing the window is acceptable.
type loginLimiter struct {
	attempts *fixedwindow.Counter
	max      int
}

func newLoginLimiter(window time.Duration, maxAttempts int, now func() time.Time) *loginLimiter {
	return &loginLimiter{attempts: fixedwindow.New(window, now), max: maxAttempts}
}

// Allow records an attempt for key and reports whether it is within limits.
func (l *loginLimiter) Allow(key string) bool {
	return l.attempts.Add(key) <= l.max
}

// Reset clears the window for key (called after a successful login).
func (l *loginLimiter) Reset(key string) {
	l.attempts.Reset(key)
}
