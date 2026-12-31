package github

import (
	"strings"
	"time"
)

// maxCheckSummaryObserved bounds the accepted selected-check snapshot size. A
// provider payload beyond this bound is treated as malformed metadata rather
// than persisted, because the summary is display-only evidence.
const maxCheckSummaryObserved = 10000

// Check display observation sources. A selected sample describes the reduced
// check set; a rollup sample only carries the provider aggregate counters.
const (
	checkDisplaySourceSelected = "selected"
	checkDisplaySourceRollup   = "rollup"
)

// CheckDisplayObservation is the display-only classification for one PR head.
// It is persisted inside CheckSummary so every surface can use the same state
// even when the persisted provider aggregate cannot describe the check set.
// An observed empty state is explicit and differs from a missing observation.
type CheckDisplayObservation struct {
	State      string    `json:"state"`
	ObservedAt time.Time `json:"observed_at"`
	// Source records which read produced the sample. Legacy rows omit it and
	// are treated as rollup evidence that no selected sample can cover.
	Source string `json:"source,omitempty"`
	// FailureRecords counts failing check runs and status contexts the read
	// observed before selection. Rollup counters cannot tell a superseded
	// failure from a current one, so this count bounds that evidence.
	FailureRecords int `json:"failure_records,omitempty"`
	// HasActiveChecks accompanies a failure in the same selected snapshot.
	HasActiveChecks bool `json:"has_active_checks,omitempty"`
	// A batch hint from complete current-head counters. Nil means unknown.
	rollupActiveRecords *int
}

// IsFailureWithActiveChecks reports when a selected observation establishes both conditions.
func (d *CheckDisplayObservation) IsFailureWithActiveChecks() bool {
	return d != nil && d.State == checkConclusionFail && d.Source == checkDisplaySourceSelected &&
		d.HasActiveChecks && !d.ObservedAt.IsZero()
}

// CheckSummary is the bounded, head-scoped description of the last selected
// detailed check snapshot. It distinguishes an all-skipped observation from an
// empty one without changing pass-rate or repair semantics.
type CheckSummary struct {
	HeadSHA    string                   `json:"head_sha"`
	Observed   int                      `json:"observed"`
	Skipped    int                      `json:"skipped"`
	Display    *CheckDisplayObservation `json:"display,omitempty"`
	Settlement *CheckSettlement         `json:"settlement,omitempty"`
}

// summarizeSelectedChecks records how many selected check records were
// observed and how many of them completed as skipped. Skipped checks stay out
// of the pass-rate counts, so this metadata is the only way a consumer can
// recognize an all-skipped snapshot.
func summarizeSelectedChecks(headSHA string, checks []CheckRun) *CheckSummary {
	summary := &CheckSummary{HeadSHA: strings.TrimSpace(headSHA), Observed: len(checks)}
	for _, check := range checks {
		if check.Status == checkStatusCompleted && check.Conclusion == checkConclusionSkipped {
			summary.Skipped++
		}
	}
	return summary
}

// validCheckSummary rejects malformed or wrong-head metadata. A nil result
// means the observation is unknown, not empty.
func validCheckSummary(summary *CheckSummary, headSHA string) *CheckSummary {
	if summary == nil {
		return nil
	}
	headSHA = strings.TrimSpace(headSHA)
	if headSHA == "" || summary.HeadSHA != headSHA {
		return nil
	}
	if summary.Observed < 0 || summary.Skipped < 0 || summary.Skipped > summary.Observed {
		return nil
	}
	if summary.Observed > maxCheckSummaryObserved {
		return nil
	}
	if summary.Display == nil && summary.Settlement == nil {
		return summary
	}
	copy := *summary
	copy.Display = validCheckDisplayObservation(summary.Display)
	copy.Settlement = validCheckSettlement(summary.Settlement, headSHA)
	return &copy
}

// validCheckDisplayObservation rejects a missing or unrecognized provider
// classification while accepting an explicit empty state.
func validCheckDisplayObservation(display *CheckDisplayObservation) *CheckDisplayObservation {
	if display == nil || display.ObservedAt.IsZero() {
		return nil
	}
	switch display.State {
	case "", checkStatusSuccess, checkStatusPending, checkConclusionFail, checkDisplayStateUnstable:
	default:
		return nil
	}
	switch display.Source {
	case "", checkDisplaySourceSelected, checkDisplaySourceRollup:
	default:
		return nil
	}
	if display.FailureRecords < 0 || display.FailureRecords > maxCheckSummaryObserved {
		return nil
	}
	copy := *display
	copy.HasActiveChecks = display.IsFailureWithActiveChecks()
	return &copy
}

// AllSkipped reports a nonempty snapshot whose every selected record completed
// as skipped.
func (s *CheckSummary) AllSkipped() bool {
	return s != nil && s.Observed > 0 && s.Skipped == s.Observed
}

func cloneCheckSummary(summary *CheckSummary) *CheckSummary {
	if summary == nil {
		return nil
	}
	copy := *summary
	if summary.Display != nil {
		display := *summary.Display
		copy.Display = &display
	}
	copy.Settlement = cloneCheckSettlement(summary.Settlement)
	return &copy
}

// checkSummarySemanticEqual compares the facts a consumer can observe. The
// provider observation timestamp advances on every sync without changing the
// classification, so it must not republish github.task_pr.updated.
func checkSummarySemanticEqual(left, right *CheckSummary) bool {
	if left == nil || right == nil {
		return left == right
	}
	if left.HeadSHA != right.HeadSHA || left.Observed != right.Observed || left.Skipped != right.Skipped {
		return false
	}
	return checkDisplaySemanticEqual(left.Display, right.Display) &&
		checkSettlementSemanticEqual(left.Settlement, right.Settlement)
}

func checkDisplaySemanticEqual(left, right *CheckDisplayObservation) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.State == right.State && left.Source == right.Source &&
		left.FailureRecords == right.FailureRecords && left.HasActiveChecks == right.HasActiveChecks
}

// coveredRollupFailure reports whether a rollup sample adds no failure evidence
// beyond a selected sample for the same head. Batch counters cannot identify
// superseded executions, so they are not authoritative over a selection that
// already counted at least as many failing records. A pending selection stays
// covered only while complete counters confirm active work; zero or unknown
// activity cannot extend it. Detailed samples are never covered, and a rollup
// failure without a positive count carries no usable evidence.
func coveredRollupFailure(previous, incoming *CheckDisplayObservation) bool {
	if previous == nil || incoming == nil {
		return false
	}
	if incoming.State != checkConclusionFail || incoming.Source != checkDisplaySourceRollup ||
		previous.Source != checkDisplaySourceSelected {
		return false
	}
	if incoming.FailureRecords <= 0 || incoming.FailureRecords > previous.FailureRecords {
		return false
	}
	if previous.State == checkStatusPending {
		return incoming.rollupActiveRecords != nil && *incoming.rollupActiveRecords > 0
	}
	return true
}

// resolveTaskPRCheckSummary applies the observation-preservation rules at the
// storage boundary. A lightweight rollup-only sync preserves same-head
// metadata, an authoritative detailed observation replaces it, a head change
// discards metadata that described the previous head, and older display
// samples never replace newer evidence for the same head.
func resolveTaskPRCheckSummary(previous *TaskPR, status *PRStatus, nextHeadSHA string) *CheckSummary {
	nextHeadSHA = strings.TrimSpace(nextHeadSHA)
	previousSummary := (*CheckSummary)(nil)
	if previous != nil && previous.HeadSHA != "" && previous.HeadSHA == nextHeadSHA {
		previousSummary = validCheckSummary(previous.CheckSummary, nextHeadSHA)
	}
	if status == nil {
		return cloneCheckSummary(previousSummary)
	}

	next := cloneCheckSummary(previousSummary)
	if status.ChecksPopulated {
		if incoming := validCheckSummary(status.CheckSummary, nextHeadSHA); incoming != nil {
			next = cloneCheckSummary(incoming)
			if previousSummary != nil {
				next.Settlement = chooseCheckSettlementObservation(previousSummary.Settlement, incoming.Settlement)
			}
		}
	}
	previousDisplay := (*CheckDisplayObservation)(nil)
	if previousSummary != nil {
		previousDisplay = previousSummary.Display
	}
	incomingDisplay := statusCheckDisplayObservation(status)
	if incomingDisplay != nil && (status.PR == nil || nextHeadSHA == "" || strings.TrimSpace(status.PR.HeadSHA) != nextHeadSHA) {
		incomingDisplay.HasActiveChecks = false
		incomingDisplay.rollupActiveRecords = nil
	}
	chosenDisplay := chooseCheckDisplayObservation(previousDisplay, incomingDisplay)
	if next == nil {
		if chosenDisplay == nil {
			return nil
		}
		next = &CheckSummary{HeadSHA: nextHeadSHA}
	}
	if next.HeadSHA != nextHeadSHA {
		next = &CheckSummary{HeadSHA: nextHeadSHA}
	}
	next.Display = chosenDisplay
	return next
}

// chooseCheckDisplayObservation keeps the newer sample for one head. Selected
// counts can arrive on a populated sync without display metadata; that must not
// discard or replace newer display evidence observed earlier. A covered
// rollup failure keeps the selected classification and can establish that
// checks settled.
func chooseCheckDisplayObservation(
	previous, incoming *CheckDisplayObservation,
) *CheckDisplayObservation {
	if incoming == nil {
		return cloneCheckDisplayObservation(previous)
	}
	if previous != nil && incoming.ObservedAt.Before(previous.ObservedAt) {
		return cloneCheckDisplayObservation(previous)
	}
	if coveredRollupFailure(previous, incoming) {
		return preserveCoveredCheckDisplay(previous, incoming)
	}
	return cloneCheckDisplayObservation(incoming)
}

func preserveCoveredCheckDisplay(previous, incoming *CheckDisplayObservation) *CheckDisplayObservation {
	next := cloneCheckDisplayObservation(previous)
	if previous.Source == checkDisplaySourceSelected && previous.State == checkConclusionFail &&
		incoming.rollupActiveRecords != nil &&
		*incoming.rollupActiveRecords == 0 && !incoming.ObservedAt.Before(previous.ObservedAt) {
		next.HasActiveChecks = false
		next.ObservedAt = incoming.ObservedAt
	}
	return next
}

func cloneCheckDisplayObservation(display *CheckDisplayObservation) *CheckDisplayObservation {
	if display == nil {
		return nil
	}
	copy := *display
	return &copy
}

// storedCheckDisplay returns the validated display sample persisted with a
// same-head summary. Passive reconstruction keeps the stored observation so a
// provider aggregate cannot replace newer display evidence.
func storedCheckDisplay(summary *CheckSummary, headSHA string) *CheckDisplayObservation {
	valid := validCheckSummary(summary, headSHA)
	if valid == nil || valid.Display == nil {
		return nil
	}
	display := *valid.Display
	return &display
}

// statusCheckDisplayObservation returns the display sample a sync supplies.
// A populated path always describes the current selected checks; legacy
// callers that only set ChecksState are normalized into the same closed state
// set. A rollup-only path supplies an observation only when it carries one.
func statusCheckDisplayObservation(status *PRStatus) *CheckDisplayObservation {
	if status == nil {
		return nil
	}
	display := status.CheckDisplay
	if display == nil {
		if !status.ChecksPopulated || status.CheckSummary != nil {
			return nil
		}
		observedAt := status.ObservedAt
		if observedAt.IsZero() {
			observedAt = time.Now().UTC()
		}
		display = &CheckDisplayObservation{State: status.ChecksState, ObservedAt: observedAt}
	}
	return validCheckDisplayObservation(display)
}
