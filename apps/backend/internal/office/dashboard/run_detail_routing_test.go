package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"
)

// fakeRunDetailRepo satisfies just the RunDetailRepo methods exercised
// by buildRunRouting. The other methods are unused by these tests.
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
func (f *fakeRunDetailRepo) ListRouteAttempts(_ context.Context, _ string) ([]models.RouteAttempt, error) {
	return f.attempts, f.err
}

func TestBuildRunRouting_NilWhenNoAttemptsAndNoSnapshot(t *testing.T) {
	repo := &fakeRunDetailRepo{}
	out, err := buildRunRouting(context.Background(), repo, &runsmodels.Run{ID: "r"})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if out != nil {
		t.Fatalf("expected nil, got %+v", out)
	}
}

func TestBuildRunRouting_IncludesExecutionProfileOnlySnapshot(t *testing.T) {
	profileID := "claude-opus"
	out, err := buildRunRouting(context.Background(), &fakeRunDetailRepo{}, &runsmodels.Run{
		ID: "r", ResolvedExecutionProfileID: &profileID,
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if out == nil || out.ResolvedExecutionProfileID != profileID {
		t.Fatalf("execution-profile-only snapshot missing: %+v", out)
	}
}

func TestBuildRunRouting_PopulatesAttemptsAndSnapshot(t *testing.T) {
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
	repo := &fakeRunDetailRepo{
		attempts: []models.RouteAttempt{
			{RunID: "r1", Seq: 1, ProviderID: "claude-acp", Tier: "frontier",
				Outcome: "failed_provider_unavailable", ErrorCode: "quota_limited",
				StartedAt: time.Now().UTC()},
		},
	}
	out, err := buildRunRouting(context.Background(), repo, run)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if out == nil {
		t.Fatalf("expected non-nil routing block")
	}
	if out.RequestedTier != "frontier" || out.ResolvedProviderID != "claude-acp" {
		t.Errorf("snapshot mismatch: %+v", out)
	}
	if len(out.LogicalProviderOrder) != 2 || out.LogicalProviderOrder[0] != "claude-acp" {
		t.Errorf("order = %v", out.LogicalProviderOrder)
	}
	if out.BlockedStatus != string(blocked) {
		t.Errorf("blocked = %q", out.BlockedStatus)
	}
	if out.EarliestRetryAt == nil {
		t.Errorf("earliest retry should be set")
	}
	if len(out.Attempts) != 1 || out.Attempts[0].ProviderID != "claude-acp" {
		t.Errorf("attempts = %+v", out.Attempts)
	}
}

func TestBuildRunRouting_IncludesSessionRecoveryReference(t *testing.T) {
	blockID := "block-1"
	reason := "native_state_missing"
	blocked := runsmodels.RoutingBlockedSessionRecoveryRequired
	out, err := buildRunRouting(context.Background(), &fakeRunDetailRepo{}, &runsmodels.Run{
		ID:                     "recovery-run",
		RoutingBlockedStatus:   &blocked,
		SessionRecoveryBlockID: &blockID,
		SessionRecoveryReason:  &reason,
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if out == nil || out.SessionRecoveryBlockID != blockID || out.SessionRecoveryReason != reason {
		t.Fatalf("session recovery projection = %+v", out)
	}
}
