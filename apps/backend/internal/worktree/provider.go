package worktree

import (
	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

// Provide creates the worktree manager using separate writer and reader pools.
func Provide(writer, reader *sqlx.DB, cfg *config.Config, log *logger.Logger) (*Manager, func() error, error) {
	store, err := NewSQLiteStore(writer, reader)
	if err != nil {
		return nil, nil, err
	}
	wtCfg := Config{
		Enabled:             cfg.Worktree.Enabled,
		BranchPrefix:        "kandev/",
		FetchTimeoutSeconds: cfg.Worktree.FetchTimeoutSeconds,
		PullTimeoutSeconds:  cfg.Worktree.PullTimeoutSeconds,
	}
	wtCfg.SetTasksBasePathFallback(cfg.ResolvedHomeDir())
	manager, err := NewManager(wtCfg, store, log)
	if err != nil {
		return nil, nil, err
	}
	return manager, func() error { return nil }, nil
}
