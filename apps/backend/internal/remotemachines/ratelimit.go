package remotemachines

import (
	"time"

	"github.com/kandev/kandev/internal/common/fixedwindow"
)

const (
	maxRejectsPerAddress = 10
	maxRejectsPerCode    = 30
)

// claimLimiter counts rejected claims in fixed one-minute windows per source
// address and per link code. Accepted claims never count, so machines behind
// one NAT can enroll concurrently. The window is per process and in memory.
type claimLimiter struct {
	rejects    *fixedwindow.Counter
	maxAddress int
	maxCode    int
}

func newClaimLimiter(window time.Duration, maxAddress, maxCode int, now func() time.Time) *claimLimiter {
	return &claimLimiter{rejects: fixedwindow.New(window, now), maxAddress: maxAddress, maxCode: maxCode}
}

func addressKey(address string) string { return "a:" + address }
func codeKey(code string) string       { return "c:" + code }

// blocked reports whether either key has exhausted its window.
func (l *claimLimiter) blocked(address, code string) bool {
	return l.rejects.Count(addressKey(address)) >= l.maxAddress ||
		l.rejects.Count(codeKey(code)) >= l.maxCode
}

// reject records one rejected claim for both keys.
func (l *claimLimiter) reject(address, code string) {
	l.rejects.Add(addressKey(address))
	l.rejects.Add(codeKey(code))
}
