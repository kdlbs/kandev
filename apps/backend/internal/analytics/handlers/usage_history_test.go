package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/analytics"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/analytics/repository"
	"github.com/stretchr/testify/require"
)

type erasedUsageRepo struct {
	recordingRepo
	failure error
}

type capturedUsageRepo struct {
	recordingRepo
	filter models.SessionUsageFilter
}

func (r *capturedUsageRepo) ListSessionUsage(_ context.Context, filter models.SessionUsageFilter) (*models.TokenUsageReport, error) {
	r.filter = filter
	return &models.TokenUsageReport{Rows: []models.TokenUsageRow{}}, nil
}

func (r *capturedUsageRepo) UpsertSessionUsage(context.Context, []models.SessionUsageMeasurement) ([]models.SessionUsageUpsertResult, error) {
	return nil, nil
}

func (r *capturedUsageRepo) ListSessionUsageMeasurements(context.Context, models.SessionUsageFilter) ([]models.SessionUsageMeasurement, error) {
	return nil, nil
}

func (r *capturedUsageRepo) ListCanonicalSessionUsageMeasurements(context.Context, models.SessionUsageFilter) ([]models.SessionUsageMeasurement, error) {
	return nil, nil
}

func (r *erasedUsageRepo) ListSessionUsage(context.Context, models.SessionUsageFilter) (*models.TokenUsageReport, error) {
	if r.failure != nil {
		return nil, r.failure
	}
	return nil, repository.ErrUsageNotVisible
}

func TestUsageHistoryAmountOverflowHasExplicitHTTPOutcome(t *testing.T) {
	router := newStatsRouterWithRepo(t, &erasedUsageRepo{failure: analytics.ErrUsageAmountOverflow})
	response := doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/token-usage")
	require.Equal(t, http.StatusUnprocessableEntity, response.Code)
	require.JSONEq(t, `{"error_code":"usage_amount_overflow","error":"usage totals exceed the supported integer range"}`, response.Body.String())
}

func TestUsageHistoryRejectsUnknownGroupingAndSplit(t *testing.T) {
	router := newStatsRouterWithRepo(t, &erasedUsageRepo{})
	for _, query := range []string{"group=unknown", "split=provider"} {
		response := doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/token-usage?"+query)
		require.Equal(t, http.StatusBadRequest, response.Code, query)
	}
}

func TestUsageHistoryPassesAgentAndSplitToRepository(t *testing.T) {
	repo := &capturedUsageRepo{}
	router := newStatsRouterWithRepo(t, repo)
	response := doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/token-usage?group=agent&agent=codex-acp&split=none")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "agent", repo.filter.GroupBy)
	require.Equal(t, "codex-acp", repo.filter.Agent)
	require.Equal(t, "none", repo.filter.Split)
}

func (r *erasedUsageRepo) UpsertSessionUsage(context.Context, []models.SessionUsageMeasurement) ([]models.SessionUsageUpsertResult, error) {
	return nil, nil
}
func (r *erasedUsageRepo) ListSessionUsageMeasurements(context.Context, models.SessionUsageFilter) ([]models.SessionUsageMeasurement, error) {
	return nil, nil
}
func (r *erasedUsageRepo) ListCanonicalSessionUsageMeasurements(context.Context, models.SessionUsageFilter) ([]models.SessionUsageMeasurement, error) {
	return nil, nil
}

func TestUsageHistoryErasedScopeDiscardsSavedClientValues(t *testing.T) {
	router := newStatsRouterWithRepo(t, &erasedUsageRepo{})
	response := doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/token-usage")
	require.Equal(t, http.StatusNotFound, response.Code, "erased and inaccessible retained scopes must use the client cache-clearing response")
	require.JSONEq(t, `{"error":"workspace not found"}`, response.Body.String())
}

// @covers AC-COSTS-USAGE-HISTORY-006.5
func TestUsageHistoryMissingRepositoryCapabilityReturnsError(t *testing.T) {
	router := newStatsRouterWithRepo(t, &recordingRepo{})
	response := doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/token-usage")
	require.Equal(t, http.StatusInternalServerError, response.Code,
		"a repository without the retained usage capability must not report an authoritative empty report")
}

// @covers AC-COSTS-USAGE-HISTORY-007.8
func TestUsageHistoryRouteAbsentWhenToggleOff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterStatsRoutes(router, &recordingRepo{}, newOwnerAuthorizer(), authzTestLogger(t), false)
	response := doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/token-usage")
	require.Equal(t, http.StatusNotFound, response.Code)
	response = doGet(t, router, "/api/v1/workspaces/"+wsA+"/stats/global")
	require.Equal(t, http.StatusOK, response.Code)
}
