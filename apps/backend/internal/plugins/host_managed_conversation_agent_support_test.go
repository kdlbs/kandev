package plugins

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	pluginstore "github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func newManagedAgentSupportHost(t *testing.T) (pluginsdk.ManagedAgentConversationManager, *managedInputServiceFake, string) {
	t.Helper()
	connection, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = connection.Close() })
	commandStore, err := state.NewCommandStore(db.NewPool(connection, connection))
	require.NoError(t, err)
	record := &pluginstore.Record{
		Manifest: manifest.Manifest{ID: "coordinator", Capabilities: manifest.Capabilities{
			APIRead: []string{"managed_agent_conversations"}, APIWrite: []string{"managed_agent_conversations"},
		}},
		InstallationID: "installation-one", Status: StatusActive,
	}
	registry := NewRegistry()
	registry.Add(record)
	svc := NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, testLogger(t))
	require.NoError(t, svc.SetPluginsDir(t.TempDir()))
	svc.SetExactCommandStore(commandStore)
	t.Cleanup(func() { _ = svc.Close() })
	digest := ManifestCapabilityDigest(record.Manifest)
	_, err = svc.approvalGrant(record.InstallationID, "workspace-one", 1, digest, []string{
		"host.v2.read:managed_agent_conversations", "host.v2.write:managed_agent_conversations",
	}, "human", "grant", "approval-one")
	require.NoError(t, err)
	managed := newManagedInputServiceFake()
	svc.SetManagedAgentConversations(managed)
	host := svc.hostForPlugin(record.ID).(pluginsdk.ExactHost)
	return host.ManagedAgentConversations(), managed, digest
}

// @covers AC-AGENTS-MANAGED-TOOL-POLICY-002.4
func TestManagedConversationHostRejectsUnsupportedAgent(t *testing.T) {
	manager, managed, digest := newManagedAgentSupportHost(t)
	ctx := context.Background()
	const reason = "agent_unsupported_for_managed_conversation"

	ensureSpec := pluginsdk.ManagedAgentConversationSpec{
		RequestID: "ensure-request", IdempotencyKey: "ensure-key", WorkspaceID: "workspace-one",
		InstanceKey: "lead", ApprovalRevision: 1, ManifestDigest: digest,
		AgentProfileID: "unsupported-profile",
	}
	managed.ensureErr = taskservice.ErrManagedAgentUnsupported

	refused, descriptor, err := manager.Ensure(ctx, ensureSpec)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.CommandUnsupported, refused.Status)
	require.Equal(t, reason, refused.Reason)
	require.NotNil(t, refused.Receipt)
	require.Empty(t, descriptor)

	replayed, _, err := manager.Ensure(ctx, ensureSpec)
	require.NoError(t, err)
	require.Equal(t, refused.Status, replayed.Status)
	require.Equal(t, refused.Reason, replayed.Reason)

	managed.ensureErr = nil
	ensureSpec.RequestID, ensureSpec.IdempotencyKey = "ensure-supported-request", "ensure-supported-key"
	ensured, conversation, err := manager.Ensure(ctx, ensureSpec)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.CommandApplied, ensured.Status)
	require.NotEmpty(t, conversation.TaskID)

	managed.enqueueErr = taskservice.ErrManagedAgentUnsupported
	input := pluginsdk.ManagedAgentInputEnqueue{
		RequestID: "enqueue-request", IdempotencyKey: "enqueue-key", WorkspaceID: "workspace-one",
		InstanceKey: "lead", ExpectedConversationRevision: conversation.Revision,
		ApprovalRevision: 1, ManifestDigest: digest, OccurrenceKey: "human-turn-one",
		Origin: pluginsdk.ManagedAgentInputHuman, Payload: "Please inspect the latest run.",
	}
	refusedInput, receipt, err := manager.EnqueueInput(ctx, input)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.CommandUnsupported, refusedInput.Status)
	require.Equal(t, reason, refusedInput.Reason)
	require.Empty(t, receipt)

	replayedInput, replayReceipt, err := manager.EnqueueInput(ctx, input)
	require.NoError(t, err)
	require.Equal(t, refusedInput.Status, replayedInput.Status)
	require.Equal(t, refusedInput.Reason, replayedInput.Reason)
	require.Empty(t, replayReceipt)
	require.Zero(t, managed.inputCount())

	managed.enqueueErr = nil
	managed.dispatchErr = taskservice.ErrManagedAgentUnsupported
	dispatch := pluginsdk.ManagedAgentConversationDispatch{
		RequestID: "dispatch-request", IdempotencyKey: "dispatch-key", WorkspaceID: "workspace-one",
		InstanceKey: "lead", ExpectedConversationRevision: conversation.Revision,
		ApprovalRevision: 1, ManifestDigest: digest, OccurrenceKey: "immediate-one",
		Origin: pluginsdk.ManagedAgentInputAutomation, Payload: "Run now",
	}
	refusedDispatch, _, _, err := manager.Dispatch(ctx, dispatch)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.CommandUnsupported, refusedDispatch.Status)
	require.Equal(t, reason, refusedDispatch.Reason)
}
