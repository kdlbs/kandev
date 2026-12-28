package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

type unlinkingGitHub struct {
	*mockGitHubService
	unlinkAtRead int
	reads        int
	merge        func()
}

func (g *unlinkingGitHub) GetTaskCIOptionsResponse(context.Context, string) (*github.TaskCIOptionsResponse, error) {
	g.reads++
	return &github.TaskCIOptionsResponse{TaskID: "task-1", AutoMergeEnabled: g.reads != g.unlinkAtRead}, nil
}

func (g *unlinkingGitHub) MergePRForAutomation(context.Context, string, string, string, int, string, string) error {
	g.merge()
	return nil
}

type unlinkingGitLab struct {
	*mockGitLabMRAutomationService
	unlinkAtRead int
	reads        int
	merge        func()
}

func (g *unlinkingGitLab) GetTaskMRAutomationEvaluation(
	context.Context, string, string, string, int,
) (*gitlab.TaskMRAutomationEvaluation, error) {
	g.reads++
	return &gitlab.TaskMRAutomationEvaluation{
		Options: &gitlab.TaskMRAutomationResponse{TaskID: "task-1", AutoMergeEnabled: g.reads != g.unlinkAtRead}}, nil
}

func (g *unlinkingGitLab) MergeMRForAutomation(context.Context, string, string, string, int) (*gitlab.MR, error) {
	g.merge()
	return &gitlab.MR{}, nil
}

// Unlinking a change request removes what keeps its task from moving. A merge
// must keep the task itself, and must not follow options read before that.
func TestProviderAutomationHoldsItsTaskWhileItMerges(t *testing.T) {
	run := map[string]func(*Service, int, func()) error{
		"github": func(svc *Service, unlinkAtRead int, merge func()) error {
			requested, syncedAt := 0, time.Now().UTC()
			svc.SetGitHubService(&unlinkingGitHub{mockGitHubService: &mockGitHubService{}, unlinkAtRead: unlinkAtRead, merge: merge})
			return svc.handleTaskPRCIAutomation(context.Background(), readyToMergePR(requested, syncedAt))
		},
		"gitlab": func(svc *Service, unlinkAtRead int, merge func()) error {
			svc.SetGitLabMRAutomationService(&unlinkingGitLab{unlinkAtRead: unlinkAtRead, merge: merge,
				mockGitLabMRAutomationService: &mockGitLabMRAutomationService{snapshot: &gitlab.MRAutomationSnapshot{
					MR:             &gitlab.MR{State: gitlabMRStateOpen, IID: 1, DetailedMergeStatus: mrDetailedStatusMergeable},
					PipelineStatus: ciAutomationCheckSuccess}}})
			return svc.handleTaskMRLifecycleAutomation(context.Background(),
				&gitlab.TaskMR{TaskID: "task-1", ProjectPath: "group/widget", MRIID: 1, State: gitlabMRStateOpen})
		},
	}
	for provider, evaluate := range run {
		for name, tc := range map[string]struct{ unlinkAtRead, merges int }{
			"linked": {0, 1}, "unlinked before the hold": {2, 0},
		} {
			t.Run(provider+" "+name, func(t *testing.T) {
				repo := setupTestRepo(t)
				seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateWaitingForInput)
				_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task-1'`)
				require.NoError(t, err)
				svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
				merges := 0
				require.NoError(t, evaluate(svc, tc.unlinkAtRead, func() {
					merges++
					require.Equal(t, 1, taskHolds(t, repo), "holds during the merge")
				}))
				require.Equal(t, tc.merges, merges)
				require.Zero(t, taskHolds(t, repo), "holds after the evaluation")
			})
		}
	}
}

// A move can overtake an event that was queued for its worker.
func TestAutomationDropsAnEventOfAnotherWorkspace(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = 'task-1'`)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	svc.SetGitHubService(&unlinkingGitHub{mockGitHubService: &mockGitHubService{}, merge: func() { t.Error("merged from the source workspace") }})
	pr := readyToMergePR(0, time.Now().UTC())
	pr.WorkspaceID = "ws1"
	require.NoError(t, svc.handleTaskPRCIAutomation(context.Background(), pr))

	moved := readyToMergePR(0, time.Now().UTC())
	moved.WorkspaceID = "ws-destination"
	svc.SetGitHubService(&unlinkingGitHub{mockGitHubService: &mockGitHubService{taskPR: moved},
		merge: func() { t.Error("merged on feedback of the source workspace") }})
	require.NoError(t, svc.handlePRFeedback(context.Background(), &bus.Event{Data: &github.PRFeedbackEvent{
		WorkspaceID: "ws1", TaskID: "task-1", Owner: moved.Owner, Repo: moved.Repo, PRNumber: moved.PRNumber}}))
	svc.ciAutomationWorkers.Wait()

	svc.SetGitLabMRAutomationService(&unlinkingGitLab{merge: func() { t.Error("merged from the source workspace") },
		mockGitLabMRAutomationService: &mockGitLabMRAutomationService{snapshot: &gitlab.MRAutomationSnapshot{
			MR:             &gitlab.MR{State: gitlabMRStateOpen, IID: 1, DetailedMergeStatus: mrDetailedStatusMergeable},
			PipelineStatus: ciAutomationCheckSuccess}}})
	require.NoError(t, svc.handleTaskMRLifecycleAutomationWithObservation(context.Background(), "ws1",
		&gitlab.TaskMR{TaskID: "task-1", ProjectPath: "group/widget", MRIID: 1, State: gitlabMRStateOpen}, nil))
}

// A merge cannot be undone, so it needs the reservation.
func TestProviderAutomationNeedsItsReservation(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task-1'; ` + refuseReservations)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	merge := func() { t.Error("merged without a reservation") }
	svc.SetGitHubService(&unlinkingGitHub{mockGitHubService: &mockGitHubService{}, merge: merge})
	require.Error(t, svc.handleTaskPRCIAutomation(context.Background(), readyToMergePR(0, time.Now().UTC())))
	svc.SetGitLabMRAutomationService(&unlinkingGitLab{merge: merge, mockGitLabMRAutomationService: &mockGitLabMRAutomationService{}})
	require.Error(t, svc.handleTaskMRLifecycleAutomation(context.Background(),
		&gitlab.TaskMR{TaskID: "task-1", ProjectPath: "group/widget", MRIID: 1, State: gitlabMRStateOpen}))
}

func taskHolds(t *testing.T, repo *sqliterepo.Repository) (count int) {
	t.Helper()
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations WHERE task_id = 'task-1'`).Scan(&count))
	return count
}

func readyToMergePR(requested int, syncedAt time.Time) *github.TaskPR {
	return &github.TaskPR{TaskID: "task-1", Owner: "acme", Repo: "widget", PRNumber: 7, State: githubPRStateOpen,
		HeadSHA: "head", ChecksState: ciAutomationCheckSuccess, MergeableState: "clean", LastSyncedAt: &syncedAt,
		InboxEvidence: &github.InboxEvidence{IdentityObservedAt: syncedAt, Reviews: &github.InboxEvidenceGroup{
			HeadSHA: "head", ObservedAt: syncedAt, RequestedReviewCount: &requested}}}
}

// The step a review task has moved to may already have lost the one-shot claim to
// the start that is refused here.
func TestRefusedAutoStartReturnsTheClaimOfAReviewTask(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedReviewTask(t, repo, "task-1", "step-now")
	steps := newMockStepGetter()
	left := &wfmodels.WorkflowStep{ID: "step-left", WorkflowID: "wf-left",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}}}
	steps.steps[left.ID] = left
	svc := createTestServiceWithScheduler(repo, steps, newMockTaskRepo(), &mockAgentManager{})
	task, err := repo.GetTask(ctx, "task-1")
	require.NoError(t, err)

	svc.autoStartTaskForLoadedStep(ctx, task, left, "task.moved", false, 0, false)
	require.Eventually(t, func() bool {
		stored, err := repo.GetTask(ctx, "task-1")
		return err == nil && stored.Metadata[models.MetaKeyAutoStartFailed] != nil
	}, 5*time.Second, 10*time.Millisecond, "failed marker")
	stored, err := repo.GetTask(ctx, "task-1")
	require.NoError(t, err)
	require.Contains(t, stored.Metadata, models.MetaKeyAutoStartClaimed)
}

func TestRefusedReviewStartReturnsItsClaim(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedReviewTask(t, repo, "task-1", "step-now")
	steps := newMockStepGetter()
	steps.steps["step-left"] = &wfmodels.WorkflowStep{ID: "step-left", WorkflowID: "wf-left"}
	svc := createTestServiceWithScheduler(repo, steps, newMockTaskRepo(), &mockAgentManager{})
	readBeforeMove, err := repo.GetTask(ctx, "task-1")
	require.NoError(t, err)
	readBeforeMove.WorkflowStepID = "step-left"

	svc.autoStartReviewTask(ctx, newReviewEvent(), readBeforeMove)
	stored, err := repo.GetTask(ctx, "task-1")
	require.NoError(t, err)
	require.Contains(t, stored.Metadata, models.MetaKeyAutoStartClaimed)
	require.Contains(t, stored.Metadata, models.MetaKeyAutoStartFailed)
}

// A lifecycle prompt names the change request of the workspace it was read in.
func TestLifecyclePromptsNeedOptionsReadUnderTheHold(t *testing.T) {
	run := map[string]func(*Service, func() bool) int{
		"github": func(svc *Service, linked func() bool) int {
			provider := &promptingGitHub{mockGitHubService: &mockGitHubService{}, linked: linked}
			svc.SetGitHubService(provider)
			require.NoError(t, svc.handleTaskPRCIAutomation(context.Background(),
				&github.TaskPR{TaskID: "task-1", Owner: "acme", Repo: "widget", PRNumber: 7, PRURL: "https://github.com/acme/widget/pull/7", State: githubPRStateMerged}))
			return len(provider.lifecyclePromptSnapshot())
		},
		"gitlab": func(svc *Service, linked func() bool) int {
			provider := &promptingGitLab{mockGitLabMRAutomationService: &mockGitLabMRAutomationService{}, linked: linked}
			svc.SetGitLabMRAutomationService(provider)
			require.NoError(t, svc.handleTaskMRLifecycleAutomation(context.Background(),
				&gitlab.TaskMR{TaskID: "task-1", ProjectPath: "group/widget", MRIID: 1, Host: "https://gitlab.com", MRURL: "https://gitlab.com/group/widget/-/merge_requests/1", State: gitlabMRStateMerged}))
			return len(provider.prompts)
		},
	}
	for provider, evaluate := range run {
		t.Run(provider, func(t *testing.T) {
			for want, unlinkedUnderHold := range []bool{true, false} {
				repo := setupTestRepo(t)
				seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateRunning)
				_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task-1'`)
				require.NoError(t, err)
				svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
				got := evaluate(svc, func() bool { return !unlinkedUnderHold || taskHolds(t, repo) == 0 })
				require.Equal(t, want, got, "prompts when unlinked before the hold: %t", unlinkedUnderHold)
			}
		})
	}
}

type promptingGitHub struct {
	*mockGitHubService
	linked func() bool
}

func (g *promptingGitHub) GetTaskCIOptionsResponse(context.Context, string) (*github.TaskCIOptionsResponse, error) {
	return &github.TaskCIOptionsResponse{TaskID: "task-1", PromptOnMerged: g.linked()}, nil
}

type promptingGitLab struct {
	*mockGitLabMRAutomationService
	linked func() bool
}

func (g *promptingGitLab) GetTaskMRAutomationEvaluation(
	context.Context, string, string, string, int,
) (*gitlab.TaskMRAutomationEvaluation, error) {
	return &gitlab.TaskMRAutomationEvaluation{
		Options: &gitlab.TaskMRAutomationResponse{TaskID: "task-1", PromptOnMerged: g.linked()}}, nil
}
