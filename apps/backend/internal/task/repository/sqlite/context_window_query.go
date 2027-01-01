package sqlite

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/db/dialect"
)

type contextWindowArgBuilder struct {
	collect bool
	next    int
	values  map[string]any
}

func (b *contextWindowArgBuilder) bind(value any) string {
	b.next++
	if b.values == nil {
		b.values = make(map[string]any)
	}
	token := fmt.Sprintf("\x00ctxarg%d\x00", b.next)
	b.values[token] = value
	return token
}

func (b *contextWindowArgBuilder) finish(query string) (string, []any) {
	var args []any
	var out strings.Builder
	for {
		start := strings.IndexByte(query, 0)
		if start < 0 {
			out.WriteString(query)
			break
		}
		end := strings.IndexByte(query[start+1:], 0)
		if end < 0 {
			out.WriteString(query)
			break
		}
		token := query[start : start+end+2]
		out.WriteString(query[:start])
		out.WriteByte('?')
		if b.collect {
			args = append(args, b.values[token])
		}
		query = query[start+end+2:]
	}
	return out.String(), args
}

func contextWindowUsed(contextWindow map[string]interface{}) (int64, error) {
	value, ok := contextWindow["used"]
	if !ok {
		return 0, errors.New("context window is missing used tokens")
	}
	switch typed := value.(type) {
	case int:
		return int64(typed), nil
	case int32:
		return int64(typed), nil
	case int64:
		return typed, nil
	case float64:
		return int64(typed), nil
	case json.Number:
		used, err := typed.Int64()
		if err != nil {
			return 0, fmt.Errorf("invalid context window used tokens: %w", err)
		}
		return used, nil
	default:
		return 0, fmt.Errorf("invalid context window used tokens: %T", value)
	}
}

// contextWindowUsedUnknown reports whether the provider withdrew its reading. An
// unknown sample replaces the visible window but is no evidence of compaction,
// so it must keep the native baseline.
func contextWindowUsedUnknown(contextWindow map[string]interface{}) bool {
	switch contextWindow["state"] {
	case streams.ContextWindowStateSizeUnknown, streams.ContextWindowStateUsedUnknown:
		return true
	default:
		return false
	}
}

// contextWindowCompactionInferenceDisabled reports whether a native sample is
// excluded from usage-drop compaction inference. Missing or non-boolean
// markers keep the legacy eligible behavior.
func contextWindowCompactionInferenceDisabled(contextWindow map[string]interface{}) bool {
	disabled, ok := contextWindow["compaction_inference_disabled"].(bool)
	return ok && disabled
}

// contextWindowPluginObservation marks a measurement supplied by the OpenCode
// integration plugin. It never changes native compaction inference.
func contextWindowPluginObservation(contextWindow map[string]interface{}) bool {
	plugin, ok := contextWindow["plugin_observation"].(bool)
	return ok && plugin
}

// updateSessionContextWindowQuery exposes the driver-specific query shape for
// contract tests. The bound values are supplied by contextWindowUpdateStatement.
func updateSessionContextWindowQuery(driver string) string {
	builder := &contextWindowArgBuilder{}
	query, _ := builder.finish(contextWindowUpdateSQL(driver, builder))
	return query
}

func contextWindowUpdateStatement(
	driver, windowJSON string,
	disabled, keepBaseline bool,
	used int64,
	now time.Time,
	sessionID string,
) (string, []any) {
	builder := &contextWindowArgBuilder{collect: true}
	query := contextWindowUpdateSQLWithBuilder(driver, windowJSON, disabled, keepBaseline, used, now, sessionID, builder)
	return builder.finish(query)
}

func contextWindowUpdateSQL(driver string, builder *contextWindowArgBuilder) string {
	return contextWindowUpdateSQLWithBuilder(
		driver, "{}", false, false, 0, time.Time{}, "", builder,
	)
}

func contextWindowUpdateSQLWithBuilder(
	driver, windowJSON string,
	disabled, keepBaseline bool,
	used int64,
	now time.Time,
	sessionID string,
	b *contextWindowArgBuilder,
) string {
	if dialect.IsPostgres(driver) {
		return postgresContextWindowUpdateSQL(windowJSON, disabled, keepBaseline, used, now, sessionID, b)
	}
	return sqliteContextWindowUpdateSQL(windowJSON, disabled, keepBaseline, used, now, sessionID, b)
}

//nolint:dupword // Nested json_set identifiers are intentional SQL nesting.
func sqliteContextWindowUpdateSQL(
	windowJSON string,
	disabled, keepBaseline bool,
	used int64,
	now time.Time,
	sessionID string,
	b *contextWindowArgBuilder,
) string {
	base := "(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END)"
	usedType := "json_type(" + base + ", '$.context_window.used') IN ('integer', 'real')"
	existingPlugin := "COALESCE(json_extract(" + base + ", '$.context_window.plugin_observation'), 0)"
	existingUsed := "json_extract(" + base + ", '$.context_window.used')"
	existingDisabled := "COALESCE(json_extract(" + base + ", '$.context_window.compaction_inference_disabled'), 0)"
	contextExists := "(json_type(" + base + ", '$.context_window') IS NOT NULL AND json_type(" + base + ", '$.context_window') <> 'null')"
	storedUsed := "CASE WHEN " + contextExists + " THEN json_extract(" + base + ", '$.context_window_native_used') END"
	storedDisabled := "CASE WHEN " + contextExists + " THEN COALESCE(json_extract(" + base + ", '$.context_window_native_disabled'), 0) ELSE 0 END"
	count := "MAX(COALESCE(CAST(json_extract(" + base + ", '$.context_compaction_count') AS INTEGER), 0), 0)"
	prevUsed := "COALESCE(" + storedUsed + ", CASE WHEN " + existingPlugin + " = 0 AND " + usedType + " THEN " + existingUsed + " END)"
	prevDisabled := "CASE WHEN " + storedUsed + " IS NOT NULL THEN " + storedDisabled + " WHEN " + existingPlugin + " = 0 AND " + usedType + " THEN " + existingDisabled + " ELSE 0 END"
	newNativeUsed := "CASE WHEN " + b.bind(keepBaseline) + " = 1 THEN COALESCE(" + storedUsed + ", CASE WHEN " + existingPlugin + " = 0 AND " + usedType + " THEN " + existingUsed + " END) ELSE " + b.bind(used) + " END"
	newNativeDisabled := "CASE WHEN " + b.bind(keepBaseline) + " = 1 THEN CASE WHEN " + storedUsed + " IS NOT NULL THEN " + storedDisabled + " WHEN " + existingPlugin + " = 0 AND " + usedType + " THEN " + existingDisabled + " ELSE NULL END ELSE " + b.bind(disabled) + " END"
	increment := "CASE WHEN " + b.bind(keepBaseline) + " = 0 AND " + b.bind(disabled) + " = 0 AND " + prevUsed + " IS NOT NULL AND " + prevDisabled + " = 0 AND CAST(" + prevUsed + " AS INTEGER) > " + b.bind(used) + " THEN " + count + " + 1 ELSE " + count + " END"
	return `
		UPDATE task_sessions
		SET metadata = json_set(
			json_set(
				json_set(
					json_set(` + base + `, '$.context_window', json(` + b.bind(windowJSON) + `)),
					'$.context_compaction_count', ` + increment + `
				),
				'$.context_window_native_used', ` + newNativeUsed + `
			),
			'$.context_window_native_disabled', ` + newNativeDisabled + `
		),
			updated_at = ` + b.bind(now) + `
		WHERE id = ` + b.bind(sessionID) + `
		RETURNING CAST(json_extract(metadata, '$.context_compaction_count') AS INTEGER)
	`
}

//nolint:dupword // Nested jsonb_set identifiers are intentional SQL nesting.
func postgresContextWindowUpdateSQL(
	windowJSON string,
	disabled, keepBaseline bool,
	used int64,
	now time.Time,
	sessionID string,
	b *contextWindowArgBuilder,
) string {
	base := "(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END)"
	usedNumber := "jsonb_typeof(" + base + " #> '{context_window,used}') = 'number'"
	existingPlugin := "CASE WHEN COALESCE(" + base + " #>> '{context_window,plugin_observation}', '') IN ('true', '1') THEN 1 ELSE 0 END"
	existingUsed := "(" + base + " #>> '{context_window,used}')::bigint"
	existingDisabled := "COALESCE(" + base + " #>> '{context_window,compaction_inference_disabled}', '') IN ('true', '1')"
	contextExists := "COALESCE(jsonb_typeof(" + base + " #> '{context_window}'), 'null') <> 'null'"
	storedUsed := "CASE WHEN " + contextExists + " THEN (" + base + " #>> '{context_window_native_used}')::bigint END"
	storedDisabled := "CASE WHEN " + contextExists + " THEN COALESCE(" + base + " #>> '{context_window_native_disabled}', '') IN ('true', '1') ELSE false END"
	count := "GREATEST(COALESCE(NULLIF((" + base + ") #>> '{context_compaction_count}', '')::bigint, 0), 0)"
	prevUsed := "COALESCE(" + storedUsed + ", CASE WHEN " + existingPlugin + " = 0 AND " + usedNumber + " THEN " + existingUsed + " END)"
	prevDisabled := "CASE WHEN " + storedUsed + " IS NOT NULL THEN " + storedDisabled + " WHEN " + existingPlugin + " = 0 AND " + usedNumber + " THEN " + existingDisabled + " ELSE false END"
	newNativeUsed := "CASE WHEN " + b.bind(keepBaseline) + "::boolean THEN COALESCE(" + storedUsed + ", CASE WHEN " + existingPlugin + " = 0 AND " + usedNumber + " THEN " + existingUsed + " END) ELSE " + b.bind(used) + "::bigint END"
	newNativeDisabled := "CASE WHEN " + b.bind(keepBaseline) + "::boolean THEN CASE WHEN " + storedUsed + " IS NOT NULL THEN " + storedDisabled + " WHEN " + existingPlugin + " = 0 AND " + usedNumber + " THEN " + existingDisabled + " ELSE NULL END ELSE " + b.bind(disabled) + "::boolean END"
	increment := "CASE WHEN NOT " + b.bind(keepBaseline) + "::boolean AND NOT " + b.bind(disabled) + "::boolean AND " + prevUsed + " IS NOT NULL AND NOT (" + prevDisabled + ") AND " + prevUsed + " > " + b.bind(used) + "::bigint THEN " + count + " + 1 ELSE " + count + " END"
	return `
		UPDATE task_sessions
		SET metadata = jsonb_set(
			jsonb_set(
				jsonb_set(
					jsonb_set(` + base + `, '{context_window}', ` + b.bind(windowJSON) + `::jsonb, true),
					'{context_compaction_count}', to_jsonb(` + increment + `), true
				),
				'{context_window_native_used}', COALESCE(to_jsonb(` + newNativeUsed + `), 'null'::jsonb), true
			),
			'{context_window_native_disabled}', COALESCE(to_jsonb(` + newNativeDisabled + `), 'null'::jsonb), true
		)::text,
			updated_at = ` + b.bind(now) + `
		WHERE id = ` + b.bind(sessionID) + `
		RETURNING ((metadata::jsonb) #>> '{context_compaction_count}')::bigint
	`
}
