package environmentsetup

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/common/securityutil"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// TaskEnvironmentSetupView contains only setup entries available to the
// calling task.
type TaskEnvironmentSetupView struct {
	SharedScript          string                   `json:"shared_script"`
	Repositories          []RevisionRepositoryView `json:"repositories"`
	RequiredSecrets       []RequiredSecretView     `json:"required_secrets"`
	OtherRepositoryCount  int                      `json:"other_repository_count"`
	PrepareScript         string                   `json:"prepare_script,omitempty"`
	PrepareScriptWithheld bool                     `json:"prepare_script_withheld,omitempty"`
	FailedSteps           []TaskFailedStep         `json:"failed_steps"`
}

// TaskFailedStep is the bounded output of one failed preparation step.
type TaskFailedStep struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exit_code,omitempty"`
	Warning  string `json:"warning,omitempty"`
	Output   string `json:"output,omitempty"`
}

// GetTaskEnvironmentSetup returns saved setup and failed step output to the
// authorized session that owns an eligible remote task environment.
func (s *Service) GetTaskEnvironmentSetup(ctx context.Context, taskID, sessionID string) (*TaskEnvironmentSetupView, error) {
	task, session, profile, err := s.taskSetupContext(ctx, taskID, sessionID)
	if err != nil {
		return nil, err
	}
	view := &TaskEnvironmentSetupView{
		Repositories:    []RevisionRepositoryView{},
		RequiredSecrets: []RequiredSecretView{},
		FailedSteps: failedTaskPrepareSteps(session.Metadata, s.setupSecretValues(ctx, &taskmodels.EnvironmentSetupRun{
			WorkspaceID: task.WorkspaceID, SessionID: sessionID,
		}, profile)),
	}
	view.PrepareScript, view.PrepareScriptWithheld = safePrepareScript(profile.PrepareScript, s.setupSecretValues(ctx, &taskmodels.EnvironmentSetupRun{
		WorkspaceID: task.WorkspaceID, SessionID: sessionID,
	}, profile))
	active, err := s.store.GetActiveEnvironmentSetupRevision(ctx, profile.ID)
	if err != nil || active == nil {
		return view, err
	}
	allowed := make(map[string]struct{}, len(task.Repositories))
	for _, repository := range task.Repositories {
		if repository != nil && repository.RepositoryID != "" {
			allowed[repository.RepositoryID] = struct{}{}
		}
	}
	filtered := *active
	filtered.Repositories = make([]taskmodels.EnvironmentSetupRepository, 0, len(allowed))
	for _, repository := range active.Repositories {
		if _, ok := allowed[repository.RepositoryID]; ok {
			filtered.Repositories = append(filtered.Repositories, repository)
		} else {
			view.OtherRepositoryCount++
		}
	}
	revision, err := s.revisionView(ctx, &filtered, profile)
	if err != nil {
		return nil, err
	}
	view.SharedScript = revision.SharedScript
	view.Repositories = revision.Repositories
	view.RequiredSecrets = revision.RequiredSecrets
	return view, nil
}

// SubmitTaskProposal creates an ordinary task's setup proposal after checking
// the caller against the task's persisted environment and session.
func (s *Service) SubmitTaskProposal(
	ctx context.Context,
	taskID, sessionID string,
	input ProposalInput,
) (*RevisionView, error) {
	task, session, profile, err := s.taskSetupContext(ctx, taskID, sessionID)
	if err != nil {
		return nil, err
	}
	if !ordinaryBoardTask(task) || session.IsPassthrough {
		return nil, ErrNotFound
	}
	owner := &taskmodels.EnvironmentSetupRun{ExecutorProfileID: profile.ID, WorkspaceID: task.WorkspaceID, SessionID: sessionID}
	if err := s.validatePrepareScriptReplacement(ctx, owner, profile, input); err != nil {
		return nil, err
	}
	repositories, err := s.validateProposalInput(ctx, task, input)
	if err != nil {
		return nil, err
	}
	if err := s.rejectSecretValues(ctx, owner, profile, input); err != nil {
		return nil, err
	}
	revision, err := s.createProposalRetryingActiveRevision(ctx, profile.ID, func(active *taskmodels.EnvironmentSetupRevision) *taskmodels.EnvironmentSetupRevision {
		sharedScript := input.SharedScript
		if prepareScriptOnlyProposal(input) && active != nil {
			sharedScript = active.SharedScript
		}
		proposal := &taskmodels.EnvironmentSetupRevision{
			ExecutorProfileID: profile.ID,
			Source:            "agent",
			Status:            taskmodels.EnvironmentSetupRevisionProposed,
			SourceTaskID:      taskID,
			SourceSessionID:   sessionID,
			PrepareScript:     cloneStringPointer(input.PrepareScript),
			BasePrepareScript: proposalPrepareScriptBase(profile, input.PrepareScript),
			SharedScript:      sharedScript,
			Repositories:      mergeTaskProposalRepositories(active, repositories),
			RequiredSecrets:   mergeTaskProposalSecrets(active, input.RequiredSecrets),
			Summary:           strings.TrimSpace(input.Summary),
		}
		if active != nil {
			proposal.SecretBindings = append([]taskmodels.EnvironmentSetupSecretBinding(nil), active.SecretBindings...)
		}
		return proposal
	})
	if err != nil {
		return nil, err
	}
	s.publishUpdated(ctx, profile.ID)
	return s.taskProposalView(ctx, revision, profile, task)
}

func (s *Service) taskSetupContext(
	ctx context.Context,
	taskID, sessionID string,
) (*taskmodels.Task, *taskmodels.TaskSession, *taskmodels.ExecutorProfile, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, nil, nil, err
	}
	authorized, err := s.EnvironmentSetupSessionAuthorized(ctx, taskID, sessionID)
	if err != nil {
		return nil, nil, nil, err
	}
	if !authorized {
		return nil, nil, nil, ErrNotFound
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, nil, nil, ErrNotFound
	}
	session, err := s.tasks.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return nil, nil, nil, ErrNotFound
	}
	profileID := session.ExecutorProfileID
	if task.Origin == taskmodels.TaskOriginEnvironmentSetup {
		run, runErr := s.store.GetStartingOrActiveEnvironmentSetupRunForSession(ctx, taskID, sessionID)
		if runErr != nil || run == nil || !setupRunOwnsSession(run, taskID, sessionID) {
			return nil, nil, nil, ErrNotFound
		}
		profileID = run.ExecutorProfileID
	}
	profile, _, err := s.loadEligibleProfile(ctx, profileID)
	if err != nil {
		return nil, nil, nil, err
	}
	return task, session, profile, nil
}

func (s *Service) taskProposalView(
	ctx context.Context,
	revision *taskmodels.EnvironmentSetupRevision,
	profile *taskmodels.ExecutorProfile,
	task *taskmodels.Task,
) (*RevisionView, error) {
	allowed := make(map[string]struct{}, len(task.Repositories))
	for _, repository := range task.Repositories {
		if repository != nil {
			allowed[repository.RepositoryID] = struct{}{}
		}
	}
	filtered := *revision
	filtered.Repositories = make([]taskmodels.EnvironmentSetupRepository, 0, len(allowed))
	for _, repository := range revision.Repositories {
		if _, ok := allowed[repository.RepositoryID]; ok {
			filtered.Repositories = append(filtered.Repositories, repository)
		}
	}
	return s.revisionView(ctx, &filtered, profile)
}

func mergeTaskProposalRepositories(
	active *taskmodels.EnvironmentSetupRevision,
	proposed []taskmodels.EnvironmentSetupRepository,
) []taskmodels.EnvironmentSetupRepository {
	merged := append([]taskmodels.EnvironmentSetupRepository(nil), proposed...)
	if active == nil {
		return merged
	}
	proposedIDs := make(map[string]struct{}, len(proposed))
	for _, repository := range proposed {
		proposedIDs[repository.RepositoryID] = struct{}{}
	}
	for _, repository := range active.Repositories {
		if _, exists := proposedIDs[repository.RepositoryID]; !exists {
			merged = append(merged, repository)
		}
	}
	return merged
}

func mergeTaskProposalSecrets(
	active *taskmodels.EnvironmentSetupRevision,
	proposed []taskmodels.EnvironmentSetupRequiredSecret,
) []taskmodels.EnvironmentSetupRequiredSecret {
	merged := make([]taskmodels.EnvironmentSetupRequiredSecret, 0, len(proposed))
	byKey := make(map[string]int, len(proposed))
	for _, secret := range proposed {
		byKey[secret.Key] = len(merged)
		merged = append(merged, secret)
	}
	if active == nil {
		return merged
	}
	for _, secret := range active.RequiredSecrets {
		if index, exists := byKey[secret.Key]; exists {
			if strings.TrimSpace(merged[index].Purpose) == "" {
				merged[index].Purpose = secret.Purpose
			}
			continue
		}
		merged = append(merged, secret)
	}
	return merged
}

func failedTaskPrepareSteps(metadata map[string]interface{}, secrets map[string]string) []TaskFailedStep {
	value, ok := metadata["prepare_result"]
	if !ok || value == nil {
		return []TaskFailedStep{}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return []TaskFailedStep{}
	}
	var result struct {
		Steps []agentruntime.PrepareStep `json:"steps"`
	}
	if json.Unmarshal(data, &result) != nil {
		return []TaskFailedStep{}
	}
	steps := make([]TaskFailedStep, 0, len(result.Steps))
	for _, step := range result.Steps {
		if step.Status != agentruntime.PrepareStepFailed && step.Warning == "" {
			continue
		}
		output := step.Output
		if output == "" {
			output = step.WarningDetail
		}
		steps = append(steps, TaskFailedStep{
			Name: step.Name, Status: string(step.Status), ExitCode: step.ExitCode,
			Warning: sanitizeTaskSetupText(step.Warning, secrets),
			Output:  tailTaskSetupOutput(sanitizeTaskSetupText(output, secrets), 2048),
		})
	}
	return steps
}

func safePrepareScript(script string, secrets map[string]string) (string, bool) {
	if prepareScriptWithheld(script, secrets) {
		return "", true
	}
	return script, false
}

func sanitizeTaskSetupText(text string, secrets map[string]string) string {
	text = securityutil.RedactSecretValues(text, secrets)
	return securityutil.SanitizeCredentialsUnbounded(text)
}

func tailTaskSetupOutput(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	const prefix = "... (truncated)\n"
	text = text[len(text)-(limit-len(prefix)):]
	for !utf8.ValidString(text) {
		text = text[1:]
	}
	return prefix + text
}
