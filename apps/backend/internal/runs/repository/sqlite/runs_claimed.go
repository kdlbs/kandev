package sqlite

import (
	"context"

	runmodels "github.com/kandev/kandev/internal/runs/models"
)

// ListClaimedTaskRuns returns every currently claimed run in stable age order.
// Office startup reconciliation filters task-bound runs and verifies current
// session ownership before settling any deferred agent failure.
func (r *Repository) ListClaimedTaskRuns(ctx context.Context) ([]*runmodels.Run, error) {
	var runs []*runmodels.Run
	if err := r.ro.SelectContext(ctx, &runs, r.ro.Rebind(`
		SELECT * FROM runs
		WHERE status = 'claimed'
		ORDER BY claimed_at ASC, id ASC
	`)); err != nil {
		return nil, err
	}
	if runs == nil {
		runs = []*runmodels.Run{}
	}
	return runs, nil
}
