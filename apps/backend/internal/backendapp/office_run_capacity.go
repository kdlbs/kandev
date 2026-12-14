package backendapp

import (
	"context"

	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// officeRunCapacityIDPrefix keeps Office run-session IDs apart from task
// session IDs in the shared ceiling population.
const officeRunCapacityIDPrefix = "office-run-session:"

type admittedRunSessionLister interface {
	ListAdmittedRunSessions(ctx context.Context) ([]officemodels.RunSessionCapacity, error)
}

type logicalGradeReader interface {
	LogicalExecutionGrade(ctx context.Context, profileID string) (string, error)
}

// officeRunCapacitySource counts taskless Office run sessions that are
// preparing or running. They own an agent process but have no task_sessions
// row, so without this source the session ceiling could not see them.
type officeRunCapacitySource struct {
	runs   admittedRunSessionLister
	grades logicalGradeReader
}

var _ orchestrator.AdmittedExecutionSource = (*officeRunCapacitySource)(nil)

// ListAdmittedExecutions reports each live run session once. Grades are read
// only when the all-execution policy needs them; a failed read stays unknown.
func (s *officeRunCapacitySource) ListAdmittedExecutions(
	ctx context.Context, includeGrades bool,
) ([]models.AdmittedExecution, error) {
	sessions, err := s.runs.ListAdmittedRunSessions(ctx)
	if err != nil {
		return nil, err
	}
	type gradeResult struct {
		grade string
		known bool
	}
	byProfile := make(map[string]gradeResult, len(sessions))
	rows := make([]models.AdmittedExecution, 0, len(sessions))
	for _, session := range sessions {
		result, seen := byProfile[session.AgentProfileID]
		if includeGrades && !seen && s.grades != nil {
			grade, gradeErr := s.grades.LogicalExecutionGrade(ctx, session.AgentProfileID)
			result = gradeResult{grade: grade, known: gradeErr == nil}
			byProfile[session.AgentProfileID] = result
		}
		rows = append(rows, models.AdmittedExecution{
			ID:         officeRunCapacityIDPrefix + session.ID,
			Grade:      result.grade,
			GradeKnown: result.known,
		})
	}
	return rows, nil
}
