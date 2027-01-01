package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

type taskInterruptionStampSession struct {
	SessionID     string `json:"session_id"`
	IncarnationID string `json:"incarnation_id"`
	InterruptedAt string `json:"interrupted_at"`
	Token         string `json:"token"`
}

type taskInterruptionStampPayload struct {
	Version           int                            `json:"version"`
	TaskID            string                         `json:"task_id"`
	Sessions          []taskInterruptionStampSession `json:"sessions"`
	InterruptedAt     json.RawMessage                `json:"interrupted_at"`
	LegacyInterrupted json.RawMessage                `json:"legacy_interrupted_at,omitempty"`
	MalformedSessions json.RawMessage                `json:"malformed_sessions,omitempty"`
}

// TaskInterruptionStamp identifies the exact warning currently projected by a
// task. It is safe to expose because it contains only a digest of private
// interruption ownership metadata.
func TaskInterruptionStamp(taskID string, metadata map[string]interface{}) string {
	if taskID == "" || metadata == nil || metadata[MetaKeyInterruptedAt] == nil {
		return ""
	}
	interruptedAt, err := json.Marshal(metadata[MetaKeyInterruptedAt])
	if err != nil {
		return ""
	}
	payload := taskInterruptionStampPayload{
		Version:       1,
		TaskID:        taskID,
		Sessions:      make([]taskInterruptionStampSession, 0),
		InterruptedAt: interruptedAt,
	}
	if legacy, exists := metadata[MetaKeyLegacyInterruptedAt]; exists && legacy != nil {
		payload.LegacyInterrupted, err = json.Marshal(legacy)
		if err != nil {
			return ""
		}
	}
	markers, _, markerErr := LoadInterruptedSessionMarkers(metadata)
	if markerErr != nil {
		payload.MalformedSessions, err = json.Marshal(metadata[MetaKeyInterruptedSessions])
		if err != nil {
			return ""
		}
	} else {
		for sessionID, marker := range markers {
			payload.Sessions = append(payload.Sessions, taskInterruptionStampSession{
				SessionID:     sessionID,
				IncarnationID: marker.IncarnationID,
				InterruptedAt: marker.InterruptedAt,
				Token:         marker.Token,
			})
		}
		sort.Slice(payload.Sessions, func(i, j int) bool {
			return payload.Sessions[i].SessionID < payload.Sessions[j].SessionID
		})
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(encoded)
	return "v1:" + hex.EncodeToString(digest[:])
}

// TaskInterruptionDismissResult describes the compare-and-remove outcome.
type TaskInterruptionDismissResult string

const (
	TaskInterruptionDismissed       TaskInterruptionDismissResult = "dismissed"
	TaskInterruptionDismissStale    TaskInterruptionDismissResult = "stale"
	TaskInterruptionDismissNotFound TaskInterruptionDismissResult = "not_found"
)
