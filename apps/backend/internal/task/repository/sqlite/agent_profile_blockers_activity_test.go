package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-AGENTS-PROFILE-DELETE-WORKSPACES-001.6, AC-AGENTS-PROFILE-DELETE-WORKSPACES-003.1
func TestAgentProfileBlockersReportActivity(t *testing.T) {
	f := seedAutomationOriginFixture(t)
	ctx := context.Background()
	const profileID = "agent-profile-activity"

	addSession := func(id, taskID, usedProfile string, state models.TaskSessionState, updatedAt time.Time) {
		t.Helper()
		if err := f.repo.CreateTaskSession(ctx, &models.TaskSession{
			ID:             id,
			TaskID:         taskID,
			AgentProfileID: usedProfile,
			State:          state,
			UpdatedAt:      updatedAt,
		}); err != nil {
			t.Fatalf("CreateTaskSession(%s): %v", id, err)
		}
	}
	addTask := func(id, title string) {
		t.Helper()
		if err := f.repo.CreateTask(ctx, &models.Task{
			ID:          id,
			WorkspaceID: autoOriginWorkspaceID,
			Title:       title,
			State:       "BACKLOG",
			Priority:    "medium",
			Origin:      models.TaskOriginManual,
		}); err != nil {
			t.Fatalf("CreateTask(%s): %v", id, err)
		}
	}
	activityTime := func(day int) time.Time {
		t.Helper()
		return time.Date(2026, time.September, day, 9, 0, 0, 0, time.UTC)
	}

	addSession("target-created", f.boardTaskID, profileID, models.TaskSessionStateCreated, activityTime(20))
	addSession("target-waiting", f.boardTaskID, profileID, models.TaskSessionStateWaitingForInput, activityTime(25))
	addSession("other-running", f.boardTaskID, "other-profile", models.TaskSessionStateRunning, activityTime(22))
	addSession("target-waiting-quick", f.quickTaskID, profileID, models.TaskSessionStateWaitingForInput, activityTime(17))
	addSession("other-starting-quick", f.quickTaskID, "other-profile", models.TaskSessionStateStarting, activityTime(18))
	addTask("t-waiting-only", "waiting only")
	addSession("target-waiting-only", "t-waiting-only", profileID, models.TaskSessionStateWaitingForInput, activityTime(19))
	addTask("t-created-only", "created only")
	addSession("target-created-only", "t-created-only", profileID, models.TaskSessionStateCreated, activityTime(18))

	addTask("t-only-other-profile", "other profile only")
	addSession("other-only-running", "t-only-other-profile", "other-profile", models.TaskSessionStateRunning, activityTime(26))

	blockers, err := f.repo.GetActiveTaskInfoByAgentProfile(ctx, profileID)
	if err != nil {
		t.Fatalf("GetActiveTaskInfoByAgentProfile: %v", err)
	}
	encoded, err := json.Marshal(blockers)
	if err != nil {
		t.Fatalf("marshal blockers: %v", err)
	}
	var got []struct {
		TaskID       string    `json:"task_id"`
		IsEphemeral  bool      `json:"is_ephemeral"`
		SessionState string    `json:"session_state"`
		LastActiveAt time.Time `json:"last_active_at"`
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("unmarshal blockers: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("expected only the four tasks using the profile, got %+v", got)
	}
	byTask := make(map[string]struct {
		IsEphemeral  bool
		SessionState string
		LastActiveAt time.Time
	}, len(got))
	for _, info := range got {
		byTask[info.TaskID] = struct {
			IsEphemeral  bool
			SessionState string
			LastActiveAt time.Time
		}{info.IsEphemeral, info.SessionState, info.LastActiveAt}
	}
	if len(byTask) != 4 {
		t.Fatalf("expected only the four tasks using the profile, got %+v", got)
	}
	if info, ok := byTask[f.boardTaskID]; !ok || info.IsEphemeral || info.SessionState != "RUNNING" || !info.LastActiveAt.Equal(activityTime(25)) {
		t.Fatalf("board task activity = %+v, want RUNNING at %s", info, activityTime(25))
	}
	if info, ok := byTask[f.quickTaskID]; !ok || !info.IsEphemeral || info.SessionState != "STARTING" || !info.LastActiveAt.Equal(activityTime(18)) {
		t.Fatalf("quick task activity = %+v, want STARTING at %s", info, activityTime(18))
	}
	if info, ok := byTask["t-waiting-only"]; !ok || info.SessionState != "WAITING_FOR_INPUT" || !info.LastActiveAt.Equal(activityTime(19)) {
		t.Fatalf("waiting task activity = %+v, want WAITING_FOR_INPUT at %s", info, activityTime(19))
	}
	if info, ok := byTask["t-created-only"]; !ok || info.SessionState != "CREATED" || !info.LastActiveAt.Equal(activityTime(18)) {
		t.Fatalf("created task activity = %+v, want CREATED at %s", info, activityTime(18))
	}
}
