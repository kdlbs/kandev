package github

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// TaskPRWorkflowWaitCursor fingerprints only semantic fields that can wake a
// CI wait. Sync timestamps are observation metadata and must not create wakes;
// the public cursor is opaque and contains no repository URL or head SHA.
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
	}{
		CandidateID: pr.ID,
		State:       pr.State,
		HeadSHA:     pr.HeadSHA,
		ChecksState: pr.ChecksState,
		ChecksTotal: pr.ChecksTotal,
		ChecksPass:  pr.ChecksPassing,
	})
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}
