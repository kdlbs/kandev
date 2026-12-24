package process

import (
	"context"
	"errors"
	"math"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// TestPTYDimension covers the narrowing guard in front of ptyexec.Start.
// InteractiveStartRequest.DefaultCols/DefaultRows arrive as plain ints off the
// wire with nothing upstream bounding them, so an out-of-range value must land
// on the default instead of wrapping into a bogus small terminal.
func TestPTYDimension(t *testing.T) {
	tests := []struct {
		name     string
		in       int
		fallback int
		want     uint16
	}{
		{"typical", 120, defaultPTYCols, 120},
		{"one", 1, defaultPTYCols, 1},
		{"max representable", math.MaxUint16, defaultPTYCols, math.MaxUint16},
		{"zero falls back", 0, defaultPTYCols, defaultPTYCols},
		{"negative falls back", -1, defaultPTYRows, defaultPTYRows},
		// Without the upper guard these would wrap: 65536 -> 0 and 100000 -> 34464.
		{"just over max falls back", math.MaxUint16 + 1, defaultPTYCols, defaultPTYCols},
		{"far over max falls back", 100000, defaultPTYRows, defaultPTYRows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ptyDimension(tt.in, tt.fallback); got != tt.want {
				t.Errorf("ptyDimension(%d, %d) = %d, want %d", tt.in, tt.fallback, got, tt.want)
			}
		})
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestInteractiveStopSignalErrorRequiresGroupExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix process group")
	}
	for _, tt := range []struct {
		name      string
		groupGone bool
		wantErr   error
	}{
		{name: "group exits", groupGone: true},
		{name: "group remains", wantErr: syscall.EPERM},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runner := NewInteractiveRunner(nil, newTestLogger(t), 1024)
			info, err := runner.Start(context.Background(), InteractiveStartRequest{
				SessionID:       "session-1",
				Command:         []string{"sleep", "30"},
				ImmediateStart:  true,
				OwnProcessGroup: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			runner.killGroupFn = func(pid int) error {
				_ = killProcessGroup(pid)
				return syscall.EPERM
			}
			runner.waitGroupExitFn = func(context.Context, int) bool { return tt.groupGone }

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := runner.Stop(ctx, info.ID); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Stop() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestInteractiveStopSignalErrorWithoutGroupProbeIsPreserved(t *testing.T) {
	runner := NewInteractiveRunner(nil, newTestLogger(t), 1024)
	runner.killGroupFn = func(int) error { return syscall.EPERM }
	runner.processGroupExitProbeSupportedFn = func() bool { return false }
	waitCalled := false
	runner.waitGroupExitFn = func(context.Context, int) bool {
		waitCalled = true
		return true
	}

	err := runner.killOwnedProcessGroup(context.Background(), 123)
	if !errors.Is(err, syscall.EPERM) {
		t.Fatalf("killOwnedProcessGroup() error = %v, want EPERM", err)
	}
	if waitCalled {
		t.Fatal("waitGroupExitFn was called without a reliable group probe")
	}
}
