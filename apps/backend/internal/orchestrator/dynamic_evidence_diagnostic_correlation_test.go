package orchestrator

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
)

func TestDynamicAttemptAntigravityNativeQuota(t *testing.T) {
	const notice = "Antigravity quota reached: Your usage limit has been reached. Contact your administrator to enable overages"
	for _, tc := range []struct{ output, effect bool }{{}, {output: true}, {effect: true}} {
		var service Service
		service.beginPromptAttempt("session-1", "execution-1", 1, true)
		data := service.withPromptAttemptEvidence(watcher.AgentEventData{
			SessionID: "session-1", AgentExecutionID: "execution-1", AgentID: "antigravity-acp", PromptGeneration: 1,
			EvidenceKnown: true, ProviderDiagnosticCandidate: true, ProviderDiagnosticText: notice,
			OutputObserved: tc.output, EffectObserved: tc.effect, ErrorMessage: notice,
			ProviderError: &streams.ProviderError{
				Source: streams.ProviderErrorSourceAntigravityNative, ProviderID: "antigravity-acp",
				Message: notice, OccurredAt: time.Now().UTC(),
			},
		})
		classified := classifyKanbanFailure(data)
		if classified.Code != routingerr.CodeQuotaLimited || !classified.FallbackAllowed ||
			dynamicPreResultSafe(data) != (!tc.output && !tc.effect) {
			t.Fatalf("unexpected fallback for %+v: %+v, %+v", tc, data, classified)
		}
	}
}

func TestDynamicAttemptEvidenceMatchesRelativeQuotaNotice(t *testing.T) {
	const notice = "Error: You have reached your current quota for this period. Your limit will reset in 1 hour, 30 minutes."
	for _, effectObserved := range []bool{false, true} {
		var service Service
		service.beginPromptAttempt("session-1", "execution-1", 1, true)
		observedAt := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
		data := watcher.AgentEventData{
			SessionID: "session-1", AgentExecutionID: "execution-1", AgentID: "codex-acp", PromptGeneration: 1,
			EvidenceKnown: true, ProviderDiagnosticCandidate: true, ProviderDiagnosticText: notice,
			OutputObserved: effectObserved, EffectObserved: effectObserved,
			ProviderError: &streams.ProviderError{
				Source: streams.ProviderErrorSourceAgentMessage, ProviderID: "codex-acp",
				Message: streams.SanitizeProviderMessage(notice), OccurredAt: observedAt,
			},
		}
		got := service.withPromptAttemptEvidence(data)
		if got.EffectObserved != effectObserved || dynamicPreResultSafe(got) == effectObserved {
			t.Fatalf("evidence after tool activity %t = %+v", effectObserved, got)
		}
		classified := classifyKanbanFailure(got)
		if classified.Code != routingerr.CodeQuotaLimited || !classified.ResetHintInferred ||
			classified.ResetHint == nil || !classified.ResetHint.Equal(observedAt.Add(90*time.Minute)) {
			t.Fatalf("classification = %+v, want a quota error with an inferred reset", classified)
		}
	}
}

func TestDynamicAttemptEvidenceMatchesCodexUsageLimitDiagnostic(t *testing.T) {
	var service Service
	const notice = "You've hit your usage limit. try again at Sep 27th, 2026 3:09 AM"
	service.beginPromptAttempt("session-1", "execution-1", 1, false)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:                   "session-1",
		AgentExecutionID:            "execution-1",
		AgentID:                     "codex-acp",
		PromptGeneration:            1,
		EvidenceKnown:               true,
		ProviderDiagnosticCandidate: true,
		ProviderDiagnosticText:      notice,
		ErrorMessage:                "Internal error",
		ProviderError: &streams.ProviderError{
			Source:     streams.ProviderErrorSourceCodexACP,
			ProviderID: "codex-acp",
			Message:    notice,
			OccurredAt: time.Now().UTC(),
		},
	})
	if got.OutputObserved {
		t.Fatal("matching Codex usage-limit notice was treated as generated output before its generic prompt error")
	}
}

// TestDynamicAttemptEvidenceRequiresDiagnosticTextContainment pins
// AC-PLATFORM-PROVIDER-ERROR-RECOVERY-001.23: a recorded diagnostic that
// classifies to the terminal failure's code but whose normalized text is not
// contained in the terminal message must keep the output fence. This is the
// "prose-matched" scenario from the peer-triaged defect: an assistant
// sentence narrating a 529 classifies identically to the terminal failure but
// is not itself the transport diagnostic.
func TestDynamicAttemptEvidenceRequiresDiagnosticTextContainment(t *testing.T) {
	var service Service
	const prose = "I ran the build and the upstream returned 529 because the provider is overloaded; retrying now."
	const terminal = "API Error: Repeated 529 Overloaded errors. The API is at capacity."

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", prose)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     terminal,
	})
	if !got.OutputObserved {
		t.Fatal("prose narrating the same code without containment was treated as a transport diagnostic")
	}
	if service.promptAttemptPreResultSafe(got) {
		t.Fatal("prose without containment was incorrectly treated as pre-result safe")
	}
}

// TestDynamicAttemptEvidenceContainmentIsCaseSensitive pins AC.23's
// case-sensitive comparison rule. Both catalogue rules feeding this path are
// case-insensitive, so containment is the only remaining discriminator: a
// title-cased diagnostic chunk classifies identically to the terminal
// failure's lower-cased text but must not satisfy containment.
func TestDynamicAttemptEvidenceContainmentIsCaseSensitive(t *testing.T) {
	var service Service
	const chunk = "API Error: 500 Internal Server Error."
	const terminal = "Internal error: API Error: 500 Internal server error. This is a server-side issue, usually temporary - try again in a moment."

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", chunk)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     terminal,
	})
	if !got.OutputObserved {
		t.Fatal("case-mismatched diagnostic was incorrectly treated as contained in the terminal message")
	}
	if service.promptAttemptPreResultSafe(got) {
		t.Fatal("case-mismatched diagnostic was incorrectly treated as pre-result safe")
	}
}

// TestDynamicAttemptEvidenceContainmentSurvivesSanitizedTrailingPunctuation
// pins the flagship "matched" scenario from the system design's input
// inventory. The diagnostic chunk arrives raw from the ACP stream and keeps
// its trailing period, but by the time the terminal provider failure reaches
// this fence its message has already been through sanitizeProviderMessage,
// which trims trailing punctuation. Containment must still hold for text
// that is otherwise identical, or the exact scenario the design is built
// around would never authorize automatic recovery.
func TestDynamicAttemptEvidenceContainmentSurvivesSanitizedTrailingPunctuation(t *testing.T) {
	var service Service
	const rawDiagnostic = "API Error: Repeated 529 Overloaded errors. The API is at capacity."
	const sanitizedTerminal = "API Error: Repeated 529 Overloaded errors. The API is at capacity"

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", rawDiagnostic)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     sanitizedTerminal,
	})
	if got.OutputObserved {
		t.Fatal("diagnostic differing from the terminal message only by sanitized trailing punctuation was treated as generated output")
	}
	if !service.promptAttemptPreResultSafe(got) {
		t.Fatal("diagnostic differing from the terminal message only by sanitized trailing punctuation was not pre-result safe")
	}
}

// TestDynamicAttemptEvidenceSecondDiagnosticDoesNotOverwriteFirst pins the
// no-overwrite rule stated independently in AC.20, AC.21 and AC.23: a second
// marked diagnostic in the same generation must not replace the first
// recorded code and text. Without this, a gateway that emits an imperfect
// diagnostic and then retries with a better-shaped one could retry its own
// way into a containment match against a terminal failure the first
// diagnostic never actually preceded.
func TestDynamicAttemptEvidenceSecondDiagnosticDoesNotOverwriteFirst(t *testing.T) {
	var service Service
	const firstDiagnostic = "API Error: Repeated 529 Overloaded errors. The API is at capacity."
	const secondDiagnostic = "API Error: 500 Internal server error."
	const terminalMatchingSecond = "Internal error: API Error: 500 Internal server error. This is a server-side issue, usually temporary - try again in a moment."

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", firstDiagnostic)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", secondDiagnostic)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     terminalMatchingSecond,
	})
	if !got.OutputObserved {
		t.Fatal("a second diagnostic overwrote the first recorded diagnostic, letting a terminal failure the first diagnostic never preceded authorize recovery")
	}
	if service.promptAttemptPreResultSafe(got) {
		t.Fatal("a second diagnostic incorrectly overwrote the first, wrongly authorizing pre-result recovery")
	}
}

// TestDynamicAttemptEvidenceToolActivityAfterDiagnosticFailsEffectFenceWithoutClearing
// pins AC.21's asymmetric clearing rule: tool activity in the same generation
// as a recorded, containment-matching diagnostic does not clear that
// diagnostic (only ordinary output does), but the attempt is still not
// pre-result safe because the effect fence fails it independently.
func TestDynamicAttemptEvidenceToolActivityAfterDiagnosticFailsEffectFenceWithoutClearing(t *testing.T) {
	var service Service
	const diagnostic = "API Error: Repeated 529 Overloaded errors. The API is at capacity."

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", diagnostic)
	service.observePromptAttempt("session-1", "execution-1", 1, false, true)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     diagnostic,
	})
	if got.OutputObserved {
		t.Fatal("tool activity incorrectly cleared a recorded diagnostic that still contains-matches the terminal failure")
	}
	if !got.EffectObserved {
		t.Fatal("tool activity was not recorded as effect evidence")
	}
	if service.promptAttemptPreResultSafe(got) {
		t.Fatal("an attempt with tool activity after a matching diagnostic was incorrectly pre-result safe")
	}
}

// TestDynamicAttemptEvidenceContainmentSatisfiedByGatewaySubstring pins the
// gateway-500 sample from the system design's input inventory: the chunk text
// is a strict substring of the sanitized terminal message, and containment
// must hold for that case exactly as it holds for the text-identical
// overloaded pair (already covered by
// TestDynamicAttemptEvidenceTreatsMatchingACPProviderDiagnosticAsPreResult).
func TestDynamicAttemptEvidenceContainmentSatisfiedByGatewaySubstring(t *testing.T) {
	var service Service
	const chunk = "API Error: 500 Internal server error."
	const terminal = "Internal error: API Error: 500 Internal server error. This is a server-side issue, usually temporary - try again in a moment."

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", chunk)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     terminal,
	})
	if got.OutputObserved {
		t.Fatal("gateway diagnostic contained in the terminal message was treated as generated output")
	}
	if !service.promptAttemptPreResultSafe(got) {
		t.Fatal("gateway diagnostic contained in the terminal message was not pre-result safe")
	}
}

// TestDynamicAttemptEvidenceContainmentRequiresMatchingCode pins the other
// half of AC.23's rule alongside the containment tests above: text
// containment alone is not sufficient, the diagnostic and the terminal
// failure must also classify to the same code. routingerr's rule order tries
// overloadedRe before gatewayServerFailureRe, so a diagnostic classifying
// provider_unavailable can be a literal substring of a terminal message that
// additionally mentions "529 ... overloaded" and therefore classifies
// provider_overloaded instead. Containment holds; the codes diverge; the fence
// must stay closed.
func TestDynamicAttemptEvidenceContainmentRequiresMatchingCode(t *testing.T) {
	var service Service
	const diagnostic = "API Error: 500 Internal Server Error"
	const terminal = "API Error: 500 Internal Server Error was retried automatically, but the provider also reported 529 overloaded upstream; giving up."

	service.beginPromptAttempt("session-1", "execution-1", 1, false)
	service.observeProviderDiagnostic("session-1", "execution-1", 1, "", diagnostic)

	got := service.withPromptAttemptEvidence(watcher.AgentEventData{
		SessionID:        "session-1",
		AgentExecutionID: "execution-1",
		PromptGeneration: 1,
		ErrorMessage:     terminal,
	})
	if !got.OutputObserved {
		t.Fatal("a terminal failure classifying to a different code than the recorded diagnostic was treated as matching on containment alone")
	}
	if service.promptAttemptPreResultSafe(got) {
		t.Fatal("a code-divergent diagnostic/terminal pair was incorrectly treated as pre-result safe")
	}
}
