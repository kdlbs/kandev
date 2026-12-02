package models

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

const snapshotReducedKey = "snapshot_reduced"

// The retained snapshot fields are exactly what Service.GetTaskSourceManifest
// still reads from a succeeded job. It decodes the snapshot, skips generations
// with no manifest, authorizes snapshot.WorkspaceID, and matches every manifest
// against snapshot.Worktrees. Dropping either key would turn a readable manifest
// into an error, including after the task row has been deleted.
const (
	// CleanupSnapshotManifestKey carries the archive/delete evidence itself.
	CleanupSnapshotManifestKey = "archive_source_manifest"
	// cleanupSnapshotWorkspaceKey authorizes who may read that evidence.
	cleanupSnapshotWorkspaceKey = "workspace_id"
	// cleanupSnapshotWorktreesKey is the inventory the manifest is matched
	// against, so a retained manifest stays self-consistent.
	cleanupSnapshotWorktreesKey = "worktrees"
)

func cleanupSnapshotRetained(key string) bool {
	return key == CleanupSnapshotManifestKey || key == cleanupSnapshotWorkspaceKey || key == cleanupSnapshotWorktreesKey
}

type SnapshotReduction struct {
	Snapshot     string
	RemovedBytes int64
	Reason       string
}

// ReduceCleanupSnapshot keeps only the archive source evidence of a succeeded
// cleanup job and records what was removed. Everything else in the snapshot is
// operational recovery material for a cleanup that already finished. An unknown
// key is dropped deliberately, because the retained set is the evidence
// contract rather than an inventory of known field names.
func ReduceCleanupSnapshot(snapshot string, reducedAt time.Time) (SnapshotReduction, error) {
	result := SnapshotReduction{Snapshot: snapshot}
	var fields rawPayloadObject
	if snapshot == "" || json.Unmarshal([]byte(snapshot), &fields) != nil || fields == nil {
		result.Reason = payloadMalformed
		return result, nil
	}
	if _, reduced := fields[snapshotReducedKey]; reduced {
		result.Reason = "already_removed"
		return result, nil
	}
	if !retainedFieldsWellTyped(fields) {
		// The evidence reader decodes these keys into typed fields; a snapshot it
		// cannot decode is left exactly as stored rather than partly reduced.
		result.Reason = payloadMalformed
		return result, nil
	}
	removed := make([]string, 0, len(fields))
	for key := range fields {
		if cleanupSnapshotRetained(key) {
			continue
		}
		removed = append(removed, key)
		delete(fields, key)
	}
	if len(removed) == 0 {
		result.Reason = "no_payload"
		return result, nil
	}
	// The marker must be deterministic so the same input encodes to the same bytes.
	sort.Strings(removed)
	return encodeSnapshotReduction(fields, removed, snapshot, reducedAt)
}

// retainedFieldsWellTyped checks the retained keys against the shapes
// GetTaskSourceManifest decodes: a string workspace identity and arrays of
// objects for the manifest and the worktree inventory. A missing key or a JSON
// null is accepted, as the reader accepts it.
func retainedFieldsWellTyped(fields rawPayloadObject) bool {
	if raw, ok := fields[cleanupSnapshotWorkspaceKey]; ok {
		var workspaceID *string
		if json.Unmarshal(raw, &workspaceID) != nil {
			return false
		}
	}
	for _, key := range []string{CleanupSnapshotManifestKey, cleanupSnapshotWorktreesKey} {
		raw, ok := fields[key]
		if !ok {
			continue
		}
		var items []map[string]json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
	}
	return true
}

func encodeSnapshotReduction(fields rawPayloadObject, removed []string, snapshot string, reducedAt time.Time) (SnapshotReduction, error) {
	marker := map[string]any{
		"version":        1,
		"reduced_at":     reducedAt.UTC().Format(time.RFC3339Nano),
		"removed_fields": removed,
		// Fixed-width notation keeps the marker length independent of the decimal
		// width of the byte count it records.
		"removed_bytes": json.Number(strconv.FormatFloat(0, 'e', 8, 64)),
	}
	encoded, err := encodeRetainedObject(fields, marker)
	if err != nil {
		return SnapshotReduction{}, err
	}
	removedBytes := int64(len(snapshot) - len(encoded))
	if removedBytes <= 0 {
		return SnapshotReduction{Snapshot: snapshot, Reason: "no_payload"}, nil
	}
	marker["removed_bytes"] = json.Number(strconv.FormatFloat(float64(removedBytes), 'e', 8, 64))
	encoded, err = encodeRetainedObject(fields, marker)
	if err != nil {
		return SnapshotReduction{}, err
	}
	return SnapshotReduction{Snapshot: string(encoded), RemovedBytes: int64(len(snapshot) - len(encoded))}, nil
}

// encodeRetainedObject rebuilds the reduced snapshot from the retained fields'
// original bytes, so the archive source evidence survives byte-for-byte instead
// of being re-marshaled.
func encodeRetainedObject(fields rawPayloadObject, marker map[string]any) ([]byte, error) {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('{')
	for _, key := range keys {
		encodedKey, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		b.Write(encodedKey)
		b.WriteByte(':')
		b.Write(fields[key])
		b.WriteByte(',')
	}
	encodedMarker, err := json.Marshal(marker)
	if err != nil {
		return nil, err
	}
	b.WriteString(`"` + snapshotReducedKey + `":`)
	b.Write(encodedMarker)
	b.WriteByte('}')
	return []byte(b.String()), nil
}
