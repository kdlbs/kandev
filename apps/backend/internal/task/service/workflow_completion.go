package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/statussummary"
)

const (
	WorkflowCompletionRequestRetry  = "retry"
	WorkflowCompletionRequestSelect = "selection"
)

type WorkflowCompletionRecoverySnapshot struct {
	Summary *statussummary.WorkflowCompletionSummary `json:"summary,omitempty"`
	Version string                                   `json:"version"`
	Actions []string                                 `json:"actions"`
	Links   []models.WorkflowCompletionLinkChoice    `json:"links"`
}

type WorkflowCompletionRecoveryResult struct {
	OperationID    string                                   `json:"operation_id"`
	AlreadyApplied bool                                     `json:"already_applied"`
	Version        string                                   `json:"version"`
	Summary        *statussummary.WorkflowCompletionSummary `json:"summary,omitempty"`
}

func (s *Service) GetWorkflowCompletionRecovery(
	ctx context.Context,
	taskID string,
) (*WorkflowCompletionRecoverySnapshot, error) {
	if err := s.authorizeTaskScope(ctx, taskID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	repo, ok := s.tasks.(repository.WorkflowCompletionRepository)
	if !ok {
		return &WorkflowCompletionRecoverySnapshot{Actions: []string{}, Links: []models.WorkflowCompletionLinkChoice{}}, nil
	}
	evaluation, err := repo.GetCurrentWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil {
		return nil, err
	}
	snapshot := &WorkflowCompletionRecoverySnapshot{Actions: []string{}, Links: []models.WorkflowCompletionLinkChoice{}}
	if evaluation == nil {
		return snapshot, nil
	}
	snapshot.Summary = statussummary.WorkflowCompletionSummaryFromEvaluation(evaluation)
	snapshot.Version = workflowCompletionVersion(evaluation.Version)
	if task != nil && task.WorkspaceID != "" {
		snapshot.Links, err = repo.ListWorkflowCompletionLinks(ctx, taskID, task.WorkspaceID)
		if err != nil {
			return nil, err
		}
	}
	checkingActive := evaluation.State == models.WorkflowCompletionStateChecking &&
		!models.WorkflowCompletionLeaseExpired(evaluation, time.Now().UTC())
	if evaluation.State != models.WorkflowCompletionStateComplete && !checkingActive &&
		evaluation.State != models.WorkflowCompletionStateReserved {
		snapshot.Actions = append(snapshot.Actions, WorkflowCompletionRequestRetry)
	}
	if evaluation.Action == "select_change_request" && len(snapshot.Links) > 0 {
		snapshot.Actions = append(snapshot.Actions, WorkflowCompletionRequestSelect)
	}
	return snapshot, nil
}

func (s *Service) RequestWorkflowCompletionRecovery(
	ctx context.Context,
	taskID, action, version, operationID, linkID string,
) (*WorkflowCompletionRecoveryResult, error) {
	if err := s.authorizeTaskScope(ctx, taskID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	repo, ok := s.tasks.(repository.WorkflowCompletionRepository)
	if !ok || task == nil {
		return nil, repoerrors.ErrTaskNotFound
	}
	versionNumber, err := validateWorkflowCompletionRecoveryAction(version, action, linkID)
	if err != nil {
		return nil, err
	}
	parsedOperationID, err := parseWorkflowCompletionOperationID(operationID)
	if err != nil {
		return nil, err
	}
	digestInput := action + "\x00" + version + "\x00" + linkID
	digest := sha256.Sum256([]byte(digestInput))
	result, err := repo.RequestWorkflowCompletion(ctx, models.WorkflowCompletionRequest{
		TaskID: taskID, WorkspaceID: task.WorkspaceID, ExpectedVersion: versionNumber,
		OperationID: parsedOperationID.String(), PayloadDigest: hex.EncodeToString(digest[:]),
		SelectedCandidateID: linkID,
	})
	if err != nil {
		return nil, err
	}
	if err := s.publishWorkflowCompletionRetryRequested(ctx, taskID, parsedOperationID); err != nil {
		return nil, err
	}
	return &WorkflowCompletionRecoveryResult{
		OperationID: parsedOperationID.String(), AlreadyApplied: result.AlreadyApplied,
		Version: workflowCompletionVersion(result.Evaluation.Version),
		Summary: statussummary.WorkflowCompletionSummaryFromEvaluation(result.Evaluation),
	}, nil
}

func validateWorkflowCompletionRecoveryAction(version, action, linkID string) (int64, error) {
	versionNumber, valid := parseWorkflowCompletionVersion(version)
	if !valid || action != WorkflowCompletionRequestRetry && action != WorkflowCompletionRequestSelect ||
		action == WorkflowCompletionRequestRetry && linkID != "" ||
		action == WorkflowCompletionRequestSelect && strings.TrimSpace(linkID) == "" {
		return 0, repoerrors.ErrWorkflowCompletionRequestInvalid
	}
	return versionNumber, nil
}

func parseWorkflowCompletionOperationID(operationID string) (uuid.UUID, error) {
	trimmed := strings.TrimSpace(operationID)
	parsed, err := uuid.Parse(trimmed)
	if err != nil || parsed.String() != trimmed {
		return uuid.Nil, repoerrors.ErrWorkflowCompletionRequestInvalid
	}
	return parsed, nil
}

func (s *Service) publishWorkflowCompletionRetryRequested(
	ctx context.Context,
	taskID string,
	operationID uuid.UUID,
) error {
	if s.eventBus == nil {
		return nil
	}
	data := map[string]string{"task_id": taskID, "operation_id": operationID.String()}
	event := bus.NewEvent(events.WorkflowCompletionRetryRequested, "task-service", data)
	return s.eventBus.Publish(ctx, events.WorkflowCompletionRetryRequested, event)
}

func parseWorkflowCompletionVersion(value string) (int64, bool) {
	if len(value) < 2 || value[0] != 'v' {
		return 0, false
	}
	version, err := strconv.ParseInt(value[1:], 10, 64)
	return version, err == nil && version > 0 && "v"+strconv.FormatInt(version, 10) == value
}

func workflowCompletionVersion(version int64) string {
	return "v" + strconv.FormatInt(version, 10)
}
