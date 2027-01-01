package backendapp

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

type projectArchiveTaskSessionReaderStub struct {
	sessions []*models.TaskSession
}

func (s projectArchiveTaskSessionReaderStub) ListTaskSessions(context.Context, string) ([]*models.TaskSession, error) {
	return s.sessions, nil
}

func TestProjectTaskQueuePendingIncludesReservedMessages(t *testing.T) {
	ctx := t.Context()
	queue := messagequeue.NewServiceMemory(logger.Default())
	identity, err := queue.ResolveSessionIdentity(ctx, "worker-task", "worker-session")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.QueueMessageWithMetadataForSession(
		ctx, identity, "accepted input", "", messagequeue.QueuedByUser, false, nil, nil,
	); err != nil {
		t.Fatalf("queue worker input: %v", err)
	}
	_, found, _, err := queue.ReserveQueuedForDeliveryWithAutoRunForSession(ctx, identity)
	if err != nil || !found {
		t.Fatalf("reserve queue entry = %t, %v", found, err)
	}
	entries, _, err := queue.SnapshotSession(ctx, identity.SessionID)
	if err != nil || len(entries) != 1 || !entries[0].IsReservedInFlight() {
		t.Fatalf("reserved queue entries = %#v, %v", entries, err)
	}

	pending, err := projectTaskHasPendingQueueInput(ctx, projectArchiveTaskSessionReaderStub{
		sessions: []*models.TaskSession{{ID: identity.SessionID, TaskID: identity.TaskID}},
	}, queue, identity.TaskID)
	if err != nil {
		t.Fatalf("check reserved worker input: %v", err)
	}
	if !pending {
		t.Fatal("reserved worker input was not treated as pending")
	}
}

func TestProjectTaskQueuePendingFailsClosedWithoutQueue(t *testing.T) {
	_, err := projectTaskHasPendingQueueInput(t.Context(), projectArchiveTaskSessionReaderStub{}, nil, "worker-task")
	if err == nil {
		t.Fatal("queue availability failure returned no error")
	}
}
