package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-006.6
func TestDeliveryRetentionIntegrationHistoricalSweep(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo, terminal, advance := seedRetentionPromptSubmission(t, engine, "historical-sweep")
			seedHistoricalCanonicalOutputs(t, repo, terminal)
			advance(26 * time.Hour)
			options := normalizeAgentDeliveryRetentionOptions(models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 1})
			// Use a fixture deadline for the persisted sweep assertions. The public budget has separate coverage.
			runBatch := func(repo *Repository) (models.AgentDeliveryRetentionBatchResult, error) {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				return repo.runAgentDeliveryRetentionBatch(ctx, options)
			}
			rollback := errors.New("rollback protected discovery")
			repo.agentDeliveryRetentionFailpoint = func(point string) error {
				if point == "after_progress" {
					return rollback
				}
				return nil
			}
			result, err := runBatch(repo)
			if !errors.Is(err, rollback) || result.DiscoveryAdvanced {
				t.Fatalf("rolled back scan claimed progress: %+v %v", result, err)
			}
			repo.agentDeliveryRetentionFailpoint = nil
			result, err = runBatch(repo)
			if err != nil || !result.DiscoveryAdvanced || result.EventPayloadsPruned != 0 {
				t.Fatalf("protected first page must commit discovery progress: %+v %v", result, err)
			}
			// Reopening the initialized repository keeps the persisted frontier.
			reopened := NewWithInitializedDB(repo.db, repo.ro, repo.log)
			reopened.clockNow = repo.clockNow
			t.Cleanup(func() {
				if err := reopened.Close(); err != nil {
					t.Error(err)
				}
			})
			pruned := 0
			for attempt := 0; attempt < 20; attempt++ {
				result, err = runBatch(reopened)
				if err != nil {
					t.Fatal(err)
				}
				pruned += result.EventPayloadsPruned
				if !result.DiscoveryAdvanced && result.EventPayloadsPruned == 0 {
					break
				}
			}
			if pruned != 2 {
				t.Fatalf("historical traversal pruned %d bodies, want 2", pruned)
			}
			// Once only protected rows remain, wrap must stop forward discovery.
			advancedOnly := true
			for attempt := 0; attempt < 20; attempt++ {
				result, err = runBatch(reopened)
				if err != nil {
					t.Fatal(err)
				}
				advancedOnly = advancedOnly && result.DiscoveryAdvanced
			}
			if advancedOnly {
				t.Fatal("protected frontier wrap reported endless forward progress")
			}
		})
	}
}
