package github

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// TaskPRWorkflowWaitCursor fingerprints the persisted fields that can wake a
// CI wait. The public cursor is opaque; it contains no repository URL or head
// SHA.
func TaskPRWorkflowWaitCursor(pr *TaskPR) string {
	if pr == nil {
		return ""
	}
	value, _ := json.Marshal(struct {
		CandidateID string
		State       string
		HeadSHA     string
		ChecksState string
		ChecksTotal int
		ChecksPass  int
		UpdatedAt   string
		SyncedAt    string
	}{
		CandidateID: pr.ID,
		State:       pr.State,
		HeadSHA:     pr.HeadSHA,
		ChecksState: pr.ChecksState,
		ChecksTotal: pr.ChecksTotal,
		ChecksPass:  pr.ChecksPassing,
		UpdatedAt:   pr.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000000000Z"),
		SyncedAt:    taskPRWaitCursorTime(pr.LastSyncedAt),
	})
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func taskPRWaitCursorTime(valueTime *time.Time) string {
	if valueTime == nil {
		return ""
	}
	return valueTime.UTC().Format("2006-01-02T15:04:05.000000000Z")
}
