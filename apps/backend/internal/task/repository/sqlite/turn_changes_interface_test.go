package sqlite_test

import (
	taskrepository "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

var _ taskrepository.TurnChangesRepository = (*sqlite.Repository)(nil)
