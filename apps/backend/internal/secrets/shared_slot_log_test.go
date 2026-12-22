package secrets

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
)

type failingSharedUseStore struct {
	*sqliteStore
	err error
}

func (s *failingSharedUseStore) InsertSharedSecretUse(ctx context.Context, use *SharedSecretUse) error {
	if s.err != nil {
		return s.err
	}
	return s.sqliteStore.InsertSharedSecretUse(ctx, use)
}

func newObservedSharedService(t *testing.T, store SecretStore, roles map[string]authz.WorkspaceRole) (*Service, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zap.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	svc := NewService(NewUserVisibleStore(store), log)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(sharedAuthorityForRoles(roles))
	return svc, logs
}

func requireNoSharedTargetInLogs(t *testing.T, logs *observer.ObservedLogs, secretID string) {
	t.Helper()
	for _, entry := range logs.All() {
		require.NotContains(t, entry.Message, secretID)
		for key, value := range entry.ContextMap() {
			require.NotEqual(t, "secret_id", key)
			require.NotContains(t, fmt.Sprint(value), secretID)
		}
	}
}

func TestSharedSlotDeliveryLogsRedactTargetAndKeepExposureRecord(t *testing.T) {
	raw := newTestSQLiteStore(t)
	store := &failingSharedUseStore{sqliteStore: raw}
	svc, logs := newObservedSharedService(t, store, map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "collab": authz.WorkspaceRoleCollaborator,
	})
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "SLOT_KEY", "value", UsePolicyCollaborators)
	value, err := svc.ResolveWorkspaceValue(sharedTestContext("collab"), WorkspaceSecretUse{
		TaskID: "task-1", SessionID: "session-1", AutomationRunID: "run-1", EnvKey: "SLOT_KEY", ActorUserID: "collab",
	}, item.ID, "ws-1")
	require.NoError(t, err)
	require.Equal(t, "value", value)
	require.Equal(t, 1, usageCount(t, raw, item.ID), "restricted exposure accounting must remain recorded")
	require.NotEmpty(t, logs.All())
	requireNoSharedTargetInLogs(t, logs, item.ID)
}

func TestSharedUseRecordingFailureIsRedactedAndBlocksRelease(t *testing.T) {
	raw := newTestSQLiteStore(t)
	store := &failingSharedUseStore{sqliteStore: raw, err: errors.New("usage insert failed for secret target")}
	svc, logs := newObservedSharedService(t, store, map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner,
	})
	item := createSharedSecret(t, svc, sharedTestContext("owner"), "ws-1", "SLOT_KEY", "value", UsePolicyOwner)
	store.err = fmt.Errorf("usage insert failed for target %s", item.ID)
	value, err := svc.ResolveWorkspaceValue(sharedTestContext("owner"), WorkspaceSecretUse{
		TaskID: "task-1", SessionID: "session-1", EnvKey: "SLOT_KEY", ActorUserID: "owner",
	}, item.ID, "ws-1")
	require.Error(t, err)
	require.Empty(t, value)
	require.NotContains(t, err.Error(), item.ID)
	require.Equal(t, 0, usageCount(t, raw, item.ID))
	requireNoSharedTargetInLogs(t, logs, item.ID)

	err = svc.RecordSharedSecretUse(sharedTestContext("owner"), WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "SLOT_KEY", ActorUserID: "owner",
	}, item.ID, "ws-1")
	require.Error(t, err)
	require.NotContains(t, err.Error(), item.ID)
	requireNoSharedTargetInLogs(t, logs, item.ID)

	const missingTarget = "shared-missing-target-synthetic"
	value, err = svc.ResolveWorkspaceValue(sharedTestContext("owner"), WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "SLOT_KEY", ActorUserID: "owner",
	}, missingTarget, "ws-1")
	require.ErrorIs(t, err, ErrNotFound)
	require.Empty(t, value)
	require.NotContains(t, err.Error(), missingTarget)
	requireNoSharedTargetInLogs(t, logs, missingTarget)
}
