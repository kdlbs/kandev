package replyoutcome

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestResolve(t *testing.T) {
	tests := []struct {
		name        string
		disposition streams.ReplyDisposition
		hasPrompt   bool
		hadOutput   bool
		hasReceipt  bool
		want        string
	}{
		{name: "clean empty success", disposition: streams.ReplyDispositionCompleted, hasPrompt: true, want: Empty},
		{name: "explicit filter", disposition: streams.ReplyDispositionContentFiltered, hasPrompt: true, want: ContentFiltered},
		{name: "excluded terminal", disposition: streams.ReplyDispositionExcluded, hasPrompt: true, want: None},
		{name: "missing prompt", disposition: streams.ReplyDispositionCompleted, want: None},
		{name: "visible output", disposition: streams.ReplyDispositionCompleted, hasPrompt: true, hadOutput: true, want: None},
		{name: "validated receipt", disposition: streams.ReplyDispositionCompleted, hasPrompt: true, hasReceipt: true, want: None},
		{name: "missing evidence", disposition: "", hasPrompt: true, want: None},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Resolve(tt.disposition, tt.hasPrompt, tt.hadOutput, tt.hasReceipt); got != tt.want {
				t.Fatalf("Resolve() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadRejectsUnknownValues(t *testing.T) {
	if got := Read(map[string]interface{}{MetadataKey: Empty}); got != Empty {
		t.Fatalf("Read() = %q, want %q", got, Empty)
	}
	if got := Read(map[string]interface{}{MetadataKey: "unknown"}); got != "" {
		t.Fatalf("Read() = %q, want empty for an unrecognized value", got)
	}
	if got := Read(nil); got != "" {
		t.Fatalf("Read() = %q, want empty for nil metadata", got)
	}
}
