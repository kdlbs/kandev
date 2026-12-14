package service

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"
	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
)

func (s *Service) replayChatHandoffs(ctx context.Context) error {
	items, err := s.repo.ReadyChatHandoffs(ctx)
	if err != nil {
		return err
	}
	var deliveryErrors []error
	for _, item := range items {
		if err := s.queueChatHandoff(ctx, item); err != nil {
			deliveryErrors = append(deliveryErrors, err)
		}
	}
	return errors.Join(deliveryErrors...)
}

func (s *Service) queueChatHandoff(ctx context.Context, item sqlite.ChatHandoffResult) error {
	payload := mustJSON(map[string]string{"task_id": item.ChatID, "delivery_task_id": item.TaskID, "delivery_state": item.Outcome, "worker_run_id": item.WorkerRunID, "worker_summary": item.Summary})
	outcome, err := s.QueueRunWithActor(ctx, item.AgentID, RunReasonHandoffCompleted, payload, item.ReturnKey, runsmodels.ActorKindSystem, "", item.WorkerRunID)
	if err != nil {
		return err
	}
	if outcome == runsservice.QueueOutcomeQueued || outcome == runsservice.QueueOutcomeDeduped {
		return s.repo.MarkChatHandoffQueued(ctx, item.CommentID)
	}
	return nil
}
