package acpcompat

import (
	"math"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestNonNegativeInt64RejectsInvalidFloatTokenCounts(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  int64
		ok    bool
	}{
		{name: "zero", value: float64(0), want: 0, ok: true},
		{name: "whole number", value: float64(42), want: 42, ok: true},
		{name: "largest representable below int64 limit", value: math.Nextafter(math.Exp2(63), 0), want: 9_223_372_036_854_774_784, ok: true},
		{name: "negative", value: float64(-1)},
		{name: "fractional", value: 1.5},
		{name: "nan", value: math.NaN()},
		{name: "positive infinity", value: math.Inf(1)},
		{name: "int64 overflow", value: math.Exp2(63)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := nonNegativeInt64(map[string]any{"tokens": tt.value}, "tokens")
			if ok != tt.ok || got != tt.want {
				t.Fatalf("nonNegativeInt64() = (%d, %t), want (%d, %t)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// @covers AC-AGENTS-GROK-002.2
func TestGrokModelSwitch(t *testing.T) {
	models := []Model{{ID: "grok-4.7", Meta: map[string]any{
		grokSupportsReasoning: true,
		grokReasoningEfforts:  []any{"low", "high"},
	}}}
	for _, tc := range []struct {
		name       string
		advertised bool
		want       []string
	}{
		{"advertised model drops dependents", true, []string{"model"}},
		{"metadata session rebuilds effort", false, []string{"model", GrokReasoningEffortOptionID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := []streams.ConfigOption{
				{ID: "model", Category: "model", CurrentValue: "grok-4.7", Advertised: tc.advertised},
				{ID: GrokReasoningEffortOptionID, CurrentValue: "high", Advertised: tc.advertised},
				{ID: GrokFastOptionID, CurrentValue: "on", Advertised: tc.advertised},
			}
			options, _ := ConfigAfterModelChange(GrokAgentID, config, models, "grok-4.7")
			ids := make([]string, 0, len(options))
			for _, option := range options {
				ids = append(ids, option.ID)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("options = %v, want %v", ids, tc.want)
			}
		})
	}
}
