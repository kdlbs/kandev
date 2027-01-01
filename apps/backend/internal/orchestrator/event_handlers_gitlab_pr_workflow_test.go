package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func newMRWorkflowFixture(t *testing.T) (*prWorkflowFixture, *mockGitLabMRAutomationService) {
	t.Helper()
	f := newPRWorkflowFixture(t, prMergedAcceptEvents())
	mrs := &mockGitLabMRAutomationService{}
	f.svc.SetGitLabMRAutomationService(mrs)
	return f, mrs
}

func linkedTaskMR(iid int, state string) *gitlab.TaskMR {
	return &gitlab.TaskMR{
		TaskID: prWorkflowTaskID, Host: "https://gitlab.example.com",
		ProjectPath: "acme/platform/widgets", MRIID: iid, State: state,
		MRURL: "https://gitlab.example.com/acme/platform/widgets/-/merge_requests/1",
	}
}

// publishMR delivers a copy, as the poller does: the lifecycle pass runs on
// the event's row in its own goroutine.
func (f *prWorkflowFixture) publishMR(t *testing.T, mr *gitlab.TaskMR) {
	t.Helper()
	snapshot := *mr
	err := f.svc.handleGitLabTaskMRUpdated(context.Background(), bus.NewEvent(
		events.GitLabTaskMRUpdated, "test", &gitlab.TaskMRUpdatedEvent{TaskMR: &snapshot},
	))
	require.NoError(t, err)
}

func (f *prWorkflowFixture) requireMovedBy(t *testing.T, step string, trigger wfmodels.StepTransitionTrigger) {
	t.Helper()
	require.Equal(t, step, f.taskStep(t))
	f.waitOnEnter(t)
	calls := f.recorder.Calls()
	require.Len(t, calls, 1)
	require.Equal(t, trigger, calls[0].trigger)
}

func TestGitLabMRWorkflow_MergedMovesTaskOnce(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	merged := linkedTaskMR(1, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{merged}

	f.publishMR(t, merged)
	f.publishMR(t, merged)

	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_DecodedBusPayloadMovesTask(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	merged := linkedTaskMR(1, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{merged}
	raw, err := json.Marshal(&gitlab.TaskMRUpdatedEvent{TaskMR: merged})
	require.NoError(t, err)
	var data map[string]any
	require.NoError(t, json.Unmarshal(raw, &data))

	require.NoError(t, f.svc.handleGitLabTaskMRUpdated(context.Background(),
		bus.NewEvent(events.GitLabTaskMRUpdated, "test", data)))

	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_ClosedUnmergedRunsOnPRClosed(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	closedAt := time.Now().UTC()
	closed := linkedTaskMR(1, "closed")
	closed.ClosedAt = &closedAt
	mrs.taskMRs = []*gitlab.TaskMR{closed}

	f.publishMR(t, closed)

	f.requireMovedBy(t, "step_exec", wfmodels.StepTransitionTriggerPRClosed)
}

func TestGitLabMRWorkflow_WaitsForEveryLinkedMR(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	first := linkedTaskMR(1, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{first, linkedTaskMR(2, "open")}

	f.publishMR(t, first)
	require.Equal(t, "step_accept", f.taskStep(t))

	second := linkedTaskMR(2, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{first, second}
	f.publishMR(t, second)

	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_WaitsForLinkedGitHubPR(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	merged := linkedTaskMR(1, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{merged}
	f.github.taskPRs = []*github.TaskPR{linkedTaskPR(1, "open")}

	f.publishMR(t, merged)
	require.Equal(t, "step_accept", f.taskStep(t))

	f.github.taskPRs = []*github.TaskPR{linkedTaskPR(1, "merged")}
	f.publishMR(t, merged)

	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_MergedGitHubPRWaitsForLinkedMR(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	pr := linkedTaskPR(1, "merged")
	f.github.taskPRs = []*github.TaskPR{pr}
	mrs.taskMRs = []*gitlab.TaskMR{linkedTaskMR(1, "open")}

	updated := bus.NewEvent(events.GitHubTaskPRUpdated, "test", pr)
	require.NoError(t, f.svc.handleTaskPRUpdated(context.Background(), updated))
	require.Equal(t, "step_accept", f.taskStep(t))

	mrs.taskMRs = []*gitlab.TaskMR{linkedTaskMR(1, "merged")}
	require.NoError(t, f.svc.handleTaskPRUpdated(context.Background(), updated))
	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_IgnoresArchivedTask(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	merged := linkedTaskMR(1, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{merged}
	require.NoError(t, f.repo.ArchiveTask(context.Background(), prWorkflowTaskID))

	f.publishMR(t, merged)

	require.Equal(t, "step_accept", f.taskStep(t))
	require.Empty(t, f.recorder.Calls())
}

func TestGitLabMRWorkflow_IgnoresMergeBeforeStepArrival(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	mergedAt := time.Now().UTC().Add(-time.Hour)
	merged := linkedTaskMR(1, "merged")
	merged.MergedAt = &mergedAt
	mrs.taskMRs = []*gitlab.TaskMR{merged}

	f.publishMR(t, merged)
	require.Equal(t, "step_accept", f.taskStep(t))

	later := time.Now().UTC().Add(time.Second)
	fresh := linkedTaskMR(1, "merged")
	fresh.MergedAt = &later
	mrs.taskMRs = []*gitlab.TaskMR{fresh}
	f.publishMR(t, fresh)

	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_IgnoresDelayedMergeOfAnotherOutcome(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	mrs.taskMRs = []*gitlab.TaskMR{linkedTaskMR(1, "open")}

	f.publishMR(t, linkedTaskMR(1, "closed"))

	require.Equal(t, "step_accept", f.taskStep(t))
	require.Empty(t, f.recorder.Calls())

	mrs.taskMRs = []*gitlab.TaskMR{linkedTaskMR(1, "closed")}
	f.publishMR(t, linkedTaskMR(1, "closed"))
	f.requireMovedBy(t, "step_exec", wfmodels.StepTransitionTriggerPRClosed)
}

func TestGitLabMRWorkflow_RetriesAfterListError(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	f.svc.taskPRWorkflowRetryDelays = []time.Duration{10 * time.Millisecond}
	merged := linkedTaskMR(1, "merged")
	f.svc.SetGitLabMRAutomationService(&flakyMRList{
		mockGitLabMRAutomationService: mrs, err: errors.New("database is locked"),
	})
	mrs.taskMRs = []*gitlab.TaskMR{merged}

	f.publishMR(t, merged)
	f.svc.ciAutomationWorkers.Wait()

	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

// flakyMRList fails the first linked MR read.
type flakyMRList struct {
	*mockGitLabMRAutomationService
	err   error
	calls atomic.Int32
}

func (m *flakyMRList) ListTaskMRsByTask(ctx context.Context, taskID string) ([]*gitlab.TaskMR, error) {
	if m.calls.Add(1) == 1 {
		return nil, m.err
	}
	return m.mockGitLabMRAutomationService.ListTaskMRsByTask(ctx, taskID)
}

func TestGitLabMRWorkflow_GitHubMergeRetriesOnGitLabListError(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	f.svc.taskPRWorkflowRetryDelays = []time.Duration{10 * time.Millisecond}
	pr := linkedTaskPR(1, "merged")
	f.github.taskPRs = []*github.TaskPR{pr}
	flaky := &flakyMRList{
		mockGitLabMRAutomationService: mrs, err: errors.New("database is locked"),
	}
	f.svc.SetGitLabMRAutomationService(flaky)
	mrs.taskMRs = []*gitlab.TaskMR{linkedTaskMR(1, "open")}

	updated := bus.NewEvent(events.GitHubTaskPRUpdated, "test", pr)
	require.NoError(t, f.svc.handleTaskPRUpdated(context.Background(), updated))
	f.svc.ciAutomationWorkers.Wait()

	require.GreaterOrEqual(t, flaky.calls.Load(), int32(2))
	require.Equal(t, "step_accept", f.taskStep(t))
	require.Empty(t, f.recorder.Calls())

	mrs.taskMRs = []*gitlab.TaskMR{linkedTaskMR(1, "merged")}
	require.NoError(t, f.svc.handleTaskPRUpdated(context.Background(), updated))
	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_GitLabMergeRetriesOnGitHubListError(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	f.svc.taskPRWorkflowRetryDelays = []time.Duration{10 * time.Millisecond}
	merged := linkedTaskMR(1, "merged")
	mrs.taskMRs = []*gitlab.TaskMR{merged}
	var calls atomic.Int32
	f.github.taskPRListFunc = func(context.Context, []string) (map[string][]*github.TaskPR, error) {
		if calls.Add(1) == 1 {
			return nil, errors.New("database is locked")
		}
		return map[string][]*github.TaskPR{prWorkflowTaskID: {linkedTaskPR(1, "merged")}}, nil
	}

	f.publishMR(t, merged)
	f.svc.ciAutomationWorkers.Wait()

	require.GreaterOrEqual(t, calls.Load(), int32(2))
	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabMRWorkflow_GitLabOnlyWiringMovesTask(t *testing.T) {
	t.Run("merged", func(t *testing.T) {
		f, mrs := newMRWorkflowFixture(t)
		f.svc.SetGitHubService(nil)
		merged := linkedTaskMR(1, "merged")
		mrs.taskMRs = []*gitlab.TaskMR{merged}

		f.publishMR(t, merged)

		f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
	})

	t.Run("closed", func(t *testing.T) {
		f, mrs := newMRWorkflowFixture(t)
		f.svc.SetGitHubService(nil)
		closedAt := time.Now().UTC()
		closed := linkedTaskMR(1, "closed")
		closed.ClosedAt = &closedAt
		mrs.taskMRs = []*gitlab.TaskMR{closed}

		f.publishMR(t, closed)

		f.requireMovedBy(t, "step_exec", wfmodels.StepTransitionTriggerPRClosed)
	})
}

func TestGitLabMRWorkflow_IsolatesKeysAcrossProvidersAndHosts(t *testing.T) {
	f, mrs := newMRWorkflowFixture(t)
	ghPR := linkedTaskPR(1, "merged")
	mrHostA := &gitlab.TaskMR{
		TaskID: prWorkflowTaskID, Host: "https://gitlab-a.example.com",
		ProjectPath: "acme/widgets", MRIID: 1, State: "merged",
		MRURL: "https://gitlab-a.example.com/acme/widgets/-/merge_requests/1",
	}
	mrHostB := &gitlab.TaskMR{
		TaskID: prWorkflowTaskID, Host: "https://gitlab-b.example.com",
		ProjectPath: "acme/widgets", MRIID: 1, State: "open",
		MRURL: "https://gitlab-b.example.com/acme/widgets/-/merge_requests/1",
	}
	f.github.taskPRs = []*github.TaskPR{ghPR}
	mrs.taskMRs = []*gitlab.TaskMR{mrHostA, mrHostB}

	require.NotEqual(t, githubTaskChange(ghPR).key(), gitlabTaskChange(mrHostA).key())
	require.NotEqual(t, gitlabTaskChange(mrHostA).key(), gitlabTaskChange(mrHostB).key())

	f.publishMR(t, mrHostA)
	require.Equal(t, "step_accept", f.taskStep(t))

	mrHostB.State = "merged"
	f.publishMR(t, mrHostB)
	f.requireMovedBy(t, "step_done", wfmodels.StepTransitionTriggerPRMerged)
}

func TestGitLabTaskChange_NormalizesHostAndRejectsMalformedPaths(t *testing.T) {
	mr := linkedTaskMR(42, "merged")
	mr.Host = "  https://gitlab.example.com/  "
	mr.ProjectPath = " acme/platform/widgets "

	got := gitlabTaskChange(mr)
	require.Equal(t, "https://gitlab.example.com", got.gitlabHost)
	require.Equal(t, "acme/platform", got.owner)
	require.Equal(t, "widgets", got.repo)
	require.Equal(t, "gitlab:https://gitlab.example.com/acme/platform/widgets!42", got.key())

	for _, tc := range []struct {
		name string
		host string
		path string
	}{
		{name: "empty host", host: "  ", path: "acme/widgets"},
		{name: "slash-only host", host: "///", path: "acme/widgets"},
		{name: "no slash", host: "https://gitlab.example.com", path: "widgets"},
		{name: "leading slash", host: "https://gitlab.example.com", path: "/widgets"},
		{name: "trailing slash", host: "https://gitlab.example.com", path: "acme/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := linkedTaskMR(1, "merged")
			invalid.Host = tc.host
			invalid.ProjectPath = tc.path
			require.Equal(t, taskChange{}, gitlabTaskChange(invalid))
		})
	}
}
