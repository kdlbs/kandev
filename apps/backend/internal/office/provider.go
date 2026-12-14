// Package office provides the office domain for autonomous agent management.
package office

import (
	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
)

// Provide creates the office SQLite repository using separate writer and reader pools.
func Provide(writer, reader *sqlx.DB, log *logger.Logger) (*sqlite.Repository, func() error, error) {
	repo, err := sqlite.NewWithDB(writer, reader, log)
	if err != nil {
		return nil, nil, err
	}
	return repo, func() error { return nil }, nil
}
