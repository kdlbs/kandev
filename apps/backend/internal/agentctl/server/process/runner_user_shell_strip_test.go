package process

import (
	"context"
	"slices"
	"testing"
)

// A user shell started for a session whose reload removed a binding must not
// inherit a same-named variable from the host process.
func TestInteractiveRunner_StartUserShellForwardsStripEnv(t *testing.T) {
	runner := NewInteractiveRunner(nil, newTestLogger(t), 2*1024*1024)

	info, err := runner.StartUserShell(
		context.Background(),
		"strip-scope", "strip-session", "term-1", t.TempDir(), "",
		&UserShellOptions{Label: "Terminal", StripEnv: []string{"REMOVED_TOKEN"}},
	)
	if err != nil {
		t.Fatalf("StartUserShell() error = %v", err)
	}

	runner.mu.RLock()
	proc, ok := runner.processes[info.ID]
	runner.mu.RUnlock()
	if !ok {
		t.Fatalf("process %q not registered", info.ID)
	}
	if !slices.Equal(proc.startReq.StripEnv, []string{"REMOVED_TOKEN"}) {
		t.Fatalf("StripEnv = %v, want the removed key", proc.startReq.StripEnv)
	}
	t.Setenv("REMOVED_TOKEN", "host-value")
	for _, entry := range mergeEnvWithStrip(proc.startEnv, proc.startReq.StripEnv) {
		if entry == "REMOVED_TOKEN=host-value" {
			t.Fatal("the shell environment inherits the removed host variable")
		}
	}
}
