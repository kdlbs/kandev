package models

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type workflowRecipientTestStore struct {
	binding *WorkflowSessionBinding
	err     error
}

func (s workflowRecipientTestStore) GetWorkflowSessionBinding(
	context.Context,
	string,
	string,
) (*WorkflowSessionBinding, error) {
	return s.binding, s.err
}

func TestWorkflowRecipientPrefersRouteAndBindingThenManagedFallback(t *testing.T) {
	task := &Task{ID: "task-1", WorkflowID: "workflow-1", WorkflowStepID: "step-b"}
	auxiliary := &TaskSession{
		ID: "auxiliary", TaskID: task.ID, State: TaskSessionStateRunning, IsPrimary: true,
		Metadata: map[string]any{SessionMetaKeyAdHoc: true},
	}
	managed := &TaskSession{ID: "managed", TaskID: task.ID, State: TaskSessionStateRunning, StartedAt: time.Unix(1, 0)}
	otherManaged := &TaskSession{ID: "other-managed", TaskID: task.ID, State: TaskSessionStateWaitingForInput, StartedAt: time.Unix(2, 0)}
	sessions := []*TaskSession{auxiliary, managed, otherManaged}

	got, err := WorkflowRecipient(context.Background(), task, "step-a", sessions, nil)
	require.NoError(t, err)
	require.Same(t, otherManaged, got, "an auxiliary primary must not replace the most recent managed session")

	task.Metadata = map[string]any{MetaKeyWorkflowSessionRoute: WorkflowSessionRoute{
		OperationID: "route-1", DestinationStepID: "step-b", DestinationID: managed.ID,
		TargetKind: "profile", Phase: "committed",
	}}
	got, err = WorkflowRecipient(context.Background(), task, "step-a", sessions, nil)
	require.NoError(t, err)
	require.Same(t, managed, got, "a valid committed route takes precedence over fallback")

	task.Metadata = nil
	store := workflowRecipientTestStore{binding: &WorkflowSessionBinding{
		TaskID: task.ID, WorkflowID: task.WorkflowID, SessionID: managed.ID,
	}}
	got, err = WorkflowRecipient(context.Background(), task, "step-a", sessions, store)
	require.NoError(t, err)
	require.Same(t, managed, got, "a valid binding takes precedence over fallback")

	store.err = errors.New("binding lookup failed")
	got, err = WorkflowRecipient(context.Background(), task, "step-a", sessions, store)
	require.ErrorContains(t, err, "binding lookup failed")
	require.Nil(t, got)
}
