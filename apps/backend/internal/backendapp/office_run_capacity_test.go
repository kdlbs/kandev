package backendapp

import (
	"context"
	"errors"
	"testing"

	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

type fakeAdmittedRunSessions struct {
	sessions []officemodels.RunSessionCapacity
}

func (f fakeAdmittedRunSessions) ListAdmittedRunSessions(context.Context) ([]officemodels.RunSessionCapacity, error) {
	return f.sessions, nil
}

type fakeLogicalGrades struct {
	grades map[string]string
	reads  int
}

func (f *fakeLogicalGrades) LogicalExecutionGrade(_ context.Context, profileID string) (string, error) {
	f.reads++
	grade, ok := f.grades[profileID]
	if !ok {
		return "", errors.New("profile unavailable")
	}
	return grade, nil
}

func TestOfficeRunCapacitySourceListsLiveRunSessions(t *testing.T) {
	grades := &fakeLogicalGrades{grades: map[string]string{"worker": "work"}}
	source := &officeRunCapacitySource{
		runs: fakeAdmittedRunSessions{sessions: []officemodels.RunSessionCapacity{
			{ID: "a", AgentProfileID: "worker"},
			{ID: "b", AgentProfileID: "worker"},
			{ID: "c", AgentProfileID: "deleted"},
		}},
		grades: grades,
	}
	rows, err := source.ListAdmittedExecutions(context.Background(), true)
	if err != nil {
		t.Fatalf("ListAdmittedExecutions: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %+v, want 3", rows)
	}
	if rows[0].ID != "office-run-session:a" || rows[0].Grade != "work" || !rows[0].GradeKnown {
		t.Fatalf("first row = %+v", rows[0])
	}
	if rows[2].GradeKnown {
		t.Fatalf("unreadable grade must stay unknown: %+v", rows[2])
	}
	if grades.reads != 2 {
		t.Fatalf("grade reads = %d, want one per profile", grades.reads)
	}
}

func TestOfficeRunCapacitySourceSkipsGradeReadsWhenNotRequested(t *testing.T) {
	grades := &fakeLogicalGrades{grades: map[string]string{"worker": "work"}}
	source := &officeRunCapacitySource{
		runs: fakeAdmittedRunSessions{sessions: []officemodels.RunSessionCapacity{
			{ID: "a", AgentProfileID: "worker"},
			{ID: "b", AgentProfileID: "worker"},
		}},
		grades: grades,
	}
	rows, err := source.ListAdmittedExecutions(context.Background(), false)
	if err != nil {
		t.Fatalf("ListAdmittedExecutions: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != officeRunCapacityIDPrefix+"a" || rows[1].ID != officeRunCapacityIDPrefix+"b" {
		t.Fatalf("rows = %+v, want both live sessions", rows)
	}
	if grades.reads != 0 {
		t.Fatalf("grade reads = %d, want none when grades are not requested", grades.reads)
	}
}
