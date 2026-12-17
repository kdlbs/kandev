package orchestrator

import (
	"context"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
)

func (s *Service) recordProjectQueueConsumed(ctx context.Context, queuedMsg *messagequeue.QueuedMessage) {
	if s.projectQueueConsumedRecorder == nil || queuedMsg == nil || queuedMsg.Metadata == nil {
		return
	}
	eventID, _ := queuedMsg.Metadata["project_event_id"].(string)
	if eventID == "" {
		return
	}
	s.projectQueueConsumedRecorder(ctx, eventID, queuedMsg.ID)
}
