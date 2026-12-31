package service

import (
	"context"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/office/models"
	runsmodels "github.com/kandev/kandev/internal/runs/models"
)

// RunSessionFailureRouter advances a taskless Office run's dynamic route after
// a classified post-start provider failure. Returning handled=true means a
// fresh run-session attempt is ready for the next scheduler dispatch.
type RunSessionFailureRouter interface {
	RouteRunSessionFailure(
		ctx context.Context,
		run *runsmodels.Run,
		session *models.RunSession,
		errorMessage, agentID string,
		providerError *streams.ProviderError,
	) (bool, error)
}
