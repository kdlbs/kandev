package backendapp

import (
	"context"
	"errors"
	"fmt"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestTaskSessionExcludedProvidersTreatsMissingSyntheticSessionAsEmpty(t *testing.T) {
	providers, err := taskSessionExcludedProviders(context.Background(), func(context.Context, string) (*taskmodels.TaskSession, error) {
		return nil, fmt.Errorf("%w: native:office-run-session:test", taskmodels.ErrTaskSessionNotFound)
	}, "native:office-run-session:test")
	if err != nil {
		t.Fatalf("missing synthetic session error = %v, want nil", err)
	}
	if len(providers) != 0 {
		t.Fatalf("missing synthetic session providers = %v, want empty", providers)
	}
}

func TestTaskSessionExcludedProvidersReadsDurableList(t *testing.T) {
	providers, err := taskSessionExcludedProviders(context.Background(), func(context.Context, string) (*taskmodels.TaskSession, error) {
		return &taskmodels.TaskSession{Metadata: map[string]any{
			taskmodels.SessionMetaKeyDynamicExcludedProviders: []any{"claude-acp", " codex-acp ", ""},
		}}, nil
	}, "session-1")
	if err != nil {
		t.Fatalf("read excluded providers: %v", err)
	}
	if len(providers) != 2 || providers[0] != "claude-acp" || providers[1] != "codex-acp" {
		t.Fatalf("excluded providers = %v, want [claude-acp codex-acp]", providers)
	}
}

func TestTaskSessionExcludedProvidersPropagatesLookupFailure(t *testing.T) {
	lookupErr := errors.New("database unavailable")
	_, err := taskSessionExcludedProviders(context.Background(), func(context.Context, string) (*taskmodels.TaskSession, error) {
		return nil, lookupErr
	}, "session-1")
	if !errors.Is(err, lookupErr) {
		t.Fatalf("lookup error = %v, want %v", err, lookupErr)
	}
}
