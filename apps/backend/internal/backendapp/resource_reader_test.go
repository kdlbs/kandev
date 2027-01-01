package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type fakeResourceWorkloads struct {
	turnStart time.Time
	work      []*taskmodels.BackgroundWorkload
}

func (f fakeResourceWorkloads) GetTurn(_ context.Context, id string) (*taskmodels.Turn, error) {
	if id != "turn" {
		return nil, errors.New("no such turn")
	}
	return &taskmodels.Turn{ID: id, StartedAt: f.turnStart}, nil
}

func (f fakeResourceWorkloads) ListBackgroundWorkloadsBySession(
	context.Context, string,
) ([]*taskmodels.BackgroundWorkload, error) {
	return f.work, nil
}

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceCandidatesStartAtTheOriginTurn(t *testing.T) {
	turnStart := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	reported := turnStart.Add(time.Minute)
	shell := func(id, turn string) *taskmodels.BackgroundWorkload {
		return &taskmodels.BackgroundWorkload{
			ID: id, Kind: "shell", State: "running", Command: "make " + id,
			OriginTurnID: turn, StartedAt: &reported,
		}
	}
	reader := sessionResourceReader{workloads: fakeResourceWorkloads{
		turnStart: turnStart,
		work:      []*taskmodels.BackgroundWorkload{shell("known", "turn"), shell("unknown", "gone")},
	}}
	got := reader.candidates(t.Context(), "session")
	if len(got) != 2 || !got[0].StartedAt.Equal(turnStart) || !got[1].StartedAt.Equal(reported) {
		t.Fatalf("unexpected candidates: %#v", got)
	}
}
