package agentchat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/scheduler"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
	"github.com/kdlbs/kandev/apps/backend/internal/runs/commentkeys"
	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
)

var errAdmissionRefused = errors.New("could not queue chat message")

var errMessageNotFound = errors.New("chat message not found")

var errInvalidMessage = errors.New("invalid message or submission ID")

var errUnsupportedExecutor = errors.New("selected execution profile cannot return a saved chat reply")

const workspacePausedOutcome = "workspace_paused"

type chatRunScheduler interface {
	QueueRunCtx(context.Context, string, scheduler.RunContext) (runsservice.QueueOutcome, error)
}

// Service accepts sends after the transport has authorized the actor to manage the workspace.
type Service struct {
	repo      *sqlite.Repository
	scheduler chatRunScheduler
}

type Submission struct {
	ProjectID    string `json:"project_id,omitempty"`
	SubmissionID string `json:"submission_id"`
	Body         string `json:"body"`
	RetryID      string `json:"retry_id"`
}

func (s *Service) Send(ctx context.Context, workspaceID, agentID, actor string, req Submission) (string, error) {
	agent, err := s.repo.GetAgentInstance(ctx, agentID)
	if err != nil {
		return "", err
	}
	if agent.WorkspaceID == "" || agent.WorkspaceID != workspaceID {
		return "", sql.ErrNoRows
	}
	if !chatReplyAvailable(agent) {
		return "", errUnsupportedExecutor
	}
	msg, err := s.resolveMessage(ctx, workspaceID, agentID, actor, req)
	if err != nil {
		return "", err
	}
	states, err := s.repo.AgentChatDelivery(ctx, []string{msg.ID})
	if err != nil {
		return msg.ID, err
	}
	idempotencyKey := commentkeys.TaskComment(msg.ID)
	if state, exists := states[msg.ID]; exists {
		if !retryUnlaunchedPause(state) {
			return msg.ID, s.repo.RecordChatDelivery(ctx, msg.ID)
		}
		idempotencyKey += ":retry:" + state.RunID
	}
	outcome, err := s.scheduler.QueueRunCtx(ctx, agentID, scheduler.RunContext{
		Reason: scheduler.RunReasonTaskComment, TaskID: msg.TaskID, WorkspaceID: workspaceID,
		ActorType: "user", ActorID: actor, CommentID: msg.ID, IdempotencyKey: idempotencyKey,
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

func chatReplyAvailable(agent *models.AgentInstance) bool {
	return agent != nil && !agent.CLIPassthrough
}

func retryUnlaunchedPause(state sqlite.ChatDelivery) bool {
	return state.Status == "finished" && state.Outcome == workspacePausedOutcome && state.RunID != ""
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
	return s.repo.SaveAgentChatMessage(ctx, workspaceID, agentID, actor, req.SubmissionID, body, req.ProjectID)
}
