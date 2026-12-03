package sandbox

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/mcp/scope"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSandboxApprovalStoreSQLite(t *testing.T) { testApprovalStore(t, sqlitePolicyDB(t)) }
func TestSandboxApprovalStorePostgres(t *testing.T) {
	testApprovalStore(t, testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t)))
}

func testApprovalStore(t *testing.T, database *sqlx.DB) {
	t.Helper()
	service, attempt, file := approvalStoreFixture(t, database)
	ctx := operatorContext(t)
	operation := ApprovalOperation{RequestID: "request", ProviderSessionID: "provider-session", ChildPID: 101, Access: "read", Target: file}
	approval, err := service.RecordApproval(ctx, "org", attempt.ID, operation, strings.Repeat("a", 64), time.Now().Add(30*time.Second))
	require.NoError(t, err)
	duplicate, err := service.RecordApproval(ctx, "org", attempt.ID, operation, strings.Repeat("a", 64), time.Now().Add(40*time.Second))
	require.NoError(t, err)
	require.Equal(t, approval, duplicate)
	_, err = service.RecordApproval(ctx, "org", attempt.ID, operation, strings.Repeat("b", 64), time.Now().Add(30*time.Second))
	require.ErrorIs(t, err, ErrConflict)
	_, err = service.DecideApproval(ctx, attempt.ID, operation.RequestID, approval.Version, "allow_once")
	require.Error(t, err, "no live callback guard must refuse grants")
	service.SetApprovalGuard(func(context.Context, *Attempt, *Approval) error { return nil })
	for _, caller := range []context.Context{
		authn.WithIdentity(t.Context(), authn.Identity{UserID: "agent", OrgID: "org", Role: authn.RoleAdmin, TokenID: "pat"}),
		scope.WithPrincipal(ctx, scope.Principal{CallerTaskID: "task", CallerSessionID: "session"}),
	} {
		_, err = service.DecideApproval(caller, attempt.ID, operation.RequestID, approval.Version, "allow_once")
		require.ErrorIs(t, err, ErrAuthority)
	}
	decided, err := service.DecideApproval(ctx, attempt.ID, operation.RequestID, approval.Version, "allow_once")
	require.NoError(t, err)
	require.Equal(t, ApprovalApproved, decided.State)
	require.Equal(t, "operator", decided.OperatorID)
	_, err = service.DecideApproval(ctx, attempt.ID, operation.RequestID, approval.Version, "deny")
	require.ErrorIs(t, err, ErrConflict)
	claimed, err := service.ClaimApproval(ctx, "org", attempt.ID, operation.RequestID, decided.Version)
	require.NoError(t, err)
	require.Equal(t, ApprovalResponding, claimed.State)
	_, err = service.ClaimApproval(ctx, "org", attempt.ID, operation.RequestID, claimed.Version)
	require.Error(t, err, "approval cannot be replayed")
	operation.RequestID = "outside"
	operation.Target = filepath.Join(t.TempDir(), "foreign")
	operation.Access = "write"
	_, err = service.RecordApproval(ctx, "org", attempt.ID, operation, strings.Repeat("a", 64), time.Now().Add(30*time.Second))
	require.Error(t, err)
	operation.RequestID = "foreign-session"
	operation.Target = file
	operation.ProviderSessionID = "another"
	_, err = service.RecordApproval(ctx, "org", attempt.ID, operation, strings.Repeat("a", 64), time.Now().Add(30*time.Second))
	require.Error(t, err)
	retained, err := service.ReadAttempt(ctx, "org", attempt.ID)
	require.NoError(t, err)
	require.Equal(t, attempt.Snapshot, retained.Snapshot, "approval must not change the policy")
}
