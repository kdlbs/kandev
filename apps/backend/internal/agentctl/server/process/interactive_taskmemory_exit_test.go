//go:build unix

package process

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types"
)

var errTestCounter = errors.New("counter unavailable")

func TestTaskMemoryExitReason(t *testing.T) {
	killed := exec.Command("sh", "-c", "kill -9 $$").Run()
	exited := exec.Command("sh", "-c", "exit 3").Run()
	tests := []struct {
		name      string
		stop      bool
		err       error
		recorded  bool
		startKill uint64
		nowKill   uint64
		countErr  error
		want      string
	}{
		{name: "kernel kill with a rising counter", err: killed, recorded: true, startKill: 2, nowKill: 3, want: types.ProcessStatusReasonOutOfMemory},
		{name: "kernel kill without a rising counter", err: killed, recorded: true, startKill: 3, nowKill: 3},
		{name: "requested stop wins", stop: true, err: killed, recorded: true, startKill: 2, nowKill: 3},
		{name: "counter not recorded at start", err: killed, nowKill: 3},
		{name: "counter unreadable at exit", err: killed, recorded: true, startKill: 2, countErr: errTestCounter},
		{name: "ordinary non-zero exit", err: exited, recorded: true, startKill: 2, nowKill: 3},
		{name: "clean exit", recorded: true, startKill: 2, nowKill: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := taskMemoryExitReason(tt.stop, tt.err, tt.startKill, tt.recorded, tt.nowKill, tt.countErr)
			if got != tt.want {
				t.Fatalf("taskMemoryExitReason() = %q, want %q", got, tt.want)
			}
		})
	}
}
