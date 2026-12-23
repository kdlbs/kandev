package acp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	antigravityCLIVersion      = "1.6.3"
	antigravityCLIQuotaMessage = "Your usage limit has been reached. Contact your administrator to enable overages."
	// antigravityCLIQuotaRecord keeps the printable fields of an agy 1.6.3
	// error step, with stand-in protobuf length bytes.
	antigravityCLIQuotaRecord = "\x0a\x07session\x12\x51" + antigravityCLIQuotaMessage +
		"\x1a\x70RESOURCE_EXHAUSTED (code 429): " + antigravityCLIQuotaMessage +
		"R\x86\x01{\"@type\":\"type.googleapis.com/google.rpc.ErrorInfo\",\"reason\":\"QUOTA_EXHAUSTED\"," +
		"\"metadata\":{\"quotaResetDelay\":\"0s\"}}(\x00"
	antigravityCLIUserStepType  = 14
	antigravityCLIModelStepType = 15
)

func newAntigravityCLIJournalRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), acpcompat.AntigravityCLIConfigRelDir)
	if err := os.MkdirAll(filepath.Join(root, acpcompat.AntigravityConversationsDir), 0o700); err != nil {
		t.Fatalf("create CLI journal root: %v", err)
	}
	return root
}

func newAntigravityCLIOutcomeFixture(t *testing.T, fake *antigravityOutcomeAgent, root string) *Adapter {
	t.Helper()
	fake.version = antigravityCLIVersion
	a := newAntigravityOutcomeFixture(t, fake, root)
	a.cfg.AuthPolicy = acpcompat.AntigravityAuthPolicyForRuntime(acpcompat.AntigravityRuntimeCLI, antigravityCLIVersion, false)
	return a
}

func sendCLIWarning(t *testing.T, fake *antigravityOutcomeAgent) {
	t.Helper()
	for _, text := range []string{"⚠ Your usage limit ", strings.TrimPrefix(antigravityCLIQuotaMessage, "Your usage limit ")} {
		if err := fake.conn.SessionUpdate(context.Background(), acp.SessionNotification{
			SessionId: acp.SessionId(fake.sessionID), Update: quotaNoticeChunk(text),
		}); err != nil {
			t.Errorf("send warning: %v", err)
		}
	}
}

func assertCLICompletion(t *testing.T, a *Adapter, wantText string) {
	t.Helper()
	var text string
	completions := 0
	for _, event := range drainEvents(a) {
		switch event.Type {
		case streams.EventTypeError:
			t.Fatalf("unexpected failure: %s", event.Error)
		case streams.EventTypeComplete:
			completions++
			if event.PromptGeneration != 1 {
				t.Fatalf("complete generation = %d, want 1", event.PromptGeneration)
			}
		case streams.EventTypeMessageChunk:
			if event.ProviderDiagnosticCandidate {
				t.Fatal("unconfirmed warning marked as diagnostic")
			}
			text += event.Text
		}
	}
	if completions != 1 || text != wantText {
		t.Fatalf("completions = %d, text = %q", completions, text)
	}
}

func TestAntigravityCLIQuotaWarning(t *testing.T) {
	root := newAntigravityCLIJournalRoot(t)
	path := createAntigravityJournal(t, root, antigravityOutcomeSessionID, antigravityStepsSchema)
	insertAntigravityStep(t, path, 0, antigravityCLIUserStepType, []byte("earlier turn"))
	fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
	fake.onPrompt = func() {
		sendCLIWarning(t, fake)
		if err := tryInsertAntigravityStep(path, 1, antigravityCLIUserStepType, []byte("prompt")); err != nil {
			t.Errorf("insert user step: %v", err)
		}
		if err := tryInsertAntigravityStep(path, 2, acpcompat.AntigravityErrorStepType, []byte(antigravityCLIQuotaRecord)); err != nil {
			t.Errorf("insert error step: %v", err)
		}
	}
	a := newAntigravityCLIOutcomeFixture(t, fake, root)
	if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	events := drainEvents(a)
	if got := tokenizeEvents(events); !slices.Equal(got, []string{"message_chunk:diagnostic", "error"}) {
		t.Fatalf("unexpected events: %v", got)
	}
	event := lastErrorEvent(t, events)
	if event.ProviderError == nil || !event.ProviderError.Valid() ||
		event.ProviderError.Source != streams.ProviderErrorSourceAntigravityNative ||
		event.PromptFailureDisposition != streams.PromptFailureDispositionRetainRuntime || event.PromptGeneration != 1 {
		t.Fatalf("unexpected terminal event: %+v", event)
	}
	// The provider message normalizer drops the closing period.
	want := "Antigravity quota reached: " + strings.TrimSuffix(antigravityCLIQuotaMessage, ".")
	if event.Error != want {
		t.Fatalf("error = %q, want %q", event.Error, want)
	}
	for _, chunk := range events {
		if chunk.Type == streams.EventTypeComplete {
			t.Fatal("completion emitted for failed CLI turn")
		}
		if chunk.Type == streams.EventTypeMessageChunk && chunk.Text != event.ProviderError.Message {
			t.Fatalf("diagnostic %q does not match terminal message", chunk.Text)
		}
	}
	if a.GetSessionID() != antigravityOutcomeSessionID {
		t.Fatalf("session changed to %q", a.GetSessionID())
	}
}

func TestAntigravityCLIWarningRequiresMatchingFailure(t *testing.T) {
	root := newAntigravityCLIJournalRoot(t)
	path := createAntigravityJournal(t, root, antigravityOutcomeSessionID, antigravityStepsSchema)
	fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
	fake.onPrompt = func() {
		sendCLIWarning(t, fake)
		if err := tryInsertAntigravityStep(path, 1, acpcompat.AntigravityErrorStepType, []byte(antigravityNewQuotaPayload)); err != nil {
			t.Errorf("insert different quota error: %v", err)
		}
	}
	a := newAntigravityCLIOutcomeFixture(t, fake, root)
	if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
		t.Fatal(err)
	}
	events := drainEvents(a)
	if got := tokenizeEvents(events); !slices.Equal(got, []string{"message_chunk", "error"}) {
		t.Fatalf("mismatched warning must count as output: %v", got)
	}
}

func TestAntigravityCLIEndTurnOutcome(t *testing.T) {
	t.Run("recovered error step is followed by more steps and completes", func(t *testing.T) {
		root := newAntigravityCLIJournalRoot(t)
		path := createAntigravityJournal(t, root, antigravityOutcomeSessionID, antigravityStepsSchema)
		fake := &antigravityOutcomeAgent{
			sessionID: antigravityOutcomeSessionID,
			onPrompt: func() {
				if err := tryInsertAntigravityStep(path, 1, acpcompat.AntigravityErrorStepType, []byte(antigravityCLIQuotaRecord)); err != nil {
					t.Errorf("insert error step: %v", err)
				}
				if err := tryInsertAntigravityStep(path, 2, antigravityCLIModelStepType, []byte("answer")); err != nil {
					t.Errorf("insert model step: %v", err)
				}
			},
		}
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		assertCLICompletion(t, a, "")
	})

	t.Run("stale error step from an earlier turn is ignored", func(t *testing.T) {
		root := newAntigravityCLIJournalRoot(t)
		path := createAntigravityJournal(t, root, antigravityOutcomeSessionID, antigravityStepsSchema)
		insertAntigravityStep(t, path, 1, acpcompat.AntigravityErrorStepType, []byte(antigravityCLIQuotaRecord))
		fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		assertCLICompletion(t, a, "")
	})

	t.Run("missing store keeps the wire success", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), acpcompat.AntigravityCLIConfigRelDir)
		fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
		fake.onPrompt = func() { sendCLIWarning(t, fake) }
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		assertCLICompletion(t, a, "⚠ "+antigravityCLIQuotaMessage)
	})

	t.Run("unverifiable journal keeps the wire success", func(t *testing.T) {
		root := newAntigravityCLIJournalRoot(t)
		createAntigravityJournal(t, root, antigravityOutcomeSessionID, `CREATE TABLE unrelated (idx INTEGER PRIMARY KEY)`)
		fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		assertCLICompletion(t, a, "")
	})
}
