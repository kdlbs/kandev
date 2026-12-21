package workflowsync

import (
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/logger"
)

// Provide builds the workflow sync service. Cleanup is a no-op today but the
// signature mirrors other integration providers so callers can register it
// uniformly. The GitHub and GitLab client providers may be nil when those
// integrations are not configured for this backend; the git source provider
// is always wired in production.
func Provide(
	writer, reader *sqlx.DB, githubClients GitHubClientProvider, gitlabClients GitLabClientProvider,
	gitProvider GitSourceProvider, applier Applier, log *logger.Logger,
) (*Service, func() error, error) {
	store, err := NewStore(writer, reader)
	if err != nil {
		return nil, nil, err
	}
	svc := NewService(store, githubClients, gitlabClients, gitProvider, applier, log)
	cleanup := func() error { return nil }
	return svc, cleanup, nil
}
