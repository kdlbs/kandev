package sandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	contract "github.com/kandev/kandev/internal/common/sandbox"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func approvalStoreFixture(t *testing.T, database *sqlx.DB, protocol ...uint32) (*Service, *Attempt, string) {
	t.Helper()
	policy := policyFixture(t)
	return approvalPolicyFixture(t, database, policy, policy, protocol...)
}

func approvalPolicyFixture(t *testing.T, database *sqlx.DB, policy, ceiling Policy, protocol ...uint32) (*Service, *Attempt, string) {
	t.Helper()
	owner := &AttemptOwner{SupervisorPID: 100, SupervisorBirth: "supervisor-birth", ChildPID: 101, ChildBirth: "child-birth", ProviderSessionID: "provider-session", AgentctlIdentity: "runtime"}
	return approvalPolicyFixtureWithOwner(t, database, policy, ceiling, owner, protocol...)
}

func approvalPolicyFixtureWithOwner(t *testing.T, database *sqlx.DB, policy, ceiling Policy, owner *AttemptOwner, protocol ...uint32) (*Service, *Attempt, string) {
	t.Helper()
	ctx := operatorContext(t)
	service, err := NewService(database, true, nil)
	require.NoError(t, err)
	service.SetTargetResolver(func(context.Context, string, string) (TargetScope, error) { return TargetScope{OrgID: "org"}, nil })
	service.SetSessionAuthorizer(func(ctx context.Context, sessionID string) error {
		identity, ok := authn.IdentityFromContext(ctx)
		if !ok || identity.OrgID != "org" || sessionID != "session" {
			return ErrNotFound
		}
		return nil
	})
	file := filepath.Join(policy.Grants.Filesystem[0].Path, "file")
	require.NoError(t, os.WriteFile(file, []byte("fixture"), 0600))
	revision, err := service.Publish(ctx, policy, 0)
	require.NoError(t, err)
	ceilingRevision := revision
	if ceiling.ID != policy.ID {
		ceilingRevision, err = service.Publish(ctx, ceiling, 0)
		require.NoError(t, err)
	}
	_, err = service.PutBinding(ctx, Binding{Scope: ScopeExecutor, TargetID: "local", Executor: &ExecutorPolicy{Mode: ModeRequired, InstallationID: policy.InstallationID, ProviderKey: policy.ProviderKey, CeilingRevisionID: ceilingRevision.ID, DefaultRevisionID: revision.ID, EligibleRevisionIDs: []string{revision.ID}}}, 0)
	require.NoError(t, err)
	selection := SelectionContext{OrgID: "org", ExecutorID: "local"}
	resolved, err := service.Resolve(ctx, selection)
	require.NoError(t, err)
	content := []byte("fixture")
	digest := sha256.Sum256(content)
	runtimeDigest := hex.EncodeToString(digest[:])
	files, err := contract.MaterializeRuntime(ctx, testutil.PrivateTempDir(t), content, runtimeDigest, nil, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, files.Close()) })
	launch := &contract.Launch{Version: 1, AttemptID: "approval-attempt", Generation: 1, PolicyDigest: revision.Digest, PackageDigest: strings.Repeat("b", 64), Root: files.Root, Prefix: []string{files.Executable}, Digests: files.Digests}
	provider := AttemptProvider{PluginID: "plugin", InstallationID: policy.InstallationID, Key: policy.ProviderKey, Version: "1", RuntimeVersion: "1", PackageDigest: launch.PackageDigest, RuntimeDigest: runtimeDigest}
	if len(protocol) > 0 {
		provider.ProtocolMajor = protocol[0]
	}
	attempt, err := service.CaptureAttempt(ctx, CaptureRequest{Selection: selection, Resolved: resolved, SessionID: "session", ExecutionID: "execution", WorkDir: policy.Grants.Filesystem[0].Path, Launch: launch, Provider: provider})
	require.NoError(t, err)
	attempt, err = service.TransitionAttempt(ctx, "org", attempt.ID, attempt.Version, AttemptStarting, nil)
	require.NoError(t, err)
	attempt, err = service.TransitionAttempt(ctx, "org", attempt.ID, attempt.Version, AttemptRunning, owner)
	require.NoError(t, err)
	return service, attempt, file
}
