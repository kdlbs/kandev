package github

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

const checkConclusionUnknown = "unknown"

const (
	// CheckSettlementConfirmationWindow delays finished-check notices for a second observation.
	CheckSettlementConfirmationWindow = time.Minute
	// CheckSettlementStallWindow bounds unchanged, unfinished check evidence.
	CheckSettlementStallWindow = 10 * time.Minute
)

// CheckSettlement is complete, selected evidence for one pull request head.
// Observation timestamps are persisted but do not change provider semantics.
type CheckSettlement struct {
	HeadSHA        string                      `json:"head_sha"`
	SetDigest      string                      `json:"set_digest"`
	Running        int                         `json:"running"`
	Unfinished     int                         `json:"unfinished"`
	Finished       int                         `json:"finished"`
	Passed         int                         `json:"passed"`
	Failed         int                         `json:"failed"`
	Skipped        int                         `json:"skipped"`
	UnchangedSince time.Time                   `json:"unchanged_since"`
	ObservedAt     time.Time                   `json:"observed_at"`
	FailedNames    []string                    `json:"failed_names,omitempty"`
	UnfinishedRuns []CheckSettlementUnfinished `json:"unfinished_runs,omitempty"`
}

// CheckSettlementUnfinished carries the bounded evidence needed to describe a stall.
type CheckSettlementUnfinished struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// summarizeCheckSettlement classifies a complete selected snapshot. Status
// contexts use their source because pending contexts are normalized to the
// in_progress status by GitHub clients.
func summarizeCheckSettlement(headSHA string, checks []CheckRun, observedAt time.Time) *CheckSettlement {
	if observedAt.IsZero() {
		return nil
	}
	type checkIdentity struct {
		id         int64
		name       string
		source     string
		status     string
		conclusion string
	}
	identities := make([]checkIdentity, 0, len(checks))
	result := &CheckSettlement{HeadSHA: strings.TrimSpace(headSHA), ObservedAt: observedAt.UTC(), UnchangedSince: observedAt.UTC()}
	for _, check := range checks {
		identities = append(identities, checkIdentity{
			id: check.ID, name: strings.TrimSpace(check.Name), source: strings.TrimSpace(check.Source),
			status: strings.TrimSpace(check.Status), conclusion: strings.TrimSpace(check.Conclusion),
		})
		classifySelectedCheck(result, check)
	}
	sort.Slice(identities, func(i, j int) bool {
		left, right := identities[i], identities[j]
		if left.name != right.name {
			return left.name < right.name
		}
		if left.source != right.source {
			return left.source < right.source
		}
		if left.id != right.id {
			return left.id < right.id
		}
		if left.status != right.status {
			return left.status < right.status
		}
		return left.conclusion < right.conclusion
	})
	var key strings.Builder
	key.WriteString(result.HeadSHA)
	for _, item := range identities {
		fmt.Fprintf(&key, "\x00%s\x00%s\x00%d\x00%s\x00%s", item.name, item.source, item.id, item.status, item.conclusion)
	}
	digest := sha256.Sum256([]byte(key.String()))
	result.SetDigest = hex.EncodeToString(digest[:])
	return result
}

// ObserveCheckSettlement classifies one complete provider snapshot and keeps
// the original quiet-window start when its head and check set are unchanged.
func ObserveCheckSettlement(
	previous *CheckSettlement,
	headSHA string,
	checks []CheckRun,
	observedAt time.Time,
) *CheckSettlement {
	return chooseCheckSettlementObservation(previous, summarizeCheckSettlement(headSHA, checks, observedAt))
}

func classifySelectedCheck(result *CheckSettlement, check CheckRun) {
	if check.Conclusion == checkConclusionActionRequired ||
		(check.Source == checkSourceStatusContext && check.Status == checkStatusInProgress) {
		result.Unfinished++
		appendUnfinishedCheck(result, check)
		return
	}
	if check.Status == checkStatusInProgress {
		result.Running++
		return
	}
	if check.Status != checkStatusCompleted {
		result.Unfinished++
		appendUnfinishedCheck(result, check)
		return
	}
	result.Finished++
	conclusion := strings.ToLower(strings.TrimSpace(check.Conclusion))
	switch conclusion {
	case checkConclusionSuccess:
		result.Passed++
	case checkConclusionSkipped, "neutral":
		result.Skipped++
	default:
		result.Failed++
		if len(result.FailedNames) < 5 {
			name := boundedCheckName(check.Name, 100)
			if conclusion == "" {
				conclusion = checkConclusionUnknown
			}
			if conclusion != checkConclusionFail {
				name = boundedCheckName(name+" ("+conclusion+")", 100)
			}
			result.FailedNames = append(result.FailedNames, name)
		}
	}
}

func appendUnfinishedCheck(settlement *CheckSettlement, check CheckRun) {
	if len(settlement.UnfinishedRuns) >= 3 {
		return
	}
	settlement.UnfinishedRuns = append(settlement.UnfinishedRuns, CheckSettlementUnfinished{
		Name: boundedCheckName(check.Name, 100), Description: boundedCheckName(check.Output, 100),
	})
}

func boundedCheckName(value string, maxRunes int) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	runes := []rune(clean)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return clean
}

func cloneCheckSettlement(settlement *CheckSettlement) *CheckSettlement {
	if settlement == nil {
		return nil
	}
	copy := *settlement
	copy.FailedNames = append([]string(nil), settlement.FailedNames...)
	copy.UnfinishedRuns = append([]CheckSettlementUnfinished(nil), settlement.UnfinishedRuns...)
	return &copy
}

func validCheckSettlement(settlement *CheckSettlement, headSHA string) *CheckSettlement {
	if settlement == nil || settlement.HeadSHA != headSHA || settlement.SetDigest == "" ||
		settlement.ObservedAt.IsZero() || settlement.UnchangedSince.IsZero() ||
		settlement.Running < 0 || settlement.Unfinished < 0 || settlement.Finished < 0 ||
		settlement.Passed < 0 || settlement.Failed < 0 || settlement.Skipped < 0 ||
		settlement.Finished != settlement.Passed+settlement.Failed+settlement.Skipped ||
		len(settlement.FailedNames) > 5 || len(settlement.UnfinishedRuns) > 3 {
		return nil
	}
	return cloneCheckSettlement(settlement)
}

func chooseCheckSettlementObservation(previous, incoming *CheckSettlement) *CheckSettlement {
	if incoming == nil {
		return cloneCheckSettlement(previous)
	}
	if previous == nil {
		return cloneCheckSettlement(incoming)
	}
	if incoming.ObservedAt.Before(previous.ObservedAt) {
		return cloneCheckSettlement(previous)
	}
	next := cloneCheckSettlement(incoming)
	if previous.SetDigest == next.SetDigest {
		next.UnchangedSince = previous.UnchangedSince
	}
	return next
}

func checkSettlementSemanticEqual(left, right *CheckSettlement) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.HeadSHA == right.HeadSHA && left.SetDigest == right.SetDigest &&
		left.Running == right.Running && left.Unfinished == right.Unfinished &&
		left.Finished == right.Finished && left.Passed == right.Passed &&
		left.Failed == right.Failed && left.Skipped == right.Skipped
}
