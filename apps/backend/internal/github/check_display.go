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

func selectedChecksHaveActivity(checks []CheckRun) bool {
	for _, check := range checks {
		if checkDisplayRunStates[strings.ToLower(strings.TrimSpace(check.Status))] == checkStatusPending {
			return true
		}
	}
	return false
}

// displayCheckStateFromRollupCounts derives the display-only state from the
// bounded GraphQL counters on one PR head. The failure count covers failing
// check runs and status contexts so a selection can later prove how many of
// them were superseded. The boolean reports whether the counters are complete
// and consistent; an incomplete observation must not replace the provider
// rollup for display.
func displayCheckStateFromRollupCounts(counts *batchedStatusCheckContexts) (state string, failures, active int, ok bool) {
	if counts == nil {
		return "", 0, 0, false
	}
	if counts.TotalCount < 0 || counts.CheckRunCount < 0 || counts.StatusContextCount < 0 {
		return "", 0, 0, false
	}
	if counts.CheckRunCount+counts.StatusContextCount != counts.TotalCount {
		return "", 0, 0, false
	}
	runFailure, runPending, runPassing, ok := sumDisplayCheckStateCounts(
		counts.CheckRunCountsByState, counts.CheckRunCount, checkDisplayRunStates,
	)
	if !ok {
		return "", 0, 0, false
	}
	statusFailure, statusPending, statusPassing, ok := sumDisplayCheckStateCounts(
		counts.StatusContextCountsByState, counts.StatusContextCount, checkDisplayStatusStates,
	)
	if !ok {
		return "", 0, 0, false
	}
	failures = runFailure + statusFailure
	active = runPending + statusPending
	switch {
	case failures > 0:
		return checkConclusionFail, failures, active, true
	case active > 0:
		return checkStatusPending, 0, active, true
	case runPassing+statusPassing > 0:
		return checkStatusSuccess, 0, 0, true
	default:
		return "", 0, 0, true
	}
}

// checkRecordIsDisplayFailure classifies one unselected provider record with
// the same maps used for rollup counters. A completed record is classified by
// its conclusion; a running or queued one by its status.
func checkRecordIsDisplayFailure(check CheckRun) bool {
	stateKey := strings.ToLower(strings.TrimSpace(check.Status))
	if stateKey == checkStatusCompleted {
		stateKey = strings.ToLower(strings.TrimSpace(check.Conclusion))
	}
	states := checkDisplayRunStates
	if check.Source == checkSourceStatusContext {
		states = checkDisplayStatusStates
	}
	return states[stateKey] == checkConclusionFail
}

// countCheckDisplayFailureRecords bounds the failing records observed before
// selection so a rollup failure can be compared with settled selected evidence.
func countCheckDisplayFailureRecords(checks []CheckRun) int {
	records := 0
	for _, check := range checks {
		if !checkRecordIsDisplayFailure(check) {
			continue
		}
		records++
		if records >= maxCheckSummaryObserved {
			return records
		}
	}
	return records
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
