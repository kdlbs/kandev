package handlers

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowRevisionMessages(t *testing.T) {
	t.Run("revision-1/valid_message_round_trips_canonically", func(t *testing.T) {
		raw := json.RawMessage(`{"version":1,"kind":"verdict","request_id":"revreq_1","candidate_ref":"revcand_1","related_finding_ids":["f2","f1"],"evidence_version":2,"disposition":"changes_requested"}`)
		parsed, err := models.ParseWorkflowReviewMessage(raw)
		require.NoError(t, err)
		require.NotNil(t, parsed)
		require.Equal(t, `{"version":1,"kind":"verdict","request_id":"revreq_1","candidate_ref":"revcand_1","related_finding_ids":["f1","f2"],"evidence_version":2,"disposition":"changes_requested"}`, parsed.CanonicalJSON())
	})

	t.Run("revision-1/rejects_unknown_fields_versions_and_incomplete_contracts", func(t *testing.T) {
		invalid := []string{
			`{"version":2,"kind":"reply","request_id":"r","candidate_ref":"c"}`,
			`{"version":1,"kind":"reply","request_id":"r","candidate_ref":"c","extra":true}`,
			`{"version":1,"kind":"evidence","request_id":"r","candidate_ref":"c"}`,
			`{"version":1,"kind":"verdict","request_id":"r","candidate_ref":"c"}`,
			`{"version":1,"kind":"reply","request_id":"r","candidate_ref":"c","disposition":"pass"}`,
			`{"version":1,"kind":"reply","request_id":"","candidate_ref":"c"}`,
		}
		for _, raw := range invalid {
			_, err := models.ParseWorkflowReviewMessage(json.RawMessage(raw))
			require.Error(t, err, raw)
		}
		huge := `{"version":1,"kind":"reply","request_id":"r","candidate_ref":"c","related_finding_ids":["` +
			string(make([]byte, 8300)) + `"]}`
		_, err := models.ParseWorkflowReviewMessage(json.RawMessage(huge))
		require.Error(t, err)
	})

	t.Run("revision-1/result_payload_never_claims_step_advance", func(t *testing.T) {
		payload := workflowReviewMessageResultPayload(&models.WorkflowReviewMessageResult{
			CandidateRef: "revcand_1", RequestID: "revreq_1", Generation: 1, EvidenceVersion: 2,
			ReviewState: models.WorkflowReviewStateChangesRequested,
			Disposition: models.WorkflowReviewDispositionChangesRequested, FindingID: "revfind_1",
			OpenFindingIDs: []string{"revfind_1"},
		})
		require.Equal(t, false, payload["advances_step"])
		require.Equal(t, "revfind_1", payload["finding_id"])
	})

	t.Run("revision-1/discovery_exposes_review_fields_only_for_review_sources", func(t *testing.T) {
		deadline := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
		ci := &models.WorkflowWaitSource{
			SourceRef: "waitsrc_ci", Kind: "ci", Label: "CI", CandidateRef: "hidden",
			SourceGeneration: "head", Cursor: "c", ExpiresAt: deadline,
		}
		review := &models.WorkflowWaitSource{
			SourceRef: "waitsrc_review", Kind: "reviewer_reply", Label: "Review request revreq_1",
			CandidateRef: "revcand_1", SourceGeneration: "revreq_1:1:1:requested", Cursor: "1:1:requested",
			ExpiresAt: deadline,
		}
		payload := workflowWaitDiscoveryPayloadWithReviews([]*models.WorkflowWaitSource{ci, review}, nil,
			map[string]map[string]any{
				"waitsrc_review": {
					"candidate_ref": "revcand_1", "request_id": "revreq_1",
					"open_finding_ids": []string{"revfind_1"}, "evidence_version": int64(1),
				},
			})
		sources, ok := payload["sources"].([]map[string]any)
		require.True(t, ok)
		require.Len(t, sources, 2)
		require.NotContains(t, sources[0], "candidate_ref")
		require.Equal(t, "revcand_1", sources[1]["candidate_ref"])
		require.Equal(t, "revreq_1", sources[1]["request_id"])
		require.Equal(t, []string{"revfind_1"}, sources[1]["open_finding_ids"])
	})
}
