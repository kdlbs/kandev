package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func (r *Repository) mergeCanonicalContentBlocksTx(ctx context.Context, tx *sqlx.Tx, messageID, raw string, blocks []streams.ContentBlock, now time.Time) error {
	metadata := map[string]any{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
			return err
		}
	}
	var existing []streams.ContentBlock
	if value, ok := metadata["content_blocks"]; ok {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(encoded, &existing); err != nil {
			return err
		}
	}
	seen := make(map[streams.ContentBlock]bool, len(existing))
	for _, block := range existing {
		seen[block] = true
	}
	for _, block := range blocks {
		if !seen[block] {
			existing = append(existing, block)
			seen[block] = true
		}
	}
	metadata["content_blocks"] = existing
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`UPDATE task_session_messages SET metadata = ?, updated_at = ? WHERE id = ?`), string(encoded), now, messageID)
	return err
}
