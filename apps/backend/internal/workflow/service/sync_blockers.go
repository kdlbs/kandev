package service

import (
	"context"
	"fmt"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/workflow/models"
)

// ResolveSyncBlockers hydrates persisted sync-blocker references against the
// current workspace state. A reference only resolves when its workflow still
// exists in the same workspace and still reports the same source path as a
// GitHub-synced workflow. Resolved groups always carry a non-nil Tasks slice,
// so an empty slice means the workflow is retained but no longer blocked.
//
// The caller owns the workspace authorization decision; this method is an
// internal read used after that decision and never grants access itself.
func (s *Service) ResolveSyncBlockers(
	ctx context.Context,
	workspaceID string,
	refs []models.SyncBlockerRef,
) ([]models.SyncBlockerGroup, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	if s.workflowProvider == nil || s.syncOps == nil {
		return nil, fmt.Errorf("workflow sync blockers are unavailable")
	}
	workflows, err := s.workflowProvider.ListWorkflows(ctx, workspaceID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to list workflows for sync blockers: %w", err)
	}
	byID := workspaceWorkflowsByID(workflows, workspaceID)
	valid, workflowIDs := validSyncBlockerRefs(refs, byID)
	if len(valid) == 0 {
		return nil, nil
	}
	tasks, err := s.syncOps.ListWorkflowBlockerTasks(ctx, workspaceID, workflowIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to list workflow sync blockers: %w", err)
	}
	return syncBlockerGroups(valid, tasks), nil
}

func workspaceWorkflowsByID(workflows []*taskmodels.Workflow, workspaceID string) map[string]*taskmodels.Workflow {
	byID := make(map[string]*taskmodels.Workflow, len(workflows))
	for _, wf := range workflows {
		if wf != nil && wf.WorkspaceID == workspaceID {
			byID[wf.ID] = wf
		}
	}
	return byID
}

func validSyncBlockerRefs(
	refs []models.SyncBlockerRef,
	byID map[string]*taskmodels.Workflow,
) ([]models.SyncBlockerRef, []string) {
	valid := make([]models.SyncBlockerRef, 0, len(refs))
	workflowIDs := make([]string, 0, len(refs))
	seen := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if !syncBlockerRefMatches(ref, byID, seen) {
			continue
		}
		seen[ref.WorkflowID] = true
		valid = append(valid, ref)
		workflowIDs = append(workflowIDs, ref.WorkflowID)
	}
	return valid, workflowIDs
}

func syncBlockerRefMatches(
	ref models.SyncBlockerRef,
	byID map[string]*taskmodels.Workflow,
	seen map[string]bool,
) bool {
	if ref.WorkflowID == "" || ref.SourcePath == "" || ref.WarningIndex < 0 || seen[ref.WorkflowID] {
		return false
	}
	wf, ok := byID[ref.WorkflowID]
	if !ok {
		return false
	}
	return wf.Source == taskmodels.WorkflowSourceGitHub && wf.SourcePath == ref.SourcePath
}

func syncBlockerGroups(
	refs []models.SyncBlockerRef,
	tasks []taskmodels.WorkflowSyncBlockerTask,
) []models.SyncBlockerGroup {
	byWorkflow := make(map[string][]models.SyncBlockerTask, len(refs))
	for _, task := range tasks {
		byWorkflow[task.WorkflowID] = append(byWorkflow[task.WorkflowID], models.SyncBlockerTask{
			ID:    task.ID,
			Title: task.Title,
		})
	}
	groups := make([]models.SyncBlockerGroup, 0, len(refs))
	for _, ref := range refs {
		group := models.SyncBlockerGroup{SyncBlockerRef: ref, Tasks: byWorkflow[ref.WorkflowID]}
		if group.Tasks == nil {
			group.Tasks = []models.SyncBlockerTask{}
		}
		groups = append(groups, group)
	}
	return groups
}
