package models

import (
	"maps"
	"strings"
)

// ReservedMetadataKeyPrefixCoordinator prefixes task metadata keys only the
// coordinator service may write, such as the conversation's tool binding. An
// update that omits one keeps it.
const ReservedMetadataKeyPrefixCoordinator = "kandev.coordinator_"

// MetaKeyRequiredSubtaskCount is a trusted routine's minimum number of durable
// child assignments. It is a creation requirement, not a child-content verdict.
const MetaKeyRequiredSubtaskCount = "kandev.office_required_subtask_count"

// MetaKeyReviewSource is the saved local Git review source of a task. Only
// the review-source action writes it; ordinary metadata updates keep it.
const MetaKeyReviewSource = "review_source"

// ReviewSourceApproval records an operator's selection of a checkout outside
// the task's own repositories, for this task only.
type ReviewSourceApproval struct {
	UserID       string `json:"user_id"`
	Path         string `json:"path"`
	CommonDir    string `json:"common_dir"`
	WorktreeRoot string `json:"worktree_root"`
	BaseRef      string `json:"base_ref"`
	HeadRef      string `json:"head_ref"`
}

// ProtectedTaskMetadataUpdate replaces caller-owned metadata while retaining
// the current server-owned lifecycle, handoff, causation, interruption and
// coordinator reserved records.
func ProtectedTaskMetadataUpdate(existing, requested map[string]interface{}) map[string]interface{} {
	updated := maps.Clone(requested)
	if updated == nil {
		updated = make(map[string]interface{})
	}
	StripOfficeCarrierMetadata(updated)
	RestoreOfficeCarrierMetadata(updated, existing)
	for _, key := range []string{
		MetaKeyDeferredLaunch, MetaKeyStepHandoffCarry, MetaKeyHandoffSource, MetaKeyHandoffs,
		MetaKeyAutomationStartOwned, MetaKeyRequiredSubtaskCount, MetaKeyLastTurnError,
		MetaKeyOfficeRequireHumanApproval,
		MetaKeyInterruptedAt, MetaKeyInterruptedSessions, MetaKeyLegacyInterruptedAt,
		MetaKeyReviewSource,
	} {
		if value, ok := existing[key]; ok {
			updated[key] = value
		} else {
			delete(updated, key)
		}
	}
	for key, value := range existing {
		if !strings.HasPrefix(key, ReservedMetadataKeyPrefixCoordinator) {
			continue
		}
		if _, present := updated[key]; !present {
			updated[key] = value
		}
	}
	return updated
}
