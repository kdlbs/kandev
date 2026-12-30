package sqlite

import (
	"github.com/kandev/kandev/internal/db/dialect"
)

// postgresSessionSummaryLateralFrom parses each JSON text column of
// task_sessions exactly once per row. The projection's per-row expressions
// reference the parsed jsonb through these lateral aliases instead of
// re-casting the raw text in every extraction; the model-label lookup
// re-evaluates its filter per models-array element, so a raw-text cast there
// re-parsed the whole metadata document once per element. The OFFSET 0 fences
// keep the planner from flattening the laterals back into per-reference
// expressions (a flattened lateral re-casts the raw text everywhere it was
// referenced, restoring the per-element cost).
const postgresSessionSummaryLateralFrom = `
		CROSS JOIN LATERAL (SELECT CASE WHEN ts.metadata IS NULL OR ts.metadata = 'null' OR ts.metadata = '' THEN '{}'::jsonb ELSE ts.metadata::jsonb END AS meta OFFSET 0) mm
		CROSS JOIN LATERAL (SELECT
				CASE WHEN jsonb_typeof(mm.meta -> 'acp_model_state' -> 'models') = 'array'
					THEN mm.meta -> 'acp_model_state' -> 'models' ELSE '[]'::jsonb END AS models,
				CASE WHEN jsonb_typeof(mm.meta -> 'acp_model_state' -> 'config_options') = 'array'
					THEN mm.meta -> 'acp_model_state' -> 'config_options' ELSE '[]'::jsonb END AS config_options,
				CASE WHEN mm.meta -> 'acp_model_state' ->> 'settings_policy' = 'provider_restored'
					THEN COALESCE(mm.meta -> 'acp_model_state' ->> 'current_model_id', '')
					ELSE COALESCE(NULLIF(mm.meta -> 'runtime_config_overrides' ->> 'model', ''),
						NULLIF(mm.meta -> 'runtime_config' ->> 'model', ''),
						mm.meta -> 'acp_model_state' ->> 'current_model_id', '')
				END AS model_id OFFSET 0) mi
		CROSS JOIN LATERAL (SELECT ts.agent_profile_snapshot::jsonb AS prof, ts.repository_snapshot::jsonb AS repo OFFSET 0) ms`

// postgresSessionSummaryModelColumns returns the model label columns that
// reference the lateral aliases defined by postgresSessionSummaryLateralFrom.
// The model_id CASE is evaluated once per row instead of once per candidate
// element of the models array.
func postgresSessionSummaryModelColumns() (string, string) {
	modelName := `COALESCE(
		(SELECT choice->>'name' FROM jsonb_array_elements(mi.models) choice WHERE choice->>'model_id' = mi.model_id LIMIT 1),
		(SELECT opt->>'name' FROM jsonb_array_elements(mi.config_options) cfg
			CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(cfg->'options') = 'array' THEN cfg->'options' ELSE '[]'::jsonb END) opt
			WHERE (cfg->>'id' = 'model' OR cfg->>'category' = 'model') AND opt->>'value' = mi.model_id LIMIT 1))`
	return "mi.model_id", modelName
}

// sessionSummaryModelColumns returns the model label columns for the SQLite
// path, where json_extract parses the raw text in place. The Postgres path
// uses postgresSessionSummaryModelColumns against the lateral aliases instead.
func sessionSummaryModelColumns(metadata string) (string, string) {
	modelID := "COALESCE(NULLIF(" + dialect.JSONExtractPath(dialect.SQLite3, metadata, "runtime_config_overrides", "model") + ", ''), NULLIF(" +
		dialect.JSONExtractPath(dialect.SQLite3, metadata, "runtime_config", "model") + ", ''), " +
		dialect.JSONExtractPath(dialect.SQLite3, metadata, "acp_model_state", "current_model_id") + ", '')"
	modelID = "CASE WHEN " + dialect.JSONExtractPath(dialect.SQLite3, metadata, "acp_model_state", "settings_policy") + " = 'provider_restored' THEN COALESCE(" + dialect.JSONExtractPath(dialect.SQLite3, metadata, "acp_model_state", "current_model_id") + ", '') ELSE " + modelID + " END"

	choices := "CASE WHEN json_type(" + metadata + ", '$.acp_model_state.models') = 'array' THEN json_extract(" + metadata + ", '$.acp_model_state.models') ELSE '[]' END"
	catalogName := "(SELECT CASE WHEN choice.type = 'object' THEN json_extract(choice.value, '$.name') END FROM json_each(" + choices + ") choice WHERE CASE WHEN choice.type = 'object' THEN json_extract(choice.value, '$.model_id') END = " + modelID + " LIMIT 1)"
	// Options of the model config option resolve names the catalog does not list,
	// as the web title does after hydration.
	configChoices := "CASE WHEN json_type(" + metadata + ", '$.acp_model_state.config_options') = 'array' THEN json_extract(" + metadata + ", '$.acp_model_state.config_options') ELSE '[]' END"
	// json_extract raises on scalar text, so each entry and option is parsed only as an object,
	// and a config entry's options only when they are an array.
	configOptionChoices := "CASE WHEN cfg.type = 'object' THEN CASE WHEN json_type(cfg.value, '$.options') = 'array' THEN json_extract(cfg.value, '$.options') ELSE '[]' END ELSE '[]' END"
	configName := "(SELECT json_extract(opt.value, '$.name') FROM json_each(" + configChoices + ") cfg, json_each(" + configOptionChoices + ") opt WHERE CASE WHEN cfg.type = 'object' THEN (json_extract(cfg.value, '$.id') = 'model' OR json_extract(cfg.value, '$.category') = 'model') END AND CASE WHEN opt.type = 'object' THEN json_extract(opt.value, '$.value') END = " + modelID + " LIMIT 1)"
	return modelID, "COALESCE(" + catalogName + ", " + configName + ")"
}
