package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

// The wrapper changes the schedule only. The read and the intervening write
// both go through the real repository and service.
type commandReadInterleaveRepo struct {
	repository.BackgroundWorkRepository
	afterRead func()
}

func (r *commandReadInterleaveRepo) completeRead() {
	if r.afterRead == nil {
		return
	}
	publish := r.afterRead
	r.afterRead = nil
	publish()
}

func (r *commandReadInterleaveRepo) GetBackgroundWorkload(ctx context.Context, sessionID, workID string) (*models.BackgroundWorkload, error) {
	work, err := r.BackgroundWorkRepository.GetBackgroundWorkload(ctx, sessionID, workID)
	if err == nil {
		r.completeRead()
	}
	return work, err
}

func (r *commandReadInterleaveRepo) ListBackgroundWorkloadsBySession(ctx context.Context, sessionID string) ([]*models.BackgroundWorkload, error) {
	work, err := r.BackgroundWorkRepository.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err == nil {
		r.completeRead()
	}
	return work, err
}

func TestBackgroundWorkReadKeepsCommandWithRunDuringReplacement(t *testing.T) {
	for _, surface := range []string{"detail", "list"} {
		t.Run(surface, func(t *testing.T) {
			svc, ctx, taskID, sessionID, repo := newBackgroundWorkSession(t)
			first := streams.WorkloadRunObservation{
				SessionID: sessionID, WorkID: "inventory", RunID: "first-run",
				Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
				Title: "First inventory", Command: "  printf '%s' 'café inventory'  ", Revision: 1,
			}
			_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, first, taskID, sessionID)
			require.NoError(t, err)
			baseline, err := svc.GetBackgroundWorkload(ctx, sessionID, first.WorkID)
			require.NoError(t, err)
			require.Equal(t, first.RunID, baseline.RunID)
			require.Equal(t, first.Command, baseline.Command)

			replacement := first
			replacement.RunID = "replacement-run"
			replacement.Title = "Replacement inventory"
			replacement.Command = ""
			replacement.Revision = 2
			svc.backgroundWork = &commandReadInterleaveRepo{
				BackgroundWorkRepository: repo.(repository.BackgroundWorkRepository),
				afterRead: func() {
					committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, replacement, taskID, sessionID)
					require.NoError(t, err)
					require.True(t, changed)
					require.Equal(t, replacement.RunID, committed.RunID)
					require.Empty(t, committed.Command)
				},
			}
			var inFlight *models.BackgroundWorkload
			if surface == "detail" {
				inFlight, err = svc.GetBackgroundWorkload(ctx, sessionID, first.WorkID)
				require.NoError(t, err)
			} else {
				rows, listErr := svc.ListBackgroundWorkloads(ctx, sessionID)
				require.NoError(t, listErr)
				require.Len(t, rows, 1)
				inFlight = rows[0]
			}
			fresh, err := svc.GetBackgroundWorkload(ctx, sessionID, first.WorkID)
			require.NoError(t, err)
			require.NotNil(t, inFlight)
			require.NotNil(t, fresh)
			t.Logf("in-flight read: run %q, title %q, command %q, revision %d", inFlight.RunID, inFlight.Title, inFlight.Command, inFlight.Revision)
			t.Logf("subsequent read: run %q, title %q, command %q, revision %d", fresh.RunID, fresh.Title, fresh.Command, fresh.Revision)
			require.Equal(t, replacement.RunID, fresh.RunID)
			require.Empty(t, fresh.Command)

			// The in-flight read may see either committed revision. It cannot
			// label the old projection as a different execution.
			switch inFlight.RunID {
			case first.RunID:
				require.Equal(t, first.Command, inFlight.Command)
				require.Equal(t, first.Title, inFlight.Title)
			case replacement.RunID:
				require.Empty(t, inFlight.Command, "replacement run must not return the earlier invocation's command")
				require.Equal(t, replacement.Title, inFlight.Title)
			default:
				t.Fatalf("unexpected invocation %q", inFlight.RunID)
			}
		})
	}
}
