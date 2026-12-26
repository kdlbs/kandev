package models

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

const snapshotReducedKey = "snapshot_reduced"

// Archive source fields remain readable through Service.GetTaskSourceManifest
// after task deletion. Managed deletion fields remain readable through
// InspectManagedDeletion so a committed operation can be replayed safely.
const (
	// CleanupSnapshotManifestKey carries the archive/delete evidence itself.
	CleanupSnapshotManifestKey = "archive_source_manifest"
	// cleanupSnapshotWorkspaceKey authorizes who may read that evidence.
	cleanupSnapshotWorkspaceKey = "workspace_id"
	// cleanupSnapshotWorktreesKey is the inventory the manifest is matched
	// against, so a retained manifest stays self-consistent.
	cleanupSnapshotWorktreesKey     = "worktrees"
	cleanupSnapshotManagedDeleteKey = "managed_delete"
)

func cleanupSnapshotRetained(key string) bool {
	return key == CleanupSnapshotManifestKey || key == cleanupSnapshotWorkspaceKey || key == cleanupSnapshotWorktreesKey || key == cleanupSnapshotManagedDeleteKey
}

type SnapshotReduction struct {
	Snapshot     string
	RemovedBytes int64
	Reason       string
}

// ReduceCleanupSnapshot keeps the source and committed deletion evidence of a
// succeeded cleanup job and records what was removed. Everything else in the
// snapshot is operational recovery material for a cleanup that already finished.
// An unknown key is dropped deliberately, because the retained set is the
// evidence contract rather than an inventory of known field names.
func ReduceCleanupSnapshot(snapshot, cleanupJobID string, reducedAt time.Time) (SnapshotReduction, error) {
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
	if !retainedEvidenceWellFormed(fields, cleanupJobID) {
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

// cleanupSnapshotEvidence mirrors the typed fields read from durable cleanup
// snapshots. Keep the JSON field types aligned with the task source manifest
// reader so retention leaves snapshots unchanged when that reader would fail.
type cleanupSnapshotEvidence struct {
	ArchiveSourceManifest []cleanupSnapshotArchiveSourceManifest `json:"archive_source_manifest"`
	WorkspaceID           *string                                `json:"workspace_id"`
	Worktrees             []*cleanupSnapshotWorktree             `json:"worktrees"`
	ManagedDelete         *cleanupSnapshotManagedDelete          `json:"managed_delete"`
}

type cleanupSnapshotManagedDelete struct {
	TaskID           string
	InstallationID   string
	WorkspaceID      string
	InstanceKey      string
	ExpectedRevision uint64    `json:"expected_revision"`
	TaskCreatedAt    time.Time `json:"task_created_at"`
	OperationID      string    `json:"operation_id"`
	PayloadDigest    string    `json:"payload_digest"`
	Ordinary         bool      `json:"ordinary,omitempty"`
	Version          int       `json:"version"`
	JobID            string    `json:"job_id"`
	Owner            string    `json:"owner"`
	Phase            string    `json:"phase"`
}

type cleanupSnapshotArchiveSourceManifest struct {
	TaskID            string                                      `json:"task_id"`
	CleanupJobID      string                                      `json:"cleanup_job_id"`
	TaskEnvironmentID string                                      `json:"task_environment_id,omitempty"`
	WorktreeID        string                                      `json:"worktree_id"`
	RepositoryID      string                                      `json:"repository_id"`
	HeadOID           string                                      `json:"head_oid"`
	IndexStateSHA256  string                                      `json:"index_state_sha256"`
	PathPresent       bool                                        `json:"path_present"`
	Entries           []cleanupSnapshotArchiveSourceManifestEntry `json:"entries,omitempty"`
}

type cleanupSnapshotArchiveSourceManifestEntry struct {
	Path            string `json:"path"`
	Status          string `json:"status"`
	ContentSHA256   string `json:"content_sha256,omitempty"`
	ContentOmission string `json:"content_omission,omitempty"`
}

type cleanupSnapshotWorktree struct {
	ID                        string                     `json:"id"`
	SessionID                 string                     `json:"session_id,omitempty"`
	TaskID                    string                     `json:"task_id"`
	TaskEnvironmentID         string                     `json:"task_environment_id,omitempty"`
	RepositoryID              string                     `json:"repository_id"`
	BranchSlug                string                     `json:"branch_slug,omitempty"`
	RepositoryPath            string                     `json:"repository_path"`
	Path                      string                     `json:"path"`
	Branch                    string                     `json:"branch"`
	BaseBranch                string                     `json:"base_branch"`
	Status                    string                     `json:"status"`
	CreatedAt                 time.Time                  `json:"created_at"`
	UpdatedAt                 time.Time                  `json:"updated_at"`
	MergedAt                  *time.Time                 `json:"merged_at,omitempty"`
	DeletedAt                 *time.Time                 `json:"deleted_at,omitempty"`
	FetchWarning              string                     `json:"fetch_warning,omitempty"`
	FetchWarningDetail        string                     `json:"fetch_warning_detail,omitempty"`
	BaseBranchFallbackWarning string                     `json:"base_branch_fallback_warning,omitempty"`
	BaseBranchFallbackDetail  string                     `json:"base_branch_fallback_detail,omitempty"`
	SetupScriptWarning        string                     `json:"setup_script_warning,omitempty"`
	SetupScriptWarningDetail  string                     `json:"setup_script_warning_detail,omitempty"`
	CheckoutOptions           *RepositoryCheckoutOptions `json:"checkout_options,omitempty"`
}

// retainedEvidenceWellFormed checks retained evidence against its reader
// contracts. Missing keys and JSON null retain the readers' existing semantics.
func retainedEvidenceWellFormed(fields rawPayloadObject, cleanupJobID string) bool {
	raw, err := json.Marshal(fields)
	if err != nil {
		return false
	}
	var evidence cleanupSnapshotEvidence
	if json.Unmarshal(raw, &evidence) != nil {
		return false
	}
	return archiveSourceManifestWellFormed(evidence, cleanupJobID) &&
		managedDeleteEvidenceWellFormed(evidence.ManagedDelete, cleanupJobID)
}

func archiveSourceManifestWellFormed(evidence cleanupSnapshotEvidence, cleanupJobID string) bool {
	if len(evidence.ArchiveSourceManifest) == 0 {
		return true
	}
	if evidence.WorkspaceID == nil || *evidence.WorkspaceID == "" || len(evidence.Worktrees) == 0 {
		return false
	}
	for _, manifest := range evidence.ArchiveSourceManifest {
		if !archiveManifestMatchesWorktree(manifest, cleanupJobID, evidence.Worktrees) {
			return false
		}
	}
	return true
}

func archiveManifestMatchesWorktree(manifest cleanupSnapshotArchiveSourceManifest, cleanupJobID string, worktrees []*cleanupSnapshotWorktree) bool {
	if manifest.TaskID == "" || manifest.CleanupJobID != cleanupJobID || manifest.WorktreeID == "" || manifest.RepositoryID == "" {
		return false
	}
	for _, worktree := range worktrees {
		if worktree != nil && manifest.WorktreeID == worktree.ID && manifest.RepositoryID == worktree.RepositoryID &&
			manifest.TaskEnvironmentID == worktree.TaskEnvironmentID && manifest.TaskID == worktree.TaskID {
			return true
		}
	}
	return false
}

func managedDeleteEvidenceWellFormed(claim *cleanupSnapshotManagedDelete, cleanupJobID string) bool {
	if claim == nil {
		return true
	}
	return claim.Version == 1 && claim.TaskID != "" && claim.InstallationID != "" &&
		claim.WorkspaceID != "" && claim.InstanceKey != "" && !claim.TaskCreatedAt.IsZero() &&
		claim.OperationID != "" && claim.PayloadDigest != "" && claim.JobID == cleanupJobID &&
		claim.Owner != "" && (claim.Phase == "reserved" || claim.Phase == "prepared" || claim.Phase == "deleted")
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
	if !PreservesAccountingUsageEvidence([]byte(snapshot), encoded) {
		return SnapshotReduction{Snapshot: snapshot, Reason: PayloadReasonProtectedUsage}, nil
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
