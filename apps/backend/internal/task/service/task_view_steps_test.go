package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type stubViewStepGetter struct {
	steps         map[string]*wfmodels.WorkflowStep
	workflowSteps map[string][]*wfmodels.WorkflowStep
	err           error
	listErr       error
	calls         int
}

func (g *stubViewStepGetter) GetStep(_ context.Context, stepID string) (*wfmodels.WorkflowStep, error) {
	g.calls++
	if g.err != nil {
		return nil, g.err
	}
	return g.steps[stepID], nil
}

func (g *stubViewStepGetter) GetNextStepByPosition(context.Context, string, int) (*wfmodels.WorkflowStep, error) {
	return nil, nil
}

func (g *stubViewStepGetter) ListStepsByWorkflow(_ context.Context, workflowID string) ([]*wfmodels.WorkflowStep, error) {
	if g.listErr != nil {
		return nil, g.listErr
	}
	return g.workflowSteps[workflowID], nil
}

type stepGetterOnly struct{}

func (stepGetterOnly) GetStep(context.Context, string) (*wfmodels.WorkflowStep, error) {
	return nil, nil
}

func (stepGetterOnly) GetNextStepByPosition(context.Context, string, int) (*wfmodels.WorkflowStep, error) {
	return nil, nil
}

func TestGetWorkflowStepSummary(t *testing.T) {
	svc := &Service{}
	name, order, err := svc.GetWorkflowStepSummary(context.Background(), "step-1")
	require.NoError(t, err)
	require.Equal(t, "", name)
	require.Equal(t, 0, order)

	getter := &stubViewStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		"step-1": {ID: "step-1", Name: "In progress", Position: 3},
	}}
	svc.SetWorkflowStepGetter(getter)
	name, order, err = svc.GetWorkflowStepSummary(context.Background(), "step-1")
	require.NoError(t, err)
	require.Equal(t, "In progress", name)
	require.Equal(t, 3, order)

	name, order, err = svc.GetWorkflowStepSummary(context.Background(), "missing")
	require.NoError(t, err)
	require.Equal(t, "", name)
	require.Equal(t, 0, order)

	name, order, err = svc.GetWorkflowStepSummary(context.Background(), "")
	require.NoError(t, err)
	require.Equal(t, "", name)
	require.Equal(t, 0, order)
	require.Equal(t, 2, getter.calls, "empty step id skips the lookup")

	getter.err = fmt.Errorf("lookup step %s: %w", "step-1", wfmodels.ErrWorkflowStepNotFound)
	name, order, err = svc.GetWorkflowStepSummary(context.Background(), "step-1")
	require.NoError(t, err)
	require.Equal(t, "", name)
	require.Equal(t, 0, order)

	getter.err = errors.New("workflow store down")
	_, _, err = svc.GetWorkflowStepSummary(context.Background(), "step-1")
	require.ErrorContains(t, err, "workflow store down")
}

func TestListWorkflowStepSummaries(t *testing.T) {
	svc := &Service{}
	steps, err := svc.ListWorkflowStepSummaries(context.Background(), "wf-1")
	require.NoError(t, err)
	require.Empty(t, steps)

	svc.SetWorkflowStepGetter(stepGetterOnly{})
	steps, err = svc.ListWorkflowStepSummaries(context.Background(), "wf-1")
	require.NoError(t, err)
	require.Empty(t, steps)

	getter := &stubViewStepGetter{workflowSteps: map[string][]*wfmodels.WorkflowStep{
		"wf-1": {
			{ID: "step-b", Name: "Review", Position: 2},
			{ID: "step-a", Name: "Backlog", Position: 0},
			nil,
			{ID: "step-c", Name: "Blocked", Position: 1},
		},
	}}
	svc.SetWorkflowStepGetter(getter)
	steps, err = svc.ListWorkflowStepSummaries(context.Background(), "wf-1")
	require.NoError(t, err)
	require.Equal(t, []WorkflowStepSummary{
		{Name: "Backlog", Order: 0},
		{Name: "Blocked", Order: 1},
		{Name: "Review", Order: 2},
	}, steps)

	steps, err = svc.ListWorkflowStepSummaries(context.Background(), "")
	require.NoError(t, err)
	require.Empty(t, steps)

	getter.listErr = errors.New("workflow store down")
	_, err = svc.ListWorkflowStepSummaries(context.Background(), "wf-1")
	require.ErrorContains(t, err, "workflow store down")
}

func TestListWorkflowStepSummariesOmitsCompletingFinalStep(t *testing.T) {
	svc := &Service{}
	getter := &stubViewStepGetter{workflowSteps: map[string][]*wfmodels.WorkflowStep{
		"wf-completing": {
			{Name: "Backlog", Position: 0},
			{Name: "Done", Position: 1, CompleteTaskOnEnter: true},
		},
		"wf-non-completing": {
			{Name: "Backlog", Position: 0},
			{Name: "Done", Position: 1, CompleteTaskOnEnter: false},
		},
		"wf-not-final-completing": {
			{Name: "Backlog", Position: 0, CompleteTaskOnEnter: true},
			{Name: "Done", Position: 1, CompleteTaskOnEnter: true},
		},
	}}
	svc.SetWorkflowStepGetter(getter)

	steps, err := svc.ListWorkflowStepSummaries(context.Background(), "wf-completing")
	require.NoError(t, err)
	require.Equal(t, []WorkflowStepSummary{{Name: "Backlog", Order: 0}}, steps)

	steps, err = svc.ListWorkflowStepSummaries(context.Background(), "wf-non-completing")
	require.NoError(t, err)
	require.Equal(t, []WorkflowStepSummary{
		{Name: "Backlog", Order: 0},
		{Name: "Done", Order: 1},
	}, steps)

	steps, err = svc.ListWorkflowStepSummaries(context.Background(), "wf-not-final-completing")
	require.NoError(t, err)
	require.Equal(t, []WorkflowStepSummary{{Name: "Backlog", Order: 0}}, steps)
}

func TestTaskForegroundActivityForSessionsExposesAggregate(t *testing.T) {
	provider := &fakeActivityProvider{byID: map[string]v1.ForegroundActivity{
		"s1": v1.ForegroundActivityBackground,
		"s2": v1.ForegroundActivityGenerating,
	}}
	svc := &Service{}
	require.Equal(t, v1.ForegroundActivity(""), svc.TaskForegroundActivityForSessions(nil))

	svc.SetForegroundActivityProvider(provider)
	running := []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateRunning}}
	require.Equal(t, v1.ForegroundActivityBackground, svc.TaskForegroundActivityForSessions(running))

	provider.byID["s1"] = ""
	provider.byID["s2"] = v1.ForegroundActivityGenerating
	both := []*models.TaskSession{
		{ID: "s1", State: models.TaskSessionStateRunning},
		{ID: "s2", State: models.TaskSessionStateRunning},
	}
	require.Equal(t, v1.ForegroundActivityGenerating, svc.TaskForegroundActivityForSessions(both))
}
