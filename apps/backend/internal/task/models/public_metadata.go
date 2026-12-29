package models

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"math"
	"strconv"
)

// PublicTaskMetadata returns a detached task metadata projection for API
// responses. Deferred-launch attribution and step-handoff carry are
// server-owned and must not expose their internal state to clients. The
// transient workflow-move marker carries encoded one-shot instructions and an
// internal move ID; it is server-owned lifecycle state and must never reach a
// public event or DTO.
//
// The session-ceiling replay payload is redacted for a stronger reason than
// tidiness: it carries the launch-scoped environment map, the composed prompt, its
// attachments and entity references. The record's discriminators, timestamps and
// reason code stay projected, so a client can still see that a deferral is pending,
// of which kind, since when and why.
func PublicTaskMetadata(metadata map[string]interface{}) map[string]interface{} {
	if metadata == nil {
		return nil
	}
	public := maps.Clone(metadata)
	delete(public, MetaKeyWorkflowMovePending)
	delete(public, MetaKeyTaskManagementDeferredFence)
	delete(public, MetaKeyStepHandoffCarry)
	delete(public, MetaKeyInterruptedSessions)
	delete(public, MetaKeyLegacyInterruptedAt)
	deferred, ok := public[MetaKeyDeferredLaunch].(map[string]interface{})
	if !ok {
		return public
	}
	publicDeferred := maps.Clone(deferred)
	delete(publicDeferred, DeferredLaunchSkipDependencyRecoveryKey)
	delete(publicDeferred, DeferredLaunchUserIDKey)
	delete(publicDeferred, DeferredLaunchRecordRecentUseKey)
	delete(publicDeferred, CeilingLaunchPayloadKey)
	delete(publicDeferred, CeilingLaunchClaimKey)
	public[MetaKeyDeferredLaunch] = publicDeferred
	return public
}

// ListTaskMetadata projects task metadata for bounded list surfaces. It starts
// from PublicTaskMetadata and retains only explicitly typed, size-bounded keys
// that board, sidebar, and task-list rows render. Every other key stays on
// canonical single-task reads.
func ListTaskMetadata(metadata map[string]interface{}) map[string]interface{} {
	public := PublicTaskMetadata(metadata)
	if len(public) == 0 {
		return nil
	}
	result := make(map[string]interface{}, len(public))
	for _, key := range listStringMetadataKeys {
		if value, ok := boundedNonEmptyString(public[key], 256); ok {
			result[key] = value
		}
	}
	if value, ok := boundedNonEmptyString(public["issue_url"], 2048); ok {
		result["issue_url"] = value
	}
	if value, ok := finiteInteger(public["issue_number"]); ok {
		result["issue_number"] = value
	}
	for _, key := range []string{
		"config_mode",
		MetaKeyPortForwardingEnabled,
		MetaKeyManagedConversationDetached,
		MetaKeyForkPRRequiresManualStart,
	} {
		if value, ok := public[key].(bool); ok {
			result[key] = value
		}
	}
	if value := workspaceListMetadata(public["workspace"]); value != nil {
		result["workspace"] = value
	}
	if value := workflowInitialSessionListMetadata(public[MetaKeyWorkflowInitialSession]); value != nil {
		result[MetaKeyWorkflowInitialSession] = value
	}
	if value := workflowSessionRouteListMetadata(public[MetaKeyWorkflowSessionRoute]); value != nil {
		result[MetaKeyWorkflowSessionRoute] = value
	}
	if config, exists := public[MetaKeyInitialSessionRuntimeConfig]; exists {
		if digest, ok := runtimeConfigDigest(config); ok {
			result[initialSessionRuntimeConfigDigestKey] = digest
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

const initialSessionRuntimeConfigDigestKey = "initial_session_runtime_config_digest"

var listStringMetadataKeys = []string{
	"review_watch_id",
	"gitlab_review_watch_id",
	"issue_watch_id",
	"gitlab_issue_watch_id",
	"jira_issue_watch_id",
	"linear_issue_watch_id",
	"sentry_issue_watch_id",
	"origin",
	MetaKeyCoordinatorID,
	MetaKeyAgentProfileID,
	MetaKeyExecutorProfileID,
	MetaKeyInitialSessionRuntimeConfigProfileID,
}

func boundedNonEmptyString(value interface{}, maxBytes int) (string, bool) {
	text, ok := value.(string)
	if !ok || text == "" || len(text) > maxBytes {
		return "", false
	}
	return text, true
}

func finiteInteger(value interface{}) (int64, bool) {
	switch number := value.(type) {
	case int:
		return int64(number), true
	case int8:
		return int64(number), true
	case int16:
		return int64(number), true
	case int32:
		return int64(number), true
	case int64:
		return number, true
	case float32:
		return finiteFloatInteger(float64(number))
	case float64:
		return finiteFloatInteger(number)
	case json.Number:
		parsed, err := strconv.ParseInt(string(number), 10, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func finiteFloatInteger(value float64) (int64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value {
		return 0, false
	}
	// float64(math.MaxInt64) rounds up to 2^63, which does not fit int64.
	if value < math.MinInt64 || value >= math.MaxInt64 {
		return 0, false
	}
	return int64(value), true
}

func workspaceListMetadata(value interface{}) map[string]interface{} {
	object, ok := metadataObject(value)
	if !ok {
		return nil
	}
	result := map[string]interface{}{}
	if mode, ok := object["mode"].(string); ok {
		switch mode {
		case "inherit_parent", "new_workspace", "shared_group":
			result["mode"] = mode
		}
	}
	if orphaned, ok := object["orphaned"].(bool); ok {
		result["orphaned"] = orphaned
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func workflowInitialSessionListMetadata(value interface{}) map[string]interface{} {
	object, ok := metadataObject(value)
	if !ok {
		return nil
	}
	result := map[string]interface{}{}
	for _, key := range []string{"session_id", "agent_profile_id"} {
		if text, ok := boundedNonEmptyString(object[key], 256); ok {
			result[key] = text
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func workflowSessionRouteListMetadata(value interface{}) map[string]interface{} {
	object, ok := metadataObject(value)
	if !ok {
		return nil
	}
	result := map[string]interface{}{}
	for _, key := range []string{"operation_id", "destination_step_id", "entry_identity", "destination_session_id"} {
		if text, ok := boundedNonEmptyString(object[key], 256); ok {
			result[key] = text
		}
	}
	if phase, ok := boundedNonEmptyString(object["phase"], 64); ok {
		result["phase"] = phase
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func metadataObject(value interface{}) (map[string]interface{}, bool) {
	switch object := value.(type) {
	case map[string]interface{}:
		return object, true
	case nil:
		return nil, false
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, false
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var projected map[string]interface{}
		if err := decoder.Decode(&projected); err != nil {
			return nil, false
		}
		return projected, true
	}
}

func runtimeConfigDigest(value interface{}) (string, bool) {
	canonical, err := CanonicalJSONOf(value)
	if err != nil || len(canonical) == 0 {
		return "", false
	}
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:]), true
}

// PublicSessionMetadata hides the Windows job name in client-facing recovery metadata.
func PublicSessionMetadata(metadata map[string]interface{}) map[string]interface{} {
	saved, ok := metadata[SessionMetaKeyAgentDeliveryRecovery]
	if !ok {
		return metadata
	}

	encoded, err := json.Marshal(saved)
	if err != nil {
		return metadata
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var recovery map[string]interface{}
	if err := decoder.Decode(&recovery); err != nil {
		return metadata
	}

	const jobNameKey = "windows_job_name"
	identity, _ := recovery["original_runtime"].(map[string]interface{})
	if _, exists := identity[jobNameKey]; !exists {
		return metadata
	}
	delete(identity, jobNameKey)
	public := maps.Clone(metadata)
	public[SessionMetaKeyAgentDeliveryRecovery] = recovery
	return public
}
