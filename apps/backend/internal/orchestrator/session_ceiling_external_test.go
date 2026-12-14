package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/system/sessioncapacity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type fakeAdmittedExecutionSource struct {
	rows                  []models.AdmittedExecution
	err                   error
	includeGradesRequests []bool
}

func (f *fakeAdmittedExecutionSource) ListAdmittedExecutions(_ context.Context, includeGrades bool) ([]models.AdmittedExecution, error) {
	f.includeGradesRequests = append(f.includeGradesRequests, includeGrades)
	return append([]models.AdmittedExecution(nil), f.rows...), f.err
}

func TestAdmittedExecutionSourceCountsTowardCeiling(t *testing.T) {
	ctx := context.Background()
	office := &fakeAdmittedExecutionSource{rows: []models.AdmittedExecution{
		{ID: "office-run-session:a", Grade: "work", GradeKnown: true},
	}}
	task := &fakeGradedExecutionLister{rows: []models.AdmittedExecution{
		{ID: "task-session", Grade: "control", GradeKnown: true},
	}}
	request := admissionRequest{taskID: "new", grade: "work", gradeKnown: true, origin: launchOriginAutomatic}

	all := newSessionCeilingController(2, task, nil)
	all.policy = sessioncapacity.PolicyAll
	all.gradeLimits = map[string]int{"work": 1, "control": 2}
	all.external = office
	if d := all.admit(ctx, request); d.admitted || d.reasonCode != ceilingReasonBothLimits || d.population != 2 {
		t.Fatalf("all policy decision = %+v, want both limits at population 2", d)
	}

	automatic := newSessionCeilingController(2, task, nil)
	automatic.external = office
	if d := automatic.admit(ctx, request); d.admitted || d.population != 2 {
		t.Fatalf("automatic policy decision = %+v, want refusal at population 2", d)
	}

	office.rows = nil
	if d := automatic.admit(ctx, request); !d.admitted {
		t.Fatalf("finished external execution did not free its slot: %+v", d)
	}
	if got := office.includeGradesRequests; len(got) != 3 || !got[0] || got[1] || got[2] {
		t.Fatalf("includeGrades requests = %v, want all-policy true and automatic-policy false", got)
	}
}

func TestAdmittedExecutionSourceFailureIsUnknownPopulation(t *testing.T) {
	ctx := context.Background()
	c := newSessionCeilingController(4, &fakeGradedExecutionLister{}, nil)
	c.policy = sessioncapacity.PolicyAll
	c.gradeLimits = map[string]int{"work": 4}
	c.external = &fakeAdmittedExecutionSource{err: errors.New("office unavailable")}
	d := c.admit(ctx, admissionRequest{taskID: "new", grade: "work", gradeKnown: true, origin: launchOriginAutomatic})
	if d.admitted || d.reasonCode != ceilingReasonUnknownPopulation {
		t.Fatalf("decision = %+v, want unknown population refusal", d)
	}
}

func TestAdmittedExecutionFailurePreservesKnownTaskOwnership(t *testing.T) {
	ctx := context.Background()
	for _, policy := range []string{sessioncapacity.PolicyAutomatic, sessioncapacity.PolicyAll} {
		t.Run(policy, func(t *testing.T) {
			task := &fakeGradedExecutionLister{rows: []models.AdmittedExecution{
				{ID: "task-session", Grade: "work", GradeKnown: true},
			}}
			source := &fakeAdmittedExecutionSource{err: errors.New("office unavailable")}
			newController := func() *sessionCeilingController {
				controller := newSessionCeilingController(4, task, nil)
				controller.policy = policy
				controller.gradeLimits = map[string]int{"work": 4}
				controller.external = source
				return controller
			}

			handoff := newController().handOffOrAdmit(ctx, admissionRequest{
				taskID: "task", sessionID: "task-session", grade: "work", gradeKnown: true,
				origin: launchOriginAutomatic, seam: "seam5",
			})
			if !handoff.admitted || !handoff.handedOff || handoff.populationKnown {
				t.Fatalf("known task-session handoff = %+v, want admitted handoff with unknown aggregate", handoff)
			}
			owned := newController().admit(ctx, admissionRequest{
				taskID: "task", sessionID: "task-session", grade: "work", gradeKnown: true,
				origin: launchOriginAutomatic, seam: "seam2",
			})
			if !owned.admitted || owned.populationKnown {
				t.Fatalf("known task-session admission = %+v, want admission with unknown aggregate", owned)
			}

			launch := newController().admit(ctx, admissionRequest{
				taskID: "new-task", sessionID: "new-session", grade: "work", gradeKnown: true,
				origin: launchOriginAutomatic, seam: "seam2",
			})
			if launch.admitted || launch.reasonCode != ceilingReasonUnknownPopulation {
				t.Fatalf("new bounded launch = %+v, want unknown-population refusal", launch)
			}
		})
	}
}

func TestAdmittedExecutionFailurePreservesKnownTaskMessageTurn(t *testing.T) {
	ctx := context.Background()
	for _, policy := range []string{sessioncapacity.PolicyAutomatic, sessioncapacity.PolicyAll} {
		t.Run(policy, func(t *testing.T) {
			task := &fakeGradedExecutionLister{rows: []models.AdmittedExecution{
				{ID: "task-session", Grade: "work", GradeKnown: true},
			}}
			controller := newSessionCeilingController(1, task, nil)
			controller.policy = policy
			controller.gradeLimits = map[string]int{"work": 1}
			controller.external = &fakeAdmittedExecutionSource{err: errors.New("office unavailable")}
			controller.resolveGrade = func(context.Context, admissionRequest) (string, error) { return "work", nil }

			if backed, err := controller.isSessionCeilingBacked(ctx, "task-session"); err != nil || !backed {
				t.Fatalf("known task session backing = %v, err %v; want backed", backed, err)
			}
			if !controller.turnCapacityAvailableForSession(ctx, "task-session") {
				t.Fatal("known task session lost turn ownership when the Office source failed")
			}
			ticket, refusal := controller.admitTurn(ctx, turnAdmissionRequest{
				taskID: "task", sessionID: "task-session", intent: turnCapacityBounded,
			})
			if refusal != nil || ticket == nil {
				t.Fatalf("known task-session turn = ticket %v refusal %+v, want admission", ticket, refusal)
			}
			ticket.release()
		})
	}
}
