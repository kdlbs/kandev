package automation

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

func subscribeAutomationChanged(t *testing.T, eventBus bus.EventBus) <-chan *bus.Event {
	t.Helper()
	ch := make(chan *bus.Event, 32)
	_, err := eventBus.Subscribe(events.AutomationChanged, func(_ context.Context, event *bus.Event) error {
		ch <- event
		return nil
	})
	require.NoError(t, err)
	return ch
}

func requireAutomationChanged(t *testing.T, ch <-chan *bus.Event, workspaceID, automationID string) {
	t.Helper()
	select {
	case event := <-ch:
		require.Equal(t, map[string]any{
			"workspace_id": workspaceID, "automation_id": automationID,
		}, event.Data)
	case <-time.After(2 * time.Second):
		t.Fatalf("no automation.changed event for %s/%s", workspaceID, automationID)
	}
}

func requireNoAutomationChanged(t *testing.T, ch <-chan *bus.Event) {
	t.Helper()
	select {
	case event := <-ch:
		t.Fatalf("unexpected automation.changed event: %#v", event.Data)
	default:
	}
}

type failingPublishBus struct {
	bus.EventBus
}

func (failingPublishBus) Publish(context.Context, string, *bus.Event) error {
	return errors.New("publish failed")
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedDefinitionLifecyclePublishesOncePerCommittedWrite(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	ctx := context.Background()
	ch := subscribeAutomationChanged(t, svc.eventBus)

	created, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{
		WorkspaceID: "ws-changed", Name: "Initial", AgentProfileID: "agent-1", ExecutorProfileID: "exec-1",
		Triggers: []CreateTriggerSpec{{
			Type: TriggerTypeManual, Config: json.RawMessage(`{}`), Enabled: true,
		}},
	})
	require.NoError(t, err)
	require.True(t, created.Enabled)
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	renamed := "Renamed"
	_, err = svc.UpdateAutomation(ctx, created.ID, &UpdateAutomationRequest{Name: &renamed})
	require.NoError(t, err)
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	invalid := ContinuationPolicy("invalid-policy")
	_, err = svc.UpdateAutomation(ctx, created.ID, &UpdateAutomationRequest{ContinuationPolicy: &invalid})
	require.Error(t, err)
	requireNoAutomationChanged(t, ch)

	require.NoError(t, svc.DisableAutomation(ctx, created.ID))
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	require.NoError(t, svc.EnableAutomation(ctx, created.ID))
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	added, err := svc.AddTrigger(ctx, &AddTriggerRequest{
		AutomationID: created.ID, Type: TriggerTypeManual, Config: json.RawMessage(`{}`), Enabled: true,
	})
	require.NoError(t, err)
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	disabled := false
	require.NoError(t, svc.UpdateTrigger(ctx, added.ID, &UpdateTriggerRequest{Enabled: &disabled}))
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	require.NoError(t, svc.DeleteTrigger(ctx, added.ID))
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)

	require.NoError(t, svc.DeleteAutomation(ctx, created.ID))
	requireAutomationChanged(t, ch, "ws-changed", created.ID)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedDeletesByWorkspacePublishesEachAutomation(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	ctx := context.Background()
	workspaceID := "ws-workspace-delete"
	for _, name := range []string{"One", "Two"} {
		require.NoError(t, svc.store.CreateAutomation(ctx, &Automation{
			WorkspaceID: workspaceID, Name: name, Enabled: true, MaxConcurrentRuns: 1,
		}))
	}
	require.NoError(t, svc.store.CreateAutomation(ctx, &Automation{
		WorkspaceID: "ws-other", Name: "Other", Enabled: true, MaxConcurrentRuns: 1,
	}))
	ch := subscribeAutomationChanged(t, svc.eventBus)

	deleted, err := svc.DeleteAutomationsByWorkspace(ctx, workspaceID)
	require.NoError(t, err)
	require.Equal(t, 2, deleted)
	seen := map[string]bool{}
	for range 2 {
		select {
		case event := <-ch:
			data, ok := event.Data.(map[string]any)
			require.True(t, ok)
			require.Len(t, data, 2)
			require.Equal(t, workspaceID, data["workspace_id"])
			seen[data["automation_id"].(string)] = true
		case <-time.After(2 * time.Second):
			t.Fatal("missing automation.changed event for workspace delete")
		}
	}
	require.Len(t, seen, 2)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedManagedScheduleWritesAndReplays(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	svc.SetManagedConversationDestinationResolver(managedScheduleResolverFake{})
	ctx := context.Background()
	ch := subscribeAutomationChanged(t, svc.eventBus)
	schedule := managedScheduleFixture()

	created, replayed, err := svc.CreateManagedConversationSchedule(ctx, "install-owner", "coordinator", schedule, "op-create", "digest-create")
	require.NoError(t, err)
	require.False(t, replayed)
	requireAutomationChanged(t, ch, "ws-1", schedule.ID)
	requireNoAutomationChanged(t, ch)

	replayedCreated, replayed, err := svc.CreateManagedConversationSchedule(ctx, "install-owner", "coordinator", schedule, "op-create", "digest-create")
	require.NoError(t, err)
	require.True(t, replayed)
	require.Equal(t, created.ID, replayedCreated.ID)
	requireNoAutomationChanged(t, ch)

	updatedInput := created
	updatedInput.Name = "Updated daily brief"
	updatedInput.ResourceRevision = created.ResourceRevision
	updated, replayed, err := svc.UpdateManagedConversationSchedule(ctx, "install-owner", "coordinator", "ws-1", created.ID, created.ResourceRevision, updatedInput, "op-update", "digest-update")
	require.NoError(t, err)
	require.False(t, replayed)
	requireAutomationChanged(t, ch, "ws-1", schedule.ID)
	requireNoAutomationChanged(t, ch)

	_, replayed, err = svc.UpdateManagedConversationSchedule(ctx, "install-owner", "coordinator", "ws-1", created.ID, created.ResourceRevision, updatedInput, "op-update", "digest-update")
	require.NoError(t, err)
	require.True(t, replayed)
	requireNoAutomationChanged(t, ch)

	_, replayed, err = svc.SetManagedConversationScheduleEnabled(ctx, "install-owner", "ws-1", created.ID, updated.ResourceRevision, false, "op-pause", "digest-pause")
	require.NoError(t, err)
	require.False(t, replayed)
	requireAutomationChanged(t, ch, "ws-1", schedule.ID)
	requireNoAutomationChanged(t, ch)

	_, replayed, err = svc.SetManagedConversationScheduleEnabled(ctx, "install-owner", "ws-1", created.ID, updated.ResourceRevision, false, "op-pause", "digest-pause")
	require.NoError(t, err)
	require.True(t, replayed)
	requireNoAutomationChanged(t, ch)

	_, err = svc.DeleteManagedConversationSchedule(ctx, "install-owner", "ws-1", created.ID, updated.ResourceRevision+1, "op-delete", "digest-delete")
	require.NoError(t, err)
	requireAutomationChanged(t, ch, "ws-1", schedule.ID)
	requireNoAutomationChanged(t, ch)

	_, err = svc.DeleteManagedConversationSchedule(ctx, "install-owner", "ws-1", created.ID, updated.ResourceRevision+1, "op-delete", "digest-delete")
	require.NoError(t, err)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedDeleteRunAndDeleteAllRuns(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	ctx := context.Background()
	automation := &Automation{WorkspaceID: "ws-runs", Name: "Run history", Enabled: true, MaxConcurrentRuns: 1}
	require.NoError(t, svc.store.CreateAutomation(ctx, automation))
	ch := subscribeAutomationChanged(t, svc.eventBus)

	run := &AutomationRun{
		AutomationID: automation.ID, TriggerType: TriggerTypeManual, Status: RunStatusSucceeded,
	}
	require.NoError(t, svc.store.CreateRun(ctx, run))
	require.NoError(t, svc.DeleteRun(ctx, run.ID))
	requireAutomationChanged(t, ch, "ws-runs", automation.ID)
	requireNoAutomationChanged(t, ch)

	for i := range 2 {
		require.NoError(t, svc.store.CreateRun(ctx, &AutomationRun{
			ID: "run-" + string(rune('a'+i)), AutomationID: automation.ID,
			TriggerType: TriggerTypeManual, Status: RunStatusSucceeded,
		}))
	}
	require.NoError(t, svc.DeleteAllRuns(ctx, automation.ID))
	requireAutomationChanged(t, ch, "ws-runs", automation.ID)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedDisableByAgentProfilePublishesEachDisabledAutomation(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	ctx := context.Background()
	first := &Automation{WorkspaceID: "ws-first", Name: "First", AgentProfileID: "profile-remove", Enabled: true, MaxConcurrentRuns: 1}
	second := &Automation{WorkspaceID: "ws-second", Name: "Second", AgentProfileID: "profile-remove", Enabled: true, MaxConcurrentRuns: 1}
	other := &Automation{WorkspaceID: "ws-other", Name: "Other", AgentProfileID: "profile-keep", Enabled: true, MaxConcurrentRuns: 1}
	for _, a := range []*Automation{first, second, other} {
		require.NoError(t, svc.store.CreateAutomation(ctx, a))
	}
	ch := subscribeAutomationChanged(t, svc.eventBus)

	bindings, err := svc.DisableByAgentProfile(ctx, "profile-remove")
	require.NoError(t, err)
	require.Len(t, bindings, 2)
	requireAutomationChanged(t, ch, "ws-first", first.ID)
	requireAutomationChanged(t, ch, "ws-second", second.ID)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedDeleteFailureAfterDisablePublishesOnce(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	ctx := context.Background()
	automation := &Automation{
		WorkspaceID: "ws-delete-partial", Name: "Delete partial", Enabled: true, MaxConcurrentRuns: 1,
	}
	require.NoError(t, svc.store.CreateAutomation(ctx, automation))
	run := &AutomationRun{
		AutomationID: automation.ID, TriggerType: TriggerTypeManual, Status: RunStatusTaskCreated,
		TaskID: "delete-partial-task", SessionID: "delete-partial-session", TurnID: "delete-partial-turn",
	}
	require.NoError(t, svc.store.CreateRun(ctx, run))
	stopErr := errors.New("stop failed")
	svc.SetRunStopper(runStopperStub{err: stopErr})
	ch := subscribeAutomationChanged(t, svc.eventBus)

	err := svc.DeleteAutomation(ctx, automation.ID)
	require.ErrorIs(t, err, stopErr)
	stored, getErr := svc.store.GetAutomation(ctx, automation.ID)
	require.NoError(t, getErr)
	require.NotNil(t, stored)
	require.False(t, stored.Enabled)
	requireAutomationChanged(t, ch, "ws-delete-partial", automation.ID)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedCreateTriggerFailurePublishesRemainingAutomation(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	ctx := context.Background()
	_, err := svc.store.db.ExecContext(ctx,
		`CREATE TRIGGER reject_automation_trigger_insert BEFORE INSERT ON automation_triggers
		BEGIN SELECT RAISE(ABORT, 'trigger insert failed'); END`)
	require.NoError(t, err)
	ch := subscribeAutomationChanged(t, svc.eventBus)

	created, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{
		WorkspaceID: "ws-create-partial", Name: "Create partial",
		Triggers: []CreateTriggerSpec{{Type: TriggerTypeManual, Config: json.RawMessage(`{}`), Enabled: true}},
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	requireAutomationChanged(t, ch, "ws-create-partial", created.ID)
	requireNoAutomationChanged(t, ch)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
func TestAutomationChangedPublishFailureNeverFailsTheWrite(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	svc.eventBus = failingPublishBus{EventBus: svc.eventBus}
	ctx := context.Background()

	created, err := svc.CreateAutomation(ctx, &CreateAutomationRequest{
		WorkspaceID: "ws-publish-fail", Name: "Publish failure",
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	renamed := "Renamed"
	_, err = svc.UpdateAutomation(ctx, created.ID, &UpdateAutomationRequest{Name: &renamed})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteAutomation(ctx, created.ID))
}
