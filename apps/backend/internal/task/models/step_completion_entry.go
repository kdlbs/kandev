package models

import (
	"encoding/json"
	"math"
	"strconv"
)

// WorkflowEntryIDFromAny accepts exact nonnegative ledger identities from typed
// metadata or JSON. Floats outside JSON's exact integer range fail closed.
func WorkflowEntryIDFromAny(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, v >= 0
	case int:
		return int64(v), v >= 0
	case float64:
		if v >= 0 && v < 9007199254740992 && math.Trunc(v) == v {
			return int64(v), true
		}
	case json.Number:
		id, err := strconv.ParseInt(string(v), 10, 64)
		return id, err == nil && id >= 0
	}
	return 0, false
}

// WorkflowSessionOwnerEpochFromAny accepts exact positive route generations
// from typed metadata or JSON.
func WorkflowSessionOwnerEpochFromAny(value interface{}) (uint64, bool) {
	switch v := value.(type) {
	case uint64:
		return v, v > 0
	case uint:
		return uint64(v), v > 0
	case int64:
		return uint64(v), v > 0
	case int:
		return uint64(v), v > 0
	case float64:
		if v > 0 && v < 9007199254740992 && math.Trunc(v) == v {
			return uint64(v), true
		}
	case json.Number:
		epoch, err := strconv.ParseUint(string(v), 10, 64)
		return epoch, err == nil && epoch > 0
	case string:
		epoch, err := strconv.ParseUint(v, 10, 64)
		return epoch, err == nil && epoch > 0
	}
	return 0, false
}

// MatchesWorkflowEntry distinguishes an explicit legacy zero entry from
// unproven provenance on a task with a known ledger entry.
func (s PendingStepCompletionSignal) MatchesWorkflowEntry(stepID string, entryID int64) bool {
	if s.StepID != stepID {
		return false
	}
	if s.WorkflowStepTransitionID == nil {
		return entryID == 0
	}
	return *s.WorkflowStepTransitionID == entryID
}

// WorkflowTurnRequiresInvocationBinding reports whether a persisted turn must
// use a dedicated workflow invocation endpoint. Legacy/unrouted workflow steps
// carry a step stamp but no committed owner epoch, so they stay on the legacy
// MCP attachment path instead of failing on runtimes without native resume.
func WorkflowTurnRequiresInvocationBinding(turn *Turn) bool {
	if turn == nil || turn.Metadata == nil {
		return false
	}
	if StringFromAny(turn.Metadata[TurnMetaKeyWorkflowStepIDAtStart]) == "" {
		return false
	}
	_, valid := WorkflowSessionOwnerEpochFromAny(turn.Metadata[TurnMetaKeyWorkflowSessionOwnerEpochAtStart])
	return valid
}
