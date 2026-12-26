package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"go.uber.org/zap"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/workflow/models"
)

// SyncWorkflowOps is the extra task-domain surface the workflow-sync applier
// needs beyond WorkflowProvider. Satisfied by the task service.
type SyncWorkflowOps interface {
	DeleteWorkflow(ctx context.Context, id string) error
	CountTasksByWorkflow(ctx context.Context, workflowID string) (int, error)
	CountTasksByWorkflowStep(ctx context.Context, stepID string) (int, error)
	SetWorkflowSource(ctx context.Context, id, source, sourcePath string) error
	ListWorkflowBlockerTasks(ctx context.Context, workspaceID string, workflowIDs []string) ([]taskmodels.WorkflowSyncBlockerTask, error)
}

// SetSyncWorkflowOps wires the task-domain operations used when applying a
// workflow sync (set during service init to break circular deps).
func (s *Service) SetSyncWorkflowOps(ops SyncWorkflowOps) {
	s.syncOps = ops
}

// SyncFileExport is one parsed, validated workflow definition file from a
// sync source (e.g. a GitHub repo). Path is the repo-relative file path. A
// nil Export marks a file that exists but could not be parsed: workflows
// previously synced from it are left untouched instead of being treated as
// removed.
type SyncFileExport struct {
	Path   string
	Export *models.WorkflowExport
}

// SyncApplyResult reports what applying a workflow sync changed. Warnings
// describe definitions that could not be applied and need user attention.
type SyncApplyResult struct {
	Created  []string `json:"created"`
	Updated  []string `json:"updated"`
	Deleted  []string `json:"deleted"`
	Warnings []string `json:"warnings"`
	// BlockedWorkflows pairs each retained-workflow warning with the workflow
	// identity it is about. WarningIndex points into Warnings.
	BlockedWorkflows []models.SyncBlockerRef `json:"blocked_workflows,omitempty"`
}

func syncKey(sourcePath, name string) string {
	return sourcePath + "\x00" + name
}

// ApplySyncedWorkflows reconciles the workspace's GitHub-sourced workflows
// with the given definition files. Workflows are matched by (source file
// path, workflow name): matches are updated in place (step identity is
// preserved by step name so tasks keep their step assignment), new
// definitions are created, and previously-synced workflows that disappeared
// from the source are deleted only when they no longer hold tasks. Manual
// workflows are never touched. Every export must already be validated.
func (s *Service) ApplySyncedWorkflows(ctx context.Context, workspaceID string, files []SyncFileExport) (*SyncApplyResult, error) {
	if s.workflowProvider == nil || s.syncOps == nil {
		return nil, fmt.Errorf("workflow sync is not wired")
	}
	existing, err := s.workflowProvider.ListWorkflows(ctx, workspaceID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to list existing workflows: %w", err)
	}
	synced := make(map[string]*taskmodels.Workflow)
	for _, wf := range existing {
		if wf.Source == taskmodels.WorkflowSourceGitHub {
			synced[syncKey(wf.SourcePath, wf.Name)] = wf
		}
	}

	result := &SyncApplyResult{}
	var applied []models.WorkflowPortable
	desired := make(map[string]bool)
	frozenPaths := make(map[string]bool)
	for _, f := range files {
		if f.Export == nil {
			frozenPaths[f.Path] = true
			continue
		}
		for _, pw := range f.Export.Workflows {
			key := syncKey(f.Path, pw.Name)
			if desired[key] {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s: duplicate workflow %q ignored", f.Path, pw.Name))
				continue
			}
			desired[key] = true
			bindings, warning := s.preflightSyncProfiles(ctx, f.Path, synced[key], pw)
			if warning != "" {
				result.Warnings = append(result.Warnings, warning)
				continue
			}
			if wf, ok := synced[key]; ok {
				s.updateSyncedWorkflow(ctx, wf, pw, result, bindings)
			} else {
				s.createSyncedWorkflow(ctx, workspaceID, pw, f.Path, result, bindings)
			}
			applied = append(applied, pw)
		}
	}
	s.deleteVanishedWorkflows(ctx, synced, desired, frozenPaths, result)
	result.Warnings = append(result.Warnings, syncWarningTexts(s.exclusionWarnings(ctx, workspaceID, applied))...)

	sort.Strings(result.Created)
	sort.Strings(result.Updated)
	sort.Strings(result.Deleted)
	s.logger.Info("applied workflow sync",
		zap.String("workspace_id", workspaceID),
		zap.Int("created", len(result.Created)),
		zap.Int("updated", len(result.Updated)),
		zap.Int("deleted", len(result.Deleted)),
		zap.Int("warnings", len(result.Warnings)))
	return result, nil
}

func (s *Service) createSyncedWorkflow(ctx context.Context, workspaceID string, pw models.WorkflowPortable, path string, result *SyncApplyResult, bindings *syncProfileBindings) {
	wf, err := s.importSingleWorkflowWithBindings(ctx, workspaceID, pw, bindings)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("%s: failed to create workflow %q: %v", path, pw.Name, err))
		return
	}
	if err := s.syncOps.SetWorkflowSource(ctx, wf.ID, taskmodels.WorkflowSourceGitHub, path); err != nil {
		// Roll the creation back: an unstamped workflow would be left as an
		// editable manual copy and the next sync would create a duplicate.
		if delErr := s.syncOps.DeleteWorkflow(ctx, wf.ID); delErr != nil {
			s.logger.Warn("failed to roll back unstamped synced workflow",
				zap.String("workflow_id", wf.ID), zap.Error(delErr))
		}
		result.Warnings = append(result.Warnings, fmt.Sprintf("%s: failed to mark workflow %q as synced: %v", path, pw.Name, err))
		return
	}
	result.Created = append(result.Created, pw.Name)
}

// updateSyncedWorkflow reconciles an existing synced workflow with its
// definition. Steps are matched by name so their IDs — referenced by
// tasks.workflow_step_id — survive the update, and steps that already match
// the definition are left untouched so a no-drift sync writes (and
// broadcasts) nothing. The workflow is skipped with a warning when steps
// can't be matched unambiguously or when a removed step still holds tasks.
func (s *Service) updateSyncedWorkflow(ctx context.Context, wf *taskmodels.Workflow, pw models.WorkflowPortable, result *SyncApplyResult, bindings *syncProfileBindings) {
	steps, err := s.repo.ListStepsByWorkflow(ctx, wf.ID)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: failed to list steps: %v", wf.Name, err))
		return
	}
	existingByName, toDelete, warning := s.planStepChanges(ctx, wf, pw, steps)
	if warning != "" {
		result.Warnings = append(result.Warnings, warning)
		return
	}

	// Position → step ID: matched steps keep their ID, new steps get one.
	posToID := make(map[int]string, len(pw.Steps))
	for _, sp := range pw.Steps {
		if st, ok := existingByName[sp.Name]; ok {
			posToID[sp.Position] = st.ID
		} else {
			posToID[sp.Position] = uuid.New().String()
		}
	}
	// Validate the complete desired step set before mutating workflow fields or
	// persisting any step. A malformed later step must leave the synced workflow
	// untouched so the next sync can retry after the source is fixed.
	desiredSteps := make([]*models.WorkflowStep, 0, len(pw.Steps))
	for _, sp := range pw.Steps {
		step := s.syncedStepWithBindings(wf.ID, sp, posToID, existingByName[sp.Name], bindings)
		if err := models.ValidateWorkflowStep(step); err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: invalid step %q: %v", wf.Name, sp.Name, err))
			return
		}
		desiredSteps = append(desiredSteps, step)
	}
	if err := validateWorkflowSessionTargets(desiredSteps); err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: invalid workflow session targets: %v", wf.Name, err))
		return
	}

	changed, err := s.applyWorkflowFields(ctx, wf, pw, bindings)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: failed to update: %v", wf.Name, err))
		return
	}
	for index, sp := range pw.Steps {
		stepChanged, err := s.applySyncedStep(ctx, wf, sp, desiredSteps[index], existingByName[sp.Name])
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: failed to apply step %q: %v", wf.Name, sp.Name, err))
			return
		}
		changed = changed || stepChanged
	}
	for _, st := range toDelete {
		if err := s.deleteStep(ctx, wf.ID, st.ID); err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: failed to remove step %q: %v", wf.Name, st.Name, err))
			return
		}
		changed = true
	}
	if changed {
		result.Updated = append(result.Updated, wf.Name)
	}
}

func (s *Service) applySyncedStep(ctx context.Context, wf *taskmodels.Workflow, sp models.StepPortable, step, existing *models.WorkflowStep) (bool, error) {
	if existing == nil {
		return true, s.repo.CreateStep(ctx, step)
	}
	step.CreatedAt = existing.CreatedAt
	if sp.StageType == "" {
		// A document written before stage types were portable states none, so
		// the step keeps the nature it already has.
		step.StageType = existing.StageType
	}
	if stepMatchesDefinition(existing, step) {
		return false, nil
	}
	if err := s.repo.UpdateStep(ctx, step); err != nil {
		return false, err
	}
	rebinding := existing.AgentProfileID != "" && existing.AgentProfileID != step.AgentProfileID
	s.logStepProfileRebindings(wf, step.Name, existing.ID, rebinding, existing.AgentProfileID, step.AgentProfileID, findReviewProfileRebindings(existing.Events, step.Events))
	return true, nil
}

func (s *Service) syncedStepWithBindings(workflowID string, sp models.StepPortable, positions map[int]string, existing *models.WorkflowStep, bindings *syncProfileBindings) *models.WorkflowStep {
	if bindings == nil {
		return s.stepFromPortableForSync(workflowID, sp, positions, existing)
	}
	step := s.stepFromPortableWithMatcherOptions(workflowID, sp, positions, nil, "", false, true)
	bindings.applyStep(step, sp)
	step.CompletionConditionsSet = true
	return step
}

func (s *Service) logStepProfileRebindings(wf *taskmodels.Workflow, stepName, stepID string, rebinding bool, oldProfileID, newProfileID string, reviewRebindings []profileRebinding) {
	if rebinding {
		s.logger.Warn("workflow sync rebinding step's agent profile",
			zap.String("workflow_id", wf.ID),
			zap.String("workflow_name", wf.Name),
			zap.String("step_id", stepID),
			zap.String("step_name", stepName),
			zap.String("old_agent_profile_id", oldProfileID),
			zap.String("new_agent_profile_id", newProfileID))
	}
	for _, reviewRebinding := range reviewRebindings {
		s.logger.Warn("workflow sync rebinding step's review agent profile",
			zap.String("workflow_id", wf.ID),
			zap.String("workflow_name", wf.Name),
			zap.String("step_id", stepID),
			zap.String("step_name", stepName),
			zap.String("old_agent_profile_id", reviewRebinding.oldID),
			zap.String("new_agent_profile_id", reviewRebinding.newID))
	}
}

type profileRebinding struct {
	oldID string
	newID string
}

func (s *Service) stepFromPortableForSync(workflowID string, sp models.StepPortable, posToID map[int]string, existing *models.WorkflowStep) *models.WorkflowStep {
	existingProfileID := ""
	if existing != nil {
		existingProfileID = existing.AgentProfileID
	}
	var matchProfile models.AgentProfileMatcher
	if s.matchProfile != nil {
		matchProfile = s.reviewProfileMatcherForSync(existing)
	}
	step := s.stepFromPortableWithMatcher(workflowID, sp, posToID, matchProfile, existingProfileID)
	step.CompletionConditionsSet = true
	return step
}

func (s *Service) reviewProfileMatcherForSync(existing *models.WorkflowStep) models.AgentProfileMatcher {
	preserved := make(map[string][]string)
	if existing != nil && s.resolveProfile != nil {
		for _, action := range existing.Events.OnEnter {
			if action.Type != models.OnEnterRunCodeReview || action.Config == nil {
				continue
			}
			profileID, ok := action.Config[models.ReviewAgentProfileConfigKey].(string)
			if !ok || profileID == "" {
				continue
			}
			if portable := s.resolveProfile(profileID); portable != nil {
				key := portableProfileKey(portable.AgentName, portable.Model, portable.Mode)
				preserved[key] = append(preserved[key], profileID)
			}
		}
	}
	return func(agentName, model, mode, currentID string) string {
		if currentID != "" {
			return s.matchProfile(agentName, model, mode, currentID)
		}
		key := portableProfileKey(agentName, model, mode)
		if candidates := preserved[key]; len(candidates) > 0 {
			profileID := candidates[0]
			preserved[key] = candidates[1:]
			return profileID
		}
		if s.matchProfile == nil {
			return ""
		}
		return s.matchProfile(agentName, model, mode, "")
	}
}

func portableProfileKey(agentName, model, mode string) string {
	return agentName + "\x00" + model + "\x00" + mode
}

func findReviewProfileRebindings(existing, desired models.StepEvents) []profileRebinding {
	oldIDs := reviewProfileIDs(existing)
	newIDs := reviewProfileIDs(desired)
	newCounts := make(map[string]int, len(newIDs))
	for _, profileID := range newIDs {
		if profileID != "" {
			newCounts[profileID]++
		}
	}
	var unmatchedOld []string
	for _, profileID := range oldIDs {
		if profileID == "" {
			continue
		}
		if newCounts[profileID] > 0 {
			newCounts[profileID]--
			continue
		}
		unmatchedOld = append(unmatchedOld, profileID)
	}
	oldCounts := make(map[string]int, len(oldIDs))
	for _, profileID := range oldIDs {
		if profileID != "" {
			oldCounts[profileID]++
		}
	}
	var unmatchedNew []string
	for _, profileID := range newIDs {
		if profileID == "" {
			continue
		}
		if oldCounts[profileID] > 0 {
			oldCounts[profileID]--
			continue
		}
		unmatchedNew = append(unmatchedNew, profileID)
	}
	var rebindings []profileRebinding
	for i, oldID := range unmatchedOld {
		newID := ""
		if i < len(unmatchedNew) {
			newID = unmatchedNew[i]
		}
		rebindings = append(rebindings, profileRebinding{oldID: oldID, newID: newID})
	}
	return rebindings
}

func reviewProfileIDs(events models.StepEvents) []string {
	var profileIDs []string
	for _, action := range events.OnEnter {
		if action.Type != models.OnEnterRunCodeReview || action.Config == nil {
			continue
		}
		profileID, _ := action.Config[models.ReviewAgentProfileConfigKey].(string)
		profileIDs = append(profileIDs, profileID)
	}
	return profileIDs
}

// stepMatchesDefinition reports whether an existing step already equals its
// desired definition (timestamps aside). Events are compared via their JSON
// encoding to normalize YAML/JSON numeric type differences in action configs.
func stepMatchesDefinition(existing, desired *models.WorkflowStep) bool {
	return existing.Name == desired.Name &&
		existing.Position == desired.Position &&
		existing.Color == desired.Color &&
		existing.Prompt == desired.Prompt &&
		existing.AllowManualMove == desired.AllowManualMove &&
		existing.IsStartStep == desired.IsStartStep &&
		existing.ShowInCommandPanel == desired.ShowInCommandPanel &&
		existing.AutoArchiveAfterHours == desired.AutoArchiveAfterHours &&
		existing.AgentProfileID == desired.AgentProfileID &&
		existing.ProfileSessionStartPolicy == desired.ProfileSessionStartPolicy &&
		existing.ProfileSessionEndPolicy == desired.ProfileSessionEndPolicy &&
		existing.DisableUnclassifiedFallback == desired.DisableUnclassifiedFallback &&
		models.EqualWorkflowSessionTarget(existing.SessionTarget, desired.SessionTarget) &&
		existing.WIPLimit == desired.WIPLimit &&
		existing.PullFromStepID == desired.PullFromStepID &&
		existing.StageType == desired.StageType &&
		existing.AutoAdvanceRequiresSignal == desired.AutoAdvanceRequiresSignal &&
		existing.CancelTriggersTurnComplete == desired.CancelTriggersTurnComplete &&
		existing.CompleteTaskOnEnter == desired.CompleteTaskOnEnter &&
		completionConditionsEqual(existing.CompletionConditions, desired.CompletionConditions) &&
		eventsEqual(existing.Events, desired.Events)
}

func completionConditionsEqual(a, b *models.CompletionConditions) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func eventsEqual(a, b models.StepEvents) bool {
	aj, errA := json.Marshal(a)
	bj, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(aj, bj)
}

// planStepChanges matches existing steps to the portable definition by name
// and decides which steps would be removed. It returns a non-empty warning
// (and the update must be skipped) when names are ambiguous or a removed step
// still holds tasks.
func (s *Service) planStepChanges(ctx context.Context, wf *taskmodels.Workflow, pw models.WorkflowPortable, steps []*models.WorkflowStep) (map[string]*models.WorkflowStep, []*models.WorkflowStep, string) {
	existingByName, toDelete, warning := matchStepChanges(wf, pw, steps)
	if warning != "" {
		return nil, nil, warning
	}
	for _, st := range toDelete {
		count, err := s.syncOps.CountTasksByWorkflowStep(ctx, st.ID)
		if err != nil {
			return nil, nil, fmt.Sprintf("workflow %q: failed to count tasks in step %q: %v", wf.Name, st.Name, err)
		}
		if count > 0 {
			return nil, nil, fmt.Sprintf("workflow %q not updated: step %q was removed from the definition but still has %d task(s); move or archive them, then sync again", wf.Name, st.Name, count)
		}
	}
	return existingByName, toDelete, ""
}

// matchStepChanges compares definitions without deciding whether removals may
// be applied. Read-only drift uses the same names without imposing write gates.
func matchStepChanges(wf *taskmodels.Workflow, pw models.WorkflowPortable, steps []*models.WorkflowStep) (map[string]*models.WorkflowStep, []*models.WorkflowStep, string) {
	existingByName := make(map[string]*models.WorkflowStep, len(steps))
	for _, st := range steps {
		if _, dup := existingByName[st.Name]; dup {
			return nil, nil, fmt.Sprintf("workflow %q has multiple steps named %q; rename them, then sync again", wf.Name, st.Name)
		}
		existingByName[st.Name] = st
	}
	desiredNames := make(map[string]bool, len(pw.Steps))
	for _, sp := range pw.Steps {
		if desiredNames[sp.Name] {
			return nil, nil, fmt.Sprintf("workflow %q defines multiple steps named %q; step names must be unique to sync", wf.Name, sp.Name)
		}
		desiredNames[sp.Name] = true
	}
	var toDelete []*models.WorkflowStep
	for _, st := range steps {
		if desiredNames[st.Name] {
			continue
		}
		toDelete = append(toDelete, st)
	}
	return existingByName, toDelete, ""
}

func (s *Service) applyWorkflowFields(ctx context.Context, wf *taskmodels.Workflow, pw models.WorkflowPortable, bindings *syncProfileBindings) (bool, error) {
	profileID := ""
	if pw.AgentProfile != nil && (s.matchProfile != nil || s.lookupProfile != nil) {
		if bindings != nil {
			profileID = bindings.workflow
		} else {
			profileID = s.matchPortableProfile(pw.AgentProfile, wf.AgentProfileID)
		}
	}
	if wf.Description == pw.Description && wf.Prompt == pw.Prompt && wf.AgentProfileID == profileID {
		return false, nil
	}
	oldProfileID := wf.AgentProfileID
	rebinding := oldProfileID != "" && oldProfileID != profileID
	wf.Description = pw.Description
	wf.Prompt = pw.Prompt
	wf.AgentProfileID = profileID
	if err := s.workflowProvider.UpdateWorkflow(ctx, wf); err != nil {
		return true, err
	}
	if rebinding {
		s.logger.Warn("workflow sync rebinding workflow's agent profile",
			zap.String("workflow_id", wf.ID),
			zap.String("workflow_name", wf.Name),
			zap.String("old_agent_profile_id", oldProfileID),
			zap.String("new_agent_profile_id", profileID))
	}
	return true, nil
}

// ReleaseSyncedWorkflows converts every GitHub-sourced workflow in the
// workspace back to a manual, editable workflow. Called when the workspace's
// sync configuration is removed so users aren't locked out of orphaned
// read-only workflows.
func (s *Service) ReleaseSyncedWorkflows(ctx context.Context, workspaceID string) ([]string, error) {
	if s.workflowProvider == nil || s.syncOps == nil {
		return nil, fmt.Errorf("workflow sync is not wired")
	}
	workflows, err := s.workflowProvider.ListWorkflows(ctx, workspaceID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to list workflows: %w", err)
	}
	var released []string
	for _, wf := range workflows {
		if wf.Source != taskmodels.WorkflowSourceGitHub {
			continue
		}
		if err := s.syncOps.SetWorkflowSource(ctx, wf.ID, taskmodels.WorkflowSourceManual, ""); err != nil {
			return released, fmt.Errorf("failed to release workflow %q: %w", wf.Name, err)
		}
		released = append(released, wf.Name)
	}
	sort.Strings(released)
	return released, nil
}

// deleteVanishedWorkflows removes previously-synced workflows whose
// definition disappeared from the source, unless they still hold tasks or
// come from a file that failed to parse this round.
//
// NOTE: a workflow rename in the source (same source_path, new name) is
// treated as delete-old + create-new, mirroring the step-rename behavior.
// Workflow-level references (e.g. workspaces.office_workflow_id) will point
// at the old ID until updated.
func (s *Service) deleteVanishedWorkflows(ctx context.Context, synced map[string]*taskmodels.Workflow, desired, frozenPaths map[string]bool, result *SyncApplyResult) {
	for key, wf := range synced {
		if desired[key] || frozenPaths[wf.SourcePath] {
			continue
		}
		count, err := s.syncOps.CountTasksByWorkflow(ctx, wf.ID)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: failed to count tasks: %v", wf.Name, err))
			continue
		}
		if count > 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q was removed from the sync source but still has %d task(s); move or archive them, then sync again", wf.Name, count))
			result.BlockedWorkflows = append(result.BlockedWorkflows, models.SyncBlockerRef{
				WorkflowID:   wf.ID,
				SourcePath:   wf.SourcePath,
				Name:         wf.Name,
				WarningIndex: len(result.Warnings) - 1,
			})
			continue
		}
		if err := s.syncOps.DeleteWorkflow(ctx, wf.ID); err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("workflow %q: failed to delete: %v", wf.Name, err))
			continue
		}
		result.Deleted = append(result.Deleted, wf.Name)
	}
}
