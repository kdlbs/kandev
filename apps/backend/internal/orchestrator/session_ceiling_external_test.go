package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/system/sessioncapacity"
	"github.com/kandev/kandev/internal/task/models"
)

type fakeAdmittedExecutionSource struct {
	rows []models.AdmittedExecution
	err  error
}

func (f *fakeAdmittedExecutionSource) ListAdmittedExecutions(context.Context) ([]models.AdmittedExecution, error) {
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
