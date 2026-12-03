package agentchat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/scheduler"
	"github.com/kandev/kandev/internal/office/shared"
	"github.com/kandev/kandev/internal/runs/commentkeys"
)

var errAdmissionRefused = errors.New("could not queue chat message")

var errMessageNotFound = errors.New("chat message not found")

var errInvalidMessage = errors.New("invalid message or submission ID")

// Service accepts sends after the transport has authorized the actor to manage the workspace.
type Service struct {
	repo      *sqlite.Repository
	scheduler *scheduler.SchedulerService
}

type Submission struct {
	ProjectID    string `json:"project_id,omitempty"`
	SubmissionID string `json:"submission_id"`
	Body         string `json:"body"`
	RetryID      string `json:"retry_id"`
}

func (s *Service) Send(ctx context.Context, workspaceID, agentID, actor string, req Submission) (string, error) {
	msg, err := s.resolveMessage(ctx, workspaceID, agentID, actor, req)
	if err != nil {
		return "", err
	}
	states, err := s.repo.AgentChatDelivery(ctx, []string{msg.ID})
	if err != nil {
		return msg.ID, err
	}
	if _, exists := states[msg.ID]; exists {
		return msg.ID, s.repo.RecordChatDelivery(ctx, msg.ID)
	}
	outcome, err := s.scheduler.QueueRunCtx(ctx, agentID, scheduler.RunContext{
		Reason: scheduler.RunReasonTaskComment, TaskID: msg.TaskID, WorkspaceID: workspaceID,
		ActorType: "user", ActorID: actor, CommentID: msg.ID, IdempotencyKey: commentkeys.TaskComment(msg.ID),
		ExtraPayload: map[string]any{shared.PayloadAgentChat: true},
	})
	if err != nil {
		return msg.ID, err
	}
	if outcome != shared.QueueOutcomeQueued && outcome != shared.QueueOutcomeDeduped {
		return msg.ID, fmt.Errorf("%w: %s", errAdmissionRefused, outcome)
	}
	return msg.ID, s.repo.RecordChatDelivery(ctx, msg.ID)
}

func (s *Service) resolveMessage(ctx context.Context, workspaceID, agentID, actor string, req Submission) (*models.TaskComment, error) {
	if req.RetryID != "" {
		if req.SubmissionID != "" || req.Body != "" || req.ProjectID != "" {
			return nil, errInvalidMessage
		}
		msg, err := s.repo.ChatMessageForRetry(ctx, workspaceID, agentID, actor, req.RetryID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errMessageNotFound
		}
		return msg, err
	}
	body := strings.TrimSpace(req.Body)
	if _, err := uuid.Parse(req.SubmissionID); err != nil || body == "" || len(body) > 32000 {
		return nil, errInvalidMessage
	}
	agent, err := s.repo.GetAgentInstance(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if agent.WorkspaceID == "" || agent.WorkspaceID != workspaceID {
		return nil, sql.ErrNoRows
	}
	return s.repo.SaveAgentChatMessage(ctx, workspaceID, agentID, actor, req.SubmissionID, body, req.ProjectID)
}
