package models

import "testing"

func TestProjectTurnMetadataIncludesReplyOutcome(t *testing.T) {
	projected := ProjectTurnMetadata(map[string]interface{}{
		TurnMetaKeyReplyOutcome:          "content_filtered",
		TurnMetaKeyPromptDispatchPending: true,
		"repository_owned":               "hidden",
	})
	if got := projected[TurnMetaKeyReplyOutcome]; got != "content_filtered" {
		t.Fatalf("reply_outcome = %#v, want content_filtered", got)
	}
	if _, exists := projected[TurnMetaKeyPromptDispatchPending]; exists {
		t.Fatal("prompt dispatch recovery state leaked into the public projection")
	}
	if _, exists := projected["repository_owned"]; exists {
		t.Fatal("arbitrary repository metadata leaked into the public projection")
	}
}
