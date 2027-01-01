package sqlite

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// The raw list's keyset predicate is shared; only the selected columns differ.
// Omit read results, file contents, edit diffs and terminal output from the scan.
func timelineColumns(driver string) string {
	metadata := `json_object('tool_call_id',json_extract(metadata,'$.tool_call_id'),
		'parent_tool_call_id',json_extract(metadata,'$.parent_tool_call_id'),
		'status',json_extract(metadata,'$.status'),
		'normalized',json_object('kind',json_extract(metadata,'$.normalized.kind'),
			'shell_exec',json_object('background',json_extract(metadata,'$.normalized.shell_exec.background'),
				'command',json_extract(metadata,'$.normalized.shell_exec.command'),
				'output',json_object('exit_code',json_extract(metadata,'$.normalized.shell_exec.output.exit_code'))),
			'generic',json_object('output',json_object('monitor',json_extract(metadata,'$.normalized.generic.output.monitor')))))`
	if dialect.IsPostgres(driver) {
		metadata = `jsonb_build_object('tool_call_id',metadata::jsonb->'tool_call_id',
			'parent_tool_call_id',metadata::jsonb->'parent_tool_call_id',
			'status',metadata::jsonb->'status',
			'normalized',jsonb_build_object('kind',metadata::jsonb#>'{normalized,kind}',
				'shell_exec',jsonb_build_object('background',metadata::jsonb#>'{normalized,shell_exec,background}',
					'command',metadata::jsonb#>'{normalized,shell_exec,command}',
					'output',jsonb_build_object('exit_code',metadata::jsonb#>'{normalized,shell_exec,output,exit_code}')),
				'generic',jsonb_build_object('output',jsonb_build_object('monitor',metadata::jsonb#>'{normalized,generic,output,monitor}'))))::text`
	}
	const tools = `type IN ('tool_read','tool_edit','tool_search','tool_execute')`
	return `CASE WHEN ` + tools + ` THEN '' ELSE content END, requests_input, type,
		CASE WHEN ` + tools + ` THEN ` + metadata + ` ELSE metadata END`
}

func readTimelineSelection(ctx context.Context, tx *sqlx.Tx, sessionID string, selected []*models.Message) ([]*models.Message, error) {
	if len(selected) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(selected))
	for _, m := range selected {
		ids = append(ids, m.ID)
	}
	marks, args := buildInPlaceholders(ids)
	query := `SELECT id,task_session_id,task_id,turn_id,author_type,author_id,content,requests_input,type,metadata,created_at,updated_at,
		CASE WHEN author_type='user' THEN prompt_seq ELSE 0 END
		FROM task_session_messages WHERE task_session_id=? AND id IN (` + marks + `)`
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), append([]any{sessionID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result, _, err := scanPromptIndexedMessageRows(rows, 0)
	return result, err
}

const timelineChunk = 256

// scanTimelineRows walks keyset chunks, newest first, until selectRows has its window.
// The classification threshold doubles so a long run is not re-indexed per chunk.
func scanTimelineRows(ctx context.Context, tx *sqlx.Tx, driver, sessionID string,
	selectRows func([]*models.Message, bool) ([]*models.Message, error),
) ([]*models.Message, error) {
	opts := models.ListMessagesOptions{Sort: "desc", Limit: timelineChunk}
	columns := timelineColumns(driver)
	var messages []*models.Message
	threshold := timelineChunk
	for {
		page, more, err := readTimelineChunk(ctx, tx, driver, sessionID, opts, columns)
		if err != nil {
			return nil, err
		}
		messages = append(messages, page...)
		if !more || len(messages) >= threshold {
			selected, err := selectRows(messages, more)
			if err != nil || selected != nil || !more {
				return selected, err
			}
			threshold *= 2
		}
		opts.Before = page[len(page)-1].ID
	}
}

func readTimelineChunk(ctx context.Context, tx *sqlx.Tx, driver, sessionID string,
	opts models.ListMessagesOptions, columns string,
) ([]*models.Message, bool, error) {
	key, id, err := readConversationMessageCursor(ctx, tx, driver, sessionID, opts.Before)
	if err != nil {
		return nil, false, err
	}
	var cursor *models.Message
	if id != "" {
		cursor = &models.Message{ID: id}
	}
	query, args := buildMessagePageQuery(driver, sessionID, opts, cursor, key, "DESC", timelineChunk, columns)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	return scanPromptIndexedMessageRows(rows, timelineChunk)
}

// readTimelineFacts returns the latest todo and the setup scripts that the
// selection does not already hold.
func readTimelineFacts(ctx context.Context, tx *sqlx.Tx, driver, sessionID string, selected []*models.Message) ([]*models.Message, error) {
	held := make(map[string]bool, len(selected))
	for _, m := range selected {
		held[m.ID] = true
	}
	lookups := []struct {
		where string
		limit int
	}{
		{where: `type='todo'`, limit: 1},
		{where: `type='script_execution' AND ` + dialect.JSONExtract(driver, "metadata", "script_type") + `='setup'`, limit: 20},
	}
	var facts []*models.Message
	for _, lookup := range lookups {
		var ids []string
		query := `SELECT id FROM task_session_messages WHERE task_session_id=? AND ` + lookup.where +
			` ORDER BY created_at DESC,id DESC LIMIT ?`
		if err := tx.SelectContext(ctx, &ids, tx.Rebind(query), sessionID, lookup.limit); err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !held[id] {
				facts = append(facts, &models.Message{ID: id})
			}
		}
	}
	return readTimelineSelection(ctx, tx, sessionID, facts)
}

// ReadTimelineSource keeps keyset chunks, boundary classification and turn reads
// in one snapshot, including on PostgreSQL's repeatable-read connection.
func (r *Repository) ReadTimelineSource(ctx context.Context, sessionID string, facts bool,
	selectRows func([]*models.Message, bool) ([]*models.Message, error),
) (models.MessageTurnWindow, error) {
	var result models.MessageTurnWindow
	tx, err := r.beginConversationSourceRead(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	driver := r.ro.DriverName()
	selected, err := scanTimelineRows(ctx, tx, driver, sessionID, selectRows)
	if err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.Messages, err = readTimelineSelection(ctx, tx, sessionID, selected)
	if err != nil {
		return result, err
	}
	active, err := readMessageTurnWindowActiveTurnID(ctx, tx, driver, sessionID)
	if err != nil {
		return result, err
	}
	result.Turns, err = readMessageTurnWindowTurns(ctx, tx, driver, sessionID, selected, active)
	if err != nil {
		return result, err
	}
	result.Coverage = &models.MessageTurnCoverage{ActiveTurnID: active}
	if facts {
		extra, err := readTimelineFacts(ctx, tx, driver, sessionID, selected)
		if err != nil {
			return result, err
		}
		result.Messages = append(result.Messages, extra...)
	}
	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("commit timeline snapshot: %w", err)
	}
	return result, nil
}
