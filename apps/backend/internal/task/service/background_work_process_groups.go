package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type TurnProcessGroupDispatcher interface {
	ListTurnProcessGroups(
		ctx context.Context,
		executionID string,
		req streams.TurnProcessGroupListRequest,
	) (streams.TurnProcessGroupListResponse, error)
}

func (s *Service) ListTurnProcessGroups(
	ctx context.Context,
	sessionID string,
) (streams.TurnProcessGroupListResponse, error) {
	unknown := streams.TurnProcessGroupListResponse{Status: streams.TurnProcessGroupListUnknown}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return unknown, errors.New("session id is required")
	}
	if err := s.AuthorizeSessionAccess(ctx, sessionID); err != nil {
		return unknown, err
	}
	hold, err := s.loadWakeupHold(ctx, sessionID)
	if err != nil {
		return unknown, nil
	}
	if hold == nil || !wakeupHoldAllowsProcessGroups(hold.State) {
		return streams.TurnProcessGroupListResponse{
			Status: streams.TurnProcessGroupListNotApplicable,
		}, nil
	}
	return s.listActiveTurnProcessGroups(ctx, sessionID, hold, unknown)
}

func (s *Service) listActiveTurnProcessGroups(
	ctx context.Context,
	sessionID string,
	hold *models.WakeupHold,
	unknown streams.TurnProcessGroupListResponse,
) (streams.TurnProcessGroupListResponse, error) {
	unknown.HoldRevision = hold.Revision
	if hold.TurnStartedAt.IsZero() || s.backgroundWorkActionDispatcher == nil {
		return unknown, nil
	}
	dispatcher, ok := s.backgroundWorkActionDispatcher.(TurnProcessGroupDispatcher)
	if !ok {
		return unknown, nil
	}
	executionID, err := s.resolveSessionExecutionID(ctx, sessionID)
	if err != nil {
		return unknown, nil
	}

	candidates, err := s.turnProcessGroupCandidates(ctx, sessionID, hold)
	if err != nil {
		return unknown, nil
	}
	listed, err := dispatcher.ListTurnProcessGroups(ctx, executionID, streams.TurnProcessGroupListRequest{
		TurnStartedAt: hold.TurnStartedAt,
		Candidates:    candidates,
	})
	if err != nil {
		return unknown, nil
	}
	currentHold, err := s.loadWakeupHold(ctx, sessionID)
	if err != nil || currentHold == nil || currentHold.Revision != hold.Revision ||
		!wakeupHoldAllowsProcessGroups(currentHold.State) {
		return streams.TurnProcessGroupListResponse{
			Status: streams.TurnProcessGroupListNotApplicable,
		}, nil
	}
	if listed.Status != streams.TurnProcessGroupListKnown &&
		listed.Status != streams.TurnProcessGroupListUnknown {
		return unknown, nil
	}
	listed.HoldRevision = hold.Revision
	return listed, nil
}

func (s *Service) turnProcessGroupCandidates(
	ctx context.Context,
	sessionID string,
	hold *models.WakeupHold,
) ([]streams.TurnProcessGroupMatchCandidate, error) {
	if s.backgroundWork == nil {
		return nil, nil
	}
	workloads, err := s.backgroundWork.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	candidates := make([]streams.TurnProcessGroupMatchCandidate, 0, len(workloads))
	for _, workload := range workloads {
		candidate, include := turnProcessGroupCandidate(workload, hold)
		if include {
			candidates = append(candidates, candidate)
		}
	}
	return candidates, nil
}

func turnProcessGroupCandidate(
	workload *models.BackgroundWorkload,
	hold *models.WakeupHold,
) (streams.TurnProcessGroupMatchCandidate, bool) {
	if workload == nil ||
		streams.NormalizeWorkloadKind(workload.Kind) != streams.WorkloadKindShell ||
		!streams.WorkloadActionableState(streams.RunState(workload.State)) ||
		strings.TrimSpace(workload.Command) == "" {
		return streams.TurnProcessGroupMatchCandidate{}, false
	}
	startedAt := hold.TurnStartedAt
	if hold.TurnID == "" || workload.OriginTurnID != hold.TurnID {
		if workload.StartedAt == nil {
			return streams.TurnProcessGroupMatchCandidate{}, false
		}
		startedAt = *workload.StartedAt
	}
	return streams.TurnProcessGroupMatchCandidate{
		WorkID:    workload.ID,
		Command:   workload.Command,
		StartedAt: startedAt,
	}, true
}

func (s *Service) executeTurnProcessGroupStop(
	ctx context.Context,
	sessionID string,
	req streams.BackgroundWorkActionRequest,
	handle string,
) (streams.BackgroundWorkActionResponse, error) {
	resp := streams.BackgroundWorkActionResponse{
		WorkID: req.WorkID, RunID: req.RunID, Action: req.Action,
	}
	hold, err := s.loadWakeupHold(ctx, sessionID)
	if err != nil || hold == nil || req.RunID == "" || hold.Revision != req.RunID ||
		!wakeupHoldAllowsProcessGroups(hold.State) {
		return resp, errors.New("wakeup hold revision changed or is not active")
	}
	opID := strings.TrimSpace(req.OperationID)
	if opID == "" {
		opID = uuid.NewString()
	}
	req.OperationID = opID
	if reservedResp, err := s.reservePendingReceipt(
		ctx, sessionID, req.WorkID, req.RunID, opID, req.Action,
	); err != nil {
		return resp, err
	} else if reservedResp != nil {
		return *reservedResp, nil
	}
	executionID, err := s.resolveSessionExecutionID(ctx, sessionID)
	if err != nil {
		return resp, err
	}
	if s.backgroundWorkActionDispatcher == nil {
		return resp, errors.New("dispatcher not configured")
	}
	req.Data = streams.TurnProcessGroupStopData(handle)
	dispatched, dispatchErr := s.backgroundWorkActionDispatcher.ExecuteBackgroundWorkAction(ctx, executionID, req)
	recordCtx, cancel := context.WithTimeout(context.Background(), actionReceiptWriteTimeout)
	defer cancel()
	s.recordActionExecutionReceipt(recordCtx, sessionID, req.WorkID, opID, req, dispatched, dispatchErr)
	if dispatchErr != nil {
		return dispatched, dispatchErr
	}
	return dispatched, nil
}

const actionReceiptWriteTimeout = 5 * time.Second

func (s *Service) loadWakeupHold(ctx context.Context, sessionID string) (*models.WakeupHold, error) {
	session, err := s.sessions.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, repoerrors.ErrTaskNotFound
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if !exists || raw == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("decode wakeup hold: %w", err)
	}
	var hold models.WakeupHold
	if err := json.Unmarshal(encoded, &hold); err != nil || hold.Revision == "" {
		return nil, errors.New("invalid wakeup hold metadata")
	}
	return &hold, nil
}

func wakeupHoldAllowsProcessGroups(state models.WakeupHoldState) bool {
	return state == models.WakeupHoldStateArming ||
		state == models.WakeupHoldStateHeld ||
		state == models.WakeupHoldStateBlocked
}
