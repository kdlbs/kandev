package fixedwindow

import (
	"fmt"
	"testing"
	"time"
)

func TestCounterCountsPerKeyWithinWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	c := New(time.Minute, func() time.Time { return now })
	if got := c.Add("a"); got != 1 {
		t.Fatalf("first Add = %d, want 1", got)
	}
	c.Add("a")
	if got := c.Count("a"); got != 2 {
		t.Fatalf("Count(a) = %d, want 2", got)
	}
	if got := c.Count("b"); got != 0 {
		t.Fatalf("Count(b) = %d, want 0", got)
	}
	now = now.Add(time.Minute)
	if got := c.Count("a"); got != 0 {
		t.Fatalf("Count after window = %d, want 0", got)
	}
	if got := c.Add("a"); got != 1 {
		t.Fatalf("Add after window = %d, want a fresh window", got)
	}
}

func TestCounterReset(t *testing.T) {
	c := New(time.Minute, nil)
	c.Add("a")
	c.Reset("a")
	if got := c.Count("a"); got != 0 {
		t.Fatalf("Count after Reset = %d, want 0", got)
	}
}

func TestCounterPurgesExpiredWindows(t *testing.T) {
	now := time.Unix(1000, 0)
	c := New(time.Minute, func() time.Time { return now })
	for i := range purgeThreshold {
		c.Add(fmt.Sprint(i))
	}
	now = now.Add(time.Minute)
	c.Add("fresh")
	if got := len(c.entries); got != 1 {
		t.Fatalf("entries after purge = %d, want 1", got)
	}
}
