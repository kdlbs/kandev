package backendapp

import (
	"testing"

	"fmt"
	"github.com/stretchr/testify/require"
	"maps"
)

// A full application start adds MCP, GitHub, plugin, usage, and environment
// setup tables plus columns that the order 03 control revision predates.
// Auth-store-only boots never add them, so each addition is optional but exact.
var ssoOrder03FullStartupTables = func() map[string]bool {
	tables := map[string]bool{
		"executor_environment_agent_results":   true,
		"executor_environment_setup_checks":    true,
		"executor_environment_setup_revisions": true,
		"executor_environment_setup_runs":      true,
	}
	maps.Copy(tables, ssoCandidateFullStartupTables)
	return tables
}()

func ssoCandidateFullStartupTableAdditions(expected, current *ssoSnapshot) (map[string]bool, error) {
	additions := map[string]bool{}
	for name := range ssoCandidateFullStartupTables {
		if _, existed := expected.Tables[name]; existed {
			continue
		}
		data, present := current.Tables[name]
		if !present {
			continue
		}
		if len(data.Rows) != 0 {
			return nil, fmt.Errorf("new full-startup table %s must be empty", name)
		}
		additions[name] = true
	}
	return additions, nil
}

var ssoOrder03FullStartupColumns = map[string]map[string]ssoColumnExpectation{
	"dynamic_agent_profiles": ssoRetryProfileColumns,
	"task_environments":      ssoEnvironmentSetupTokenColumns,
	"task_usage_events":      ssoCandidateUsageColumns,
}

func ssoOrder03FullStartupAdditions(
	expected, current *ssoSnapshot,
) (map[string]bool, map[string]map[string]ssoColumnExpectation, error) {
	tables := map[string]bool{}
	for name := range ssoOrder03FullStartupTables {
		if _, existed := expected.Tables[name]; existed {
			continue
		}
		data, present := current.Tables[name]
		if !present {
			continue
		}
		if len(data.Rows) != 0 {
			return nil, nil, fmt.Errorf("new full-startup table %s must be empty", name)
		}
		tables[name] = true
	}
	columns := map[string]map[string]ssoColumnExpectation{}
	for name, additions := range ssoOrder03FullStartupColumns {
		table, present := current.Tables[name]
		expectedTable, existed := expected.Tables[name]
		if !existed || !present {
			continue
		}
		have := ssoColumnSchemaByName(table.ColumnSchema)
		expectedHave := ssoColumnSchemaByName(expectedTable.ColumnSchema)
		for column := range additions {
			if _, ok := expectedHave[column]; ok {
				continue
			}
			if _, ok := have[column]; ok {
				columns[name] = additions
				break
			}
		}
	}
	environmentTables, err := ssoEnvironmentSetupTableAdditions(expected, current)
	if err != nil {
		return nil, nil, err
	}
	maps.Copy(tables, environmentTables)
	if expectedTable, exists := expected.Tables["task_environments"]; exists {
		if currentTable, present := current.Tables["task_environments"]; present && environmentSetupTokenColumnAdded(expectedTable, currentTable) {
			columns["task_environments"] = ssoEnvironmentSetupTokenColumns
		}
	}
	return tables, columns, nil
}

func mergeSSOTableSets(sets ...map[string]bool) map[string]bool {
	merged := map[string]bool{}
	for _, set := range sets {
		maps.Copy(merged, set)
	}
	return merged
}

func ssoOrder03FullStartupFixture() (control, candidate *ssoSnapshot) {
	_, control = ssoOrder03ComparisonFixture()
	control.Tables["task_environments"] = ssoTableData{
		Columns:      []string{"id"},
		ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "TEXT", PrimaryKeyOrder: 1}},
		Rows:         [][]ssoCellValue{{{Kind: "string", Value: "environment-1"}}},
	}
	control.Tables["dynamic_agent_profiles"] = ssoTableData{
		Columns:      []string{"id", "name"},
		ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "TEXT", PrimaryKeyOrder: 1}, {Name: "name", Type: "TEXT"}},
		Rows:         [][]ssoCellValue{{{Kind: "string", Value: "p1"}, {Kind: "string", Value: "profile"}}},
	}
	candidate = ssoOrder03CandidateFixture(control, "candidate")
	table := candidate.Tables["dynamic_agent_profiles"]
	candidate.Tables["dynamic_agent_profiles"] = appendColumns(table, []ssoColumnSchema{
		{Name: "failed_route_auto_retry_enabled", Type: "INTEGER", Default: "0", HasDefault: true},
		{Name: "failed_route_auto_retry_max", Type: "INTEGER", Default: "1", HasDefault: true},
	}, []ssoCellValue{{Kind: "int", Value: "0"}, {Kind: "int", Value: "1"}})
	table = candidate.Tables["task_environments"]
	candidate.Tables["task_environments"] = appendColumns(table, []ssoColumnSchema{
		{Name: "sprites_token_secret_id", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
	}, []ssoCellValue{{Kind: "string", Value: ""}})
	for name := range ssoOrder03FullStartupTables {
		candidate.Tables[name] = ssoTableData{}
	}
	return control, candidate
}

func TestSSOOrder03ComparatorFullStartupAdditions(t *testing.T) {
	compare := func(control, candidate *ssoSnapshot) error {
		return compareSSOOrder03Snapshots(control, candidate, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil)
	}
	control, candidate := ssoOrder03FullStartupFixture()
	require.NoError(t, compare(control, candidate))

	t.Run("auth-only boot without the additions", func(t *testing.T) {
		_, authOnly := ssoOrder03FullStartupFixture()
		authOnly.Tables["dynamic_agent_profiles"] = control.Tables["dynamic_agent_profiles"]
		authOnly.Tables["task_environments"] = control.Tables["task_environments"]
		for name := range ssoOrder03FullStartupTables {
			delete(authOnly.Tables, name)
		}
		require.NoError(t, compare(control, authOnly))
	})
	t.Run("wrong default", func(t *testing.T) {
		_, mutated := ssoOrder03FullStartupFixture()
		mutated.Tables["dynamic_agent_profiles"] = replaceColumnSchema(mutated.Tables["dynamic_agent_profiles"],
			ssoColumnSchema{Name: "failed_route_auto_retry_max", Type: "INTEGER", Default: "3", HasDefault: true})
		require.Error(t, compare(control, mutated))
	})
	t.Run("only one column added", func(t *testing.T) {
		_, mutated := ssoOrder03FullStartupFixture()
		table := mutated.Tables["dynamic_agent_profiles"]
		table.Columns = table.Columns[:3]
		table.ColumnSchema = table.ColumnSchema[:3]
		table.Rows[0] = table.Rows[0][:3]
		mutated.Tables["dynamic_agent_profiles"] = table
		require.ErrorContains(t, compare(control, mutated), "failed_route_auto_retry_max")
	})
	t.Run("existing row changed", func(t *testing.T) {
		_, mutated := ssoOrder03FullStartupFixture()
		mutated.Tables["dynamic_agent_profiles"].Rows[0][1] = ssoCellValue{Kind: "string", Value: "renamed"}
		require.ErrorContains(t, compare(control, mutated), "original rows changed")
	})
	t.Run("new table must be empty", func(t *testing.T) {
		_, mutated := ssoOrder03FullStartupFixture()
		mutated.Tables["task_usage_receipts"] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "x"}}}}
		require.ErrorContains(t, compare(control, mutated), "must be empty")
	})
	t.Run("unlisted table still rejected", func(t *testing.T) {
		_, mutated := ssoOrder03FullStartupFixture()
		mutated.Tables["surprise_table"] = ssoTableData{}
		require.ErrorContains(t, compare(control, mutated), "added table set changed")
	})
}
