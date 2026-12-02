//go:build linux

package sandboxruntime

import (
	"context"
	"os"
	"os/exec"
	"testing"

	policy "github.com/kandev/kandev/internal/agent/sandbox"
	"github.com/kandev/kandev/internal/auth/authn"
	contract "github.com/kandev/kandev/internal/common/sandbox"
	"github.com/stretchr/testify/require"
)

func TestSandboxRuntimeFailedSpawnReceiptReleasesAttempt(t *testing.T) {
	ctx, manager, prepared := sandboxStartReceiptFixture(t)
	require.NoError(t, prepared.MarkStart(ctx))
	require.Error(t, prepared.Close(), "a missing start reply cannot prove no spawn")
	launch := prepared.Launch()
	receipt := &contract.StartReceipt{Version: 1, AttemptID: launch.AttemptID, Generation: launch.Generation + 1, PolicyDigest: launch.PolicyDigest, Outcome: contract.StartNotStarted}
	require.Error(t, prepared.ApplyStartReceipt(ctx, "agentctl", receipt))
	require.DirExists(t, launch.Root)
	receipt.Generation = launch.Generation
	require.NoError(t, prepared.ApplyStartReceipt(ctx, "agentctl", receipt))
	require.NoError(t, prepared.Close())
	require.NoDirExists(t, launch.Root)
	stored, err := manager.policies.LatestSessionAttempt(context.Background(), "org", "session")
	require.NoError(t, err)
	require.Equal(t, policy.AttemptStopped, stored.State)
	require.Nil(t, stored.Owner, "a failed spawn must not fabricate a process identity")
	require.Error(t, prepared.ApplyStartReceipt(ctx, "agentctl", receipt), "closed attempt rejects further replies")
}

func TestSandboxRuntimeRecoversOwnerlessStart(t *testing.T) {
	for _, live := range []bool{false, true} {
		name := "empty containment"
		if live {
			name = "populated containment"
		}
		t.Run(name, func(t *testing.T) {
			ctx, manager, prepared := sandboxStartReceiptFixture(t)
			launch := prepared.Launch()
			require.NoError(t, prepared.MarkStart(ctx))
			restarted := NewManager(manager.policies, manager.providers, manager.base)
			t.Cleanup(func() { require.NoError(t, restarted.Close()) })
			if live {
				stop := launchOwnerlessProbe(t, launch)
				attempt, err := restarted.ReconcileAttempt(ctx, "org", launch.AttemptID)
				require.ErrorIs(t, err, policy.ErrConflict)
				require.Equal(t, policy.AttemptRecoveryRequired, attempt.State)
				require.DirExists(t, launch.Root)
				stop()
			}
			// Simulate a start handler that acquired its lease before the backend exited.
			executable, err := os.Executable()
			require.NoError(t, err)
			lateStart := exec.CommandContext(ctx, executable, "-test.run=^$")
			lease, err := launch.Containment.Configure(lateStart)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, lease.Close()) })
			attempt, err := restarted.ReconcileAttempt(ctx, "org", launch.AttemptID)
			require.NoError(t, err)
			require.Equal(t, policy.AttemptStopped, attempt.State)
			require.Nil(t, attempt.Owner)
			require.NoDirExists(t, launch.Root)
			require.Error(t, lateStart.Run(), "settling the attempt must revoke already-open start leases")
			_, err = restarted.ReconcileAttempt(ctx, "org", launch.AttemptID)
			require.NoError(t, err)
		})
	}
}

func launchOwnerlessProbe(t *testing.T, launch *contract.Launch) func() {
	t.Helper()
	command := exec.CommandContext(t.Context(), "cat")
	input, err := command.StdinPipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = input.Close() })
	lease, err := launch.Containment.Configure(command)
	require.NoError(t, err)
	defer func() { require.NoError(t, lease.Close()) }()
	require.NoError(t, command.Start())
	t.Cleanup(func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	})
	contained, err := launch.Containment.Contains(command.Process.Pid)
	require.NoError(t, err)
	require.True(t, contained)
	return func() {
		require.NoError(t, input.Close())
		require.NoError(t, command.Wait(), "recovery must leave the unverified live process alone")
	}
}

func sandboxStartReceiptFixture(t *testing.T) (context.Context, *Manager, *Prepared) {
	t.Helper()
	packagePath := os.Getenv("KANDEV_TEST_SANDBOX_PACKAGE")
	if packagePath == "" {
		t.Skip("requires dedicated sandbox package")
	}
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "operator", OrgID: "org", Role: authn.RoleAdmin, SessionID: "browser"})
	providers, policies, selection := runtimeFixture(t, ctx, packagePath)
	installed, err := providers.ListSandboxProviders(ctx)
	require.NoError(t, err)
	require.Len(t, installed, 1)
	binding := installed[0].Binding
	work := t.TempDir()
	revision, err := policies.Publish(ctx, policy.Policy{ID: "work", Name: "Work", InstallationID: binding.InstallationID, ProviderKey: binding.ProviderKey, Grants: contract.Grants{Filesystem: []contract.FilesystemGrant{{Path: work, Writable: true}}}}, 0)
	require.NoError(t, err)
	_, err = policies.PutBinding(ctx, policy.Binding{Scope: policy.ScopeExecutor, TargetID: selection.ExecutorID, Executor: &policy.ExecutorPolicy{Mode: policy.ModeRequired, InstallationID: binding.InstallationID, ProviderKey: binding.ProviderKey, CeilingRevisionID: revision.ID, DefaultRevisionID: revision.ID, EligibleRevisionIDs: []string{revision.ID}}}, 0)
	require.NoError(t, err)
	base := t.TempDir()
	require.NoError(t, os.Chmod(base, 0o700))
	manager := NewManager(policies, providers, base)
	t.Cleanup(func() { require.NoError(t, manager.Close()) })
	prepared, err := manager.Prepare(ctx, PrepareRequest{Selection: selection, SessionID: "session", ExecutionID: "execution", Generation: 1, WorkDir: work, Arguments: []string{"/bin/true"}})
	require.NoError(t, err)
	// Any contained test process is reaped by its own cleanup before this one.
	t.Cleanup(func() { prepared.startDispatched = false; _ = prepared.Close() })
	return ctx, manager, prepared
}
