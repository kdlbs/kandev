package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

type failingSessionReadRepo struct {
	*sqliterepo.Repository
}

func (failingSessionReadRepo) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return nil, errors.New("session store unavailable")
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4: a move's model or agent
// options that cannot be applied before launch because the step or the
// session cannot be read raise the session-configuration warning.
func TestApplyWorkflowSessionConfigBeforeLaunch_WarnsWhenLookupFails(t *testing.T) {
	options := &workflowmove.EntryOptions{Model: "gpt-5.6-terra", ConfigOptions: map[string]string{"effort": "high"}}
	for name, breakLookup := range map[string]func(*Service, *sqliterepo.Repository){
		"step": func(svc *Service, _ *sqliterepo.Repository) {
			svc.workflowStepGetter = &mockStepGetter{getStepFunc: func(context.Context, string) (*wfmodels.WorkflowStep, error) {
				return nil, errors.New("step store unavailable")
			}}
		},
		"session": func(svc *Service, repo *sqliterepo.Repository) {
			svc.repo = failingSessionReadRepo{Repository: repo}
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "task-lookup", "session-lookup", "step-target")
			steps := newMockStepGetter()
			steps.steps["step-target"] = &wfmodels.WorkflowStep{ID: "step-target", WorkflowID: "wf1"}
			svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), &mockAgentManager{})
			messages := &mockMessageCreator{}
			svc.messageCreator = messages
			breakLookup(svc, repo)

			svc.applyWorkflowSessionConfigBeforeLaunchForStep(t.Context(), "task-lookup", "session-lookup", "step-target", options)

			warnings := messages.workflowSessionConfigWarnings()
			if len(warnings) != 1 || !strings.Contains(warnings[0], "model and agent settings") {
				t.Fatalf("warnings = %q, want one warning naming the move's settings", warnings)
			}
		})
	}

	t.Run("no move settings", func(t *testing.T) {
		repo := setupTestRepo(t)
		seedSession(t, repo, "task-lookup", "session-lookup", "step-target")
		svc := createTestServiceWithAgent(repo, &mockStepGetter{getStepFunc: func(context.Context, string) (*wfmodels.WorkflowStep, error) {
			return nil, errors.New("step store unavailable")
		}}, newMockTaskRepo(), &mockAgentManager{})
		messages := &mockMessageCreator{}
		svc.messageCreator = messages

		svc.applyWorkflowSessionConfigBeforeLaunchForStep(t.Context(), "task-lookup", "session-lookup", "step-target",
			&workflowmove.EntryOptions{Instructions: "go"})

		if warnings := messages.workflowSessionConfigWarnings(); len(warnings) != 0 {
			t.Fatalf("warnings = %q, want none without move settings", warnings)
		}
	})
}
