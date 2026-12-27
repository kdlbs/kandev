package handlers

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type suspendedStartOrchestrator struct{ *resumeRetryOrchestrator }

func (o suspendedStartOrchestrator) StartCreatedSessionWithDeliverySubmission(
	context.Context, string, string, string, string, orchestrator.DirectPromptStartOptions,
) (*executor.TaskExecution, error) {
	return nil, o.startErr
}

func TestForwardMessageAsPrompt_SuspendedQueueKeepsMessageMetadata(t *testing.T) {
	suspended := &orchestrator.FixedProfileSuspendedError{}
	tests := map[string]struct {
		startCreated bool
		orch         *resumeRetryOrchestrator
	}{
		"prompt":          {orch: &resumeRetryOrchestrator{promptErr: suspended}},
		"created session": {startCreated: true, orch: &resumeRetryOrchestrator{startErr: suspended}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			repo := &resumeRetryRepo{sessionStateSequencer: sessionStateSequencer{
				states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
			}}
			h := newTestMessageHandlersWithOrchestrator(t, repo, suspendedStartOrchestrator{tc.orch})
			attachments := []v1.MessageAttachment{{Type: "image", Data: "data", MimeType: "image/png"}}
			references := []v1.EntityReference{{
				Version: 1, Provider: "github", Kind: "issue", ID: "1", Title: "one", URL: "https://example.com/1",
			}}

			h.forwardMessageAsPrompt(context.Background(), "task-1", "session-1", "profile-1", "continue",
				"", true, attachments, references, tc.startCreated, "",
				canvasGuidanceProjection{deliverySubmissionID: "message-1"})

			require.Equal(t, 1, tc.orch.queuePromptCalls)
			assert.Empty(t, repo.createdMessages)
			meta := tc.orch.queueMetadata
			assert.Equal(t, "message-1", meta[messagequeue.MetadataDurableTranscriptMessageID])
			assert.Equal(t, true, meta["user_message_recorded"])
			assert.Equal(t, true, meta[orchestrator.MetaKeyTurnStartAlreadyProcessed])
			assert.Equal(t, true, meta["plan_mode"])
			assert.NotEmpty(t, meta["attachments"])
			assert.NotEmpty(t, meta[messagequeue.MetadataEntityReferences])
		})
	}
}
