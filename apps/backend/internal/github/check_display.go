package github

import "strings"

// checkDisplayRunStates maps GraphQL CheckRunState values to the display
// classification used by the selected-check reducer. Unknown values make the
// observation incomplete so the provider rollup stays authoritative.
var checkDisplayRunStates = map[string]string{
	"success":         checkStatusSuccess,
	"completed":       checkStatusSuccess,
	"failure":         checkConclusionFail,
	"timed_out":       checkConclusionFail,
	"action_required": checkConclusionFail,
	"queued":          checkStatusPending,
	"in_progress":     checkStatusPending,
	"pending":         checkStatusPending,
	"requested":       checkStatusPending,
	"waiting":         checkStatusPending,
	"cancelled":       "",
	"skipped":         "",
	"neutral":         "",
	"stale":           "",
}

// checkDisplayStatusStates maps GraphQL StatusState values to the display
// classification. Status contexts distinguish an explicit error from failure.
var checkDisplayStatusStates = map[string]string{
	"success":  checkStatusSuccess,
	"failure":  checkConclusionFail,
	"error":    checkConclusionFail,
	"pending":  checkStatusPending,
	"expected": checkStatusPending,
}

// displayCheckStateFromRollupCounts derives the display-only state from the
// bounded GraphQL counters on one PR head. The boolean reports whether the
// counters are complete and consistent; an incomplete observation must not
// replace the provider rollup for display.
func displayCheckStateFromRollupCounts(counts *batchedStatusCheckContexts) (string, bool) {
	if counts == nil {
		return "", false
	}
	if counts.TotalCount < 0 || counts.CheckRunCount < 0 || counts.StatusContextCount < 0 {
		return "", false
	}
	if counts.CheckRunCount+counts.StatusContextCount != counts.TotalCount {
		return "", false
	}
	runFailure, runPending, runPassing, ok := sumDisplayCheckStateCounts(
		counts.CheckRunCountsByState, counts.CheckRunCount, checkDisplayRunStates,
	)
	if !ok {
		return "", false
	}
	statusFailure, statusPending, statusPassing, ok := sumDisplayCheckStateCounts(
		counts.StatusContextCountsByState, counts.StatusContextCount, checkDisplayStatusStates,
	)
	if !ok {
		return "", false
	}
	switch {
	case runFailure+statusFailure > 0:
		return checkConclusionFail, true
	case runPending+statusPending > 0:
		return checkStatusPending, true
	case runPassing+statusPassing > 0:
		return checkStatusSuccess, true
	default:
		return "", true
	}
}

func sumDisplayCheckStateCounts(
	entries []batchedCheckStateCount,
	total int,
	states map[string]string,
) (failure, pending, passing int, ok bool) {
	sum := 0
	for _, entry := range entries {
		if entry.Count < 0 {
			return 0, 0, 0, false
		}
		sum += entry.Count
		if entry.Count == 0 {
			continue
		}
		state, known := states[strings.ToLower(strings.TrimSpace(entry.State))]
		if !known {
			return 0, 0, 0, false
		}
		switch state {
		case checkConclusionFail:
			failure += entry.Count
		case checkStatusPending:
			pending += entry.Count
		case checkStatusSuccess:
			passing += entry.Count
		}
	}
	if sum != total {
		return 0, 0, 0, false
	}
	return failure, pending, passing, true
}
