package acp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	antigravityCLIVersion      = "1.6.3"
	antigravityCLIQuotaMessage = "Your usage limit has been reached. Contact your administrator to enable overages."
	// antigravityCLIQuotaRecord keeps the printable fields of an agy 1.6.3
	// error step, with stand-in protobuf length bytes.
	antigravityCLIQuotaRecord = "\x0a\x24session\x12\x51" + antigravityCLIQuotaMessage +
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

func TestAntigravityCLIEndTurnOutcome(t *testing.T) {
	t.Run("terminal quota error step fails an end_turn prompt", func(t *testing.T) {
		root := newAntigravityCLIJournalRoot(t)
		path := createAntigravityJournal(t, root, antigravityOutcomeSessionID, antigravityStepsSchema)
		insertAntigravityStep(t, path, 0, antigravityCLIUserStepType, []byte("earlier turn"))
		fake := &antigravityOutcomeAgent{
			sessionID: antigravityOutcomeSessionID,
			onPrompt: func() {
				if err := tryInsertAntigravityStep(path, 1, antigravityCLIUserStepType, []byte("prompt")); err != nil {
					t.Errorf("insert user step: %v", err)
				}
				if err := tryInsertAntigravityStep(path, 2, acpcompat.AntigravityErrorStepType, []byte(antigravityCLIQuotaRecord)); err != nil {
					t.Errorf("insert error step: %v", err)
				}
			},
		}
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		event := antigravityErrorEvent(t, a)
		if event.ProviderError.Source != streams.ProviderErrorSourceAntigravityNative {
			t.Fatalf("provider source = %q, want native journal evidence", event.ProviderError.Source)
		}
		// The provider message normalizer drops the closing period.
		want := "Antigravity quota reached: " + strings.TrimSuffix(antigravityCLIQuotaMessage, ".")
		if event.Error != want {
			t.Fatalf("error = %q, want %q", event.Error, want)
		}
		assertNoAntigravityComplete(t, a)
		if a.GetSessionID() != antigravityOutcomeSessionID {
			t.Fatalf("session changed to %q", a.GetSessionID())
		}
	})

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
		if event := waitForEventType(t, a, streams.EventTypeComplete); event.PromptGeneration != 1 {
			t.Fatalf("complete generation = %d, want 1", event.PromptGeneration)
		}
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
		if event := waitForEventType(t, a, streams.EventTypeComplete); event.PromptGeneration != 1 {
			t.Fatalf("complete generation = %d, want 1", event.PromptGeneration)
		}
	})

	t.Run("missing store keeps the wire success", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), acpcompat.AntigravityCLIConfigRelDir)
		fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if event := waitForEventType(t, a, streams.EventTypeComplete); event.PromptGeneration != 1 {
			t.Fatalf("complete generation = %d, want 1", event.PromptGeneration)
		}
	})

	t.Run("unverifiable journal keeps the wire success", func(t *testing.T) {
		root := newAntigravityCLIJournalRoot(t)
		createAntigravityJournal(t, root, antigravityOutcomeSessionID, `CREATE TABLE unrelated (idx INTEGER PRIMARY KEY)`)
		fake := &antigravityOutcomeAgent{sessionID: antigravityOutcomeSessionID}
		a := newAntigravityCLIOutcomeFixture(t, fake, root)
		if err := a.Prompt(context.Background(), "do work", nil, 1); err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		event := waitForEventType(t, a, streams.EventTypeComplete)
		if event.PromptGeneration != 1 {
			t.Fatalf("complete generation = %d, want 1", event.PromptGeneration)
		}
		for _, later := range drainEvents(a) {
			if later.Type == streams.EventTypeError && strings.Contains(later.Error, "could not be verified") {
				t.Fatalf("CLI success was withheld: %q", later.Error)
			}
		}
	})
}
