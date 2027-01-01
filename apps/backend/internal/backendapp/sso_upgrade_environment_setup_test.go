package backendapp

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

var ssoEnvironmentSetupTableNames = []string{
	"executor_environment_agent_results",
	"executor_environment_setup_checks",
	"executor_environment_setup_revisions",
	"executor_environment_setup_runs",
}

var ssoEnvironmentSetupTokenColumn = ssoColumnExpectation{
	Type: "text", Nullable: false, Default: "''", HasDefault: true,
}

var ssoEnvironmentSetupTokenColumns = map[string]ssoColumnExpectation{
	"sprites_token_secret_id": ssoEnvironmentSetupTokenColumn,
}

func ssoEnvironmentSetupTableAdditions(expected, current *ssoSnapshot) (map[string]bool, error) {
	additions := map[string]bool{}
	present := false
	for _, name := range ssoEnvironmentSetupTableNames {
		if _, ok := current.Tables[name]; ok {
			present = true
			break
		}
	}
	if !present {
		return additions, nil
	}
	for _, name := range ssoEnvironmentSetupTableNames {
		data, ok := current.Tables[name]
		if !ok {
			return nil, fmt.Errorf("new full-startup table %s is missing", name)
		}
		if _, existed := expected.Tables[name]; existed {
			continue
		}
		if len(data.Rows) != 0 {
			return nil, fmt.Errorf("new full-startup table %s must be empty", name)
		}
		additions[name] = true
	}
	return additions, nil
}

func environmentSetupTokenColumnAdded(expected, current ssoTableData) bool {
	expectedHasColumn := slices.Contains(expected.Columns, "sprites_token_secret_id")
	return !expectedHasColumn && slices.Contains(current.Columns, "sprites_token_secret_id")
}

func TestSSOEnvironmentSetupTableAdditions(t *testing.T) {
	expected := &ssoSnapshot{Tables: map[string]ssoTableData{}}
	current := &ssoSnapshot{Tables: map[string]ssoTableData{}}
	for _, name := range ssoEnvironmentSetupTableNames {
		current.Tables[name] = ssoTableData{}
	}
	additions, err := ssoEnvironmentSetupTableAdditions(expected, current)
	require.NoError(t, err)
	for _, name := range ssoEnvironmentSetupTableNames {
		require.True(t, additions[name], name)
	}

	t.Run("partial schema is rejected", func(t *testing.T) {
		partial := cloneSSOSnapshot(current)
		delete(partial.Tables, ssoEnvironmentSetupTableNames[0])
		_, err := ssoEnvironmentSetupTableAdditions(expected, partial)
		require.ErrorContains(t, err, "is missing")
	})
	t.Run("populated new table is rejected", func(t *testing.T) {
		populated := cloneSSOSnapshot(current)
		data := populated.Tables[ssoEnvironmentSetupTableNames[0]]
		data.Rows = [][]ssoCellValue{{{Kind: "string", Value: "unexpected"}}}
		populated.Tables[ssoEnvironmentSetupTableNames[0]] = data
		_, err := ssoEnvironmentSetupTableAdditions(expected, populated)
		require.ErrorContains(t, err, "must be empty")
	})
}

func TestSSOUpgradeComparisonAllowsSpritesCredentialReference(t *testing.T) {
	expected := &ssoSnapshot{Engine: "sqlite", Tables: map[string]ssoTableData{
		"kandev_meta": {
			Columns:      []string{"key", "value"},
			ColumnSchema: []ssoColumnSchema{{Name: "key", Type: "TEXT"}, {Name: "value", Type: "TEXT"}},
			Rows:         [][]ssoCellValue{{{Kind: "string", Value: "kandev_version"}, {Kind: "string", Value: "prior"}}},
		},
		"task_environments": {
			Columns:      []string{"id"},
			ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "TEXT", PrimaryKeyOrder: 1}},
			Rows:         [][]ssoCellValue{{{Kind: "string", Value: "environment-1"}}},
		},
	}, Files: map[string]string{},
	}
	current := cloneSSOSnapshot(expected)
	meta := current.Tables["kandev_meta"]
	meta.Rows[0][1] = ssoCellValue{Kind: "string", Value: "candidate"}
	current.Tables["kandev_meta"] = meta
	environment := current.Tables["task_environments"]
	current.Tables["task_environments"] = appendColumns(environment, []ssoColumnSchema{
		{Name: "sprites_token_secret_id", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
	}, []ssoCellValue{{Kind: "string", Value: ""}})

	require.NoError(t, compareSSOUpgradeSnapshots(expected, current, "prior", "candidate", nil, nil, nil))
}

func TestSSOOrder04ComparisonAllowsSpritesCredentialReference(t *testing.T) {
	_, control := ssoOrder04ComparisonFixture()
	control.Tables["task_environments"] = ssoTableData{
		Columns:      []string{"id"},
		ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "TEXT", PrimaryKeyOrder: 1}},
		Rows:         [][]ssoCellValue{{{Kind: "string", Value: "environment-1"}}},
	}
	candidate := ssoOrder04CandidateFixture(control, "candidate")
	environment := candidate.Tables["task_environments"]
	candidate.Tables["task_environments"] = appendColumns(environment, []ssoColumnSchema{
		{Name: "sprites_token_secret_id", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
	}, []ssoCellValue{{Kind: "string", Value: ""}})

	require.NoError(t, compareSSOOrder04Snapshots(control, candidate, ssoUpgradeOrder04ControlRevision, "candidate", nil))
}
