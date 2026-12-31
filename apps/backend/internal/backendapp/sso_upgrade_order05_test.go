package backendapp

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

var ssoOrder05CoverageColumn = map[string]map[string]ssoColumnExpectation{
	"auth_sso_binding_revisions": {
		"coverage_sha256": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	},
}

func compareSSOOrder05Snapshots(
	expected, current *ssoSnapshot, expectedRevision, currentRevision string, allowedExtraFiles map[string]bool,
) error {
	if expected.Engine != current.Engine {
		return fmt.Errorf("engine changed from %s to %s", expected.Engine, current.Engine)
	}
	if err := compareSSOVersionMarker(expected, expectedRevision); err != nil {
		return fmt.Errorf("expected marker: %w", err)
	}
	if err := compareSSOVersionMarker(current, currentRevision); err != nil {
		return fmt.Errorf("current marker: %w", err)
	}
	featureTables, featureColumns, err := ssoCandidateFeatureAdditions(expected, current)
	if err != nil {
		return err
	}
	environmentTables, err := ssoEnvironmentSetupTableAdditions(expected, current)
	if err != nil {
		return err
	}
	fullStartupTables, err := ssoCandidateFullStartupTableAdditions(expected, current)
	if err != nil {
		return err
	}
	featureTables = mergeSSOTableSets(featureTables, environmentTables, fullStartupTables)
	expected, err = ssoExpectedCandidateTemplateSnapshot(expected, current, expectedRevision, featureTables)
	if err != nil {
		return err
	}
	if err := compareSSOTableSet(expected.Tables, current.Tables, featureTables); err != nil {
		return fmt.Errorf("added table set: %w", err)
	}
	if err := validateSSOOrder04Marker(expected, "auth_sso_schema_version", 2); err != nil {
		return fmt.Errorf("expected %w", err)
	}
	if err := validateSSOOrder04Marker(current, "auth_sso_schema_version", 3); err != nil {
		return err
	}
	for _, snapshot := range []*ssoSnapshot{expected, current} {
		if err := validateSSOOrder04Marker(snapshot, "sso_unit_grant_schema_version", 2); err != nil {
			return err
		}
	}
	for name, expectedTable := range expected.Tables {
		actual, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("table %s was removed", name)
		}
		additions := mergeSSOColumnAdditions(ssoOrder05CoverageColumn[name], featureColumns[name])
		if environmentSetupTokenColumnAdded(expectedTable, actual) {
			additions = mergeSSOColumnAdditions(additions, ssoEnvironmentSetupTokenColumns)
		}
		if err := compareSSOTableWithAdditionsIgnoringSchemaMarkers(name, expectedTable, actual, additions); err != nil {
			return err
		}
		if err := checkOrder04AddedColumnValues(name, actual, additions); err != nil {
			return err
		}
		if err := compareSSOCandidateIndexSet(name, expectedTable.Indexes, actual.Indexes, current.Engine); err != nil {
			return err
		}
		if err := compareSSOForeignKeySet(name, expectedTable.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return err
		}
	}
	for name, digest := range expected.Files {
		if current.Files[name] != digest {
			return fmt.Errorf("home file %s changed or was removed", name)
		}
	}
	for name := range current.Files {
		if _, ok := expected.Files[name]; !ok && !allowedExtraFiles[name] {
			return fmt.Errorf("unexpected home file %s", name)
		}
	}
	return nil
}

func compareSSOOrder05HistoricalToControl(
	historical, control *ssoSnapshot, historicalRevision, controlRevision string,
) error {
	if historical.Engine != control.Engine {
		return fmt.Errorf("engine changed from %s to %s", historical.Engine, control.Engine)
	}
	if err := compareSSOVersionMarker(historical, historicalRevision); err != nil {
		return fmt.Errorf("historical marker: %w", err)
	}
	if err := compareSSOVersionMarker(control, controlRevision); err != nil {
		return fmt.Errorf("control marker: %w", err)
	}
	if err := compareSSOTableSet(historical.Tables, control.Tables, nil); err != nil {
		return fmt.Errorf("base table set: %w", err)
	}
	for _, snapshot := range []*ssoSnapshot{historical, control} {
		for _, marker := range []string{"auth_sso_schema_version", "sso_unit_grant_schema_version"} {
			if err := validateSSOOrder04Marker(snapshot, marker, 2); err != nil {
				return err
			}
		}
	}
	for name, expectedTable := range historical.Tables {
		actual, ok := control.Tables[name]
		if !ok {
			return fmt.Errorf("table %s was removed", name)
		}
		if err := compareSSOTableWithAdditionsIgnoringSchemaMarkers(name, expectedTable, actual, nil); err != nil {
			return err
		}
		if err := compareSSOIndexSet(name, expectedTable.Indexes, actual.Indexes, nil); err != nil {
			return err
		}
		if err := compareSSOForeignKeySet(name, expectedTable.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return err
		}
	}
	for name, digest := range historical.Files {
		if control.Files[name] != digest {
			return fmt.Errorf("home file %s changed or was removed", name)
		}
	}
	for name := range control.Files {
		if _, ok := historical.Files[name]; !ok {
			return fmt.Errorf("unexpected home file %s", name)
		}
	}
	return nil
}

func ssoOrder05BaseSnapshot(version string) *ssoSnapshot {
	return &ssoSnapshot{Engine: "sqlite", Tables: map[string]ssoTableData{
		"kandev_meta": {
			Columns: []string{"key", "value"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "key", Type: "TEXT", Nullable: false},
				{Name: "value", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "kandev_version"}, {Kind: "string", Value: version}}},
		},
		"auth_sso_schema_version": {
			Columns: []string{"id", "version"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "version", Type: "INTEGER", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "int", Value: "2"}}},
		},
		"sso_unit_grant_schema_version": {
			Columns: []string{"id", "version"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "version", Type: "INTEGER", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "int", Value: "2"}}},
		},
		"auth_sso_mode": {
			Columns: []string{"id", "mode"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "mode", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "string", Value: "legacy"}}},
		},
		"auth_sso_bindings": {
			Columns: []string{"id", "issuer", "enabled"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "issuer", Type: "TEXT", Nullable: false},
				{Name: "enabled", Type: "BOOLEAN", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "binding-1"}, {Kind: "string", Value: "https://idp.example"}, {Kind: "bool", Value: "true"}}},
		},
		"auth_sso_binding_revisions": {
			Columns: []string{"binding_id", "revision", "slot_revision"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "binding_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "revision", Type: "BIGINT", Nullable: false, PrimaryKeyOrder: 2},
				{Name: "slot_revision", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "binding-1"}, {Kind: "int", Value: "1"}, {Kind: "string", Value: "slot-1"},
			}},
			Indexes: []ssoIndexSchema{{
				Name: "idx_auth_sso_binding_revisions_pair", Unique: true,
				Definition: "CREATE UNIQUE INDEX idx_auth_sso_binding_revisions_pair ON auth_sso_binding_revisions(binding_id, revision)",
			}},
			ForeignKeys: []ssoForeignKeySchema{{
				Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings",
				ReferencedColumns: []string{"id"}, OnDelete: "CASCADE",
			}},
		},
	}, Files: map[string]string{"data/kandev.db": "digest"}}
}

func ssoOrder05Candidate(base *ssoSnapshot) *ssoSnapshot {
	candidate := cloneSSOSnapshot(base)
	meta := candidate.Tables["kandev_meta"]
	meta.Rows[0][1] = ssoCellValue{Kind: "string", Value: "candidate"}
	candidate.Tables["kandev_meta"] = meta
	marker := candidate.Tables["auth_sso_schema_version"]
	marker.Rows[0][1] = ssoCellValue{Kind: "int", Value: "3"}
	candidate.Tables["auth_sso_schema_version"] = marker
	revisions := candidate.Tables["auth_sso_binding_revisions"]
	revisions = appendColumns(revisions,
		[]ssoColumnSchema{{Name: "coverage_sha256", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true}},
		[]ssoCellValue{{Kind: "string", Value: ""}})
	candidate.Tables["auth_sso_binding_revisions"] = revisions
	return candidate
}

func testSSOOrder05Comparator(t *testing.T) {
	historical := ssoOrder05BaseSnapshot("prior")
	control := ssoOrder05BaseSnapshot("control")
	candidate := ssoOrder05Candidate(control)
	require.NoError(t, compareSSOOrder05HistoricalToControl(historical, control, "prior", "control"))
	require.NoError(t, compareSSOOrder05Snapshots(control, candidate, "control", "candidate", nil))

	t.Run("valid", func(t *testing.T) {
		require.NoError(t, compareSSOOrder05Snapshots(control, ssoOrder05Candidate(control),
			"control", "candidate", nil))
	})
	t.Run("environment-setup-additions", func(t *testing.T) {
		expected := ssoOrder05BaseSnapshot("control")
		expected.Tables["task_environments"] = ssoTableData{
			Columns:      []string{"id"},
			ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "TEXT", PrimaryKeyOrder: 1}},
			Rows:         [][]ssoCellValue{{{Kind: "string", Value: "environment-1"}}},
		}
		current := ssoOrder05Candidate(expected)
		for _, name := range ssoEnvironmentSetupTableNames {
			current.Tables[name] = ssoTableData{}
		}
		taskEnvironments := current.Tables["task_environments"]
		taskEnvironments = appendColumns(taskEnvironments,
			[]ssoColumnSchema{{Name: "sprites_token_secret_id", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true}},
			[]ssoCellValue{{Kind: "string", Value: ""}})
		current.Tables["task_environments"] = taskEnvironments

		require.NoError(t, compareSSOOrder05Snapshots(expected, current, "control", "candidate", nil))
	})
	t.Run("new full-startup table is allowed only when empty", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		mutated.Tables["github_workspace_connection_versions"] = ssoTableData{}
		require.NoError(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil))

		mutated.Tables["github_workspace_connection_versions"] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "unexpected"}}}}
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil), "new full-startup table github_workspace_connection_versions must be empty")
	})
	t.Run("missing-coverage-column", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		revisions := mutated.Tables["auth_sso_binding_revisions"]
		position := len(revisions.Columns) - 1
		revisions.Columns = revisions.Columns[:position]
		revisions.ColumnSchema = revisions.ColumnSchema[:position]
		for index := range revisions.Rows {
			revisions.Rows[index] = revisions.Rows[index][:position]
		}
		mutated.Tables["auth_sso_binding_revisions"] = revisions
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"columns changed")
	})
	t.Run("wrong-type", func(t *testing.T) {
		mutated := order05MutateCoverageColumn(control, func(column *ssoColumnSchema) { column.Type = "BIGINT" })
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"unexpected definition")
	})
	t.Run("wrong-nullability", func(t *testing.T) {
		mutated := order05MutateCoverageColumn(control, func(column *ssoColumnSchema) { column.Nullable = true })
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"unexpected definition")
	})
	t.Run("wrong-default", func(t *testing.T) {
		mutated := order05MutateCoverageColumn(control, func(column *ssoColumnSchema) {
			column.Default = "'approved'"
		})
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"unexpected definition")
	})
	t.Run("wrong-backfill", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		revisions := mutated.Tables["auth_sso_binding_revisions"]
		revisions.Rows[0][len(revisions.Columns)-1] = ssoCellValue{Kind: "string", Value: "approved"}
		mutated.Tables["auth_sso_binding_revisions"] = revisions
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"added column coverage_sha256 has value")
	})
	t.Run("auth-marker-value", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		marker := mutated.Tables["auth_sso_schema_version"]
		marker.Rows[0][1] = ssoCellValue{Kind: "int", Value: "2"}
		mutated.Tables["auth_sso_schema_version"] = marker
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"auth_sso_schema_version")
	})
	t.Run("orgunit-marker-value", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		marker := mutated.Tables["sso_unit_grant_schema_version"]
		marker.Rows[0][1] = ssoCellValue{Kind: "int", Value: "3"}
		mutated.Tables["sso_unit_grant_schema_version"] = marker
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"sso_unit_grant_schema_version")
	})
	t.Run("mode-changed", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		mode := mutated.Tables["auth_sso_mode"]
		mode.Rows[0][1] = ssoCellValue{Kind: "string", Value: "active"}
		mutated.Tables["auth_sso_mode"] = mode
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"original rows changed")
	})
	t.Run("wrong-outer-version", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		meta := mutated.Tables["kandev_meta"]
		meta.Rows[0][1] = ssoCellValue{Kind: "string", Value: "other"}
		mutated.Tables["kandev_meta"] = meta
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"schema marker")
	})
	t.Run("existing-row-changed", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		binding := mutated.Tables["auth_sso_bindings"]
		binding.Rows[0][1] = ssoCellValue{Kind: "string", Value: "changed"}
		mutated.Tables["auth_sso_bindings"] = binding
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"original rows changed")
	})
	t.Run("unexpected-table", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		mutated.Tables["unexpected_order05_table"] = ssoTableData{}
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"added table set changed")
	})
	t.Run("unexpected-column", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		table := mutated.Tables["auth_sso_bindings"]
		table.Columns = append(table.Columns, "unexpected")
		table.ColumnSchema = append(table.ColumnSchema, ssoColumnSchema{Name: "unexpected", Type: "TEXT", Nullable: true})
		for index := range table.Rows {
			table.Rows[index] = append(table.Rows[index], ssoCellValue{Kind: "nil"})
		}
		mutated.Tables["auth_sso_bindings"] = table
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"columns changed")
	})
	t.Run("index-change", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		table := mutated.Tables["auth_sso_binding_revisions"]
		table.Indexes[0].Definition = "CREATE UNIQUE INDEX idx_auth_sso_binding_revisions_pair ON auth_sso_binding_revisions(revision, binding_id)"
		mutated.Tables["auth_sso_binding_revisions"] = table
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"index idx_auth_sso_binding_revisions_pair changed")
	})
	t.Run("constraint-change", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		table := mutated.Tables["auth_sso_binding_revisions"]
		table.ForeignKeys[0].OnDelete = "RESTRICT"
		mutated.Tables["auth_sso_binding_revisions"] = table
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"foreign key")
	})
	t.Run("file-change", func(t *testing.T) {
		mutated := ssoOrder05Candidate(control)
		mutated.Files["data/kandev.db"] = "different"
		require.ErrorContains(t, compareSSOOrder05Snapshots(control, mutated, "control", "candidate", nil),
			"home file data/kandev.db changed")
	})
	t.Run("control-difference", func(t *testing.T) {
		mutated := cloneSSOSnapshot(control)
		binding := mutated.Tables["auth_sso_bindings"]
		binding.Rows[0][1] = ssoCellValue{Kind: "string", Value: "changed"}
		mutated.Tables["auth_sso_bindings"] = binding
		require.ErrorContains(t, compareSSOOrder05HistoricalToControl(historical, mutated, "prior", "control"),
			"original rows changed")
	})
}

func order05MutateCoverageColumn(control *ssoSnapshot, mutate func(*ssoColumnSchema)) *ssoSnapshot {
	candidate := ssoOrder05Candidate(control)
	revisions := candidate.Tables["auth_sso_binding_revisions"]
	column := revisions.ColumnSchema[len(revisions.ColumnSchema)-1]
	mutate(&column)
	revisions.ColumnSchema[len(revisions.ColumnSchema)-1] = column
	candidate.Tables["auth_sso_binding_revisions"] = revisions
	return candidate
}
