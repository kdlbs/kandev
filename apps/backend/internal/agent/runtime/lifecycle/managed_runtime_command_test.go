package lifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type managedRuntimeSelectionStore struct {
	selection managedruntime.Selection
	found     bool
	err       error
}

type managedRuntimeOpenCodeStore struct {
	managedRuntimeSelectionStore
	openCodeSelection managedruntime.OpenCodeSelection
}

func (s managedRuntimeOpenCodeStore) GetOpenCodeSelection(context.Context) (managedruntime.OpenCodeSelection, bool, error) {
	return s.openCodeSelection, true, nil
}

func (s managedRuntimeSelectionStore) Get(
	context.Context,
	string,
	string,
) (managedruntime.Selection, bool, error) {
	return s.selection, s.found, s.err
}

func (s managedRuntimeSelectionStore) Save(context.Context, string, string, string) error {
	return nil
}

func (s managedRuntimeSelectionStore) Delete(context.Context, string, string) error {
	return nil
}

func TestBuildAgentCommandUsesEffectiveVersionAcrossExecutors(t *testing.T) {
	log := newTestLogger()
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: log}
	manager.SetManagedRuntimeSelectionStore(managedRuntimeSelectionStore{
		selection: managedruntime.Selection{Package: "opencode-ai", Version: "1.18.5"},
		found:     true,
	})
	agent := agents.NewOpenCodeACP()

	tests := []struct {
		name         string
		executorType models.ExecutorType
		wantVersion  bool
	}{
		{name: "standalone", executorType: models.ExecutorTypeLocal, wantVersion: true},
		{name: "worktree", executorType: models.ExecutorTypeWorktree, wantVersion: true},
		{name: "docker", executorType: models.ExecutorTypeLocalDocker, wantVersion: true},
		{name: "ssh", executorType: models.ExecutorTypeSSH, wantVersion: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmds, err := manager.buildAgentCommandWithContext(
				context.Background(),
				&LaunchRequest{ExecutorType: string(tt.executorType)},
				nil,
				agent,
				tt.executorType.Runtime(),
				false,
			)
			if err != nil {
				t.Fatalf("buildAgentCommandWithContext: %v", err)
			}
			hasVersion := strings.Contains(cmds.initial, "opencode-ai@1.18.5")
			if hasVersion != tt.wantVersion {
				t.Fatalf("command = %q, version present = %v, want %v", cmds.initial, hasVersion, tt.wantVersion)
			}
		})
	}
}

func TestBuildAgentCommandFailsWhenActiveSelectionCannotBeRead(t *testing.T) {
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newTestLogger()}
	wantErr := errors.New("selection unavailable")
	manager.SetManagedRuntimeSelectionStore(managedRuntimeSelectionStore{err: wantErr})

	_, err := manager.buildAgentCommandWithContext(
		context.Background(),
		&LaunchRequest{ExecutorType: string(models.ExecutorTypeLocal)},
		nil,
		agents.NewOpenCodeACP(),
		agentruntime.RuntimeStandalone,
		false,
	)
	if !errors.Is(err, wantErr) {
		t.Fatalf("selection error = %v, want %v", err, wantErr)
	}
}

func TestBuildAgentCommandUsesSelectedOpenCodeFamilyAcrossExecutors(t *testing.T) {
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newTestLogger()}
	manager.SetManagedRuntimeSelectionStore(managedRuntimeOpenCodeStore{openCodeSelection: managedruntime.OpenCodeSelection{
		SchemaVersion: 1, Family: managedruntime.OpenCodeFamilyV2, Source: managedruntime.OpenCodeSourceManaged,
		Package: "@opencode/cli", SelectedVersion: "2.0.18", AppliedDefaultVersion: "2.0.18", Revision: 1,
	}})
	openCode := agents.NewOpenCodeACP()
	for _, executorType := range []models.ExecutorType{models.ExecutorTypeLocal, models.ExecutorTypeLocalDocker, models.ExecutorTypeSSH} {
		cmds, err := manager.buildAgentCommandWithContext(context.Background(), &LaunchRequest{ExecutorType: string(executorType)}, nil, openCode, executorType.Runtime(), true)
		if err != nil {
			t.Fatalf("build %s command: %v", executorType, err)
		}
		if !strings.Contains(cmds.initial, "@opencode/cli@2.0.18") || !strings.Contains(cmds.initial, "acp --print-logs") || strings.Contains(cmds.initial, "--log-level") {
			t.Fatalf("%s command = %q, want selected v2 package, version, and flags", executorType, cmds.initial)
		}
		wantRuntime := managedruntime.OpenCodeRuntime{Family: managedruntime.OpenCodeFamilyV2, Source: managedruntime.OpenCodeSourceManaged, Version: "2.0.18"}
		if cmds.openCodeRuntime != wantRuntime {
			t.Fatalf("%s lost resolved runtime identity: %+v", executorType, cmds.openCodeRuntime)
		}
	}
}

func TestBuildFreshAgentCommandUsesExactVersionForStandaloneRestart(t *testing.T) {
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newTestLogger()}
	manager.SetManagedRuntimeSelectionStore(managedRuntimeSelectionStore{
		selection: managedruntime.Selection{Package: "opencode-ai", Version: "1.18.5"},
		found:     true,
	})

	commands, err := manager.buildFreshAgentCommand(
		context.Background(),
		&AgentExecution{RuntimeName: agentruntime.RuntimeStandalone},
		agents.NewOpenCodeACP(),
	)
	if err != nil {
		t.Fatalf("buildFreshAgentCommand: %v", err)
	}
	if !strings.Contains(commands.initial, "opencode-ai@1.18.5") {
		t.Fatalf("restart command = %q, want exact selected version", commands.initial)
	}
}

// @covers AC-AGENTS-RUNTIME-UPDATES-002.4 and AC-AGENTS-RUNTIME-UPDATES-002.5
func TestBuildFreshAgentCommandUsesReviewedDefaultAfterSelectionReset(t *testing.T) {
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newTestLogger()}
	manager.SetManagedRuntimeSelectionStore(managedRuntimeSelectionStore{found: false})
	agent := agents.NewOpenCodeACP()

	commands, err := manager.buildFreshAgentCommand(
		context.Background(),
		&AgentExecution{RuntimeName: agentruntime.RuntimeStandalone},
		agent,
	)
	if err != nil {
		t.Fatalf("buildFreshAgentCommand: %v", err)
	}
	want := agent.ManagedNPMRuntime().DefaultVersionOrPinned()
	if !strings.Contains(commands.initial, "opencode-ai@"+want) {
		t.Fatalf("restart command = %q, want reviewed default %q", commands.initial, want)
	}
}

func TestBuildFreshAgentCommandFailsWhenStandaloneSelectionCannotBeRead(t *testing.T) {
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newTestLogger()}
	wantErr := errors.New("selection unavailable")
	manager.SetManagedRuntimeSelectionStore(managedRuntimeSelectionStore{err: wantErr})

	_, err := manager.buildFreshAgentCommand(
		context.Background(),
		&AgentExecution{RuntimeName: agentruntime.RuntimeStandalone},
		agents.NewOpenCodeACP(),
	)
	if !errors.Is(err, wantErr) {
		t.Fatalf("selection error = %v, want %v", err, wantErr)
	}
}

func TestBuildFreshAgentCommandUsesEffectiveVersionForRemoteRestart(t *testing.T) {
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newTestLogger()}
	manager.SetManagedRuntimeSelectionStore(managedRuntimeSelectionStore{
		selection: managedruntime.Selection{Package: "opencode-ai", Version: "1.18.5"},
		found:     true,
	})

	commands, err := manager.buildFreshAgentCommand(
		context.Background(),
		&AgentExecution{RuntimeName: agentruntime.RuntimeSSH},
		agents.NewOpenCodeACP(),
	)
	if err != nil {
		t.Fatalf("buildFreshAgentCommand: %v", err)
	}
	if !strings.Contains(commands.initial, "opencode-ai@1.18.5") {
		t.Fatalf("remote restart command = %q, want exact selected version", commands.initial)
	}
}

func TestRemotePreflightUsesResolvedManagedRuntimeVersion(t *testing.T) {
	req := &ExecutorCreateRequest{
		AgentConfig:           agents.NewOpenCodeACP(),
		ManagedRuntimeVersion: "1.18.5",
	}
	got := buildRemotePreflightAgentCommand(req).Args()
	want := []string{"npx", "--yes", managedRuntimePreferOfflineArg, "--prefix", "~/.kandev/managed-npm-runtime", "opencode-ai@1.18.5", "acp", "--print-logs"}
	if !strings.EqualFold(strings.Join(got, " "), strings.Join(want, " ")) {
		t.Fatalf("remote preflight command = %#v, want %#v", got, want)
	}
}

func TestRemotePreflightUsesResolvedOpenCodeFamily(t *testing.T) {
	req := &ExecutorCreateRequest{
		AgentConfig:           agents.NewOpenCodeACP(),
		ManagedRuntimeVersion: "2.0.18",
		ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
		ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
	}
	got := buildRemotePreflightAgentCommand(req).Args()
	want := []string{"npx", "--yes", "--prefer-offline", "--prefix", "~/.kandev/managed-npm-runtime", "@opencode/cli@2.0.18", "acp", "--print-logs"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("remote preflight command = %#v, want %#v", got, want)
	}
}
