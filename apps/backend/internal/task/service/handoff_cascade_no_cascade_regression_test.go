package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

func TestDeleteTaskTree_NoCascadeArchivedInheritedChildrenSQLite(t *testing.T) {
	for _, withMarker := range []bool{false, true} {
		name := "without orphan marker"
		if withMarker {
			name = "with orphan marker"
		}
		t.Run(name, func(t *testing.T) {
			taskService, bus, repo := createTestService(t)
			ctx := context.Background()
			const rootID = "delete-archived-root"
			const childID = "delete-archived-child"
			workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, rootID)
			child := inheritParentChildTask(childID, rootID, workspaceID, workflowID)
			archivedAt := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
			child.ArchivedAt = &archivedAt
			if withMarker {
				workspace := child.Metadata["workspace"].(map[string]interface{})
				workspace[orphanedWorkspaceKey] = true
				workspace[orphanedReasonWorkspaceKey] = orphanedReasonParentArchived
				workspace[orphanedParentIDKey] = rootID
				workspace[orphanedAtKey] = archivedAt.Format(time.RFC3339Nano)
			}
			if err := repo.CreateTask(ctx, child); err != nil {
				t.Fatalf("CreateTask(child): %v", err)
			}
			if _, err := repo.DB().ExecContext(ctx,
				`UPDATE tasks SET archived_at = ? WHERE id = ?`, archivedAt, childID); err != nil {
				t.Fatalf("archive child: %v", err)
			}

			handoff := NewHandoffService(repo, repo, nil, nil, nil, nil)
			handoff.SetTaskEventPublisher(taskService)
			if _, err := handoff.DeleteTaskTree(ctx, rootID, false); err != nil {
				t.Fatalf("DeleteTaskTree: %v", err)
			}

			got, err := repo.GetTask(ctx, childID)
			if err != nil {
				t.Fatalf("GetTask(child): %v", err)
			}
			if got == nil || got.ArchivedAt == nil || !got.ArchivedAt.Equal(archivedAt) {
				t.Fatalf("archived child = %#v, want the archived row preserved", got)
			}
			if got.ParentID != "" {
				t.Fatalf("child parent_id = %q, want empty root parent", got.ParentID)
			}
			workspace := got.Metadata["workspace"].(map[string]interface{})
			if workspace["mode"] != workspaceModeSharedGroup {
				t.Fatalf("child workspace mode = %#v, want %q", workspace["mode"], workspaceModeSharedGroup)
			}
			for _, key := range []string{
				orphanedWorkspaceKey, orphanedReasonWorkspaceKey, orphanedParentIDKey, orphanedAtKey,
			} {
				if _, ok := workspace[key]; ok {
					t.Errorf("child workspace[%q] = %#v, want key cleared", key, workspace[key])
				}
			}
			assertTaskUpdatedHasNullParent(t, bus.GetPublishedEvents(), childID)
		})
	}
}

func TestDeleteTaskTree_NoCascadeConflictRestoresOnlyChildrenChangedByDelete(t *testing.T) {
	taskService, _, repo := createTestService(t)
	ctx := context.Background()
	const rootID = "delete-conflict-root"
	const firstChildID = "delete-conflict-first-child"
	const competingChildID = "delete-conflict-competing-child"
	workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, rootID)
	marker := map[string]interface{}{
		"mode":                          workspaceModeInheritParent,
		orphanedWorkspaceKey:            true,
		orphanedReasonWorkspaceKey:      orphanedReasonParentArchived,
		orphanedParentIDKey:             rootID,
		orphanedAtKey:                   "2026-10-23T12:00:00Z",
		"existing_workspace_preference": "preserve-me",
	}
	for _, child := range []*models.Task{
		inheritParentChildTask(firstChildID, rootID, workspaceID, workflowID),
		inheritParentChildTask(competingChildID, rootID, workspaceID, workflowID),
	} {
		child.Metadata["workspace"] = map[string]interface{}{}
		for key, value := range marker {
			child.Metadata["workspace"].(map[string]interface{})[key] = value
		}
		if err := repo.CreateTask(ctx, child); err != nil {
			t.Fatalf("CreateTask(%s): %v", child.ID, err)
		}
	}
	for id, createdAt := range map[string]time.Time{
		firstChildID:     time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC),
		competingChildID: time.Date(2026, 10, 23, 11, 0, 0, 0, time.UTC),
	} {
		if _, err := repo.DB().ExecContext(ctx, `UPDATE tasks SET created_at = ? WHERE id = ?`, createdAt, id); err != nil {
			t.Fatalf("set %s creation order: %v", id, err)
		}
	}

	competingRepo := &competingNoCascadeWorkspaceWriteRepo{
		Repository:  repo,
		repository:  repo,
		competeOnID: competingChildID,
	}
	handoff := NewHandoffService(competingRepo, competingRepo, nil, nil, nil, nil)
	handoff.SetTaskEventPublisher(taskService)
	_, err := handoff.DeleteTaskTree(ctx, rootID, false)
	var conflict *TaskDeleteChildWorkspaceConflictError
	if !errors.As(err, &conflict) || conflict.ChildID != competingChildID || conflict.Reason != TaskDeleteChildWorkspaceChanged {
		t.Fatalf("DeleteTaskTree error = %v, want workspace conflict for %s", err, competingChildID)
	}

	competing, err := repo.GetTask(ctx, competingChildID)
	if err != nil {
		t.Fatalf("GetTask(competing child): %v", err)
	}
	if competing == nil || competing.ParentID != rootID {
		t.Fatalf("competing child = %#v, want original parent", competing)
	}
	competingWorkspace := competing.Metadata["workspace"].(map[string]interface{})
	if competingWorkspace["mode"] != workspaceModeSharedGroup || competingWorkspace["winner_edit"] != "kept" {
		t.Fatalf("competing child workspace = %#v, want competing edit preserved", competingWorkspace)
	}
	first, err := repo.GetTask(ctx, firstChildID)
	if err != nil {
		t.Fatalf("GetTask(first child): %v", err)
	}
	if first == nil || first.ParentID != rootID {
		t.Fatalf("first child = %#v, want its original parent", first)
	}
	if got := first.Metadata["workspace"]; !reflect.DeepEqual(got, marker) {
		t.Fatalf("first child workspace = %#v, want restored snapshot %#v", got, marker)
	}
}

func TestDeleteTaskTree_NoCascadePublishesExplicitParentDetach(t *testing.T) {
	taskService, bus, repo := createTestService(t)
	ctx := context.Background()
	const rootID = "delete-event-root"
	const childID = "delete-event-child"
	workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, rootID)
	if err := repo.CreateTask(ctx, inheritParentChildTask(childID, rootID, workspaceID, workflowID)); err != nil {
		t.Fatalf("CreateTask(child): %v", err)
	}
	bus.ClearEvents()
	handoff := NewHandoffService(repo, repo, nil, nil, nil, nil)
	handoff.SetTaskEventPublisher(taskService)
	if _, err := handoff.DeleteTaskTree(ctx, rootID, false); err != nil {
		t.Fatalf("DeleteTaskTree: %v", err)
	}
	assertTaskUpdatedHasNullParent(t, bus.GetPublishedEvents(), childID)
}

func TestDeleteTaskTree_NoCascadeKeepsCompetingReparentEvent(t *testing.T) {
	taskService, eventBus, repo := createTestService(t)
	ctx := context.Background()
	const rootID = "delete-reparent-root"
	const competingParentID = "delete-reparent-winner"
	const childID = "delete-reparent-child"
	workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, rootID)
	if err := repo.CreateTask(ctx, inheritParentChildTask(competingParentID, "", workspaceID, workflowID)); err != nil {
		t.Fatalf("CreateTask(competing parent): %v", err)
	}
	child := inheritParentChildTask(childID, rootID, workspaceID, workflowID)
	child.Metadata["workspace"].(map[string]interface{})[models.WorkspaceModeKey] = workspaceModeSharedGroup
	if err := repo.CreateTask(ctx, child); err != nil {
		t.Fatalf("CreateTask(child): %v", err)
	}
	eventBus.ClearEvents()
	competingRepo := &competingNoCascadeWorkspaceWriteRepo{
		Repository:             repo,
		repository:             repo,
		competeReparentChildID: childID,
		competingParentID:      competingParentID,
	}
	handoff := NewHandoffService(competingRepo, competingRepo, nil, nil, nil, nil)
	handoff.SetTaskEventPublisher(taskService)
	if _, err := handoff.DeleteTaskTree(ctx, rootID, false); err != nil {
		t.Fatalf("DeleteTaskTree: %v", err)
	}

	got, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(child): %v", err)
	}
	if got.ParentID != competingParentID {
		t.Fatalf("child parent_id = %q, want competing parent %q", got.ParentID, competingParentID)
	}
	for _, event := range eventBus.GetPublishedEvents() {
		if event.Type != events.TaskUpdated {
			continue
		}
		data, ok := event.Data.(map[string]interface{})
		if !ok || data["task_id"] != childID {
			continue
		}
		if data["parent_id"] != competingParentID {
			t.Fatalf("task.updated parent_id = %#v, want %q", data["parent_id"], competingParentID)
		}
		return
	}
	t.Fatalf("no task.updated event for %s", childID)
}

func TestRestoreNoCascadeChildRestoresParentWhenWorkspaceChanged(t *testing.T) {
	_, _, repo := createTestService(t)
	ctx := context.Background()
	const rootID = "restore-conflict-root"
	const childID = "restore-conflict-child"
	workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, rootID)
	original := inheritParentChildTask(childID, rootID, workspaceID, workflowID)
	original.Metadata["workspace"].(map[string]interface{})[orphanedWorkspaceKey] = true
	original.Metadata["workspace"].(map[string]interface{})[orphanedParentIDKey] = rootID
	if err := repo.CreateTask(ctx, original); err != nil {
		t.Fatalf("CreateTask(child): %v", err)
	}
	snapshot, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(snapshot): %v", err)
	}
	workspace := snapshot.Metadata["workspace"].(map[string]interface{})
	normalizedWorkspace := cloneTaskMetadata(workspace)
	normalizedWorkspace["mode"] = workspaceModeSharedGroup
	clearOrphanedWorkspaceMetadata(normalizedWorkspace)
	landed, err := repo.SetTaskWorkspaceMetadataIfUnchanged(
		ctx, childID, models.ObservedWorkspaceGuard(workspace), normalizedWorkspace,
	)
	if err != nil || !landed {
		t.Fatalf("normalize child workspace: landed=%t err=%v", landed, err)
	}
	if err := repo.ReparentDirectChildrenInWorkspace(ctx, rootID, "", workspaceID); err != nil {
		t.Fatalf("reparent child: %v", err)
	}
	expected, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(expected): %v", err)
	}
	competingEdit := *expected
	competingEdit.Metadata = cloneTaskMetadata(expected.Metadata)
	competingEdit.Metadata["workspace"] = cloneTaskMetadata(expected.Metadata["workspace"].(map[string]interface{}))
	currentWorkspace := competingEdit.Metadata["workspace"].(map[string]interface{})
	currentWorkspace["mode"] = workspaceModeInheritParent
	currentWorkspace["winner_edit"] = "kept"
	encoded, err := json.Marshal(competingEdit.Metadata)
	if err != nil {
		t.Fatalf("marshal competing workspace edit: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx,
		`UPDATE tasks SET metadata = ? WHERE id = ?`, string(encoded), childID); err != nil {
		t.Fatalf("write competing workspace edit: %v", err)
	}

	if err := repo.RestoreNoCascadeChildIfUnchanged(ctx, expected, snapshot, true); err == nil {
		t.Fatal("compensation error = nil, want workspace-change diagnostic")
	}
	got, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(restored): %v", err)
	}
	if got.ParentID != rootID {
		t.Fatalf("child parent_id = %q, want restored parent %q", got.ParentID, rootID)
	}
	gotWorkspace := got.Metadata["workspace"].(map[string]interface{})
	if gotWorkspace["mode"] != workspaceModeInheritParent || gotWorkspace["winner_edit"] != "kept" {
		t.Fatalf("child workspace = %#v, want competing edit preserved", gotWorkspace)
	}
	if gotWorkspace[orphanedWorkspaceKey] != true || gotWorkspace[orphanedParentIDKey] != rootID {
		t.Fatalf("child orphan markers = %#v, want untouched markers restored", gotWorkspace)
	}
}

func TestRestoreNoCascadeChildRestoresWorkspaceWhenParentChanged(t *testing.T) {
	_, _, repo := createTestService(t)
	ctx := context.Background()
	const rootID = "restore-parent-conflict-root"
	const competingParentID = "restore-parent-conflict-winner"
	const childID = "restore-parent-conflict-child"
	workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, rootID)
	competingParent := inheritParentChildTask(competingParentID, "", workspaceID, workflowID)
	if err := repo.CreateTask(ctx, competingParent); err != nil {
		t.Fatalf("CreateTask(competing parent): %v", err)
	}
	original := inheritParentChildTask(childID, rootID, workspaceID, workflowID)
	original.Metadata["workspace"].(map[string]interface{})[orphanedWorkspaceKey] = true
	original.Metadata["workspace"].(map[string]interface{})[orphanedParentIDKey] = rootID
	if err := repo.CreateTask(ctx, original); err != nil {
		t.Fatalf("CreateTask(child): %v", err)
	}
	snapshot, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(snapshot): %v", err)
	}
	workspace := snapshot.Metadata["workspace"].(map[string]interface{})
	normalizedWorkspace := cloneTaskMetadata(workspace)
	normalizedWorkspace[models.WorkspaceModeKey] = workspaceModeSharedGroup
	clearOrphanedWorkspaceMetadata(normalizedWorkspace)
	landed, err := repo.SetTaskWorkspaceMetadataIfUnchanged(
		ctx, childID, models.ObservedWorkspaceGuard(workspace), normalizedWorkspace,
	)
	if err != nil || !landed {
		t.Fatalf("normalize child workspace: landed=%t err=%v", landed, err)
	}
	if err := repo.ReparentDirectChildrenInWorkspace(ctx, rootID, "", workspaceID); err != nil {
		t.Fatalf("reparent child: %v", err)
	}
	expected, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(expected): %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, `UPDATE tasks SET parent_id = ? WHERE id = ?`, competingParentID, childID); err != nil {
		t.Fatalf("write competing parent: %v", err)
	}

	if err := repo.RestoreNoCascadeChildIfUnchanged(ctx, expected, snapshot, true); err == nil {
		t.Fatal("compensation error = nil, want parent-change diagnostic")
	}
	got, err := repo.GetTask(ctx, childID)
	if err != nil {
		t.Fatalf("GetTask(restored): %v", err)
	}
	if got.ParentID != competingParentID {
		t.Fatalf("child parent_id = %q, want competing parent %q", got.ParentID, competingParentID)
	}
	gotWorkspace := got.Metadata["workspace"].(map[string]interface{})
	if gotWorkspace[models.WorkspaceModeKey] != workspaceModeInheritParent ||
		gotWorkspace[orphanedWorkspaceKey] != true || gotWorkspace[orphanedParentIDKey] != rootID {
		t.Fatalf("child workspace = %#v, want original workspace fields restored", gotWorkspace)
	}
}

func TestTaskDeleteChildConflictHasCompensationErrors(t *testing.T) {
	conflict := &TaskDeleteChildWorkspaceConflictError{
		ChildID: "child-a",
		Reason:  TaskDeleteChildWorkspaceChanged,
	}
	if TaskDeleteChildConflictHasCompensationErrors(conflict) {
		t.Fatal("plain child conflict reported a compensation error")
	}
	if TaskDeleteChildConflictHasCompensationErrors(errors.Join(conflict, errors.New("child disappeared"))) {
		t.Fatal("unrelated joined error reported as a compensation error")
	}
	joined := errors.Join(conflict, wrapTaskDeleteCompensationError(errors.New("restore child failed")))
	if !TaskDeleteChildConflictHasCompensationErrors(joined) {
		t.Fatal("joined compensation error was not detected")
	}
}

func assertTaskUpdatedHasNullParent(t *testing.T, published []*bus.Event, taskID string) {
	t.Helper()
	for _, event := range published {
		if event.Type != events.TaskUpdated {
			continue
		}
		data, ok := event.Data.(map[string]interface{})
		if !ok || data["task_id"] != taskID {
			continue
		}
		parentID, present := data["parent_id"]
		if !present || parentID != nil {
			t.Fatalf("task.updated parent_id = %#v (present %t), want explicit null", parentID, present)
		}
		return
	}
	t.Fatalf("no task.updated event for %s", taskID)
}

type competingNoCascadeWorkspaceWriteRepo struct {
	*sqliterepo.Repository
	repository             *sqliterepo.Repository
	competeOnID            string
	competed               bool
	competeReparentChildID string
	competingParentID      string
	reparentCompeted       bool
}

func (r *fakeDeleteRepo) RestoreNoCascadeChildIfUnchanged(
	_ context.Context,
	expected, restored *models.Task,
	restoreWorkspace bool,
) error {
	r.base.mu.Lock()
	defer r.base.mu.Unlock()
	task := r.base.tasks[expected.ID]
	if task == nil {
		return errors.New("task not found")
	}
	if task.ParentID != expected.ParentID {
		return errors.New("task parent changed during compensation")
	}
	if restoreWorkspace {
		currentWorkspace, _ := task.Metadata["workspace"].(map[string]interface{})
		expectedWorkspace, _ := expected.Metadata["workspace"].(map[string]interface{})
		restoredWorkspace, _ := restored.Metadata["workspace"].(map[string]interface{})
		keys := []string{
			models.WorkspaceModeKey,
			models.WorkspaceOrphanedKey,
			models.WorkspaceOrphanedReasonKey,
			models.WorkspaceOrphanedParentIDKey,
			models.WorkspaceOrphanedAtKey,
		}
		for _, key := range keys {
			current, currentExists := currentWorkspace[key]
			want, expectedExists := expectedWorkspace[key]
			if currentExists != expectedExists || (currentExists && !reflect.DeepEqual(current, want)) {
				return errors.New("task workspace changed during compensation")
			}
		}
		if currentWorkspace == nil {
			currentWorkspace = make(map[string]interface{})
			task.Metadata["workspace"] = currentWorkspace
		}
		for _, key := range keys {
			if value, exists := restoredWorkspace[key]; exists {
				currentWorkspace[key] = value
			} else {
				delete(currentWorkspace, key)
			}
		}
	}
	task.ParentID = restored.ParentID
	return nil
}

func (r *competingNoCascadeWorkspaceWriteRepo) SetTaskWorkspaceMetadataIfUnchanged(
	ctx context.Context,
	taskID string,
	guard models.OrphanWriteGuard,
	value map[string]interface{},
) (bool, error) {
	if taskID == r.competeOnID && !r.competed {
		r.competed = true
		task, err := r.repository.GetTask(ctx, taskID)
		if err != nil {
			return false, err
		}
		workspace := task.Metadata["workspace"].(map[string]interface{})
		workspace["mode"] = workspaceModeSharedGroup
		workspace["winner_edit"] = "kept"
		encoded, err := json.Marshal(task.Metadata)
		if err != nil {
			return false, err
		}
		if _, err := r.repository.DB().ExecContext(ctx,
			`UPDATE tasks SET metadata = ? WHERE id = ?`, string(encoded), taskID); err != nil {
			return false, err
		}
	}
	return r.repository.SetTaskWorkspaceMetadataIfUnchanged(ctx, taskID, guard, value)
}

func (r *competingNoCascadeWorkspaceWriteRepo) ReparentDirectChildrenInWorkspaceReturningIDs(
	ctx context.Context,
	oldParentID, newParentID, workspaceID string,
	childIDs []string,
) ([]string, error) {
	if r.competeReparentChildID != "" && !r.reparentCompeted {
		r.reparentCompeted = true
		if _, err := r.repository.DB().ExecContext(ctx,
			`UPDATE tasks SET parent_id = ? WHERE id = ?`, r.competingParentID, r.competeReparentChildID); err != nil {
			return nil, err
		}
	}
	return r.repository.ReparentDirectChildrenInWorkspaceReturningIDs(ctx, oldParentID, newParentID, workspaceID, childIDs)
}
