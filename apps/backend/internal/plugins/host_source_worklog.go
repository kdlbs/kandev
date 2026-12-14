package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	maxSourceIssueWorklogComment = 32768
	maxSourceIssueWorklogSeconds = 30 * 24 * 60 * 60
)

type exactSourceIssueWorklogManager struct{ host *pluginHost }

func (h *pluginHost) SourceIssueWorklog() pluginsdk.ExactSourceIssueWorklogManager {
	return exactSourceIssueWorklogManager{host: h}
}

func (m exactSourceIssueWorklogManager) Log(
	ctx context.Context,
	command pluginsdk.SourceIssueWorklogCommand,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	started, err := validateSourceIssueWorklog(command)
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_worklog"}, nil, nil
	}
	command.StartedAt = started.UTC().Format(time.RFC3339Nano)
	command.IdempotencyKey = sourceIssueWorklogLedgerKey(command.TaskID, command.SessionID, command.IdempotencyKey)
	return m.host.applySourceIssueWritebackValidated(ctx, pluginsdk.SourceIssueWritebackCommand{
		RequestID: command.RequestID, WorkspaceID: command.WorkspaceID, TaskID: command.TaskID,
		IdempotencyKey: command.IdempotencyKey, ExpectedTaskResourceVersion: command.ExpectedTaskResourceVersion,
		ExpectedSourceResourceVersion: command.ExpectedSourceResourceVersion,
		ApprovalRevision:              command.ApprovalRevision, ManifestDigest: command.ManifestDigest,
		SessionID: command.SessionID, DurationSeconds: command.DurationSeconds,
		StartedAt: command.StartedAt, Comment: command.Comment,
	}, sourceIssueOperationWorklog, func(ctx context.Context, command pluginsdk.SourceIssueWritebackCommand) error {
		member, err := m.host.taskSessionBelongsToTask(ctx, command.WorkspaceID, command.TaskID, command.SessionID)
		if err != nil {
			return errSourceIssueSessionLookup
		}
		if !member {
			return errSourceIssueSessionNotOnTask
		}
		return nil
	})
}

func validateSourceIssueWorklog(command pluginsdk.SourceIssueWorklogCommand) (time.Time, error) {
	if !isBoundedApprovalIdentifier(command.RequestID) || !isBoundedApprovalIdentifier(command.WorkspaceID) ||
		!isBoundedApprovalIdentifier(command.TaskID) || !isBoundedApprovalIdentifier(command.SessionID) ||
		!isBoundedApprovalIdentifier(command.IdempotencyKey) ||
		!isBoundedApprovalIdentifier(command.ExpectedTaskResourceVersion) ||
		!isBoundedApprovalIdentifier(command.ExpectedSourceResourceVersion) ||
		command.ApprovalRevision == 0 || !isBoundedApprovalIdentifier(command.ManifestDigest) {
		return time.Time{}, errors.New("required worklog identity is missing or invalid")
	}
	if command.DurationSeconds <= 0 || command.DurationSeconds > maxSourceIssueWorklogSeconds {
		return time.Time{}, errors.New("worklog duration must be positive and bounded")
	}
	started, err := time.Parse(time.RFC3339, strings.TrimSpace(command.StartedAt))
	if err != nil {
		return time.Time{}, errors.New("worklog start time must be RFC 3339")
	}
	if len(command.Comment) > maxSourceIssueWorklogComment || strings.ContainsRune(command.Comment, '\x00') {
		return time.Time{}, errors.New("worklog comment is invalid")
	}
	return started, nil
}

// sourceIssueWorklogLedgerKey scopes the caller's key to the task and session
// so two sessions cannot collide on the same caller-supplied key.
func sourceIssueWorklogLedgerKey(taskID, sessionID, key string) string {
	digest := sha256.Sum256([]byte(taskID + "\x00" + sessionID + "\x00" + key))
	return "worklog:" + hex.EncodeToString(digest[:])
}

func (h *pluginHost) taskSessionBelongsToTask(ctx context.Context, workspaceID, taskID, sessionID string) (bool, error) {
	if h.taskData == nil {
		return false, errors.New("task data is unavailable")
	}
	task, err := h.taskData.GetTask(ctx, taskID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			return false, nil
		}
		return false, err
	}
	if task == nil || task.WorkspaceID != workspaceID {
		return false, nil
	}
	sessions, err := h.taskData.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, err
	}
	for _, session := range sessions {
		if session != nil && session.ID == sessionID {
			return true, nil
		}
	}
	return false, nil
}
