package messagequeue

import (
	"context"
	"sort"
)

// ListLifecycleEntriesByOrigin pages retained queue entries by stable identity.
// A recovery caller must still pass through normal queue reservation and checks.
func (s *Service) ListLifecycleEntriesByOrigin(ctx context.Context, origin, after string, limit int) ([]QueuedMessage, error) {
	if limit <= 0 {
		return nil, nil
	}
	if scanner, ok := s.repo.(interface {
		listLifecycleEntriesByOrigin(context.Context, string, string, int) ([]QueuedMessage, error)
	}); ok {
		return scanner.listLifecycleEntriesByOrigin(ctx, origin, after, limit)
	}
	// In-memory queues and repository adapters can reuse the existing lifecycle read.
	entries, err := s.repo.ListDurableLifecycleEntries(ctx)
	if err != nil {
		return nil, err
	}
	result := entries[:0]
	for _, entry := range entries {
		if entry.ID > after && entry.Metadata["origin"] == origin {
			result = append(result, entry)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result[:min(limit, len(result))], nil
}

func (r *sqliteRepository) listLifecycleEntriesByOrigin(ctx context.Context, origin, after string, limit int) ([]QueuedMessage, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
 SELECT id, session_id, task_id, position, content, model, plan_mode,
        attachments_json, metadata_json, queued_at, queued_by
 FROM queued_messages WHERE id > ? AND metadata_json LIKE ?
 ORDER BY id LIMIT ?`), after, `%"origin":"`+origin+`"%`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []QueuedMessage
	for rows.Next() {
		msg, err := scanQueuedRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *msg)
	}
	return result, rows.Err()
}
