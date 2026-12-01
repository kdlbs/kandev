package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/system/sessioncapacity"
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
