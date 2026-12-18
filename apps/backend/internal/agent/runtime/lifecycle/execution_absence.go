package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

// ErrExecutionAbsenceUnconfirmed reports that a missing in-memory registry
// entry could not be proven absent from persisted runtime inventory. Callers
// must retain cleanup responsibility and must not treat the stop as complete.
var ErrExecutionAbsenceUnconfirmed = errors.New("execution absence unconfirmed")

type persistedExecutionInventoryLister interface {
	ListExecutorsRunning(context.Context) ([]*models.ExecutorRunning, error)
}

// missingExecutionStopError verifies a registry miss against persisted runtime
// inventory before classifying the execution as absent. A persisted active row
// or an unreadable/ambiguous inventory fails closed.
func (m *Manager) missingExecutionStopError(ctx context.Context, executionID string) error {
	notFound := func() error {
		return fmt.Errorf("execution %q not found: %w", executionID, ErrExecutionNotFound)
	}
	if m == nil || m.runningWriter == nil {
		return notFound()
	}
	lister, ok := m.runningWriter.(persistedExecutionInventoryLister)
	if !ok {
		return notFound()
	}
	rows, err := lister.ListExecutorsRunning(ctx)
	if err != nil {
		return fmt.Errorf(
			"execution %q not found: verify persisted runtime absence: %w: %w: %w",
			executionID, ErrExecutionNotFound, ErrExecutionAbsenceUnconfirmed, err,
		)
	}
	var matching []*models.ExecutorRunning
	for _, row := range rows {
		if row == nil || strings.TrimSpace(row.AgentExecutionID) != executionID {
			continue
		}
		matching = append(matching, row)
	}
	switch len(matching) {
	case 0:
		return notFound()
	case 1:
		row := matching[0]
		if isTerminalExecutorRunningStatus(row.Status) {
			return notFound()
		}
		return fmt.Errorf(
			"execution %q not found: persisted %s runtime is %s: %w: %w",
			executionID, row.Runtime, row.Status, ErrExecutionNotFound, ErrExecutionAbsenceUnconfirmed,
		)
	default:
		return fmt.Errorf(
			"execution %q not found: %d persisted runtime rows match: %w: %w",
			executionID, len(matching), ErrExecutionNotFound, ErrExecutionAbsenceUnconfirmed,
		)
	}
}
