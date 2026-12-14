package repository_test

import (
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

// The workspace-source rollback path needs the guarded cleanup operation, but
// consumers of RepositoryEntityRepository must not be forced to provide it.
var _ repository.RepositoryCleanupRepository = (*sqlite.Repository)(nil)
