package api

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type promptRecord struct {
	text        string
	attachments []v1.MessageAttachment
	generation  uint64
}

type recordingAdapter struct {
	adapter.AgentAdapter
	promptCalls []promptRecord
	steerCalls  []promptRecord
}

func (r *recordingAdapter) Prompt(
	_ context.Context,
	message string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
) error {
	r.promptCalls = append(r.promptCalls, promptRecord{message, attachments, promptGeneration})
	return nil
}

type steerableAdapter struct {
	*recordingAdapter
}

func (s *steerableAdapter) SupportsSteering() bool { return true }

func (s *steerableAdapter) PromptSteer(
	_ context.Context,
	message string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
) error {
	s.steerCalls = append(s.steerCalls, promptRecord{message, attachments, promptGeneration})
	return nil
}

// Legacy steer requests are delivered through the ordinary serialized prompt
// path and never reach an adapter's legacy PromptSteer method.
func TestLegacySteerRequestUsesOrdinaryPromptRouting(t *testing.T) {
	s := &Server{}
	attachments := []v1.MessageAttachment{{Type: "image", Name: "shot.png"}}
	for _, tc := range []struct {
		name      string
		steerable bool
		reqSteer  bool
	}{
		{name: "legacy steer request on capable adapter uses ordinary prompt", steerable: true, reqSteer: true},
		{name: "legacy steer request on ordinary adapter uses ordinary prompt", reqSteer: true},
		{name: "ordinary prompt on capable adapter never steers", steerable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingAdapter{}
			var adpt adapter.AgentAdapter = rec
			if tc.steerable {
				adpt = &steerableAdapter{recordingAdapter: rec}
			}
			req := PromptRequest{
				Text:             "read the spec first",
				Attachments:      attachments,
				PromptGeneration: 9,
				Steer:            tc.reqSteer,
			}
			if err := s.promptWithCanvasGuidance(context.Background(), adpt, req, nil); err != nil {
				t.Fatalf("promptWithCanvasGuidance: %v", err)
			}
			if len(rec.promptCalls) != 1 || len(rec.steerCalls) != 0 {
				t.Fatalf("prompt=%d steer=%d, want ordinary prompt only", len(rec.promptCalls), len(rec.steerCalls))
			}
		})
	}
}
