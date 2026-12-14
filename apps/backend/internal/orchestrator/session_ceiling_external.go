package orchestrator

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/system/sessioncapacity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// AdmittedExecutionSource lists live agent executions that run outside the
// task_sessions table but consume the same instance capacity. Taskless Office
// run sessions are the production source. Each row ID must be unique across
// every source, because the population unions sources by ID.
type AdmittedExecutionSource interface {
	ListAdmittedExecutions(ctx context.Context, includeGrades bool) ([]models.AdmittedExecution, error)
}

// SetAdmittedExecutionSource adds live non-task executions to the session
// ceiling population. They are read at every decision, like task sessions, so
// a finished execution frees its slot without a release callback. A read
// failure makes the population unknown, the same as a task repository failure.
func (s *Service) SetAdmittedExecutionSource(source AdmittedExecutionSource) {
	if s == nil || s.sessionCeiling == nil {
		return
	}
	c := s.sessionCeiling
	c.mu.Lock()
	c.external = source
	c.mu.Unlock()
	s.signalCeilingSweep()
}

func (c *sessionCeilingController) externalExecutionsLocked(ctx context.Context) ([]models.AdmittedExecution, error) {
	if c.external == nil {
		return nil, nil
	}
	return c.external.ListAdmittedExecutions(ctx, c.policy == sessioncapacity.PolicyAll)
}
