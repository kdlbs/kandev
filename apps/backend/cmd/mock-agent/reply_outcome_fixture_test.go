package main

import "testing"

func TestPlainScenarioPromptNormalizesOrdinaryFixtureText(t *testing.T) {
	tests := []struct {
		prompt string
		want   string
		ok     bool
	}{
		{prompt: "e2e:empty-turn", want: "/e2e:empty-turn", ok: true},
		{prompt: "  e2e:content-filter  ", want: "/e2e:content-filter", ok: true},
		{prompt: "e2e:async-followup keep args", want: "/e2e:async-followup keep args", ok: true},
		{prompt: "ordinary prompt", ok: false},
		{prompt: "e2e:not-a-scenario", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.prompt, func(t *testing.T) {
			got, ok := plainScenarioPrompt(tt.prompt)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("plainScenarioPrompt(%q) = (%q, %v), want (%q, %v)", tt.prompt, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestContentFilterFixturePrompt(t *testing.T) {
	if !isContentFilterFixturePrompt("e2e:content-filter") {
		t.Fatal("plain content-filter fixture was not recognized")
	}
	if !isContentFilterFixturePrompt("/e2e:content-filter") {
		t.Fatal("slash content-filter fixture was not recognized")
	}
	wrapped := "<kandev-system>\nTask context\n</kandev-system>\ne2e:content-filter"
	if !isContentFilterFixturePrompt(stripKandevSystem(wrapped)) {
		t.Fatal("wrapped content-filter fixture was not recognized after system-context stripping")
	}
	if isContentFilterFixturePrompt("e2e:empty-turn") {
		t.Fatal("empty-turn fixture was mistaken for a content filter")
	}
	if isContentFilterFixturePrompt("ordinary prompt") {
		t.Fatal("ordinary prompt was mistaken for a content filter")
	}
}
