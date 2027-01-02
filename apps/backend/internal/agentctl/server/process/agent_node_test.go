//go:build !windows

package process

import (
	"os"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/common/agentlaunch"
)

func TestBuildFinalCommandIsolatesAgentNode(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, isolate := range []bool{true, false} {
		manager := NewManager(&config.InstanceConfig{
			WorkDir:          t.TempDir(),
			AgentArgs:        []string{"npx", "--yes", "pkg@1.2.3"},
			IsolateAgentNode: isolate,
		}, newTestLogger(t))
		manager.adapter = newStubAdapter()
		oneShot := &adapter.OneShotConfig{InitialArgs: []string{"npx", "-y", "pkg@1.2.3"}, ContinueArgs: []string{"native", "go"}}
		manager.adapterCfg = &adapter.Config{OneShotConfig: oneShot}
		if err := manager.buildFinalCommand(); err != nil {
			t.Fatal(err)
		}
		want := []string{"npx", "--yes", "pkg@1.2.3"}
		initial := []string{"npx", "-y", "pkg@1.2.3"}
		if isolate {
			want, initial = agentlaunch.Wrap(executable, want), agentlaunch.Wrap(executable, initial)
		}
		if !slices.Equal(manager.cmd.Args, want) {
			t.Errorf("isolate=%v command = %v, want %v", isolate, manager.cmd.Args, want)
		}
		if !slices.Equal(oneShot.InitialArgs, initial) || !slices.Equal(oneShot.ContinueArgs, []string{"native", "go"}) {
			t.Errorf("isolate=%v one-shot = %v / %v", isolate, oneShot.InitialArgs, oneShot.ContinueArgs)
		}
		if got := manager.GetFinalCommand(); got != "npx --yes pkg@1.2.3" {
			t.Errorf("isolate=%v reported command = %q", isolate, got)
		}
	}
}

func TestPassthroughStartIsolatesAgentNode(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(&config.InstanceConfig{WorkDir: t.TempDir(), IsolateAgentNode: true}, newTestLogger(t))
	request := manager.Passthrough().isolatedRequest(InteractiveStartRequest{Command: []string{"npx", "-y", "@openai/codex"}})
	if want := agentlaunch.Wrap(executable, []string{"npx", "-y", "@openai/codex"}); !slices.Equal(request.Command, want) {
		t.Fatalf("terminal command = %v, want %v", request.Command, want)
	}
}
