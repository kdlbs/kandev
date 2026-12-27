//go:build !windows

package process

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
)

func startOutputTestProcess(t *testing.T, runner *ProcessRunner, command string) string {
	t.Helper()
	info, err := runner.Start(context.Background(), StartProcessRequest{
		SessionID: "session-1", Kind: types.ProcessKindCustom, Command: command,
	})
	if err != nil {
		t.Errorf("start process: %v", err)
		return ""
	}
	return info.ID
}

func awaitTerminalOutput(t *testing.T, runner *ProcessRunner, id string) string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		info, ok := runner.Observe(id, true)
		if ok && info.Status == types.ProcessStatusExited {
			var output strings.Builder
			for _, chunk := range info.Output {
				output.WriteString(chunk.Data)
			}
			return output.String()
		}
		time.Sleep(time.Millisecond)
	}
	t.Errorf("process %s did not exit", id)
	return ""
}

func TestProcessRunnerFastExitKeepsOutputWithTerminalStatus(t *testing.T) {
	runner := NewProcessRunner(nil, newTestLogger(t), 1<<20)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 15 {
				id := startOutputTestProcess(t, runner, "printf out; printf err >&2")
				if output := awaitTerminalOutput(t, runner, id); !strings.Contains(output, "out") || !strings.Contains(output, "err") {
					t.Errorf("terminal output = %q, want out and err", output)
				}
			}
		})
	}
	wg.Wait()
}

func TestProcessRunnerDetachedOutputHolderDoesNotBlockRetirement(t *testing.T) {
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid is required to leave the process group")
	}
	runner := NewProcessRunner(nil, newTestLogger(t), 1<<20)
	id := startOutputTestProcess(t, runner, "setsid sleep 15 & sleep 0.2; printf out")
	if output := awaitTerminalOutput(t, runner, id); output != "out" {
		t.Fatalf("terminal output = %q, want out", output)
	}
	deadline := time.Now().Add(8 * time.Second)
	for len(runner.List("session-1")) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("a detached output holder kept the exited process active")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
