package state

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Personal estimates are independent of transcript reconciliation. A response
// belongs to one user and producer, even if delivery is retried after navigation.
type Estimate struct {
	ID       string `json:"id"`
	Task     string `json:"taskId"`
	Session  string `json:"sessionId"`
	Model    string `json:"model"`
	Duration int64  `json:"durationMs"`
	NanoUSD  *int64 `json:"nanoUsd"`
}

type EstimateTotal struct {
	Plugin   string `db:"plugin_id" json:"pluginId"`
	Model    string `db:"model" json:"model"`
	Day      string `db:"day" json:"day"`
	TaskOnly int    `db:"task_only" json:"taskOnly"`
	Count    int64  `db:"events" json:"events"`
	Duration int64  `db:"duration" json:"durationMs"`
	NanoUSD  int64  `db:"amount" json:"nanoUsd"`
	Unpriced int64  `db:"unpriced" json:"unpriced"`
}

func (s *UserStore) initEstimates() error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS plugin_cost_estimates (
 plugin_id TEXT NOT NULL, user_id TEXT NOT NULL, event_id TEXT NOT NULL,
 task_id TEXT NOT NULL, session_id TEXT NOT NULL, model TEXT NOT NULL,
 day TEXT NOT NULL, duration_ms BIGINT NOT NULL, nano_usd BIGINT,
 PRIMARY KEY(plugin_id,user_id,event_id))`,
		`CREATE INDEX IF NOT EXISTS plugin_estimates_task ON plugin_cost_estimates(user_id,task_id,session_id)`,
		`CREATE INDEX IF NOT EXISTS plugin_estimates_day ON plugin_cost_estimates(user_id,plugin_id,day)`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *UserStore) RecordEstimate(ctx context.Context, plugin, user string, e Estimate) error {
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`INSERT INTO plugin_cost_estimates
 (plugin_id,user_id,event_id,task_id,session_id,model,day,duration_ms,nano_usd)
 VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(plugin_id,user_id,event_id) DO NOTHING`),
		plugin, user, e.ID, e.Task, e.Session, e.Model, time.Now().UTC().Format(time.DateOnly), e.Duration, e.NanoUSD)
	return err
}

var ErrEstimateMissing = errors.New("estimate not found")

// AttachEstimate only claims an unassigned event once, after task creation.
func (s *UserStore) AttachEstimate(ctx context.Context, plugin, user, id, task string) error {
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE plugin_cost_estimates SET task_id=?
 WHERE plugin_id=? AND user_id=? AND event_id=? AND task_id='' AND session_id=''`), task, plugin, user, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return err
	}
	var existing Estimate
	err = s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT task_id, session_id FROM plugin_cost_estimates
 WHERE plugin_id=? AND user_id=? AND event_id=?`), plugin, user, id).Scan(&existing.Task, &existing.Session)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEstimateMissing
	}
	if err != nil {
		return err
	}
	if existing.Task != task || existing.Session != "" {
		return ErrConflict
	}
	return nil
}

func (s *UserStore) ClearEstimates(ctx context.Context, plugin, user string) error {
	_, err := s.db.ExecContext(ctx, s.db.Rebind(`DELETE FROM plugin_cost_estimates WHERE plugin_id=? AND user_id=?`), plugin, user)
	return err
}

func (s *UserStore) EstimateTotals(ctx context.Context, user, plugin, task, session, since string) ([]EstimateTotal, error) {
	if session != "" && task == "" {
		return nil, errors.New("session requires task")
	}
	q := `SELECT plugin_id,model,day,CASE WHEN session_id='' AND task_id<>'' THEN 1 ELSE 0 END AS task_only,
 COUNT(*) AS events,SUM(duration_ms) AS duration, COALESCE(SUM(nano_usd),0) AS amount,
 COUNT(*)-COUNT(nano_usd) AS unpriced FROM plugin_cost_estimates WHERE user_id=? AND day>=?`
	args := []any{user, since}
	if plugin != "" {
		q += " AND plugin_id=?"
		args = append(args, plugin)
	}
	if task != "" {
		q += " AND task_id=?"
		args = append(args, task)
	}
	if session != "" {
		q += " AND (session_id=? OR session_id='')"
		args = append(args, session)
	}
	rows := []EstimateTotal{}
	err := s.ro.SelectContext(ctx, &rows, s.ro.Rebind(q+" GROUP BY plugin_id,model,day,task_only ORDER BY day DESC,plugin_id,model"), args...)
	return rows, err
}
