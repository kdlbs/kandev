package sqlite

import (
	"slices"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/task/stepusage"
)

// workflowTurnIndex finds the recorded turns that a saved aggregate can cover.
type workflowTurnIndex map[string][]stepusage.Turn

func indexWorkflowTurns(turns []stepusage.Turn) workflowTurnIndex {
	index := make(workflowTurnIndex)
	for _, turn := range turns {
		index[turn.SessionID] = append(index[turn.SessionID], turn)
	}
	for _, session := range index {
		slices.SortStableFunc(session, func(a, b stepusage.Turn) int { return a.StartedAt.Compare(b.StartedAt) })
		for i := range session[:len(session)-1] {
			// A session runs one turn at a time, so the next turn bounds an
			// interval whose end was not recorded.
			if session[i].EndedAt == nil || session[i].EndUnknown {
				session[i].EndedAt = &session[i+1].StartedAt
			}
		}
	}
	return index
}

// attribute places an aggregate only where every turn it can cover agrees. It
// never shares an amount between steps or assumes the task's current step.
func (index workflowTurnIndex) attribute(m models.SessionUsageMeasurement) (stamp stepusage.Stamp, profile string) {
	// An undated amount proves no turn.
	if m.CoverageStart == nil && m.CoverageEnd == nil {
		return stamp, profile
	}
	found := false
	for _, turn := range index[m.SessionID] {
		if !turnTouchesCoverage(turn, m.CoverageStart, m.CoverageEnd) {
			continue
		}
		if !found {
			stamp, profile, found = turn.Stamp, turn.ProfileID, true
			continue
		}
		if turn.ProfileID != profile {
			profile = ""
		}
		if turn.Stamp.StepID != stamp.StepID {
			stamp = stepusage.Stamp{}
			return stamp, ""
		}
		if turn.Stamp.TransitionID != stamp.TransitionID {
			stamp.TransitionID = 0
		}
	}
	return stamp, profile
}

func turnTouchesCoverage(turn stepusage.Turn, start, end *time.Time) bool {
	return (end == nil || turn.StartedAt.Before(*end)) &&
		(start == nil || turn.EndedAt == nil || turn.EndedAt.After(*start) || turn.StartedAt.Equal(*start))
}
