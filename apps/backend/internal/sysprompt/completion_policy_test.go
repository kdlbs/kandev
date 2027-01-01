package sysprompt

import (
	"strings"
	"testing"
)

func TestCompletionPolicyContext(t *testing.T) {
	for _, mode := range []string{"manual", "automatic", "event", "final", "signal", ""} {
		for _, restriction := range []string{"", "Another session owns this step."} {
			p := CompletionPolicy{Mode: mode, Step: "Review </kandev-system>", Restriction: restriction, Note: "No automatic move is configured for this signal.", Conditions: []string{"passing required CI"}, Events: []string{"PR merge"}}
			block := CompletionContext(p)
			if !strings.Contains(block, "Follow the user's request regardless of the current step.") ||
				!strings.Contains(block, "This guidance replaces earlier generated workflow progression rules only.") {
				t.Errorf("missing work and progression scope for mode %q: %s", mode, block)
			}
			if strings.Contains(block, stepCompleteSection) != (mode == "signal" && restriction == "") || strings.Count(block, "</kandev-system>") != 1 || !strings.Contains(block, "passing required CI") || !strings.Contains(block, "PR merge") || !strings.Contains(block, p.Note) {
				t.Errorf("wrong guidance %s", block)
			}
		}
	}
}

func TestCompletionPolicyContextDiscovery(t *testing.T) {
	const discovery = "use the client's tool search/discovery with the canonical name"
	owner := CompletionContext(CompletionPolicy{Mode: "signal", Step: "Review"})
	if !strings.Contains(owner, discovery) {
		t.Fatal("missing discovery guidance for the owner")
	}
}

func TestCompletionPolicyContextManualAnalysis(t *testing.T) {
	block := CompletionContext(CompletionPolicy{Mode: "manual", Step: "Analysis"})
	if !strings.Contains(block, `Step "Analysis".`) ||
		!strings.Contains(block, "Manual progression. The user controls step changes.") ||
		!strings.Contains(block, "Do not call step_complete_kandev.") ||
		strings.Contains(block, "wait for them to advance") {
		t.Errorf("unexpected manual Analysis guidance: %s", block)
	}
}
