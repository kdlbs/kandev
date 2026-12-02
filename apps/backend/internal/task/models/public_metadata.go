package models

import (
	"bytes"
	"encoding/json"
	"maps"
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
	delete(publicDeferred, DeferredLaunchUserIDKey)
	delete(publicDeferred, DeferredLaunchRecordRecentUseKey)
	delete(publicDeferred, CeilingLaunchPayloadKey)
	delete(publicDeferred, CeilingLaunchClaimKey)
	public[MetaKeyDeferredLaunch] = publicDeferred
	return public
}

// PublicSessionMetadata hides the Windows job name in client-facing recovery
// metadata and limits an inference-closure checkpoint to its public status.
func PublicSessionMetadata(metadata map[string]interface{}) map[string]interface{} {
	metadata = publicInferenceClosureMetadata(metadata)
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
