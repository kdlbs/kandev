package remotemachines

import (
	"testing"
	"time"
)

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.2
func TestRejectedClaimLimits(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	l := newClaimLimiter(time.Minute, maxRejectsPerAddress, maxRejectsPerCode)
	l.now = clock.Now
	for i := range maxRejectsPerAddress {
		if l.blocked("10.0.0.1", "aaaaaa") {
			t.Fatalf("blocked after %d rejections", i)
		}
		l.reject("10.0.0.1", "aaaaaa")
	}
	if !l.blocked("10.0.0.1", "bbbbbb") {
		t.Fatal("address limit not enforced across codes")
	}
	if l.blocked("10.0.0.2", "bbbbbb") {
		t.Fatal("another address must not be blocked")
	}
	for range maxRejectsPerCode - maxRejectsPerAddress {
		l.reject("10.0.0.3", "aaaaaa")
	}
	if !l.blocked("10.0.0.9", "aaaaaa") {
		t.Fatal("code limit not enforced across addresses")
	}
	clock.Advance(time.Minute)
	if l.blocked("10.0.0.1", "aaaaaa") {
		t.Fatal("limits must reset when the window ends")
	}
}
