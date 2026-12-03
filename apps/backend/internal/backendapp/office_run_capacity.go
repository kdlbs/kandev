package backendapp

import (
	"context"

	officemodels "github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
)

// officeRunCapacityIDPrefix keeps Office run-session IDs apart from task
// session IDs in the shared ceiling population.
const officeRunCapacityIDPrefix = "office-run-session:"

type unfinishedRunSessionLister interface {
	ListUnfinishedRunSessions(ctx context.Context) ([]officemodels.RunSession, error)
}

type logicalGradeReader interface {
	LogicalExecutionGrade(ctx context.Context, profileID string) (string, error)
}

// officeRunCapacitySource counts taskless Office run sessions that are
// preparing or running. They own an agent process but have no task_sessions
// row, so without this source the session ceiling could not see them.
type officeRunCapacitySource struct {
	runs   unfinishedRunSessionLister
	grades logicalGradeReader
}

var _ orchestrator.AdmittedExecutionSource = (*officeRunCapacitySource)(nil)

// ListAdmittedExecutions reports each live run session once. The grade is the
// Office agent's explicit logical grade; a read failure leaves it unknown so
// the all-execution policy refuses instead of guessing.
func (s *officeRunCapacitySource) ListAdmittedExecutions(ctx context.Context) ([]models.AdmittedExecution, error) {
	sessions, err := s.runs.ListUnfinishedRunSessions(ctx)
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
		if !seen && s.grades != nil {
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
