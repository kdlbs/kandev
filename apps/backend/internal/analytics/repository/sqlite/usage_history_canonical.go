package sqlite

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/analytics/models"
)

// ListCanonicalUsagePage returns the last committed projection generation.
func (r *Repository) ListCanonicalUsagePage(ctx context.Context, filter models.SessionUsageFilter) ([]models.SessionUsageMeasurement, models.UsageProjectionState, error) {
	return r.listProjectedUsagePage(ctx, filter)
}
