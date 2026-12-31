package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/registry"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestClassifyLaunchFailureUsesTypedBaseBranchCategory(t *testing.T) {
	classification := classifyLaunchFailure(errors.Join(
		errors.New("environment preparation failed"), worktree.ErrInvalidBaseBranch,
	))
	if classification.code != models.LaunchErrorCategoryBaseBranchMissing {
		t.Fatalf("classification code = %q, want %q", classification.code, models.LaunchErrorCategoryBaseBranchMissing)
	}
	if classification.message == "" || classification.message == "environment preparation failed" {
		t.Fatalf("classification message = %q, want safe user message", classification.message)
	}
}

func TestWorktreeRecoveryFailureIsActionableWithoutRetryActions(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-1"] = &models.TaskSession{
		ID: "session-1", TaskID: "task-1", State: models.TaskSessionStateCreated,
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	recoveryErr := &worktree.WorktreeRecoveryError{
		TaskID: "task-1", Checkout: "/tasks/task-1/repo",
		Reason: `linked-worktree admin target "/repos/main/.git/worktrees/task-1" is missing`,
	}

	changed, _, _ := exec.transitionLaunchFailure(
		context.Background(), "task-1", "session-1", "repo-1", "task-repo-1", recoveryErr, nil,
	)
	if !changed {
		t.Fatal("transitionLaunchFailure did not transition the session")
	}
	session, err := repo.GetTaskSession(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	errorValue, found := models.LoadLastAgentError(session.Metadata)
	if !found {
		t.Fatal("typed launch error was not persisted")
	}
	if errorValue.Code != models.LaunchErrorCategoryGenericLaunchFailure {
		t.Fatalf("error code = %q, want generic launch failure", errorValue.Code)
	}
	if errorValue.Message == "" || !strings.Contains(errorValue.Message, recoveryErr.Checkout) || !strings.Contains(errorValue.Message, "task-1") {
		t.Fatalf("error message = %q, want actionable task and checkout details", errorValue.Message)
	}
	if len(errorValue.RecoveryActions) != 0 {
		t.Fatalf("recovery actions = %#v, want no retry actions", errorValue.RecoveryActions)
	}
}

func TestMainCheckoutInspectionTimeoutRemainsRetryable(t *testing.T) {
	inspectionErr := fmt.Errorf("git inspection timed out: %w", context.DeadlineExceeded)
	classification := classifyLaunchFailure(inspectionErr)
	if classification.noRetry {
		t.Fatal("inspection timeout was classified as a no-retry metadata refusal")
	}
	if classification.code != models.LaunchErrorCategoryGenericLaunchFailure {
		t.Fatalf("classification code = %q, want generic launch failure", classification.code)
	}

	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	persisted := exec.buildLastAgentError(context.Background(), "task-1", "task-repo-1", inspectionErr)
	if len(persisted.RecoveryActions) != 1 || persisted.RecoveryActions[0] != models.RecoveryActionRetryLaunch {
		t.Fatalf("persisted recovery actions = %#v, want ordinary retry action", persisted.RecoveryActions)
	}
}

func TestInconclusiveWorktreeReuseFailureRetainsRetryAction(t *testing.T) {
	inspectionErr := fmt.Errorf("%w: git inspection timed out: %w",
		worktree.ErrReuseWorktreeUnavailable, context.DeadlineExceeded)
	classification := classifyLaunchFailure(inspectionErr)
	if classification.noRetry {
		t.Fatal("inconclusive reuse inspection was classified as a permanent refusal")
	}
	if classification.code != models.LaunchErrorCategoryGenericLaunchFailure {
		t.Fatalf("classification code = %q, want generic launch failure", classification.code)
	}

	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	persisted := exec.buildLastAgentError(context.Background(), "task-1", "task-repo-1", inspectionErr)
	if len(persisted.RecoveryActions) != 1 || persisted.RecoveryActions[0] != models.RecoveryActionRetryLaunch {
		t.Fatalf("persisted recovery actions = %#v, want ordinary retry action", persisted.RecoveryActions)
	}
}

func TestPermanentWorktreeReuseRefusalRemovesRetryAction(t *testing.T) {
	refusal := fmt.Errorf("%w: %w", worktree.ErrReuseWorktreeUnavailable,
		models.PermanentWorkspaceReuseError("canonical worktree belongs to another repository"))
	classification := classifyLaunchFailure(refusal)
	if !classification.noRetry {
		t.Fatal("permanent workspace refusal retained a retry action")
	}
	if !errors.Is(refusal, worktree.ErrReuseWorktreeUnavailable) || !errors.Is(refusal, models.ErrWorkspaceReusePermanent) {
		t.Fatalf("refusal = %v, want both reuse identities", refusal)
	}
}

func TestLocalRepositoryFileLaunchRefusesRetry(t *testing.T) {
	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	agents := registry.NewRegistry(exec.logger)
	agents.LoadDefaults()
	backends := lifecycle.NewExecutorRegistry(exec.logger)
	backends.Register(lifecycle.NewStandaloneExecutor(nil, "", 0, exec.logger))
	manager := lifecycle.NewManager(agents, nil, backends, nil, nil, nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), exec.logger)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })
	file := filepath.Join(t.TempDir(), "checkout")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err := manager.Launch(context.Background(), &lifecycle.LaunchRequest{
		TaskID: "task-1", AgentProfileID: "claude-acp", ExecutorType: string(models.ExecutorTypeLocal),
		RepositoryID: "repo-1", RepoName: "checkout", RepositoryPath: file, WorkspaceLayout: "repository",
	})
	require.ErrorIs(t, err, worktree.ErrReuseWorktreeUnavailable)
	require.True(t, classifyLaunchFailure(err).noRetry, "unexpected retry for %v", err)
	require.Empty(t, exec.buildLastAgentError(context.Background(), "task-1", "task-repo-1", err).RecoveryActions)
	require.ErrorIs(t, err, models.ErrWorkspaceReusePermanent)
	require.ErrorIs(t, err, models.ErrWorkspaceReuseUnsafe)
}

func TestPrepareSessionBlocksWorktreeRecoveryBeforePersistingSession(t *testing.T) {
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	admission, ok := any(exec).(interface {
		SetWorktreeRecoveryAdmission(WorktreeRecoveryAdmissionFunc)
	})
	if !ok {
		t.Fatal("executor has no worktree recovery admission seam")
	}

	recoveryErr := &worktree.WorktreeRecoveryError{
		TaskID: "task-1", Checkout: "/tasks/task-1/repo", Reason: "recovery is active",
	}
	checks := 0
	admission.SetWorktreeRecoveryAdmission(WorktreeRecoveryAdmissionFunc(func(_ context.Context, taskID string) error {
		checks++
		if taskID != "task-1" {
			t.Fatalf("admission task ID = %q, want task-1", taskID)
		}
		return recoveryErr
	}))

	_, err := exec.PrepareSession(context.Background(), &v1.Task{ID: "task-1"}, "profile-1", "", "", "")
	if !errors.Is(err, worktree.ErrWorktreeCorrupted) {
		t.Fatalf("PrepareSession() error = %v, want worktree recovery error", err)
	}
	if checks != 1 {
		t.Fatalf("admission checks = %d, want 1", checks)
	}
	if len(repo.createTaskSessionCalls) != 0 {
		t.Fatalf("CreateTaskSession calls = %d, want 0", len(repo.createTaskSessionCalls))
	}
}

func TestClassifyLaunchFailureUsesWorkspaceCheckoutCategory(t *testing.T) {
	classification := classifyLaunchFailure(errors.Join(
		errors.New("PR ref could not be materialized"), worktree.ErrWorkspaceCheckoutFailed,
	))
	if classification.code != models.LaunchErrorCategoryWorkspaceCheckoutFailed {
		t.Fatalf("classification code = %q, want %q", classification.code, models.LaunchErrorCategoryWorkspaceCheckoutFailed)
	}
}

func TestManagedCloneRelocationLaunchFailureOffersOnlyExplicitRecovery(t *testing.T) {
	classification := classifyLaunchFailure(&worktree.ManagedCloneRelocationRequiredError{TaskID: "task-1"})
	if classification.code != models.LaunchErrorCategoryManagedCloneRelocationRequired {
		t.Fatalf("classification code = %q, want managed clone relocation", classification.code)
	}
	actions := launchFailureRecoveryActions(classification.code, "", false)
	if len(actions) != 1 || actions[0] != models.RecoveryActionRelocateAndResume {
		t.Fatalf("recovery actions = %#v, want explicit relocation only", actions)
	}
	value := map[string]interface{}{
		"message": "workspace needs recovery", "code": classification.code,
		"recovery_actions": actions, "occurred_at": time.Now().UTC(),
	}
	normalized, found := models.LoadLastAgentError(map[string]interface{}{models.SessionMetaKeyLastAgentError: value})
	if !found || len(normalized.RecoveryActions) != 1 || normalized.RecoveryActions[0] != models.RecoveryActionRelocateAndResume {
		t.Fatalf("normalized recovery actions = %#v, want explicit relocation", normalized.RecoveryActions)
	}
}

func TestTransitionLaunchFailurePersistsTypedErrorAndExactTaskRepository(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-1"] = &models.TaskSession{
		ID: "session-1", TaskID: "task-1", State: models.TaskSessionStateCreated,
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)

	changed, _, _ := exec.transitionLaunchFailure(
		context.Background(), "task-1", "session-1", "repo-1", "task-repo-1",
		errors.Join(errors.New("prepare failed"), worktree.ErrInvalidBaseBranch), nil,
	)
	if !changed {
		t.Fatal("transitionLaunchFailure did not transition the session")
	}
	session, err := repo.GetTaskSession(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	errorValue, found := models.LoadLastAgentError(session.Metadata)
	if !found {
		t.Fatal("typed launch error was not persisted")
	}
	if errorValue.Code != models.LaunchErrorCategoryBaseBranchMissing {
		t.Fatalf("error code = %q, want %q", errorValue.Code, models.LaunchErrorCategoryBaseBranchMissing)
	}
	if errorValue.TaskRepositoryID != "task-repo-1" {
		t.Fatalf("task repository id = %q, want task-repo-1", errorValue.TaskRepositoryID)
	}
	if len(errorValue.RecoveryActions) != 2 ||
		errorValue.RecoveryActions[0] != models.RecoveryActionRetryDefault ||
		errorValue.RecoveryActions[1] != models.RecoveryActionPickBaseBranch {
		t.Fatalf("recovery actions = %#v, want default retry and branch picker", errorValue.RecoveryActions)
	}
}

func TestGenericLaunchFailureAlwaysOffersRetryLaunch(t *testing.T) {
	exec := &Executor{}
	exec.launchFailureReviewEligibility = func(context.Context, string) (bool, error) {
		return true, nil
	}
	errorValue := exec.buildLastAgentError(context.Background(), "task-1", "", errors.New("start failed"))
	if len(errorValue.RecoveryActions) != 1 || errorValue.RecoveryActions[0] != models.RecoveryActionRetryLaunch {
		t.Fatalf("eligible recovery actions = %#v, want retry_launch", errorValue.RecoveryActions)
	}

	exec.launchFailureReviewEligibility = func(context.Context, string) (bool, error) {
		return false, errors.New("lookup failed")
	}
	errorValue = exec.buildLastAgentError(context.Background(), "task-1", "", errors.New("start failed"))
	if len(errorValue.RecoveryActions) != 1 || errorValue.RecoveryActions[0] != models.RecoveryActionRetryLaunch {
		t.Fatalf("failed eligibility lookup exposed recovery actions = %#v", errorValue.RecoveryActions)
	}
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.4
func TestSpriteSetupFailure(t *testing.T) {
	exec := &Executor{}
	const detail = "The agent controller checksum did not match after upload."
	launchErr := &lifecycle.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationStart,
		Code:      models.AgentErrorCauseCodeUnknown,
		Class:     models.AgentErrorCauseReasonSpriteControllerDigestMismatch,
		Detail:    detail,
		Cause:     errors.New("provider diagnostic sentinel must not persist"),
	}

	errorValue := exec.buildLastAgentError(context.Background(), "task-1", "", launchErr)
	if len(errorValue.Causes) != 1 {
		t.Fatalf("bootstrap causes = %#v, want one safe cause", errorValue.Causes)
	}
	cause := errorValue.Causes[0]
	if cause.Operation != models.AgentErrorCauseOperationStart ||
		cause.Code != models.AgentErrorCauseCodeUnknown ||
		cause.Reason != models.AgentErrorCauseReasonSpriteControllerDigestMismatch ||
		cause.Detail != detail {
		t.Fatalf("bootstrap cause = %#v, want safe start transfer cause", cause)
	}
	if !strings.Contains(errorValue.Details, detail) {
		t.Fatalf("launch details = %q, want safe installation reason", errorValue.Details)
	}
	if strings.Contains(errorValue.Details, "provider diagnostic sentinel") ||
		strings.Contains(cause.Detail, "provider diagnostic sentinel") {
		t.Fatalf("launch error exposed provider detail: %#v", errorValue)
	}
}

func TestBuildLastAgentErrorSanitizesRepositoryPreparationDetails(t *testing.T) {
	exec := &Executor{}
	launchErr := &lifecycle.RepositoryPreparationError{
		RepositoryID:   "repo-back",
		RepositoryName: "backend",
		Cause:          errors.New("fatal: https://user:ghp_abcdefghijklmnopqrstuvwxyz1234567890AB@example.com/repo.git"),
	}

	errorValue := exec.buildLastAgentError(context.Background(), "task-1", "task-repo-2", launchErr)
	if !strings.Contains(errorValue.Details, "repo-back") || !strings.Contains(errorValue.Details, "backend") {
		t.Fatalf("launch details = %q, want repository identity", errorValue.Details)
	}
	if errorValue.Phase != models.LaunchErrorPhaseBootstrap {
		t.Fatalf("launch phase = %q, want bootstrap", errorValue.Phase)
	}
	if strings.Contains(errorValue.Details, "ghp_abcdefghijklmnopqrstuvwxyz1234567890AB") ||
		strings.Contains(errorValue.Details, "user:") {
		t.Fatalf("launch details exposed credential-bearing URL: %q", errorValue.Details)
	}
}

func TestBuildBootstrapLastAgentErrorUsesSafeCorrelatedProjection(t *testing.T) {
	exec := &Executor{}
	launchErr := &lifecycle.BootstrapFailure{
		Operation: "resume",
		Code:      models.AgentErrorCauseCodePermissionDenied,
		Detail:    "The required contribution access was denied.",
		Cause:     errors.New("permission denied for /private/worktree token=ghp_secret"),
	}

	errorValue := exec.buildBootstrapLastAgentError(
		context.Background(), "task-1", "session-1", "execution-1", launchErr, true,
	)
	if errorValue.Message != "The agent could not start." {
		t.Fatalf("bootstrap message = %q, want safe generic copy", errorValue.Message)
	}
	if errorValue.Code != models.LaunchErrorCategoryGenericLaunchFailure {
		t.Fatalf("bootstrap code = %q, want generic launch failure", errorValue.Code)
	}
	if errorValue.Phase != models.LaunchErrorPhaseBootstrap ||
		errorValue.ExecutionID != "execution-1" || errorValue.AttemptID != "execution-1" {
		t.Fatalf("bootstrap identity = %+v", errorValue)
	}
	if strings.Contains(errorValue.Details, "private/worktree") || strings.Contains(errorValue.Details, "ghp_secret") {
		t.Fatalf("bootstrap details exposed raw failure: %q", errorValue.Details)
	}
	if len(errorValue.Causes) != 1 || errorValue.Causes[0].Operation != models.AgentErrorCauseOperationResume ||
		errorValue.Causes[0].Code != models.AgentErrorCauseCodePermissionDenied {
		t.Fatalf("bootstrap causes = %#v", errorValue.Causes)
	}
}

func TestBuildBootstrapLastAgentErrorProjectsAuthenticationCause(t *testing.T) {
	failure := &lifecycle.BootstrapFailure{
		Operation: models.AgentErrorCauseOperationResume,
		Code:      models.AgentErrorCauseCodeAuthenticationRequired,
		Detail:    "Agent authentication is required.",
		SessionFailure: &agentctltypes.SessionOperationFailure{
			Code:        agentctltypes.SessionOperationFailureCodeAuthenticationRequired,
			AuthMethods: []streams.AuthMethodInfo{{ID: "cursor_login", Name: "Cursor login"}},
		},
		Cause: errors.New("private provider diagnostic"),
	}

	lastError := (&Executor{}).buildBootstrapLastAgentError(
		context.Background(), "task-1", "session-1", "execution-1", failure, true,
	)
	if lastError.Code != models.LaunchErrorCategoryGenericLaunchFailure {
		t.Fatalf("outer category = %q, want generic launch failure", lastError.Code)
	}
	if lastError.Phase != models.LaunchErrorPhaseBootstrap || lastError.ExecutionID != "execution-1" {
		t.Fatalf("durable bootstrap identity = %+v", lastError)
	}
	if len(lastError.Causes) != 1 || lastError.Causes[0].Operation != models.AgentErrorCauseOperationResume ||
		lastError.Causes[0].Code != models.AgentErrorCauseCodeAuthenticationRequired ||
		lastError.Causes[0].Detail != "Agent authentication is required." {
		t.Fatalf("durable authentication cause = %#v", lastError.Causes)
	}
	encoded, err := json.Marshal(lastError)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "cursor_login") || strings.Contains(string(encoded), "private provider diagnostic") {
		t.Fatalf("durable error should not contain transient methods or raw diagnostics: %s", encoded)
	}
}

func TestBuildBootstrapLastAgentErrorProjectsTypedSelectionEvidence(t *testing.T) {
	promptNotSent := true
	launchErr := &lifecycle.BootstrapFailure{
		Code:           models.AgentErrorCauseCodeModelUnavailable,
		Reason:         models.AgentErrorCauseReasonRequestedNotAdvertised,
		RequestedModel: "anthropic/claude-opus-4-8",
		EffectiveModel: "provider-default",
		PromptNotSent:  &promptNotSent,
		Cause:          errors.New("provider diagnostic token=must-not-leak"),
	}

	errorValue := (&Executor{}).buildBootstrapLastAgentError(
		context.Background(), "task-1", "session-1", "execution-1", launchErr, false,
	)
	if len(errorValue.Causes) != 1 {
		t.Fatalf("bootstrap causes = %#v", errorValue.Causes)
	}
	cause := errorValue.Causes[0]
	if cause.Operation != models.AgentErrorCauseOperationStart ||
		cause.Code != models.AgentErrorCauseCodeModelUnavailable ||
		cause.Reason != models.AgentErrorCauseReasonRequestedNotAdvertised ||
		cause.RequestedModel != "anthropic/claude-opus-4-8" ||
		cause.EffectiveModel != "provider-default" || cause.PromptNotSent == nil || !*cause.PromptNotSent {
		t.Fatalf("bootstrap selection cause = %+v", cause)
	}
	encoded, err := json.Marshal(errorValue)
	if err != nil {
		t.Fatalf("marshal safe bootstrap projection: %v", err)
	}
	if strings.Contains(string(encoded), "must-not-leak") || strings.Contains(string(encoded), "token=") {
		t.Fatalf("bootstrap projection exposed provider diagnostic: %s", encoded)
	}
}

func TestBootstrapFailureProjection(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-1"] = &models.TaskSession{
		ID:               "session-1",
		TaskID:           "task-1",
		State:            models.TaskSessionStateStarting,
		AgentExecutionID: "exec-1",
	}
	repo.tasks["task-1"] = &models.Task{ID: "task-1", State: v1.TaskStateReview}
	stopCh := make(chan struct{})
	manager := &mockAgentManager{
		startAgentProcessFunc: func(context.Context, string) error {
			return &lifecycle.BootstrapFailure{
				Operation: models.AgentErrorCauseOperationResume,
				Code:      models.AgentErrorCauseCodePermissionDenied,
				Detail:    "The required contribution access was denied.",
				Cause:     errors.New("permission denied for /private/worktree token=ghp_secret"),
			}
		},
		stopAgentFunc: func(context.Context, string, bool) error {
			close(stopCh)
			return nil
		},
	}
	exec := newTestExecutor(t, manager, repo)
	exec.SetOnSessionStateChange(func(ctx context.Context, _, sessionID string, state models.TaskSessionState, message string) error {
		return repo.UpdateTaskSessionState(ctx, sessionID, state, message)
	})
	exec.SetOnBootstrapFailureTransition(func(
		ctx context.Context,
		taskID, sessionID, _ string,
		_ models.TaskSessionState,
		_ string,
		_ string,
		errorValue models.LastAgentError,
	) (bool, models.TaskSessionState, error) {
		changed, _, err := repo.CommitBootstrapFailureIfCurrentExecution(
			ctx,
			taskID,
			sessionID,
			"exec-1",
			models.TaskSessionStateStarting,
			"",
			errorValue,
		)
		if err != nil || !changed {
			return changed, models.TaskSessionStateStarting, err
		}
		return true, models.TaskSessionStateFailed, nil
	})

	exec.runAgentProcessAsync(
		context.Background(), "task-1", "session-1", "exec-1",
		func(context.Context) { t.Fatal("onSuccess ran after bootstrap failure") },
		false, true,
	)
	select {
	case <-stopCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for failed execution cleanup")
	}

	session, err := repo.GetTaskSession(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if session.State != models.TaskSessionStateFailed {
		t.Fatalf("session state = %q, want FAILED", session.State)
	}
	if session.ErrorMessage != "The agent could not start." {
		t.Fatalf("session error message = %q, want safe generic copy", session.ErrorMessage)
	}
	errorValue, found := models.LoadLastAgentError(session.Metadata)
	if !found {
		t.Fatal("bootstrap failure was not persisted")
	}
	if errorValue.Phase != models.LaunchErrorPhaseBootstrap ||
		errorValue.ExecutionID != "exec-1" || errorValue.AttemptID != "exec-1" {
		t.Fatalf("bootstrap correlation = %+v", errorValue)
	}
	if errorValue.Stamp() == "" || len(errorValue.Causes) != 1 {
		t.Fatalf("bootstrap identity/cause = %+v", errorValue)
	}
	if strings.Contains(errorValue.Details, "private/worktree") || strings.Contains(errorValue.Details, "ghp_secret") {
		t.Fatalf("bootstrap details exposed raw startup error: %q", errorValue.Details)
	}
}

func TestContributionFetchLaunchFailureProjection(t *testing.T) {
	executor := &Executor{}
	const detail = "contribution source fetch failed: Git authentication is required"
	report := executor.buildLastAgentError(
		context.Background(), "task-1", "task-repo-1", &lifecycle.BootstrapFailure{Detail: detail},
	)
	require.Equal(t, detail, report.Details)
	require.Equal(t, []string{models.RecoveryActionRetryLaunch}, report.RecoveryActions)
	require.Len(t, report.Causes, 1)
	require.Equal(t, models.AgentErrorCauseCodeUnknown, report.Causes[0].Code)
	require.Equal(t, detail, report.Causes[0].Detail)
}

func TestBootstrapFailureHistoryRepairRunsAfterAcceptedCommitError(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-repair"] = &models.TaskSession{
		ID:               "session-repair",
		TaskID:           "task-repair",
		State:            models.TaskSessionStateStarting,
		AgentExecutionID: "exec-repair",
	}
	repo.tasks["task-repair"] = &models.Task{ID: "task-repair", State: v1.TaskStateReview}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	var repairCalls int
	exec.SetOnBootstrapFailureTransition(func(
		context.Context,
		string,
		string,
		string,
		models.TaskSessionState,
		string,
		string,
		models.LastAgentError,
	) (bool, models.TaskSessionState, error) {
		return true, models.TaskSessionStateFailed, errors.New("transcript write failed after admission")
	})
	exec.SetOnBootstrapFailureMessageRepair(func(
		context.Context,
		string,
		string,
		string,
		models.LastAgentError,
	) error {
		repairCalls++
		return nil
	})

	exec.handleAgentProcessStartFailure(
		context.Background(),
		"task-repair",
		"session-repair",
		"exec-repair",
		errors.New("agent process failed to start"),
		false,
		false,
	)

	if repairCalls != 1 {
		t.Fatalf("bootstrap history repair calls = %d, want 1", repairCalls)
	}
}

func TestBootstrapFailureSuccessorFence(t *testing.T) {
	repo := newMockRepository()
	successor := models.LastAgentError{
		Message:          "The agent could not start.",
		OccurredAt:       time.Now().UTC(),
		AgentExecutionID: "exec-new",
		ExecutionID:      "exec-new",
		Phase:            models.LaunchErrorPhaseBootstrap,
		AttemptID:        "exec-new",
		Code:             models.LaunchErrorCategoryGenericLaunchFailure,
		Details:          "operation=agent_bootstrap; cause=timeout",
		StampValue:       "successor-stamp",
	}
	repo.sessions["session-1"] = &models.TaskSession{
		ID:               "session-1",
		TaskID:           "task-1",
		State:            models.TaskSessionStateRunning,
		AgentExecutionID: "exec-new",
		Metadata: map[string]interface{}{
			models.SessionMetaKeyLastAgentError: successor,
		},
	}
	stopCh := make(chan struct{})
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "exec-new", nil
		},
		stopAgentFunc: func(context.Context, string, bool) error {
			close(stopCh)
			return nil
		},
	}
	exec := newTestExecutor(t, manager, repo)
	exec.handleAgentProcessStartFailure(
		context.Background(), "task-1", "session-1", "exec-old",
		&lifecycle.BootstrapFailure{
			Operation: models.AgentErrorCauseOperationResume,
			Code:      models.AgentErrorCauseCodePermissionDenied,
			Detail:    "The required contribution access was denied.",
			Cause:     errors.New("old execution failed"),
		},
		true, true,
	)
	select {
	case <-stopCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for stale execution cleanup")
	}

	session, err := repo.GetTaskSession(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if session.State != models.TaskSessionStateRunning {
		t.Fatalf("successor session state = %q, want RUNNING", session.State)
	}
	current, found := models.LoadLastAgentError(session.Metadata)
	if !found || current.Stamp() != "successor-stamp" {
		t.Fatalf("successor error = %+v, found=%t; stale failure replaced it", current, found)
	}
}

func TestBootstrapFailureCASMissDoesNotStopSameExecutionRetry(t *testing.T) {
	const attemptID = "start-attempt-old"
	repo := newMockRepository()
	repo.sessions["session-retry"] = &models.TaskSession{
		ID:               "session-retry",
		TaskID:           "task-retry",
		State:            models.TaskSessionStateStarting,
		AgentExecutionID: "exec-shared",
		Metadata:         map[string]interface{}{models.SessionMetaKeyAgentStartAttemptID: attemptID},
	}
	var stopCalls int
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "exec-shared", nil
		},
		stopAgentFunc: func(context.Context, string, bool) error {
			stopCalls++
			return nil
		},
	}
	exec := newTestExecutor(t, manager, repo)
	exec.SetOnBootstrapFailureTransition(func(
		_ context.Context,
		_, sessionID, _ string,
		_ models.TaskSessionState,
		_ string,
		expectedStartAttemptID string,
		_ models.LastAgentError,
	) (bool, models.TaskSessionState, error) {
		if expectedStartAttemptID != attemptID {
			t.Fatalf("attempt ID = %q, want %q", expectedStartAttemptID, attemptID)
		}
		// A retry reuses the same execution but advances the durable attempt
		// identity after the stale attempt's ownership read and before its CAS.
		repo.mu.Lock()
		repo.sessions[sessionID].Metadata[models.SessionMetaKeyAgentStartAttemptID] = "start-attempt-new"
		repo.mu.Unlock()
		return false, models.TaskSessionStateStarting, nil
	})

	owned := exec.handleAgentProcessStartFailure(
		context.Background(),
		"task-retry",
		"session-retry",
		"exec-shared",
		errors.New("stale attempt failed"),
		true,
		false,
		attemptID,
	)
	if owned {
		t.Fatal("stale attempt was reported as owner after its failure CAS missed")
	}
	if stopCalls != 0 {
		t.Fatalf("StopAgent calls = %d, want 0 for the same-execution retry", stopCalls)
	}
	session, err := repo.GetTaskSession(context.Background(), "session-retry")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if session.State != models.TaskSessionStateStarting {
		t.Fatalf("retry session state = %q, want STARTING", session.State)
	}
	if models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID]) != "start-attempt-new" {
		t.Fatal("retry attempt identity was overwritten")
	}
	if _, found := models.LoadLastAgentError(session.Metadata); found {
		t.Fatal("stale attempt error replaced the retry's session metadata")
	}
}

type bootstrapFailureSuccessorFenceRepository struct {
	*mockRepository
	successor      models.LastAgentError
	expectedStamp  string
	commitCallSeen bool
}

func (r *bootstrapFailureSuccessorFenceRepository) CommitBootstrapFailureIfCurrentExecution(
	_ context.Context,
	_, sessionID, _ string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	_ models.LastAgentError,
) (bool, time.Time, error) {
	r.commitCallSeen = true
	if expectedState != models.TaskSessionStateStarting && expectedState != models.TaskSessionStateRunning {
		return false, time.Time{}, errors.New("unexpected bootstrap state")
	}
	if expectedStamp != r.expectedStamp {
		return false, time.Time{}, errors.New("bootstrap stamp was not captured from the final ownership read")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.sessions[sessionID]
	session.AgentExecutionID = "exec-new"
	session.State = models.TaskSessionStateRunning
	session.Metadata = map[string]interface{}{
		models.SessionMetaKeyLastAgentError: r.successor,
	}
	return false, time.Time{}, nil
}

func TestBootstrapFailureSuccessorFenceAfterFinalOwnershipRead(t *testing.T) {
	oldError := models.LastAgentError{
		Message:    "previous bootstrap failure",
		OccurredAt: time.Date(2026, 9, 11, 9, 0, 0, 0, time.UTC),
		StampValue: "old-stamp",
	}
	successor := models.LastAgentError{
		Message:          "The agent could not start.",
		OccurredAt:       time.Now().UTC(),
		AgentExecutionID: "exec-new",
		ExecutionID:      "exec-new",
		Phase:            models.LaunchErrorPhaseBootstrap,
		AttemptID:        "exec-new",
		Code:             models.LaunchErrorCategoryGenericLaunchFailure,
		Details:          "operation=agent_bootstrap; cause=successor",
		StampValue:       "successor-stamp",
	}
	for _, test := range []struct {
		name          string
		metadata      map[string]interface{}
		expectedStamp string
	}{
		{name: "absent error"},
		{
			name: "unchanged stamp",
			metadata: map[string]interface{}{
				models.SessionMetaKeyLastAgentError: oldError,
			},
			expectedStamp: "old-stamp",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &bootstrapFailureSuccessorFenceRepository{
				mockRepository: newMockRepository(),
				successor:      successor,
				expectedStamp:  test.expectedStamp,
			}
			repo.sessions["session-1"] = &models.TaskSession{
				ID:               "session-1",
				TaskID:           "task-1",
				State:            models.TaskSessionStateStarting,
				AgentExecutionID: "exec-old",
				Metadata:         test.metadata,
			}
			stopCh := make(chan struct{})
			manager := &mockAgentManager{
				getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
					return "exec-old", nil
				},
				stopAgentFunc: func(context.Context, string, bool) error {
					close(stopCh)
					return nil
				},
			}
			exec := newTestExecutor(t, manager, repo)
			exec.handleAgentProcessStartFailure(
				context.Background(), "task-1", "session-1", "exec-old",
				errors.New("old execution failed"), true, true,
			)
			select {
			case <-stopCh:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for stale execution cleanup")
			}
			if !repo.commitCallSeen {
				t.Fatal("atomic bootstrap failure committer was not used")
			}
			session, err := repo.GetTaskSession(context.Background(), "session-1")
			if err != nil {
				t.Fatalf("GetTaskSession: %v", err)
			}
			if session.State != models.TaskSessionStateRunning || session.AgentExecutionID != "exec-new" {
				t.Fatalf("successor session = %+v, want RUNNING/exec-new", session)
			}
			current, found := models.LoadLastAgentError(session.Metadata)
			if !found || current.Stamp() != "successor-stamp" {
				t.Fatalf("successor error = %+v, found=%t; stale failure replaced it", current, found)
			}
		})
	}
}

func TestBuildLastAgentErrorNamesDamagedDeliveryRecord(t *testing.T) {
	exec := &Executor{}
	launchErr := fmt.Errorf("failed to create execution: %w", agentruntime.ErrDeliveryJournalDamaged)

	errorValue := exec.buildLastAgentError(context.Background(), "task-1", "", launchErr)

	if len(errorValue.Causes) != 1 || errorValue.Causes[0].Code != models.AgentErrorCauseCodeDeliveryRecordDamaged {
		t.Fatalf("launch causes = %+v, want damaged delivery record", errorValue.Causes)
	}
}
