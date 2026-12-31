package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	runsmodels "github.com/kandev/kandev/internal/runs/models"
)

// fakeRunDetailRepo satisfies just the RunDetailRepo methods exercised here.
type fakeRunDetailRepo struct {
	attempts []models.RouteAttempt
	err      error
}

func (f *fakeRunDetailRepo) GetRunWithCosts(_ context.Context, _ string) (*runsmodels.Run, *sqlite.RunCostRollup, error) {
	return nil, nil, nil
}
func (f *fakeRunDetailRepo) ListTasksTouchedByRun(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}
func (f *fakeRunDetailRepo) ListRunEvents(_ context.Context, _ string, _, _ int) ([]*runsmodels.RunEvent, error) {
	return nil, nil
}
func (f *fakeRunDetailRepo) ListRunSkillSnapshots(_ context.Context, _ string) ([]models.RunSkillSnapshot, error) {
	return nil, nil
}
func (f *fakeRunDetailRepo) ListSharedRunsForAgentPaged(_ context.Context, _ string, _ time.Time, _ string, _ int) ([]*runsmodels.Run, error) {
	return nil, nil
}
func (f *fakeRunDetailRepo) GetAgentInstance(_ context.Context, _ string) (*models.AgentInstance, error) {
	return nil, nil
}

func TestBuildRunRouting_NilWhenNoSnapshot(t *testing.T) {
	if out := buildRunRouting(&runsmodels.Run{ID: "r"}); out != nil {
		t.Fatalf("expected nil, got %+v", out)
	}
}

func TestBuildRunRouting_IncludesExecutionProfileOnlySnapshot(t *testing.T) {
	profileID := "claude-opus"
	out := buildRunRouting(&runsmodels.Run{ID: "r", ResolvedExecutionProfileID: &profileID})
	if out == nil || out.ResolvedExecutionProfileID != profileID {
		t.Fatalf("execution-profile-only snapshot missing: %+v", out)
	}
}

func TestBuildRunRouting_PopulatesSnapshotWithoutLegacyAttempts(t *testing.T) {
	order := `["claude-acp","codex-acp"]`
	tier := "frontier"
	prov := "claude-acp"
	model := "opus"
	blocked := runsmodels.RoutingBlockedStatus("waiting_for_provider_capacity")
	retry := time.Now().UTC().Add(time.Minute)
	run := &runsmodels.Run{
		ID:                   "r1",
		LogicalProviderOrder: &order,
		RequestedTier:        &tier,
		ResolvedProviderID:   &prov,
		ResolvedModel:        &model,
		RoutingBlockedStatus: &blocked,
		EarliestRetryAt:      &retry,
	}
	out := buildRunRouting(run)
	if out == nil || out.RequestedTier != "frontier" || out.ResolvedProviderID != "claude-acp" {
		t.Fatalf("snapshot mismatch: %+v", out)
	}
	if len(out.LogicalProviderOrder) != 2 || out.LogicalProviderOrder[0] != "claude-acp" {
		t.Errorf("order = %v", out.LogicalProviderOrder)
	}
	if out.BlockedStatus != string(blocked) || out.EarliestRetryAt == nil {
		t.Errorf("blocked=%q retry=%v", out.BlockedStatus, out.EarliestRetryAt)
	}
	if len(out.Attempts) != 0 {
		t.Errorf("attempts = %+v, want none read from legacy table", out.Attempts)
	}
}

func TestBuildRunRouting_IncludesSessionRecoveryReference(t *testing.T) {
	blockID := "block-1"
	reason := "native_state_missing"
	blocked := runsmodels.RoutingBlockedSessionRecoveryRequired
	out := buildRunRouting(&runsmodels.Run{
		ID:                     "recovery-run",
		RoutingBlockedStatus:   &blocked,
		SessionRecoveryBlockID: &blockID,
		SessionRecoveryReason:  &reason,
	})
	if out == nil || out.SessionRecoveryBlockID != blockID || out.SessionRecoveryReason != reason {
		t.Fatalf("session recovery projection = %+v", out)
	}
}
