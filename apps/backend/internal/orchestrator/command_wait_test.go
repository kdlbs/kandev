package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestCommandWaitLifecycle(t *testing.T) {
	live := models.CommandFact{WorkID: "build", Phase: "live", Started: 1, Observed: 10}
	exited := models.CommandFact{WorkID: "tests", Phase: "exited", Outcome: "failed", Observed: 20, Deadline: 60020}
	facts := []models.CommandFact{live, exited}
	p := commandSummary(facts, 60020)
	require.Equal(t, "live", p.Phase)
	require.Equal(t, 1, p.Active)
	require.Equal(t, 1, p.Failed)
	require.Equal(t, []string{"build"}, p.LiveWorkIDs)
	require.Equal(t, []string{"tests"}, p.FinishedWorkIDs)
	require.True(t, commandWaitEqual(p, commandSummary(facts, 60020)))
	facts[0].WorkID = "new-build"
	require.False(t, commandWaitEqual(p, commandSummary(facts, 60020)))
	facts[0] = models.CommandFact{Phase: "exited", Outcome: "completed", Observed: 30, Deadline: 60030}
	require.Equal(t, "awaiting", commandSummary(facts, 60029).Phase)
	require.Equal(t, "inspect", commandSummary(facts, 60030).Phase)
	facts[1].Phase = "consumed"
	facts[0].Phase = "lost"
	facts[0].WorkID = "build"
	facts[0].LastConfirmed = 10
	require.Equal(t, []string{"build"}, commandSummary(facts, 60029).UnconfirmedWorkIDs)
	require.EqualValues(t, 10, commandSummary(facts, 60029).LastConfirmed)
	require.Equal(t, "lost", commandSummary(facts, 60029).Phase)
	require.Equal(t, "unknown", commandSummary(facts, 60030).Phase)
	facts[0].Phase = "retired"
	require.Nil(t, commandSummary(facts, 60030))
}

type commandRepo struct {
	*parkedTestRepo
	run         models.BackgroundRun
	entry       int64
	question    bool
	failInput   bool
	failRead    bool
	failSession bool
}

func (r *commandRepo) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	if r.failSession {
		return nil, context.DeadlineExceeded
	}
	return r.parkedTestRepo.GetTaskSession(ctx, id)
}
func (r *commandRepo) GetTaskWorkflowStepEntry(context.Context, string) (string, string, int64, error) {
	return "workflow", "step", r.entry, nil
}
func (r *commandRepo) CommandWaitSessions(context.Context) ([]string, error) {
	return []string{"s"}, nil
}
func (r *commandRepo) CommandWaitRuns(context.Context, string) ([]models.BackgroundRun, error) {
	if r.failRead {
		return nil, context.DeadlineExceeded
	}
	return []models.BackgroundRun{r.run}, nil
}
func (r *commandRepo) UpdateCommandFact(_ context.Context, run models.BackgroundRun, f models.CommandFact) (bool, error) {
	if r.run.CommandWaitJSON != run.CommandWaitJSON {
		return false, nil
	}
	r.run.CommandWaitJSON = f.Encode()
	return true, nil
}
func (r *commandRepo) FindActiveClarificationMessagesBySessionID(context.Context, string) ([]*models.Message, error) {
	if r.failInput {
		return nil, context.DeadlineExceeded
	}
	if r.question {
		return []*models.Message{{}}, nil
	}
	return nil, nil
}

func TestCommandWaitRestartAndOwnership(t *testing.T) {
	ctx := context.Background()
	session := &models.TaskSession{ID: "s", TaskID: "task", State: models.TaskSessionStateWaitingForInput}
	repo := &commandRepo{parkedTestRepo: newParkedTestRepo(session)}
	s, _, _ := newParkedTestService(t, repo.parkedTestRepo)
	s.repo = repo
	f := models.CommandFact{Version: 1, Step: "step", Phase: "live", Started: 1, Observed: 10}
	repo.run.CommandWaitJSON = f.Encode()
	s.refreshCommands(ctx, "s", "event")
	require.True(t, s.hasKnownBackgroundWork("s"))
	repo.failRead = true
	s.refreshCommands(ctx, "s", "idle")
	_, _, _, prior := s.CommandActivitySnapshot("s")
	require.NotNil(t, prior)
	slot, _ := s.commandSessions.Load("s")
	require.NotNil(t, slot.(*commandSession).timer)
	repo.failRead = false
	repo.failSession = true
	s.refreshCommands(ctx, "s", "expiry")
	_, _, _, prior = s.CommandActivitySnapshot("s")
	require.NotNil(t, prior)
	require.NotNil(t, slot.(*commandSession).timer)
	repo.failSession = false
	s.restoreCommandWaits(ctx)
	require.True(t, s.hasKnownBackgroundWork("s"))
	parked, rev, _, status := s.CommandActivitySnapshot("s")
	require.False(t, parked)
	require.Equal(t, "lost", status.Phase)
	deadline := status.Deadline
	facts, ok := readCommandFacts(ctx, repo, session, "restart", true, deadline-1000)
	require.True(t, ok)
	require.Equal(t, deadline, facts[0].Deadline)
	require.Equal(t, "unknown", commandSummary(facts, deadline).Phase)
	f.Phase = "exited"
	f.Outcome = "completed"
	f.Deadline = deadline
	repo.run.CommandWaitJSON = f.Encode()
	s.restoreCommandWaits(ctx)
	_, current, _, status := s.CommandActivitySnapshot("s")
	require.Greater(t, current, rev)
	require.Equal(t, "awaiting", status.Phase)
	require.Equal(t, deadline, status.Deadline)
	repo.failInput = true
	s.refreshCommands(ctx, "s", "expiry")
	_, _, _, status = s.CommandActivitySnapshot("s")
	require.NotNil(t, status)
	require.Equal(t, deadline, status.Deadline)
	require.NotNil(t, slot.(*commandSession).timer)
	repo.failInput = false
	repo.question = true
	s.refreshCommands(ctx, "s", "expiry")
	_, _, _, status = s.CommandActivitySnapshot("s")
	require.Nil(t, status)
	repo.question = false
	s.refreshCommands(ctx, "s", "input")
	_, _, _, status = s.CommandActivitySnapshot("s")
	require.NotNil(t, status)
	require.Equal(t, deadline, status.Deadline)
	repo.entry++
	s.refreshCommands(ctx, "s", "move")
	s.refreshCommands(ctx, "s", "expiry")
	_, _, _, status = s.CommandActivitySnapshot("s")
	require.Nil(t, status)
	after, _ := repo.run.CommandFact()
	require.Equal(t, "retired", after.Phase)
	_, tracked := s.commandSessions.Load("s")
	require.False(t, tracked)
	require.False(t, s.ObservedDetachedLaunch("s"))
}

func TestCommandWaitKanbanEntries(t *testing.T) {
	ctx := context.Background()
	session := &models.TaskSession{ID: "s", TaskID: "task", State: models.TaskSessionStateWaitingForInput}
	repo := &commandRepo{parkedTestRepo: newParkedTestRepo(session)}
	s, _, _ := newParkedTestService(t, repo.parkedTestRepo)
	s.repo = repo
	defer s.stopCommandTimer("s")
	f := models.CommandFact{Version: 1, Step: "progress", Phase: "live", Started: 1, Observed: 10}
	repo.run.WorkloadID = "build"
	repo.run.CommandWaitJSON = f.Encode()
	repo.entry++
	s.refreshCommands(ctx, "s", "event")
	require.True(t, s.hasKnownBackgroundWork("s"))
	_, rev, _, projected := s.CommandActivitySnapshot("s")
	require.Equal(t, []string{"build"}, projected.LiveWorkIDs)
	s.refreshCommands(ctx, "s", "event")
	_, nextRev, _, _ := s.CommandActivitySnapshot("s")
	require.Equal(t, rev, nextRev, "identical IDs must not publish a new revision")
	f, _ = repo.run.CommandFact()
	require.Equal(t, repo.entry, f.Entry)
	require.EqualValues(t, 10, f.Observed)
	f.Phase = "exited"
	f.Outcome = "completed"
	repo.run.CommandWaitJSON = f.Encode()
	s.refreshCommands(ctx, "s", "event")
	_, _, _, wait := s.CommandActivitySnapshot("s")
	require.NotNil(t, wait)
	require.Equal(t, "awaiting", wait.Phase)
	f.Phase = "live"
	f.Outcome = ""
	repo.run.CommandWaitJSON = f.Encode()
	s.refreshCommands(ctx, "s", "manual")
	for range 2 {
		repo.entry++
		s.refreshCommands(ctx, "s", "move")
	}
	f, _ = repo.run.CommandFact()
	require.Equal(t, "manual", f.Phase)
	require.Equal(t, repo.entry, f.Entry)
	f.Phase = "lost"
	f.Deadline = 60000
	repo.run.CommandWaitJSON = f.Encode()
	repo.entry++
	s.refreshCommands(ctx, "s", "move")
	f, _ = repo.run.CommandFact()
	require.Equal(t, "lost", f.Phase)
	require.EqualValues(t, 60000, f.Deadline)
}
