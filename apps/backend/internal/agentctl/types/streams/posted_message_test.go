package streams

import "testing"

func TestNewPostedMessageEventKeepsIdentityAndContent(t *testing.T) {
	content := "  ## Heading\n\n- item  \n"
	event := NewPostedMessageEvent("post-1", content, PostedOrderingUnconfirmed)

	if event.Type != EventTypeMessageChunk || event.Text != content {
		t.Fatalf("event = %+v, want verbatim message chunk", event)
	}
	if event.CanonicalMessageBaseID != "post-1" || event.CanonicalMessageID != "post-1" || event.ProtocolMessageID != "post-1" {
		t.Fatalf("event IDs = %+v, want the post ID in every message identity field", event)
	}
	tags := PostedMessageMetadata(event.Data)
	if tags[AgentEventDataPostedVia] != PostedViaPostMessageTool || tags[AgentEventDataPostedOrdering] != PostedOrderingUnconfirmed {
		t.Fatalf("tags = %+v, want route and ordering", tags)
	}
}

func TestPostedMessageMetadataIgnoresOtherData(t *testing.T) {
	for _, raw := range []any{nil, "x", map[string]any{}, map[string]any{AgentEventDataPostedVia: "other"}} {
		if tags := PostedMessageMetadata(raw); tags != nil {
			t.Fatalf("PostedMessageMetadata(%v) = %v, want nil", raw, tags)
		}
	}
}
