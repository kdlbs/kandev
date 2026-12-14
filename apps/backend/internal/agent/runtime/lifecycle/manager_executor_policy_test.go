package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestPolicyRejectsLaunchBeforeSetup(t *testing.T) {
	m := &Manager{}
	m.SetExecutionPolicy(policy.New(nil, policy.Settings{Disabled: []string{"local"}}))
	for _, kind := range []string{"", "local_pc", "worktree"} {
		_, err := m.Launch(context.Background(), &LaunchRequest{ExecutorType: kind})
		if !errors.Is(err, policy.ErrHostDisabled) {
			t.Errorf("launch using %q: %v", kind, err)
		}
	}
}

func TestPolicyRejectsLegacyWorktreeLaunch(t *testing.T) {
	m := &Manager{}
	m.SetExecutionPolicy(policy.New(nil, policy.Settings{Disabled: []string{"worktree"}}))
	_, err := m.Launch(context.Background(), &LaunchRequest{ExecutorType: "local", UseWorktree: true})
	if !errors.Is(err, policy.ErrTypeDisabled) {
		t.Fatalf("legacy launch using a worktree: %v", err)
	}
}

func TestExecutorPolicyStopPreservesWorkerWorkspace(t *testing.T) {
	for _, runtime := range []executor.Name{
		executor.NameKubernetes, executor.NameSprites, executor.NamePluginRemote,
	} {
		if forceExecutorPolicyStop(runtime) {
			t.Errorf("executor policy requested force teardown for %s", runtime)
		}
	}
}

func TestProviderPolicyUsesProfileAndAllocatedIdentity(t *testing.T) {
	identity := "plugin:kandev-test:remote"
	id := models.ExecutorProviderExecutorID(identity)
	other := models.ExecutorProviderExecutorID("plugin:kandev-test:other")
	m := &Manager{executorProfileReader: &fakeExecutorProfileReader{profiles: map[string]*models.ExecutorProfile{
		"example": {ExecutorID: id},
		"other":   {ExecutorID: other},
	}}}
	m.SetExecutionPolicy(policy.New(nil, policy.Settings{Disabled: []string{id}}))
	if _, err := m.admitExecutorCreation(t.Context(), "plugin_remote", "example"); !errors.Is(err, policy.ErrTypeDisabled) {
		t.Fatalf("denied provider admission: %v", err)
	}
	release, err := m.admitExecutorCreation(t.Context(), "plugin_remote", "other")
	if err != nil {
		t.Fatal(err)
	}
	release()
	for _, metadata := range []map[string]interface{}{
		{MetadataKeyPluginExecutor: pluginExecutorInventory{ProviderIdentity: identity}},
		{MetadataKeyPluginExecutor: map[string]interface{}{"provider_identity": identity}},
	} {
		record := &models.ExecutorRunning{Runtime: executor.NamePluginRemote, ExecutorID: other, Metadata: metadata}
		if got := recordedExecutorType(record); got != id {
			t.Errorf("recovery used %q, want allocated provider %q", got, id)
		}
		execution := &AgentExecution{RuntimeName: executor.NamePluginRemote, metadata: metadata}
		if got := executionPolicyType(execution); got != id {
			t.Errorf("live execution used %q, want %q", got, id)
		}
	}
	if err := m.CheckExecutionPolicy(recordedExecutorType(&models.ExecutorRunning{Runtime: executor.NamePluginRemote})); !errors.Is(err, policy.ErrTypeDisabled) {
		t.Fatalf("unresolved inventory bypassed provider policy: %v", err)
	}
}
