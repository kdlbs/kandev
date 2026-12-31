package backendapp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var ssoOrder04AddedTables = map[string]bool{
	"auth_sso_user_watermarks":  true,
	"auth_sso_retired_subjects": true,
	"sso_unit_rule_targets":     true,
	"org_deletions":             true,
}

var ssoOrder04AddedColumns = map[string]map[string]ssoColumnExpectation{
	"auth_mutation_guard": {
		"sequence": {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
	},
	"auth_sso_attempts": {
		"start_sequence": {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
	},
	"auth_sso_links": {
		"link_generation": {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
		"last_sequence":   {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
	},
	"auth_sso_audit_events": {
		"binding_revision":  {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
		"sequence":          {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
		"tenant_id":         {Type: "text", Nullable: false, Default: "''", HasDefault: true},
		"reason_code":       {Type: "text", Nullable: false, Default: "''", HasDefault: true},
		"source_ids_json":   {Type: "text", Nullable: false, Default: "'[]'", HasDefault: true},
		"role_changes_json": {Type: "text", Nullable: false, Default: "'{}'", HasDefault: true},
	},
	"auth_sso_bindings": {
		"suspended":              {Type: "boolean", Nullable: false, Default: "false", HasDefault: true},
		"pending_write_id":       {Type: "text", Nullable: false, Default: "''", HasDefault: true},
		"pending_write_revision": {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
	},
	"auth_sso_binding_revisions": {
		"slot_revision": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	},
	"sso_unit_link_authority": {
		"mapped_org_admin": {Type: "boolean", Nullable: false, Default: "false", HasDefault: true},
	},
}

func ssoOrder04AddedColumnsWithBase(base map[string]map[string]ssoColumnExpectation) map[string]map[string]ssoColumnExpectation {
	combined := make(map[string]map[string]ssoColumnExpectation, len(base)+len(ssoOrder04AddedColumns))
	for table, columns := range base {
		copied := make(map[string]ssoColumnExpectation, len(columns))
		for name, expectation := range columns {
			copied[name] = expectation
		}
		combined[table] = copied
	}
	for table, columns := range ssoOrder04AddedColumns {
		if combined[table] == nil {
			combined[table] = make(map[string]ssoColumnExpectation)
		}
		for name, expectation := range columns {
			combined[table][name] = expectation
		}
	}
	return combined
}

type ssoOrder04ColumnExpectation struct {
	Name            string
	Type            string
	Nullable        bool
	PrimaryKeyOrder int
	Default         string
	HasDefault      bool
}

type ssoOrder04TableExpectation struct {
	Columns     []ssoOrder04ColumnExpectation
	ForeignKeys []ssoForeignKeySchema
	Indexes     map[string]string
}

var ssoOrder04TableExpectations = map[string]ssoOrder04TableExpectation{
	"auth_sso_user_watermarks": {
		Columns: []ssoOrder04ColumnExpectation{
			{Name: "user_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "generation", Type: "bigint", Default: "0", HasDefault: true},
			{Name: "last_sequence", Type: "bigint", Default: "0", HasDefault: true},
		},
	},
	"auth_sso_retired_subjects": {
		Columns: []ssoOrder04ColumnExpectation{
			{Name: "binding_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "issuer", Type: "text", PrimaryKeyOrder: 2},
			{Name: "subject", Type: "text", PrimaryKeyOrder: 3},
			{Name: "retired_at", Type: "timestamp"},
		},
		ForeignKeys: []ssoForeignKeySchema{
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
		},
	},
	"sso_unit_rule_targets": {
		Columns: []ssoOrder04ColumnExpectation{
			{Name: "binding_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "rule_id", Type: "text", PrimaryKeyOrder: 2},
			{Name: "org_id", Type: "text"},
			{Name: "scope_kind", Type: "text"},
			{Name: "unit_id", Type: "text"},
			{Name: "binding_revision", Type: "bigint"},
		},
		ForeignKeys: []ssoForeignKeySchema{
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"unit_id"}, ReferencedTable: "org_units", ReferencedColumns: []string{"id"}, OnDelete: "RESTRICT"},
		},
		Indexes: map[string]string{
			"idx_sso_unit_rule_targets_unit": "unit_id",
			"idx_sso_unit_rule_targets_org":  "org_id",
		},
	},
	"org_deletions": {
		Columns: []ssoOrder04ColumnExpectation{
			{Name: "org_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "started_at", Type: "timestamp"},
			{Name: "updated_at", Type: "timestamp"},
		},
	},
}

const ssoOrder04AuditIndexName = "idx_auth_sso_audit_binding_sequence"
const ssoOrder04AuditIndexNormalized = "createindexidx_auth_sso_audit_binding_sequenceonauth_sso_audit_eventsbinding_id,sequence"

func normalizeOrder04Type(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch {
	case strings.Contains(normalized, "timestamp") || normalized == "datetime" || normalized == "timestamptz":
		return "timestamp"
	case normalized == "bigint" || normalized == "int8":
		return "bigint"
	case normalized == "integer" || normalized == "int" || normalized == "int4":
		return "integer"
	case normalized == "text" || strings.HasPrefix(normalized, "varchar") || strings.HasPrefix(normalized, "character varying"):
		return "text"
	case normalized == "boolean" || normalized == "bool":
		return "boolean"
	default:
		return normalized
	}
}

func validateSSOOrder04AddedTable(table string, data ssoTableData, engine string) error {
	expected, ok := ssoOrder04TableExpectations[table]
	if !ok {
		return fmt.Errorf("unclassified order 04 table %s", table)
	}
	if len(data.ColumnSchema) != len(expected.Columns) {
		return fmt.Errorf("table %s has %d columns, want %d", table, len(data.ColumnSchema), len(expected.Columns))
	}
	if len(data.Columns) != len(data.ColumnSchema) {
		return fmt.Errorf("table %s column metadata is incomplete", table)
	}
	for index, want := range expected.Columns {
		got := data.ColumnSchema[index]
		if got.Name != want.Name || data.Columns[index] != want.Name ||
			normalizeOrder04Type(got.Type) != want.Type || got.Nullable != want.Nullable ||
			got.PrimaryKeyOrder != want.PrimaryKeyOrder ||
			got.HasDefault != want.HasDefault || normalizeSSODefault(got.Default) != want.Default {
			return fmt.Errorf("table %s column %s has incompatible definition: %+v", table, want.Name, got)
		}
	}
	if err := validateOrder04Indexes(table, data.Indexes, expected.Indexes, engine); err != nil {
		return err
	}
	if err := compareSSOForeignKeySet(table, nil, data.ForeignKeys, expected.ForeignKeys); err != nil {
		return err
	}
	if len(data.Rows) != 0 {
		return fmt.Errorf("table %s is expected empty, found %d rows", table, len(data.Rows))
	}
	return nil
}

func validateOrder04Indexes(table string, actual []ssoIndexSchema, required map[string]string, engine string) error {
	byName := map[string]ssoIndexSchema{}
	for _, index := range actual {
		if _, duplicate := byName[index.Name]; duplicate {
			return fmt.Errorf("table %s repeats index %s", table, index.Name)
		}
		byName[index.Name] = index
	}
	for name, column := range required {
		index, ok := byName[name]
		if !ok {
			return fmt.Errorf("table %s is missing required index %s", table, name)
		}
		if index.Unique || index.Partial || !ssoOrder03IndexMatches(index.Definition, table, column) {
			return fmt.Errorf("table %s index %s has unexpected definition %q", table, name, index.Definition)
		}
	}
	primaryKeyIndexes := 0
	for name, index := range byName {
		if _, ok := required[name]; ok {
			continue
		}
		primaryKey := (engine == "sqlite" && strings.HasPrefix(name, "sqlite_autoindex_"+table+"_")) ||
			(engine == "postgres" && name == table+"_pkey")
		if !primaryKey {
			return fmt.Errorf("table %s has unexpected index %s", table, name)
		}
		if !index.Unique {
			return fmt.Errorf("table %s primary key index %s is not unique", table, name)
		}
		primaryKeyIndexes++
	}
	if primaryKeyIndexes != 1 {
		return fmt.Errorf("table %s primary key indexes = %d, want one", table, primaryKeyIndexes)
	}
	return nil
}

func validateSSOOrder04Marker(snapshot *ssoSnapshot, table string, want int) error {
	data, ok := snapshot.Tables[table]
	if !ok {
		return fmt.Errorf("marker table %s is missing", table)
	}
	if len(data.Rows) != 1 {
		return fmt.Errorf("marker table %s rows = %d, want one", table, len(data.Rows))
	}
	positions := map[string]int{}
	for index, name := range data.Columns {
		positions[name] = index
	}
	idPos, versionPos := positions["id"], positions["version"]
	if idPos >= len(data.Rows[0]) || versionPos >= len(data.Rows[0]) {
		return fmt.Errorf("marker table %s row is malformed", table)
	}
	wantVersion := fmt.Sprintf("%d", want)
	if data.Rows[0][idPos] != (ssoCellValue{Kind: "int", Value: "1"}) ||
		data.Rows[0][versionPos] != (ssoCellValue{Kind: "int", Value: wantVersion}) {
		return fmt.Errorf("marker table %s row = %+v, want id=1 version=%d", table, data.Rows[0], want)
	}
	return nil
}

func order04IndexAllowed(table string, index ssoIndexSchema) bool {
	return table == "auth_sso_audit_events" && index.Name == ssoOrder04AuditIndexName &&
		!index.Unique && !index.Partial &&
		normalizeSSOIndexDefinition(index.Definition) == ssoOrder04AuditIndexNormalized
}

func compareOrder04IndexSet(table string, expected, actual []ssoIndexSchema) error {
	want := make(map[string]ssoIndexSchema, len(expected))
	for _, index := range expected {
		want[index.Name] = index
	}
	got := make(map[string]ssoIndexSchema, len(actual))
	for _, index := range actual {
		got[index.Name] = index
	}
	for name, index := range want {
		if actualIndex, ok := got[name]; !ok || actualIndex != index {
			return fmt.Errorf("table %s index %s changed", table, name)
		}
	}
	for name, index := range got {
		if _, exists := want[name]; exists {
			continue
		}
		if !order04IndexAllowed(table, index) {
			return fmt.Errorf("table %s has unexpected index %s (%q)", table, name, index.Definition)
		}
	}
	if table == "auth_sso_audit_events" {
		index, ok := got[ssoOrder04AuditIndexName]
		if !ok {
			return fmt.Errorf("table %s is missing required index %s", table, ssoOrder04AuditIndexName)
		}
		if !order04IndexAllowed(table, index) {
			return fmt.Errorf("table %s index %s has unexpected definition %q", table, index.Name, index.Definition)
		}
	}
	return nil
}

func order04CellMatchesDefault(cell ssoCellValue, defaultValue string) bool {
	switch defaultValue {
	case "0":
		return cell.Kind == "int" && cell.Value == "0"
	case "1":
		return (cell.Kind == "int" && cell.Value == "1") || (cell.Kind == "bool" && cell.Value == "true")
	case "false":
		return (cell.Kind == "bool" && cell.Value == "false") || (cell.Kind == "int" && cell.Value == "0")
	case "true":
		return (cell.Kind == "bool" && cell.Value == "true") || (cell.Kind == "int" && cell.Value == "1")
	case "''":
		return cell.Kind == "string" && cell.Value == ""
	case "'[]'":
		return cell.Kind == "string" && cell.Value == "[]"
	case "'{}'":
		return cell.Kind == "string" && cell.Value == "{}"
	default:
		return false
	}
}

func checkOrder04AddedColumnValues(table string, actual ssoTableData, additions map[string]ssoColumnExpectation) error {
	positions := map[string]int{}
	for index, name := range actual.Columns {
		positions[name] = index
	}
	for column, expectation := range additions {
		position, ok := positions[column]
		if !ok {
			return fmt.Errorf("table %s is missing expected added column %s", table, column)
		}
		for rowIndex, row := range actual.Rows {
			if expectation.Backfill != "" {
				if row[position] != (ssoCellValue{Kind: "string", Value: expectation.Backfill}) {
					return fmt.Errorf("table %s row %d added column %s has value %+v, want backfill %q",
						table, rowIndex, column, row[position], expectation.Backfill)
				}
				continue
			}
			if expectation.Nullable && !expectation.HasDefault && row[position].Kind == "nil" {
				continue
			}
			if !order04CellMatchesDefault(row[position], expectation.Default) {
				return fmt.Errorf("table %s row %d added column %s has value %+v, want default %q",
					table, rowIndex, column, row[position], expectation.Default)
			}
		}
	}
	return nil
}

func compareSSOOrder04HistoricalToControl(historical, control *ssoSnapshot, historicalRevision, controlRevision string) error {
	if err := compareSSOOrder03HistoricalToControl(historical, control, historicalRevision, controlRevision); err != nil {
		return err
	}
	for _, table := range []string{"auth_sso_schema_version", "sso_unit_grant_schema_version"} {
		if _, ok := historical.Tables[table]; !ok {
			continue
		}
		if err := validateSSOOrder04Marker(historical, table, 1); err != nil {
			return fmt.Errorf("historical %w", err)
		}
		if err := validateSSOOrder04Marker(control, table, 1); err != nil {
			return fmt.Errorf("control %w", err)
		}
	}
	return nil
}

func compareSSOOrder04Snapshots(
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
	if err := compareSSOTableSet(expected.Tables, current.Tables, mergeSSOTableSets(ssoOrder04AddedTables, featureTables)); err != nil {
		return fmt.Errorf("added table set: %w", err)
	}
	for _, marker := range []string{"auth_sso_schema_version", "sso_unit_grant_schema_version"} {
		if err := validateSSOOrder04Marker(expected, marker, 1); err != nil {
			return fmt.Errorf("expected %w", err)
		}
	}
	authV3 := validateSSOOrder04Marker(current, "auth_sso_schema_version", 3) == nil
	if err := validateSSOOrder04Marker(current, "sso_unit_grant_schema_version", 2); err != nil {
		return err
	}
	if !authV3 {
		if err := validateSSOOrder04Marker(current, "auth_sso_schema_version", 2); err != nil {
			return err
		}
	}
	for name, expectedTable := range expected.Tables {
		actual, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("table %s was removed", name)
		}
		additions := mergeSSOColumnAdditions(ssoOrder04AddedColumns[name], featureColumns[name])
		if environmentSetupTokenColumnAdded(expectedTable, actual) {
			additions = mergeSSOColumnAdditions(additions, ssoEnvironmentSetupTokenColumns)
		}
		if authV3 {
			additions = mergeSSOColumnAdditions(additions, ssoOrder05CoverageColumn[name])
		}
		if err := compareSSOTableWithAdditionsIgnoringSchemaMarkers(name, expectedTable, actual, additions); err != nil {
			return err
		}
		if err := checkOrder04AddedColumnValues(name, actual, additions); err != nil {
			return err
		}
		compareIndexes := func(table string, expected, actual []ssoIndexSchema) error {
			return compareSSOCandidateIndexSet(table, expected, actual, current.Engine)
		}
		if name == "auth_sso_audit_events" {
			compareIndexes = compareOrder04IndexSet
		}
		if err := compareIndexes(name, expectedTable.Indexes, actual.Indexes); err != nil {
			return err
		}
		if err := compareSSOForeignKeySet(name, expectedTable.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return err
		}
	}
	for name := range ssoOrder04AddedTables {
		data, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("expected table %s is missing", name)
		}
		if err := validateSSOOrder04AddedTable(name, data, current.Engine); err != nil {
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

func testSSOOrder04Comparator(t *testing.T) {
	historical, control := ssoOrder04ComparisonFixture()
	candidate := ssoOrder04CandidateFixture(control, "candidate")
	require.NoError(t, compareSSOOrder04HistoricalToControl(historical, control, "prior", ssoUpgradeOrder04ControlRevision))
	require.NoError(t, compareSSOOrder04Snapshots(control, candidate, ssoUpgradeOrder04ControlRevision, "candidate", nil))

	t.Run("valid", func(t *testing.T) {
		require.NoError(t, compareSSOOrder04Snapshots(control, candidate, ssoUpgradeOrder04ControlRevision, "candidate", nil))
	})
	t.Run("existing-row-changed", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_bindings"]
		table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "changed"}
		mutated.Tables["auth_sso_bindings"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "original rows changed")
	})
	t.Run("unexpected-table", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		mutated.Tables["unexpected_order04_table"] = ssoTableData{}
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "added table set changed")
	})
	t.Run("missing-table", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		delete(mutated.Tables, "org_deletions")
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "added table set changed")
	})
	t.Run("environment setup tables are allowed only as a complete empty set", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		for _, name := range ssoEnvironmentSetupTableNames {
			mutated.Tables[name] = ssoTableData{}
		}
		require.NoError(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil))

		delete(mutated.Tables, ssoEnvironmentSetupTableNames[0])
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "is missing")

		mutated.Tables[ssoEnvironmentSetupTableNames[0]] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "unexpected"}}}}
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "must be empty")
	})
	t.Run("new full-startup table is allowed only when empty", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		mutated.Tables["github_workspace_connection_versions"] = ssoTableData{}
		require.NoError(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil))

		mutated.Tables["github_workspace_connection_versions"] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "unexpected"}}}}
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "new full-startup table github_workspace_connection_versions must be empty")
	})
	t.Run("unexpected-column", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_bindings"]
		table.Columns = append(table.Columns, "unexpected")
		table.ColumnSchema = append(table.ColumnSchema, ssoColumnSchema{Name: "unexpected", Type: "TEXT"})
		for index := range table.Rows {
			table.Rows[index] = append(table.Rows[index], ssoCellValue{Kind: "nil"})
		}
		mutated.Tables["auth_sso_bindings"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "columns changed")
	})
	t.Run("wrong-default", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_bindings"]
		for index, column := range table.ColumnSchema {
			if column.Name == "suspended" {
				table.ColumnSchema[index].Default = "TRUE"
			}
		}
		mutated.Tables["auth_sso_bindings"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "unexpected definition")
	})
	t.Run("wrong-backfill", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_audit_events"]
		for index, column := range table.Columns {
			if column == "tenant_id" {
				table.Rows[0][index] = ssoCellValue{Kind: "string", Value: "wrong"}
			}
		}
		mutated.Tables["auth_sso_audit_events"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "added column tenant_id has value")
	})
	t.Run("missing-index", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_rule_targets"]
		kept := table.Indexes[:0]
		for _, index := range table.Indexes {
			if index.Name != "idx_sso_unit_rule_targets_unit" {
				kept = append(kept, index)
			}
		}
		table.Indexes = kept
		mutated.Tables["sso_unit_rule_targets"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "missing required index")
	})
	t.Run("missing-audit-index", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_audit_events"]
		kept := table.Indexes[:0]
		for _, index := range table.Indexes {
			if index.Name != ssoOrder04AuditIndexName {
				kept = append(kept, index)
			}
		}
		table.Indexes = kept
		mutated.Tables["auth_sso_audit_events"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "missing required index")
	})
	t.Run("unexpected-index", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_rule_targets"]
		table.Indexes = append(table.Indexes, ssoIndexSchema{Name: "idx_unexpected", Definition: "CREATE INDEX idx_unexpected ON sso_unit_rule_targets(role)"})
		mutated.Tables["sso_unit_rule_targets"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "unexpected index")
	})
	t.Run("foreign-key", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_rule_targets"]
		table.ForeignKeys[1].OnDelete = "CASCADE"
		mutated.Tables["sso_unit_rule_targets"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "foreign key")
	})
	t.Run("populated-new-table", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["org_deletions"]
		table.Rows = append(table.Rows, []ssoCellValue{{Kind: "string", Value: "org-a"}})
		mutated.Tables["org_deletions"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "expected empty")
	})
	t.Run("auth-marker-value", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_schema_version"]
		table.Rows[0][1] = ssoCellValue{Kind: "int", Value: "1"}
		mutated.Tables["auth_sso_schema_version"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "auth_sso_schema_version")
	})
	t.Run("orgunit-marker-value", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grant_schema_version"]
		table.Rows[0][1] = ssoCellValue{Kind: "int", Value: "1"}
		mutated.Tables["sso_unit_grant_schema_version"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "sso_unit_grant_schema_version")
	})
	t.Run("wrong-outer-version", func(t *testing.T) {
		mutated := ssoOrder04CandidateFixture(control, "candidate")
		table := mutated.Tables["kandev_meta"]
		table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "other"}
		mutated.Tables["kandev_meta"] = table
		require.ErrorContains(t, compareSSOOrder04Snapshots(control, mutated, ssoUpgradeOrder04ControlRevision, "candidate", nil), "schema marker")
	})
	t.Run("control-difference", func(t *testing.T) {
		mutated := cloneSSOSnapshot(control)
		table := mutated.Tables["auth_sso_bindings"]
		table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "changed"}
		mutated.Tables["auth_sso_bindings"] = table
		require.ErrorContains(t, compareSSOOrder04HistoricalToControl(historical, mutated, "prior", ssoUpgradeOrder04ControlRevision), "original rows changed")
	})
}

func TestSSOOrder04StrictRollbackComparisonPreservesUnrelatedSchemaMarker(t *testing.T) {
	_, baseline := ssoOrder04ComparisonFixture()
	require.NoError(t, compareSSOOrder04RollbackTables(baseline, cloneSSOSnapshot(baseline), "auth_sso_schema_version"))
	mutated := cloneSSOSnapshot(baseline)
	table := mutated.Tables["sso_unit_grant_schema_version"]
	table.Rows = nil
	mutated.Tables["sso_unit_grant_schema_version"] = table
	require.ErrorContains(t,
		compareSSOOrder04RollbackTables(baseline, mutated, "auth_sso_schema_version"),
		"original rows changed")
}

func ssoOrder04ComparisonFixture() (*ssoSnapshot, *ssoSnapshot) {
	historical := &ssoSnapshot{Engine: "sqlite", Tables: map[string]ssoTableData{
		"kandev_meta": {
			Columns: []string{"key", "value"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "key", Type: "TEXT", Nullable: false},
				{Name: "value", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "kandev_version"}, {Kind: "string", Value: "prior"}}},
		},
		"auth_sso_schema_version": {
			Columns:      []string{"id", "version"},
			ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1}, {Name: "version", Type: "INTEGER", Nullable: false}},
			Rows:         [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "int", Value: "1"}}},
		},
		"sso_unit_grant_schema_version": {
			Columns:      []string{"id", "version"},
			ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1}, {Name: "version", Type: "INTEGER", Nullable: false}},
			Rows:         [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "int", Value: "1"}}},
		},
		"auth_mutation_guard": {
			Columns:      []string{"id"},
			ColumnSchema: []ssoColumnSchema{{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1}},
			Rows:         [][]ssoCellValue{{{Kind: "int", Value: "1"}}},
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
		"auth_sso_links": {
			Columns: []string{"id", "binding_id", "user_id"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "binding_id", Type: "TEXT", Nullable: false},
				{Name: "user_id", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "link-1"}, {Kind: "string", Value: "binding-1"}, {Kind: "string", Value: "user-1"}}},
		},
		"auth_sso_attempts": {
			Columns: []string{"id", "binding_id"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "binding_id", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "attempt-1"}, {Kind: "string", Value: "binding-1"}}},
		},
		"auth_sso_audit_events": {
			Columns: []string{"id", "outcome"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "outcome", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "audit-1"}, {Kind: "string", Value: "success"}}},
		},
		"auth_sso_binding_revisions": {
			Columns: []string{"binding_id", "revision"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "binding_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "revision", Type: "BIGINT", Nullable: false, PrimaryKeyOrder: 2},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "binding-1"}, {Kind: "int", Value: "1"}}},
		},
		"sso_unit_link_authority": {
			Columns: []string{"link_id", "binding_id", "binding_revision", "verified_at", "valid_until", "link_generation", "user_generation"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "link_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "binding_id", Type: "TEXT", Nullable: false},
				{Name: "binding_revision", Type: "BIGINT", Nullable: false},
				{Name: "verified_at", Type: "DATETIME", Nullable: false},
				{Name: "valid_until", Type: "DATETIME", Nullable: true},
				{Name: "link_generation", Type: "BIGINT", Nullable: false},
				{Name: "user_generation", Type: "BIGINT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "link-1"}, {Kind: "string", Value: "binding-1"}, {Kind: "int", Value: "1"},
				{Kind: "time", Value: "2026-12-01T00:00:00Z"}, {Kind: "time", Value: "2026-12-01T08:00:00Z"},
				{Kind: "int", Value: "1"}, {Kind: "int", Value: "1"},
			}},
		},
	}, Files: map[string]string{"config.yaml": "mode:600:hash"}}
	control := cloneSSOSnapshot(historical)
	meta := control.Tables["kandev_meta"]
	meta.Rows[0][1] = ssoCellValue{Kind: "string", Value: ssoUpgradeOrder04ControlRevision}
	control.Tables["kandev_meta"] = meta
	return historical, control
}

func ssoOrder04CandidateFixture(control *ssoSnapshot, revision string) *ssoSnapshot {
	candidate := cloneSSOSnapshot(control)
	meta := candidate.Tables["kandev_meta"]
	meta.Rows[0][1] = ssoCellValue{Kind: "string", Value: revision}
	candidate.Tables["kandev_meta"] = meta
	appendOrder04AddedColumns(candidate)
	appendOrder04AuditIndex(candidate)
	for _, table := range []string{"auth_sso_schema_version", "sso_unit_grant_schema_version"} {
		data := candidate.Tables[table]
		data.Rows[0][1] = ssoCellValue{Kind: "int", Value: "2"}
		candidate.Tables[table] = data
	}
	appendOrder04AddedTables(candidate)
	return candidate
}

func appendOrder04AddedColumns(candidate *ssoSnapshot) {
	for table, columns := range ssoOrder04AddedColumns {
		data := candidate.Tables[table]
		for _, name := range order04ColumnOrder(table) {
			expectation := columns[name]
			data.Columns = append(data.Columns, name)
			data.ColumnSchema = append(data.ColumnSchema, ssoColumnSchema{
				Name: name, Type: strings.ToUpper(expectation.Type), Nullable: expectation.Nullable,
				Default: expectation.Default, HasDefault: expectation.HasDefault,
			})
			value := order04DefaultCell(expectation.Default)
			for index := range data.Rows {
				data.Rows[index] = append(data.Rows[index], value)
			}
		}
		candidate.Tables[table] = data
	}
}

func appendOrder04AuditIndex(candidate *ssoSnapshot) {
	audit := candidate.Tables["auth_sso_audit_events"]
	audit.Indexes = append(audit.Indexes, ssoIndexSchema{
		Name:       ssoOrder04AuditIndexName,
		Definition: "CREATE INDEX " + ssoOrder04AuditIndexName + " ON auth_sso_audit_events(binding_id, sequence)",
	})
	candidate.Tables["auth_sso_audit_events"] = audit
}

func appendOrder04AddedTables(candidate *ssoSnapshot) {
	for name := range ssoOrder04TableExpectations {
		candidate.Tables[name] = order04AddedTableData(name, candidate.Engine)
	}
}

func order04AddedTableData(name, engine string) ssoTableData {
	expectation := ssoOrder04TableExpectations[name]
	columns := make([]string, len(expectation.Columns))
	schemas := make([]ssoColumnSchema, len(expectation.Columns))
	for index, column := range expectation.Columns {
		columns[index] = column.Name
		schemas[index] = ssoColumnSchema{
			Name: column.Name, Type: strings.ToUpper(column.Type),
			Nullable: column.Nullable, PrimaryKeyOrder: column.PrimaryKeyOrder,
			Default: column.Default, HasDefault: column.HasDefault,
		}
	}
	indexes := make([]ssoIndexSchema, 0, len(expectation.Indexes)+1)
	for indexName, column := range expectation.Indexes {
		indexes = append(indexes, ssoIndexSchema{
			Name: indexName, Definition: "CREATE INDEX " + indexName + " ON " + name + "(" + column + ")",
		})
	}
	if len(expectation.Columns) > 0 && expectation.Columns[0].PrimaryKeyOrder == 1 {
		if engine == "sqlite" {
			indexes = append(indexes, ssoIndexSchema{Name: "sqlite_autoindex_" + name + "_1", Unique: true})
		} else {
			indexes = append(indexes, ssoIndexSchema{Name: name + "_pkey", Unique: true})
		}
	}
	foreignKeys := make([]ssoForeignKeySchema, 0, len(expectation.ForeignKeys))
	for index, key := range expectation.ForeignKeys {
		foreignKeys = append(foreignKeys, ssoForeignKeySchema{
			Name: fmt.Sprintf("%s_fk_%d", name, index), Columns: key.Columns,
			ReferencedTable: key.ReferencedTable, ReferencedColumns: key.ReferencedColumns,
			OnUpdate: "NO ACTION", OnDelete: key.OnDelete, Match: "NONE",
		})
	}
	return ssoTableData{
		Columns: columns, ColumnSchema: schemas, Indexes: indexes, ForeignKeys: foreignKeys,
		Rows: [][]ssoCellValue{},
	}
}

func order04ColumnOrder(table string) []string {
	switch table {
	case "auth_mutation_guard":
		return []string{"sequence"}
	case "auth_sso_attempts":
		return []string{"start_sequence"}
	case "auth_sso_links":
		return []string{"link_generation", "last_sequence"}
	case "auth_sso_audit_events":
		return []string{"binding_revision", "sequence", "tenant_id", "reason_code", "source_ids_json", "role_changes_json"}
	case "auth_sso_bindings":
		return []string{"suspended", "pending_write_id", "pending_write_revision"}
	case "auth_sso_binding_revisions":
		return []string{"slot_revision"}
	case "sso_unit_link_authority":
		return []string{"mapped_org_admin"}
	default:
		return nil
	}
}

func order04DefaultCell(defaultValue string) ssoCellValue {
	switch defaultValue {
	case "0":
		return ssoCellValue{Kind: "int", Value: "0"}
	case "false":
		return ssoCellValue{Kind: "bool", Value: "false"}
	case "''":
		return ssoCellValue{Kind: "string", Value: ""}
	case "'[]'":
		return ssoCellValue{Kind: "string", Value: "[]"}
	case "'{}'":
		return ssoCellValue{Kind: "string", Value: "{}"}
	default:
		return ssoCellValue{Kind: "nil"}
	}
}
