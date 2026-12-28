package remotemachines

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain asserts that no goroutines from this package outlive the test
// process. Each control connection owns a write loop and a reconcile loop, and
// both must exit when the connection closes.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
