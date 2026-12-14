package orchestrator

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/system/sessioncapacity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestSessionCapacityObservationReportsAdmittedPopulation(t *testing.T) {
	lister := &fakeAdmittedLister{}
	lister.set("s1", "s2")
	svc := &Service{sessionCeiling: newTestController(t, 4, lister)}

	got := svc.SessionCapacityObservation(context.Background())

	if !got.Enabled || !got.Known || got.Limit != 4 || got.Policy != sessioncapacity.PolicyAutomatic {
		t.Fatalf("observation = %+v", got)
	}
	if got.InUse == nil || *got.InUse != 2 {
		t.Fatalf("in_use = %v, want 2", got.InUse)
	}
	if got.ObservedAt.IsZero() {
		t.Fatal("observed_at is zero")
	}
	if got.GradeLimits == nil {
		t.Fatal("grade_limits is nil for the automatic policy")
	}
}

func TestSessionCapacityObservationOmitsCountsWhenPopulationUnknown(t *testing.T) {
	lister := &fakeAdmittedLister{}
	lister.fail(errors.New("database unavailable"))
	svc := &Service{sessionCeiling: newTestController(t, 3, lister)}

	got := svc.SessionCapacityObservation(context.Background())

	if got.Known || got.InUse != nil || got.GradeInUse != nil {
		t.Fatalf("unknown population reported counts: %+v", got)
	}
	if got.Limit != 3 || !got.Enabled {
		t.Fatalf("configured limit lost: %+v", got)
	}
}

func TestSessionCapacityObservationDisabledCeiling(t *testing.T) {
	svc := &Service{sessionCeiling: newTestController(t, unlimitedSessionCeiling, &fakeAdmittedLister{})}

	if got := svc.SessionCapacityObservation(context.Background()); got.Enabled {
		t.Fatalf("disabled ceiling reported enabled: %+v", got)
	}
}

// @covers AC-AGENTS-SESSION-CEILING-002.8
func TestSessionCapacityObservationIncludesExecutionGradePopulation(t *testing.T) {
	lister := &fakeGradedExecutionLister{rows: []models.AdmittedExecution{
		{ID: "s1", Grade: "work", GradeKnown: true},
		{ID: "s2", Grade: "other", GradeKnown: true},
	}}
	controller := newSessionCeilingController(4, lister, zap.NewNop())
	controller.policy = sessioncapacity.PolicyAll
	controller.gradeLimits = map[string]int{"work": 3}
	svc := &Service{sessionCeiling: controller}

	got := svc.SessionCapacityObservation(context.Background())

	if !got.Enabled || !got.Known || !got.NeedsConfiguration || got.Limit != 4 {
		t.Fatalf("observation = %+v", got)
	}
	if got.InUse == nil || *got.InUse != 2 {
		t.Fatalf("in_use = %v, want 2", got.InUse)
	}
	if got.GradeInUse["work"] != 1 || got.GradeInUse["other"] != 1 || len(got.GradeInUse) != 2 {
		t.Fatalf("grade_in_use = %v, want work=1 and other=1", got.GradeInUse)
	}
}
