package backendapp

import (
	"context"
	"errors"
	"testing"

	officemodels "github.com/kandev/kandev/internal/office/models"
)

type fakeUnfinishedRunSessions struct{ sessions []officemodels.RunSession }

func (f fakeUnfinishedRunSessions) ListUnfinishedRunSessions(context.Context) ([]officemodels.RunSession, error) {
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
		runs: fakeUnfinishedRunSessions{sessions: []officemodels.RunSession{
			{ID: "a", AgentProfileID: "worker"},
			{ID: "b", AgentProfileID: "worker"},
			{ID: "c", AgentProfileID: "deleted"},
		}},
		grades: grades,
	}
	rows, err := source.ListAdmittedExecutions(context.Background())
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
