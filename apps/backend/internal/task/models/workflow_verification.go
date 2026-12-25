package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const WorkflowWaitKindVerification = "verification"

// WorkflowCompletionCriterionVerified reports whether the criterion currently
// carries submitted verification evidence for its current criterion revision.
func WorkflowCompletionCriterionVerified(criterion *TaskCompletionCriterion) bool {
	return criterion != nil && criterion.CriterionRevision > 0 &&
		criterion.VerifiedRevision == criterion.CriterionRevision && criterion.Evidence != nil
}

// WorkflowVerificationSourceGeneration pins one task completion criterion's
// meaning and evidence subject so a refreshed digest cannot substitute another
// criterion revision.
func WorkflowVerificationSourceGeneration(
	taskID string,
	criterion TaskCompletionCriterion,
) string {
	canonical, _ := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		CriterionID       string `json:"criterion_id"`
		CriterionRevision int64  `json:"criterion_revision"`
		SubjectKind       string `json:"subject_kind"`
		SubjectID         string `json:"subject_id"`
	}{
		TaskID: taskID, CriterionID: criterion.ID, CriterionRevision: criterion.CriterionRevision,
		SubjectKind: criterion.EvidenceSubject.Kind, SubjectID: criterion.EvidenceSubject.ID,
	})
	digest := sha256.Sum256(canonical)
	return "verify:" + hex.EncodeToString(digest[:])
}

// WorkflowVerificationWaitCursor changes when the task gate revision or the
// criterion's submitted verification evidence changes.
func WorkflowVerificationWaitCursor(
	gateRevision int64,
	criterion TaskCompletionCriterion,
) string {
	var evidence any
	if criterion.Evidence != nil {
		evidence = struct {
			Subject   TaskCompletionEvidenceSubject `json:"subject"`
			Summary   string                        `json:"summary"`
			Reference string                        `json:"reference"`
		}{criterion.Evidence.Subject, criterion.Evidence.Summary, criterion.Evidence.Reference}
	}
	verifiedAt := ""
	if criterion.VerifiedAt != nil {
		verifiedAt = criterion.VerifiedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00")
	}
	canonical, _ := json.Marshal(struct {
		GateRevision      int64  `json:"gate_revision"`
		CriterionRevision int64  `json:"criterion_revision"`
		VerifiedRevision  int64  `json:"verified_revision"`
		Evidence          any    `json:"evidence"`
		VerifiedAt        string `json:"verified_at"`
	}{
		GateRevision: gateRevision, CriterionRevision: criterion.CriterionRevision,
		VerifiedRevision: criterion.VerifiedRevision, Evidence: evidence,
		VerifiedAt: verifiedAt,
	})
	digest := sha256.Sum256(canonical)
	return "verifycur:" + hex.EncodeToString(digest[:])
}

// WorkflowVerificationCursors maps each criterion to its durable source
// revision cursor for one completion gate snapshot.
func WorkflowVerificationCursors(snapshot *TaskCompletionGateSnapshot) map[string]string {
	if snapshot == nil {
		return nil
	}
	cursors := make(map[string]string, len(snapshot.Criteria))
	for _, criterion := range snapshot.Criteria {
		criterion.ID = strings.TrimSpace(criterion.ID)
		criterion.Description = strings.TrimSpace(criterion.Description)
		criterion.EvidenceSubject.Kind = strings.TrimSpace(criterion.EvidenceSubject.Kind)
		criterion.EvidenceSubject.ID = strings.TrimSpace(criterion.EvidenceSubject.ID)
		if criterion.ID == "" {
			continue
		}
		cursors[criterion.ID] = WorkflowVerificationWaitCursor(snapshot.Revision, criterion)
	}
	return cursors
}

// WorkflowVerificationSourceLabel returns a bounded public label for one
// trusted verification criterion.
func WorkflowVerificationSourceLabel(criterion TaskCompletionCriterion) string {
	description := strings.TrimSpace(criterion.Description)
	if description == "" {
		description = strings.TrimSpace(criterion.ID)
	}
	label := "Verification for " + description
	runes := []rune(label)
	if len(runes) > 96 {
		label = string(runes[:96])
	}
	return label
}

// WorkflowVerificationResultRef is the bounded result reference recorded on a
// settled verification wait.
func WorkflowVerificationResultRef(criterionID string) string {
	value := strings.TrimSpace(criterionID)
	if len(value) > 64 {
		value = value[:64]
	}
	if value == "" {
		return "verification:verified"
	}
	return fmt.Sprintf("verification:verified:%s", value)
}
