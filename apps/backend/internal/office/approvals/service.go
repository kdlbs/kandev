package approvals

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/shared"
	runsservice "github.com/kandev/kandev/internal/runs/service"

	"go.uber.org/zap"
)

// Repo is the persistence interface required by ApprovalService.
type Repo interface {
	CreateApproval(ctx context.Context, approval *Approval) error
	GetApproval(ctx context.Context, id string) (*Approval, error)
	ListApprovals(ctx context.Context, workspaceID string) ([]*Approval, error)
	ListPendingApprovals(ctx context.Context, workspaceID string) ([]*Approval, error)
	UpdateApproval(ctx context.Context, approval *Approval) error
	UpdateApprovalIfStatus(ctx context.Context, approval *Approval, expectedStatus string) (bool, error)
}

// AgentWriter activates agents by updating their status.
type AgentWriter interface {
	UpdateAgentStatusFields(ctx context.Context, agentID, status, pauseReason string) error
}

// RunQueuer enqueues run requests for agent instances, attributed to a
// typed actor (AC-OFFICE-RUN-CAUSATION-001.15).
type RunQueuer interface {
	QueueRunWithActor(
		ctx context.Context,
		agentInstanceID, reason, payload, idempotencyKey string,
		actorKind runsmodels.ActorKind, actorID string,
		causingRunID string,
	) (runsservice.QueueOutcome, error)
}

// SkillApprovalApplier applies or closes a skill proposal when its approval is
// decided. It receives the committed approval row.
type SkillApprovalApplier interface {
	ApplySkillApproval(ctx context.Context, approval *models.Approval) error
}

// ApprovalService handles approval CRUD and decide logic.
type ApprovalService struct {
	repo         Repo
	logger       *logger.Logger
	activity     shared.ActivityLogger
	runs         RunQueuer
	agentWriter  AgentWriter
	skillChanges SkillApprovalApplier
	eventBus     bus.EventBus
}

// NewApprovalService constructs an ApprovalService.
func NewApprovalService(
	repo Repo,
	log *logger.Logger,
	activity shared.ActivityLogger,
	runs RunQueuer,
) *ApprovalService {
	return &ApprovalService{
		repo:     repo,
		logger:   log.WithFields(zap.String("component", "approvals-service")),
		activity: activity,
		runs:     runs,
	}
}

// SetAgentWriter wires in an agent writer for activating agents on approval.
func (s *ApprovalService) SetAgentWriter(w AgentWriter) {
	s.agentWriter = w
}

// SetEventBus wires approval lifecycle broadcasts for mounted inboxes.
func (s *ApprovalService) SetEventBus(eventBus bus.EventBus) {
	s.eventBus = eventBus
}

// SetSkillApprovalApplier wires in the skill writer that publishes an approved
// proposal or closes a rejected one.
func (s *ApprovalService) SetSkillApprovalApplier(a SkillApprovalApplier) {
	s.skillChanges = a
}

// CreateApprovalWithActivity creates a new approval, logs the activity, and
// returns the created approval.
func (s *ApprovalService) CreateApprovalWithActivity(ctx context.Context, approval *Approval) error {
	if approval.Status == "" {
		approval.Status = StatusPending
	}
	if err := s.repo.CreateApproval(ctx, approval); err != nil {
		return fmt.Errorf("create approval: %w", err)
	}

	s.activity.LogActivity(ctx, approval.WorkspaceID, "system", approval.RequestedByAgentProfileID,
		"approval.created", "approval", approval.ID,
		fmt.Sprintf(`{"type":%q}`, approval.Type))

	s.logger.Info("approval created",
		zap.String("approval_id", approval.ID),
		zap.String("type", approval.Type))
	s.publishApprovalEvent(ctx, events.OfficeApprovalCreated, approval)
	return nil
}

// DecideApproval resolves an approval and performs side effects based on the
// approval type: activating agents, moving tasks, creating skills, and
// queuing runs for the requesting agent. actorKind identifies who decidedBy
// actually is (an authenticated agent, or a human/UI caller) so the queued
// approval_resolved run carries a real actor instead of a hardcoded default.
func (s *ApprovalService) DecideApproval(
	ctx context.Context,
	approvalID, status, decidedBy string,
	actorKind runsmodels.ActorKind,
	note string,
) (*Approval, error) {
	if status != StatusApproved && status != StatusRejected {
		return nil, fmt.Errorf("invalid status: %s (must be approved or rejected)", status)
	}

	approval, err := s.repo.GetApproval(ctx, approvalID)
	if err != nil {
		return nil, fmt.Errorf("get approval: %w", err)
	}
	if approval.Status != StatusPending {
		return nil, fmt.Errorf("approval already decided: %s", approval.Status)
	}

	now := time.Now().UTC()
	approval.Status = models.ApprovalStatus(status)
	approval.DecisionNote = note
	approval.DecidedBy = decidedBy
	approval.DecidedAt = &now

	// Apply side effects before committing the terminal decision. A failure
	// leaves the approval pending, so a later decision retries the same
	// idempotent application instead of stranding an approved row with no
	// corresponding change.
	if err := s.applyApprovalSideEffects(ctx, approval, actorKind); err != nil {
		s.logger.Error("approval side effects failed",
			zap.String("approval_id", approvalID),
			zap.Error(err))
		return approval, fmt.Errorf("approval side effect failed; decision remains pending: %w", err)
	}

	advanced, err := s.repo.UpdateApprovalIfStatus(ctx, approval, StatusPending)
	if err != nil {
		return approval, fmt.Errorf("side effect applied but decision commit failed; retry is safe: %w", err)
	}
	if !advanced {
		return nil, fmt.Errorf("approval already decided or changed concurrently")
	}

	s.activity.LogActivity(ctx, approval.WorkspaceID, "user", decidedBy,
		"approval.resolved", "approval", approval.ID,
		fmt.Sprintf(`{"status":%q,"type":%q}`, status, approval.Type))

	s.logger.Info("approval decided",
		zap.String("approval_id", approvalID),
		zap.String("status", status))
	s.publishApprovalEvent(ctx, events.OfficeApprovalResolved, approval)
	return approval, nil
}

func (s *ApprovalService) publishApprovalEvent(ctx context.Context, eventType string, approval *models.Approval) {
	if s.eventBus == nil || approval == nil {
		return
	}
	payload, err := json.Marshal(map[string]string{
		"approval_id":  approval.ID,
		"workspace_id": approval.WorkspaceID,
		"type":         approval.Type,
		"status":       string(approval.Status),
	})
	if err != nil {
		return
	}
	event := bus.NewEvent(eventType, "office-approvals", payload)
	if err := s.eventBus.Publish(ctx, eventType, event); err != nil {
		s.logger.Warn("publish approval event failed",
			zap.String("approval_id", approval.ID), zap.Error(err))
	}
}

// GetApproval returns an approval by ID.
func (s *ApprovalService) GetApproval(ctx context.Context, id string) (*Approval, error) {
	return s.repo.GetApproval(ctx, id)
}

// GetPendingApprovals returns all pending approvals for a workspace.
func (s *ApprovalService) GetPendingApprovals(ctx context.Context, wsID string) ([]*Approval, error) {
	return s.repo.ListPendingApprovals(ctx, wsID)
}

// ListApprovals returns all approvals for a workspace.
func (s *ApprovalService) ListApprovals(ctx context.Context, wsID string) ([]*Approval, error) {
	return s.repo.ListApprovals(ctx, wsID)
}

// applyApprovalSideEffects handles type-specific logic after an approval is
// decided. Each case is intentionally simple; complex orchestration belongs
// in the scheduler/run layer.
func (s *ApprovalService) applyApprovalSideEffects(
	ctx context.Context, approval *Approval, actorKind runsmodels.ActorKind,
) error {
	if approval.Status == StatusRejected {
		if approval.Type == ApprovalTypeHireAgent {
			return s.onHireAgentRejected(ctx, approval, actorKind)
		}
		if approval.Type == ApprovalTypeSkillCreation && s.skillChanges != nil {
			if err := s.skillChanges.ApplySkillApproval(ctx, approval); err != nil {
				return err
			}
		}
		return s.queueApprovalRun(ctx, approval, actorKind)
	}

	switch approval.Type {
	case ApprovalTypeHireAgent:
		return s.onHireAgentApproved(ctx, approval, actorKind)
	case ApprovalTypeTaskReview:
		// Task state transitions are handled by the orchestrator via runs.
		return s.queueApprovalRun(ctx, approval, actorKind)
	case ApprovalTypeSkillCreation:
		if s.skillChanges != nil {
			if err := s.skillChanges.ApplySkillApproval(ctx, approval); err != nil {
				return err
			}
		}
		return s.queueApprovalRun(ctx, approval, actorKind)
	default:
		return s.queueApprovalRun(ctx, approval, actorKind)
	}
}

func (s *ApprovalService) onHireAgentApproved(
	ctx context.Context, approval *Approval, actorKind runsmodels.ActorKind,
) error {
	agentID := extractAgentProfileID(approval.Payload)
	if agentID != "" && s.agentWriter != nil {
		if err := s.agentWriter.UpdateAgentStatusFields(ctx, agentID, "idle", ""); err != nil {
			s.logger.Warn("failed to activate agent on hire approval",
				zap.String("agent_id", agentID),
				zap.Error(err))
		}
	}
	return s.queueApprovalRun(ctx, approval, actorKind)
}

func (s *ApprovalService) onHireAgentRejected(
	ctx context.Context, approval *Approval, actorKind runsmodels.ActorKind,
) error {
	agentID := extractAgentProfileID(approval.Payload)
	if agentID != "" && s.agentWriter != nil {
		if err := s.agentWriter.UpdateAgentStatusFields(ctx, agentID, "stopped", "hire rejected"); err != nil {
			s.logger.Warn("failed to stop agent on hire rejection",
				zap.String("agent_id", agentID),
				zap.Error(err))
		}
	}
	return s.queueApprovalRun(ctx, approval, actorKind)
}

// extractAgentProfileID attempts to parse an agent_profile_id from the approval payload JSON.
func extractAgentProfileID(payload string) string {
	if payload == "" {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return ""
	}
	id, _ := m["agent_profile_id"].(string)
	return id
}

func (s *ApprovalService) queueApprovalRun(
	ctx context.Context, approval *Approval, actorKind runsmodels.ActorKind,
) error {
	if approval.RequestedByAgentProfileID == "" {
		return nil
	}
	payload := fmt.Sprintf(
		`{"approval_id":%q,"type":%q,"status":%q,"note":%q}`,
		approval.ID, approval.Type, approval.Status, approval.DecisionNote,
	)
	idempotencyKey := "approval:" + approval.ID
	// An approval decision is triggered by an HTTP request (a human or an
	// authenticated agent deciding it), not from within an agent's own
	// run, so there is no live causing run to chain from: this always
	// roots a new causation chain (AC-OFFICE-RUN-CAUSATION-001.2).
	_, err := s.runs.QueueRunWithActor(ctx, approval.RequestedByAgentProfileID,
		"approval_resolved", payload, idempotencyKey, actorKind, approval.DecidedBy, "")
	return err
}
