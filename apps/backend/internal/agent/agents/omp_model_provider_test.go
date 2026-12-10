package agents

import "testing"

func TestOmpModelProvider(t *testing.T) {
	agent := NewOmpACP()
	cases := []struct {
		model string
		want  string
	}{
		{model: "anthropic/claude-sonnet", want: "anthropic"},
		{model: "OpenAI-Codex/gpt", want: "openai-codex"},
		{model: "  LiteLLM/model  ", want: "litellm"},
		{model: "gpt-5", want: ""},
		{model: "/x", want: ""},
		{model: "", want: ""},
	}
	for _, tc := range cases {
		if got := agent.ModelProvider(tc.model); got != tc.want {
			t.Errorf("ModelProvider(%q) = %q, want %q", tc.model, got, tc.want)
		}
	}
}
