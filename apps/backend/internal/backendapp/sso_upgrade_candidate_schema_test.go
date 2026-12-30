package backendapp

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/kandev/kandev/config/workflows"
	"github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

// Historical controls and auth-only fault probes may lack tables created by
// full candidate startup. A new table must be explicitly listed and empty.
var ssoCandidateFeatureTables = map[string]bool{
	"agent_subscriptions":                 true,
	"plugin_cost_estimates":               true,
	"ssh_workspace_removals":              true,
	"task_closure_events":                 true,
	"task_deleted_session_intervals":      true,
	"task_turn_pauses":                    true,
	"task_workflow_completion_operations": true,
	"task_workflow_completions":           true,
	"workflow_review_candidates":          true,
	"workflow_review_findings":            true,
	"workflow_review_input_generations":   true,
	"workflow_wait_sources":               true,
	"workflow_waits":                      true,
}

var ssoCandidateFeatureColumns = map[string]map[string]ssoColumnExpectation{
	"tasks": {
		// The historical fixtures seed tasks with no agent start.
		"workflow_profile_pinning":  {Type: "text", Nullable: true, Backfill: "eligible"},
		"workflow_profile_snapshot": {Type: "text", Nullable: true},
	},
	"task_step_transitions": {
		"to_workspace_id":       {Type: "text", Nullable: true},
		"to_workflow_name":      {Type: "text", Nullable: true},
		"to_workflow_step_name": {Type: "text", Nullable: true},
	},
	"task_usage_corrections": {
		"step_stamps": {Type: "text", Nullable: true},
	},
	"task_usage_events": {
		"workflow_step_id":       {Type: "text", Nullable: true},
		"workflow_transition_id": {Type: "bigint", Nullable: true},
	},
	"workflow_steps": {
		"completion_conditions": {Type: "text", Nullable: true},
	},
	"task_message_send_operations": {
		"requested_workflow_message": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	},
	"task_session_background_runs": {
		"command_wait_json": {Type: "text", Nullable: true},
	},
	"usage_projection_generations": {
		"selection_version": {Type: "integer", Default: "0", HasDefault: true},
	},
}

var ssoCandidateFeatureIndexes = map[string]ssoIndexSchema{
	"task_step_transitions": {
		Name:       "idx_task_step_transitions_session",
		Definition: "CREATE INDEX idx_task_step_transitions_session ON task_step_transitions(session_id) WHERE session_id IS NOT NULL",
		Partial:    true,
	},
	"usage_canonical_facts": {
		Name:       "idx_usage_canonical_task",
		Definition: "CREATE INDEX idx_usage_canonical_task ON usage_canonical_facts(scope_id, generation, task_id, coverage_start, fact_key)",
	},
}

func compareSSOCandidateIndexSet(table string, expected, actual []ssoIndexSchema) error {
	if addition, ok := ssoCandidateFeatureIndexes[table]; ok && !slices.ContainsFunc(expected, func(index ssoIndexSchema) bool {
		return index.Name == addition.Name
	}) {
		for _, index := range actual {
			normalized := index
			normalized.Definition = strings.Join(strings.Fields(index.Definition), " ")
			normalized.Definition = strings.Replace(normalized.Definition,
				" ON public."+table+" USING btree (", " ON "+table+"(", 1)
			if normalized == addition {
				expected = append(slices.Clone(expected), index)
				break
			}
		}
	}
	return compareSSOIndexSet(table, expected, actual, nil)
}

func TestSSOUpgradeCandidateTransitionIndex(t *testing.T) {
	index := ssoIndexSchema{
		Name:       "idx_task_step_transitions_session",
		Definition: "CREATE INDEX idx_task_step_transitions_session ON task_step_transitions(session_id) WHERE session_id IS NOT NULL",
		Partial:    true,
	}
	require.NoError(t, compareSSOCandidateIndexSet("task_step_transitions", nil, []ssoIndexSchema{index}))
	index.Definition = strings.ReplaceAll(index.Definition, "session_id", "task_id")
	require.ErrorContains(t, compareSSOCandidateIndexSet("task_step_transitions", nil, []ssoIndexSchema{index}),
		"unexpected index idx_task_step_transitions_session")
}

func TestSSOUpgradeCandidateUsageIndex(t *testing.T) {
	index := ssoIndexSchema{
		Name:       "idx_usage_canonical_task",
		Definition: "CREATE INDEX idx_usage_canonical_task ON public.usage_canonical_facts USING btree (scope_id, generation, task_id, coverage_start, fact_key)",
	}
	require.NoError(t, compareSSOCandidateIndexSet("usage_canonical_facts", nil, []ssoIndexSchema{index}))
	index.Definition = strings.ReplaceAll(index.Definition, "task_id", "subject_id")
	require.ErrorContains(t, compareSSOCandidateIndexSet("usage_canonical_facts", nil, []ssoIndexSchema{index}),
		"unexpected index idx_usage_canonical_task")
}

func ssoCandidateFeatureAdditions(
	expected, current *ssoSnapshot,
) (map[string]bool, map[string]map[string]ssoColumnExpectation, error) {
	tables := map[string]bool{}
	if expected != nil && current != nil {
		for name := range ssoCandidateFeatureTables {
			if _, existed := expected.Tables[name]; existed {
				continue
			}
			data, present := current.Tables[name]
			if !present {
				continue
			}
			if len(data.Rows) != 0 {
				return nil, nil, fmt.Errorf("new candidate feature table %s must be empty", name)
			}
			tables[name] = true
		}
	}
	columns := map[string]map[string]ssoColumnExpectation{}
	if expected != nil && current != nil {
		for name, additions := range ssoCandidateFeatureColumns {
			expectedTable, expectedPresent := expected.Tables[name]
			actualTable, actualPresent := current.Tables[name]
			if !expectedPresent || !actualPresent {
				continue
			}
			expectedColumns := ssoColumnSchemaByName(expectedTable.ColumnSchema)
			actualColumns := ssoColumnSchemaByName(actualTable.ColumnSchema)
			for column, expectation := range additions {
				if _, existed := expectedColumns[column]; existed {
					continue
				}
				if _, present := actualColumns[column]; !present {
					continue
				}
				if columns[name] == nil {
					columns[name] = map[string]ssoColumnExpectation{}
				}
				columns[name][column] = expectation
			}
		}
	}
	return tables, columns, nil
}

func mergeSSOColumnAdditions(base map[string]ssoColumnExpectation, extra map[string]ssoColumnExpectation) map[string]ssoColumnExpectation {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	merged := make(map[string]ssoColumnExpectation, len(base)+len(extra))
	for name, expectation := range base {
		merged[name] = expectation
	}
	for name, expectation := range extra {
		if _, exists := merged[name]; !exists {
			merged[name] = expectation
		}
	}
	return merged
}

// Candidate repository startup refreshes bundled definitions. Partial
// migrations and historical restores still compare against the original rows.
func ssoExpectedCandidateTemplateSnapshot(
	expected, current *ssoSnapshot, revision string, featureTables map[string]bool,
) (*ssoSnapshot, error) {
	if revision != ssoUpgradeSelectedControlRevision() || !featureTables["workflow_waits"] {
		return expected, nil
	}
	templates, ok := expected.Tables["workflow_templates"]
	if !ok {
		return expected, nil
	}
	refreshed, err := expectedStarterTemplateRefresh(templates, current.Tables["workflow_templates"])
	if err != nil {
		return nil, err
	}
	snapshot := *expected
	snapshot.Tables = maps.Clone(expected.Tables)
	snapshot.Tables["workflow_templates"] = refreshed
	return &snapshot, nil
}

func TestSSOCandidateFeatureAdditionRequiresEmptyAgentSubscriptionsTable(t *testing.T) {
	expected := &ssoSnapshot{Tables: map[string]ssoTableData{}}
	current := &ssoSnapshot{Tables: map[string]ssoTableData{
		"agent_subscriptions": {},
	}}

	tables, columns, err := ssoCandidateFeatureAdditions(expected, current)
	require.NoError(t, err)
	require.True(t, tables["agent_subscriptions"])
	require.Empty(t, columns)

	current.Tables["agent_subscriptions"] = ssoTableData{
		Rows: [][]ssoCellValue{{{Kind: "string", Value: "existing-subscription"}}},
	}
	_, _, err = ssoCandidateFeatureAdditions(expected, current)
	require.ErrorContains(t, err, "new candidate feature table agent_subscriptions must be empty")
}

// expectedStarterTemplateRefresh allows only the bundled starter content and
// its write timestamp. The regular comparison still checks each row and column.
func expectedStarterTemplateRefresh(expected, actual ssoTableData) (ssoTableData, error) {
	columns := make(map[string]int, len(expected.Columns))
	for index, name := range expected.Columns {
		columns[name] = index
	}
	for _, name := range []string{"id", "is_system", "steps", "description", "updated_at"} {
		if _, ok := columns[name]; !ok || !slices.Contains(actual.Columns, name) {
			return expected, fmt.Errorf("workflow_templates missing %s", name)
		}
	}
	templates, err := workflows.LoadTemplates()
	if err != nil {
		return expected, err
	}
	projected := make(map[string][]ssoCellValue, len(actual.Rows))
	for _, row := range actual.Rows {
		projected[row[slices.Index(actual.Columns, "id")].Value] = row
	}
	expected.Rows = slices.Clone(expected.Rows)
	for index, row := range expected.Rows {
		id := row[columns["id"]].Value
		if row[columns["is_system"]] != (ssoCellValue{Kind: "int", Value: "1"}) {
			continue
		}
		templateRow, err := refreshedStarterRow(id, row, columns, templates)
		if err != nil {
			return expected, err
		}
		if templateRow == nil {
			continue
		}
		if current := projected[id]; current != nil {
			timestamp := current[slices.Index(actual.Columns, "updated_at")]
			if _, err := ssoDecodeValue(timestamp); timestamp.Kind != "time" || err != nil {
				return expected, fmt.Errorf("workflow template %s has invalid refresh timestamp", id)
			}
			templateRow[columns["updated_at"]] = timestamp
		}
		expected.Rows[index] = templateRow
	}
	return expected, nil
}

func refreshedStarterRow(
	id string, row []ssoCellValue, columns map[string]int, templates []*models.WorkflowTemplate,
) ([]ssoCellValue, error) {
	switch id {
	case "standard", "architecture", "feature-dev", "pr-review":
	default:
		return nil, nil
	}
	for _, template := range templates {
		if template.ID != id {
			continue
		}
		steps, err := json.Marshal(template.Steps)
		if err != nil {
			return nil, err
		}
		description := ssoCellValue{Kind: "string", Value: template.Description}
		definition := ssoCellValue{Kind: "string", Value: string(steps)}
		if row[columns["steps"]] == definition && row[columns["description"]] == description {
			return nil, nil
		}
		refreshed := slices.Clone(row)
		refreshed[columns["steps"]] = definition
		refreshed[columns["description"]] = description
		return refreshed, nil
	}
	return nil, fmt.Errorf("workflow starter template %s missing from bundle", id)
}

func TestSSOUpgradeStarterRefreshKeepsCustomTemplateRowsStrict(t *testing.T) {
	value := func(text string) ssoCellValue { return ssoCellValue{Kind: "string", Value: text} }
	stamp := ssoCellValue{Kind: "time", Value: "2026-01-01T00:00:00Z"}
	before := ssoTableData{
		Columns: []string{"id", "is_system", "steps", "description", "updated_at"},
		Rows: [][]ssoCellValue{
			{value("standard"), {Kind: "int", Value: "1"}, value("[]"), value("Old"), stamp},
			{value("architecture"), {Kind: "int", Value: "0"}, value("[]"), value("Custom"), stamp},
		},
	}
	for _, name := range before.Columns {
		before.ColumnSchema = append(before.ColumnSchema, ssoColumnSchema{Name: name})
	}
	actual := before
	actual.Rows = [][]ssoCellValue{slices.Clone(before.Rows[0]), slices.Clone(before.Rows[1])}
	templates, err := workflows.LoadTemplates()
	require.NoError(t, err)
	for _, template := range templates {
		if template.ID != "standard" {
			continue
		}
		encoded, err := json.Marshal(template.Steps)
		require.NoError(t, err)
		actual.Rows[0][2] = value(string(encoded))
		actual.Rows[0][3] = value(template.Description)
	}
	require.NotEqual(t, before.Rows[0][2], actual.Rows[0][2])
	projected, err := expectedStarterTemplateRefresh(before, actual)
	require.NoError(t, err)
	require.NoError(t, compareSSOTableWithAdditions("workflow_templates", projected, actual, nil))
	actual.Rows[1][3] = value("Overwritten")
	require.ErrorContains(t, compareSSOTableWithAdditions("workflow_templates", projected, actual, nil), "original rows changed")
	actual.Rows[1][3] = before.Rows[1][3]
	actual.Rows[0][2] = value("[]")
	require.ErrorContains(t, compareSSOTableWithAdditions("workflow_templates", projected, actual, nil), "original rows changed")
}
