package system

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/system/dataretention"
	"github.com/kdlbs/kandev/apps/backend/internal/system/jobs"
	"github.com/kdlbs/kandev/apps/backend/internal/system/toolretention"
)

func TestReportDataRetentionMapsPartialToTerminalJobState(t *testing.T) {
	eventBus := bus.NewMemoryEventBus(logger.Default())
	var got *jobs.Job
	subscription, err := eventBus.Subscribe(events.SystemJobUpdate, func(_ context.Context, event *bus.Event) error {
		var ok bool
		got, ok = event.Data.(*jobs.Job)
		if !ok {
			t.Errorf("event data has type %T, want *jobs.Job", event.Data)
		}
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, subscription.Unsubscribe()) })

	reportDataRetention(context.Background(), eventBus, nil, &dataretention.Operation{
		ID:    "partial-operation",
		Kind:  "cleanup",
		State: "partial",
	})

	require.NotNil(t, got)
	require.Equal(t, jobs.StateFailed, got.State)
	require.Equal(t, "partial", got.Result["state"])
}

func TestReportDataRetentionPreservesCancellationState(t *testing.T) {
	eventBus := bus.NewMemoryEventBus(logger.Default())
	var got *jobs.Job
	subscription, err := eventBus.Subscribe(events.SystemJobUpdate, func(_ context.Context, event *bus.Event) error {
		var ok bool
		got, ok = event.Data.(*jobs.Job)
		if !ok {
			t.Errorf("event data has type %T, want *jobs.Job", event.Data)
		}
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, subscription.Unsubscribe()) })

	reportDataRetention(context.Background(), eventBus, nil, &dataretention.Operation{
		ID:    "cancelled-operation",
		Kind:  "cleanup",
		State: "cancelled",
	})

	require.NotNil(t, got)
	require.Equal(t, jobs.State("cancelled"), got.State)
	require.Equal(t, "cancelled", got.Result["state"])
}

func TestReportToolRetentionPreservesCancellationState(t *testing.T) {
	eventBus := bus.NewMemoryEventBus(logger.Default())
	var got *jobs.Job
	subscription, err := eventBus.Subscribe(events.SystemJobUpdate, func(_ context.Context, event *bus.Event) error {
		var ok bool
		got, ok = event.Data.(*jobs.Job)
		if !ok {
			t.Errorf("event data has type %T, want *jobs.Job", event.Data)
		}
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, subscription.Unsubscribe()) })

	reportToolRetention(context.Background(), eventBus, nil, &toolretention.Operation{
		ID:    "cancelled-tool-operation",
		Kind:  "cleanup",
		State: "cancelled",
	})

	require.NotNil(t, got)
	require.Equal(t, jobs.State("cancelled"), got.State)
	require.Equal(t, "cancelled", got.Result["state"])
}
