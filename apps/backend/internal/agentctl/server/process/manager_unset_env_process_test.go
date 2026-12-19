package process

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
)

// A workspace process started after a reload sees the reloaded values and
// not a removed key, even when agentctl inherited that key from its host.
func TestReloadedEnvironmentReachesANewChildProcess(t *testing.T) {
	t.Setenv("QA_REMOVED_TOKEN", "host-value")
	mgr := NewManager(&config.InstanceConfig{
		WorkDir: t.TempDir(), SessionID: "session-1", AgentEnv: config.CollectAgentEnvWithoutAdditional(),
	}, newTestLogger(t))
	t.Cleanup(func() { _ = mgr.Stop(context.Background()) })
	configureWithUnset(t, mgr, map[string]string{"QA_REMOVED_TOKEN": "launch", "QA_ROTATED": "v1"}, nil)

	configureWithUnset(t, mgr, map[string]string{"QA_ROTATED": "v2"}, []string{"QA_REMOVED_TOKEN"})

	output := runEnvFixture(t, mgr, "QA_REMOVED_TOKEN", "QA_ROTATED")
	if !strings.Contains(output, "QA_REMOVED_TOKEN unset") {
		t.Fatalf("child output = %q, want the removed key absent", output)
	}
	if !strings.Contains(output, "QA_ROTATED=v2") {
		t.Fatalf("child output = %q, want the reloaded value", output)
	}
}

// runEnvFixture starts a workspace process that prints the given keys and
// returns its output once every key is reported.
func runEnvFixture(t *testing.T, mgr *Manager, keys ...string) string {
	t.Helper()
	command, env := fixtureShellExec("env " + strings.Join(keys, " "))
	started, err := mgr.StartProcess(context.Background(), StartProcessRequest{
		SessionID: "session-1", Kind: types.ProcessKindDev, Command: command, Env: env,
	})
	if err != nil {
		t.Fatalf("StartProcess() error = %v", err)
	}
	t.Cleanup(func() { _ = mgr.StopProcess(context.Background(), StopProcessRequest{ProcessID: started.ID}) })
	var output string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if info, ok := mgr.GetProcess(started.ID, true); ok {
			output = processOutput(info)
			if strings.Count(output, "\n") >= len(keys) {
				return output
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("env fixture output = %q, want one line per key", output)
	return ""
}

func processOutput(info *ProcessInfo) string {
	var output strings.Builder
	for _, chunk := range info.Output {
		output.WriteString(chunk.Data)
	}
	return output.String()
}
