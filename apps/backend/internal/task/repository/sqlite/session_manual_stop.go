package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
)

// LatestManualStop binds the offer to the persisted cancellation message.
// A successor turn invalidates the offer even after a backend restart.
func (r *Repository) LatestManualStop(ctx context.Context, sessionID string) (string, error) {
	turn, err := r.GetLatestTurnBySessionID(ctx, sessionID)
	if err != nil || turn == nil || turn.CompletedAt == nil {
		return "", err
	}
	var id string
	var metadata []byte
	err = r.ro.QueryRowContext(ctx, r.ro.Rebind(`SELECT id,metadata FROM task_session_messages
 WHERE task_session_id=? AND turn_id=? AND type=? AND author_type=?
 ORDER BY created_at DESC,id DESC LIMIT 1`), sessionID, turn.ID, models.MessageTypeStatus, models.MessageAuthorAgent).Scan(&id, &metadata)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var status struct {
		Cancelled bool `json:"cancelled"`
	}
	if json.Unmarshal(metadata, &status) != nil || !status.Cancelled {
		return "", nil
	}
	return id, nil
}
