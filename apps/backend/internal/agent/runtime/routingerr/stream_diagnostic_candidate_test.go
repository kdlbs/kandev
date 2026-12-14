package routingerr

import (
	"regexp"
	"slices"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/replayfixtures"
)

func TestStreamDiagnosticCandidateMatchesFullClassification(t *testing.T) {
	resetInjection()
	for _, provider := range []string{"opencode-acp", "codex-acp", "claude-acp", "cursor-acp", "unknown"} {
		for _, text := range []string{
			"", "The changes are ready.", "빌드가 끝났습니다.", "한글…", "한국어와 Go 테스트 2건.",
			"请求过多，请稍后重试", "中文 429", "한글과 K 및 ſ", "일반🙂문자열",
			"429", "429\n한국어 안내", "AI_APICallError: Weekly usage limit reached",
			"Internal error: Dev Plan credit limit reached",
			"Internal error: Dev Plan credit limit reached\n한국어 안내",
			"한글\nAI_APICallError: Weekly usage limit reached",
			"Error: You have reached your current quota for this period. Your limit will reset in 1 hour.",
			"Example: Internal error: Dev Plan credit limit reached", "한글 /폴더/테스트",
		} {
			full := Classify(Input{Phase: PhasePromptSend, ProviderID: provider, Stderr: text})
			// Relative quota notices are handled only by the turn-level observer.
			want := full.Confidence == ConfHigh && full.FallbackAllowed &&
				full.ClassifierRule != RuleRelativeQuotaNotice
			if got := IsStreamDiagnosticCandidate(provider, text); got != want {
				t.Errorf("provider=%s chunk=%q got=%v want=%v (%s)", provider, text, got, want, full.ClassifierRule)
			}
		}
	}
}

func TestStreamDiagnosticCandidateGateCoverage(t *testing.T) {
	resetInjection()
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"빌드가 끝났습니다.", false}, {"한글…", false}, {"한글과 API 결과 2건입니다.", false},
		{"请求过多，请稍后重试", true}, {"한글과 K", true}, {"한글과 ſ", true}, {"일반🙂문자열", true},
		{"Internal error: Dev Plan credit limit reached\n한국어 안내", true},
	} {
		if got := mayClassifyStreamText("opencode-acp", tc.text); got != tc.want {
			t.Errorf("text=%q may classify=%v want=%v", tc.text, got, tc.want)
		}
	}
}

func BenchmarkStreamDiagnosticCandidate(b *testing.B) {
	for _, tc := range []struct {
		name string
		text string
	}{
		{"English", "The build completed and the new layout is ready."},
		{"Korean", "빌드가 끝났고 새 화면을 확인했습니다."},
		{"Mixed", "Kandev에서 작업 2건을 확인했습니다."},
	} {
		b.Run(tc.name+"/Full", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e := Classify(Input{Phase: PhasePromptSend, ProviderID: "opencode-acp", Stderr: tc.text})
				_ = e.Confidence == ConfHigh && e.FallbackAllowed
			}
		})
		b.Run(tc.name+"/Gated", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = IsStreamDiagnosticCandidate("opencode-acp", tc.text)
			}
		})
	}
}

func TestStreamDiagnosticCandidateDerivesStatusLiterals(t *testing.T) {
	resetInjection()
	for _, tc := range []struct{ pattern, status string }{
		{claudeRateLimitSignature, "429"},
		{`(?im)^\s*(?:418\b|new-quota-marker)`, "418"},
	} {
		tokens := patternGateTokens(regexp.MustCompile(tc.pattern))
		if !slices.Contains(tokens, tc.status) {
			t.Errorf("status %s missing from %v", tc.status, tokens)
		}
	}
	if !mayClassifyStreamText("claude-acp", "429") {
		t.Fatal("bare textual 429 must reach the classifier")
	}
	if !IsStreamDiagnosticCandidate("claude-acp", "429") {
		t.Fatal("bare textual 429 must retain its candidate marker")
	}
}

func TestStreamDiagnosticCandidateMatchesReplayCatalogue(t *testing.T) {
	resetInjection()
	fixtures := replayfixtures.MustLoad()
	providers := map[string]struct{}{"unknown": {}}
	for provider := range providerRules {
		providers[provider] = struct{}{}
	}
	for _, fixture := range fixtures {
		providers[fixture.AgentID] = struct{}{}
	}
	for _, fixture := range fixtures {
		for _, frame := range fixture.Frames {
			for _, text := range []string{frame.Text, frame.Message} {
				if text == "" {
					continue
				}
				for provider := range providers {
					full := Classify(Input{Phase: PhasePromptSend, ProviderID: provider, Stderr: text})
					want := full.Confidence == ConfHigh && full.FallbackAllowed &&
						full.ClassifierRule != RuleRelativeQuotaNotice
					if got := IsStreamDiagnosticCandidate(provider, text); got != want {
						t.Errorf("%s provider=%s got=%v want=%v (%s)", fixture.FileName, provider, got, want, full.ClassifierRule)
					}
				}
			}
		}
	}
}

func TestStreamDiagnosticCandidateDerivesConservativeLiterals(t *testing.T) {
	for _, tc := range []struct {
		name, expression string
		want             []string
	}{
		{"optional prefix", `(?i)^(?:unused-prefix\s+)?requiredguard$`, []string{"requiredguard"}},
		{"positive repeat", `(?i)^(?:retrymarker[0-9]){2,4}$`, []string{"retrymarker"}},
		{"optional repeat", `(?i)^(?:retrymarker[0-9]){0,4}$`, nil},
		{"uncovered alternate", `(?i)^(?:quotamarker|[0-9]+)$`, nil},
		{"no usable literal", `^[A-Z0-9]{3,}$`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := patternGateTokens(regexp.MustCompile(tc.expression))
			if !slices.Equal(got, tc.want) {
				t.Errorf("gate tokens = %v, want %v", got, tc.want)
			}
		})
	}
}
