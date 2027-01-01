package deliveryretention

import (
	"context"
	"errors"

	"go.uber.org/zap"
)

func (w *Worker) configuredBatchRowLimit(phase string) int {
	limit := w.opts.BatchRows
	if phase == "retention" {
		limit = min(limit, BackgroundBatchRows)
	}
	return limit
}

func (w *Worker) batchRowLimit(phase string) int {
	limit := w.configuredBatchRowLimit(phase)
	if reduced := w.batchRows[phase]; reduced > 0 {
		limit = min(limit, reduced)
	}
	return limit
}

// recordBatchFailure reports whether the failure only lowered the row ceiling.
func (w *Worker) recordBatchFailure(ctx context.Context, phase, reason string, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	previous := w.batchRowLimit(phase)
	adapted := false
	// Retry the same protected frontier with less work after an expired lease.
	// The configured ceiling and repository transaction budgets still apply.
	if errors.Is(err, context.DeadlineExceeded) {
		if w.batchRows == nil {
			w.batchRows = make(map[string]int)
		}
		w.batchRows[phase] = max(1, previous/2)
		adapted = previous > 1
	}
	if w.opts.Logger != nil {
		// Shrinking the batch is the expected answer to a busy host. A single
		// row that still misses the deadline leaves nothing to adapt.
		log := w.opts.Logger.Warn
		if adapted {
			log = w.opts.Logger.Debug
		}
		log("agent_delivery.retention.batch_failed",
			zap.String("phase", phase), zap.String("reason", reason),
			zap.Int("candidate_rows", previous), zap.Int("next_candidate_rows", w.batchRowLimit(phase)),
			zap.String("source", failureSource(err)), zap.Error(loggableBatchError(err)))
	}
	return adapted
}

func (w *Worker) recordBatchSuccess(phase string) {
	reduced := w.batchRows[phase]
	if reduced <= 0 {
		return
	}
	limit := w.configuredBatchRowLimit(phase)
	recovered := min(reduced*2, limit)
	if recovered >= limit {
		delete(w.batchRows, phase)
		return
	}
	w.batchRows[phase] = recovered
}
