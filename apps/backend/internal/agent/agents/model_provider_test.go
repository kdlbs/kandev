package agents

import "testing"

// @covers AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2
func TestModelProvider(t *testing.T) {
	tests := []struct {
		name  string
		agent Agent
		model string
		want  string
	}{
		{name: "OMP", agent: NewOmpACP(), model: "Anthropic/claude-sonnet", want: "anthropic"},
		{name: "OpenCode", agent: NewOpenCodeACP(), model: "OpenCode-Go/model", want: "opencode-go"},
		{name: "without provider", agent: NewOpenCodeACP(), model: "default-model", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qualified, ok := tt.agent.(ProviderQualifiedModelAgent)
			if !ok {
				t.Fatal("agent does not declare provider-qualified model support")
			}
			if got := qualified.ModelProvider(tt.model); got != tt.want {
				t.Fatalf("ModelProvider(%q) = %q, want %q", tt.model, got, tt.want)
			}
		})
	}
}
