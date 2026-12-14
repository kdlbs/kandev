package service

import (
	"context"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type routineRunTaskStateChangedData struct {
	TaskID   string `json:"task_id"`
	OldState string `json:"old_state"`
	NewState string `json:"new_state"`
}

func (s *Service) handleRoutineRunTaskStateChanged(ctx context.Context, event *bus.Event) error {
	data, err := decodeEventData[routineRunTaskStateChangedData](event)
	if err != nil || data.TaskID == "" || data.OldState == "" || data.OldState == data.NewState {
		return nil
	}
	if routineRunTerminalStatus(data.NewState) == "" || s.routineRunSyncer == nil {
		return nil
	}
	if s.routineRunStateReader == nil {
		s.logger.Warn("cannot verify task state before routine run completion",
			zap.String("task_id", data.TaskID))
		return nil
	}
	task, err := s.routineRunStateReader.GetTask(ctx, data.TaskID)
	if err != nil {
		s.logger.Warn("read task state before routine run completion",
			zap.String("task_id", data.TaskID), zap.Error(err))
		return nil
	}
	if task == nil {
		s.logger.Warn("task not found before routine run completion",
			zap.String("task_id", data.TaskID))
		return nil
	}
	status := routineRunTerminalStatus(string(task.State))
	if status == "" {
		return nil
	}
	if err := s.routineRunSyncer.SyncRunStatus(ctx, data.TaskID, status); err != nil {
		s.logger.Warn("sync routine run status",
			zap.String("task_id", data.TaskID),
			zap.String("status", status),
			zap.Error(err))
	}
	return nil
}

func routineRunTerminalStatus(taskState string) string {
	switch taskState {
	case "COMPLETED":
		return "done"
	case "FAILED":
		return "failed"
	case string(v1.TaskStateCancelled):
		return "cancelled"
	default:
		return ""
	}
}
