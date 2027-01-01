package backendapp

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var ssoOrder03AddedTables = map[string]bool{
	"sso_unit_grant_schema_version":   true,
	"sso_unit_grants":                 true,
	"sso_unit_link_authority":         true,
	"sso_unit_user_grant_generations": true,
	"auth_sso_user_watermarks":        true,
	"auth_sso_retired_subjects":       true,
	"sso_unit_rule_targets":           true,
	"org_deletions":                   true,
}

func assertSSOOrder03TablesComplete(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	var count, version int
	require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM sso_unit_grant_schema_version`))
	require.Equal(t, 1, count)
	require.NoError(t, raw.Get(&version, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`))
	require.Equal(t, 1, version)
	for _, table := range []string{
		"sso_unit_grants", "sso_unit_link_authority", "sso_unit_user_grant_generations",
		"org_deletions",
	} {
		var exists int
		if target.engine == "sqlite" {
			require.NoError(t, raw.Get(&exists, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table))
		} else {
			require.NoError(t, raw.Get(&exists, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`, table))
		}
		require.Equal(t, 1, exists, table)
		var rows int
		require.NoError(t, raw.Get(&rows, "SELECT COUNT(*) FROM "+table), table)
		require.Zero(t, rows, table)
	}
	snapshot := target.snapshot(t)
	require.NotContains(t, snapshot.Tables, "sso_unit_rule_targets")
	require.NotContains(t, snapshot.Tables["sso_unit_link_authority"].Columns, "mapped_org_admin")
}

type ssoOrder03ColumnExpectation struct {
	Name            string
	Type            string
	Nullable        bool
	PrimaryKeyOrder int
	Default         string
	HasDefault      bool
}

type ssoOrder03TableExpectation struct {
	Columns     []ssoOrder03ColumnExpectation
	ForeignKeys []ssoForeignKeySchema
	Indexes     map[string]string
	Empty       bool
	Marker      bool
}

var ssoOrder03TableExpectations = map[string]ssoOrder03TableExpectation{
	"sso_unit_grant_schema_version": {
		Columns: []ssoOrder03ColumnExpectation{
			{Name: "id", Type: "integer", PrimaryKeyOrder: 1},
			{Name: "version", Type: "integer"},
		},
		Marker: true,
	},
	"sso_unit_grants": {
		Columns: []ssoOrder03ColumnExpectation{
			{Name: "binding_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "link_id", Type: "text", PrimaryKeyOrder: 2},
			{Name: "rule_id", Type: "text", PrimaryKeyOrder: 3},
			{Name: "user_id", Type: "text"},
			{Name: "org_id", Type: "text"},
			{Name: "scope_kind", Type: "text"},
			{Name: "unit_id", Type: "text"},
			{Name: "role", Type: "text"},
			{Name: "binding_revision", Type: "bigint"},
			{Name: "link_generation", Type: "bigint"},
		},
		ForeignKeys: []ssoForeignKeySchema{
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"link_id"}, ReferencedTable: "auth_sso_links", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"user_id"}, ReferencedTable: "users", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"unit_id"}, ReferencedTable: "org_units", ReferencedColumns: []string{"id"}, OnDelete: "RESTRICT"},
		},
		Indexes: map[string]string{
			"idx_sso_unit_grants_user": "user_id",
			"idx_sso_unit_grants_unit": "unit_id",
		},
		Empty: true,
	},
	"sso_unit_link_authority": {
		Columns: []ssoOrder03ColumnExpectation{
			{Name: "link_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "binding_id", Type: "text"},
			{Name: "binding_revision", Type: "bigint"},
			{Name: "verified_at", Type: "timestamp"},
			{Name: "valid_until", Type: "timestamp", Nullable: true},
			{Name: "link_generation", Type: "bigint"},
			{Name: "user_generation", Type: "bigint"},
			{Name: "mapped_org_admin", Type: "boolean", Default: "false", HasDefault: true},
		},
		ForeignKeys: []ssoForeignKeySchema{
			{Columns: []string{"link_id"}, ReferencedTable: "auth_sso_links", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
			{Columns: []string{"binding_id"}, ReferencedTable: "auth_sso_bindings", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
		},
		Empty: true,
	},
	"sso_unit_user_grant_generations": {
		Columns: []ssoOrder03ColumnExpectation{
			{Name: "user_id", Type: "text", PrimaryKeyOrder: 1},
			{Name: "generation", Type: "bigint"},
		},
		ForeignKeys: []ssoForeignKeySchema{
			{Columns: []string{"user_id"}, ReferencedTable: "users", ReferencedColumns: []string{"id"}, OnDelete: "CASCADE"},
		},
		Empty: true,
	},
}

func compareSSOOrder03HistoricalToControl(historical, control *ssoSnapshot, historicalRevision, controlRevision string) error {
	return compareSSOOrder03Snapshots(historical, control, historicalRevision, controlRevision, nil, nil)
}

func compareSSOOrder03Snapshots(
	expected, current *ssoSnapshot, expectedRevision, currentRevision string,
	addedTables map[string]bool, allowedExtraFiles map[string]bool,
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
	fullTables, fullColumns, err := ssoOrder03FullStartupAdditions(expected, current)
	if err != nil {
		return err
	}
	featureTables, featureColumns, err := ssoCandidateFeatureAdditions(expected, current)
	if err != nil {
		return err
	}
	expected, err = ssoExpectedCandidateTemplateSnapshot(expected, current, expectedRevision, featureTables)
	if err != nil {
		return err
	}
	if err := compareSSOTableSet(expected.Tables, current.Tables, mergeSSOTableSets(addedTables, fullTables, featureTables)); err != nil {
		return fmt.Errorf("added table set: %w", err)
	}
	authV2 := order03AuthSchemaV2(current)
	authV3 := order03AuthSchemaV3(current)
	orgunitV2 := order03OrgunitSchemaV2(current)
	for name, expectedTable := range expected.Tables {
		actual, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("table %s was removed", name)
		}
		allowed := map[string]ssoColumnExpectation{}
		for column, expectation := range fullColumns[name] {
			allowed[column] = expectation
		}
		if authV2 {
			for column, expectation := range ssoOrder04AddedColumns[name] {
				if strings.HasPrefix(name, "auth_") {
					allowed[column] = expectation
				}
			}
		}
		if authV3 {
			for column, expectation := range ssoOrder05CoverageColumn[name] {
				allowed[column] = expectation
			}
		}
		if orgunitV2 {
			for column, expectation := range ssoOrder04AddedColumns[name] {
				if name == "sso_unit_link_authority" {
					allowed[column] = expectation
				}
			}
		}
		allowed = mergeSSOColumnAdditions(allowed, featureColumns[name])
		if err := compareSSOTableWithAdditionsIgnoringSchemaMarkers(name, expectedTable, actual, allowed); err != nil {
			return err
		}
		if err := checkOrder04AddedColumnValues(name, actual, allowed); err != nil {
			return err
		}
		if name == "auth_sso_audit_events" && authV2 {
			if err := compareOrder04IndexSet(name, expectedTable.Indexes, actual.Indexes); err != nil {
				return err
			}
		} else if err := compareSSOCandidateIndexSet(name, expectedTable.Indexes, actual.Indexes, current.Engine); err != nil {
			return err
		}
		if err := compareSSOForeignKeySet(name, expectedTable.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return err
		}
	}
	for name := range addedTables {
		data, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("expected table %s is missing", name)
		}
		if err := validateSSOOrder03AddedTable(name, data, current.Engine); err != nil {
			return err
		}
	}
	for _, marker := range []string{"auth_sso_schema_version", "sso_unit_grant_schema_version"} {
		if _, ok := expected.Tables[marker]; ok {
			if err := validateSSOOrder04Marker(expected, marker, 1); err != nil {
				return fmt.Errorf("expected %w", err)
			}
		}
	}
	if _, ok := current.Tables["auth_sso_schema_version"]; ok {
		want := 1
		if authV2 {
			want = 2
		}
		if authV3 {
			want = 3
		}
		if err := validateSSOOrder04Marker(current, "auth_sso_schema_version", want); err != nil {
			return err
		}
	}
	if _, ok := current.Tables["sso_unit_grant_schema_version"]; ok {
		want := 1
		if orgunitV2 {
			want = 2
		}
		if err := validateSSOOrder04Marker(current, "sso_unit_grant_schema_version", want); err != nil {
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

func validateSSOOrder03AddedTable(table string, data ssoTableData, engine string) error {
	return validateSSOGrantTable(table, data, engine, "2")
}

func validateSSOGrantTable(table string, data ssoTableData, engine, version string) error {
	if _, ok := ssoOrder04TableExpectations[table]; ok {
		return validateSSOOrder04AddedTable(table, data, engine)
	}
	expected, ok := ssoOrder03TableExpectations[table]
	if !ok {
		return fmt.Errorf("unclassified order 03 table %s", table)
	}
	if version == "1" && table == "sso_unit_link_authority" {
		expected.Columns = expected.Columns[:len(expected.Columns)-1]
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
			normalizeSSOOrder03Type(got.Type) != want.Type || got.Nullable != want.Nullable ||
			got.PrimaryKeyOrder != want.PrimaryKeyOrder ||
			got.HasDefault != want.HasDefault || normalizeSSODefault(got.Default) != want.Default {
			return fmt.Errorf("table %s column %s has incompatible definition: %+v", table, want.Name, got)
		}
	}
	if err := validateSSOOrder03Indexes(table, data.Indexes, expected.Indexes, engine); err != nil {
		return err
	}
	if err := compareSSOForeignKeySet(table, nil, data.ForeignKeys, expected.ForeignKeys); err != nil {
		return err
	}
	if expected.Empty && len(data.Rows) != 0 {
		return fmt.Errorf("table %s is expected empty, found %d rows", table, len(data.Rows))
	}
	if expected.Marker {
		if err := validateSSOOrder03Marker(table, data, version); err != nil {
			return err
		}
	}
	return nil
}

func validateSSOOrder03Indexes(table string, actual []ssoIndexSchema, required map[string]string, engine string) error {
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
	for name, index := range byName {
		if _, ok := required[name]; ok {
			continue
		}
		primaryKey := (engine == "sqlite" && strings.HasPrefix(name, "sqlite_autoindex_")) ||
			(engine == "postgres" && name == table+"_pkey")
		if !primaryKey {
			return fmt.Errorf("table %s has unexpected index %s", table, name)
		}
		if !index.Unique {
			return fmt.Errorf("table %s primary key index %s is not unique", table, name)
		}
	}
	return nil
}

func validateSSOOrder03Marker(table string, data ssoTableData, want string) error {
	if len(data.Rows) != 1 {
		return fmt.Errorf("table %s schema version marker rows = %d, want one", table, len(data.Rows))
	}
	positions := map[string]int{}
	for index, name := range data.Columns {
		positions[name] = index
	}
	id, version := positions["id"], positions["version"]
	if len(data.Rows[0]) <= id || len(data.Rows[0]) <= version {
		return fmt.Errorf("table %s marker row is malformed", table)
	}
	if data.Rows[0][id] != (ssoCellValue{Kind: "int", Value: "1"}) ||
		data.Rows[0][version] != (ssoCellValue{Kind: "int", Value: want}) {
		return fmt.Errorf("table %s schema version marker row is %+v, want id=1 version=%s", table, data.Rows[0], want)
	}
	return nil
}

func normalizeSSOOrder03Type(value string) string {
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
	default:
		return normalized
	}
}

const ssoOrder03IndexIdentifierPattern = `(?:"(?:[^"]|"")*"|` + "`(?:[^`]|``)*`" + `|\[[^\]]*\]|[A-Za-z_][A-Za-z0-9_$]*)`

var ssoOrder03IndexDefinitionPattern = regexp.MustCompile(
	`(?is)^\s*CREATE\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?` +
		ssoOrder03IndexIdentifierPattern + `\s+ON\s+(?:` +
		ssoOrder03IndexIdentifierPattern + `\s*\.\s*)?(?P<table>` +
		ssoOrder03IndexIdentifierPattern + `)(?:\s+USING\s+(?P<using>` +
		ssoOrder03IndexIdentifierPattern + `))?\s*\(\s*(?P<column>` +
		ssoOrder03IndexIdentifierPattern + `)\s*\)\s*;?\s*$`,
)

func ssoOrder03IndexMatches(definition, table, column string) bool {
	match := ssoOrder03IndexDefinitionPattern.FindStringSubmatch(definition)
	if match == nil {
		return false
	}
	using := match[ssoOrder03IndexDefinitionPattern.SubexpIndex("using")]
	if using != "" && !ssoOrder03IndexIdentifierEqual(using, "btree") {
		return false
	}
	return ssoOrder03IndexIdentifierEqual(match[ssoOrder03IndexDefinitionPattern.SubexpIndex("table")], table) &&
		ssoOrder03IndexIdentifierEqual(match[ssoOrder03IndexDefinitionPattern.SubexpIndex("column")], column)
}

func ssoOrder03IndexIdentifierEqual(raw, want string) bool {
	switch {
	case len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"':
		return strings.ReplaceAll(raw[1:len(raw)-1], `""`, `"`) == want
	case len(raw) >= 2 && raw[0] == '`' && raw[len(raw)-1] == '`':
		return strings.ReplaceAll(raw[1:len(raw)-1], "``", "`") == want
	case len(raw) >= 2 && raw[0] == '[' && raw[len(raw)-1] == ']':
		return raw[1:len(raw)-1] == want
	default:
		return strings.EqualFold(raw, want)
	}
}

func testSSOOrder03Comparator(t *testing.T) {
	t.Helper()
	historical, control := ssoOrder03ComparisonFixture()
	candidate := ssoOrder03CandidateFixture(control, "candidate")
	require.NoError(t, compareSSOOrder03HistoricalToControl(historical, control, "prior", ssoUpgradeOrder03ControlRevision))
	require.NoError(t, compareSSOOrder03Snapshots(control, candidate, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil))

	t.Run("valid", func(t *testing.T) {
		require.NoError(t, compareSSOOrder03Snapshots(control, candidate, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil))
	})
	t.Run("existing-manual-role", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["unit_members"]
		table.Rows[0][2] = ssoCellValue{Kind: "string", Value: "maintainer"}
		mutated.Tables["unit_members"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "original rows changed")
	})
	t.Run("credential-result", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sessions"]
		table.Rows[0][2] = ssoCellValue{Kind: "string", Value: "sso"}
		mutated.Tables["auth_sessions"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "original rows changed")
	})
	t.Run("access-result", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["workspace_members"]
		table.Rows[0][2] = ssoCellValue{Kind: "string", Value: "collaborator"}
		mutated.Tables["workspace_members"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "original rows changed")
	})
	t.Run("mode", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["auth_sso_mode"]
		table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "active"}
		mutated.Tables["auth_sso_mode"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "original rows changed")
	})
	t.Run("grant-emptiness", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grants"]
		table.Rows = append(table.Rows, []ssoCellValue{{Kind: "string", Value: "unexpected"}})
		mutated.Tables["sso_unit_grants"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "expected empty")
	})
	t.Run("unexpected-schema", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		mutated.Tables["unexpected_order03_table"] = ssoTableData{}
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "added table set changed")
	})
	t.Run("missing-grant-table", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		delete(mutated.Tables, "sso_unit_user_grant_generations")
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "added table set changed")
	})
	t.Run("marker-value", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grant_schema_version"]
		table.Rows[0][1] = ssoCellValue{Kind: "int", Value: "3"}
		mutated.Tables["sso_unit_grant_schema_version"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "schema version marker row")
	})
	t.Run("wrong-outer-version", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["kandev_meta"]
		table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "other"}
		mutated.Tables["kandev_meta"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "schema marker")
	})
	t.Run("grant-column-type", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grants"]
		table.ColumnSchema[7].Type = "INTEGER"
		mutated.Tables["sso_unit_grants"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "incompatible definition")
	})
	t.Run("grant-foreign-key", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grants"]
		table.ForeignKeys[3].OnDelete = "CASCADE"
		mutated.Tables["sso_unit_grants"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "foreign key")
	})
	t.Run("missing-grant-index", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grants"]
		kept := table.Indexes[:0]
		for _, index := range table.Indexes {
			if index.Name != "idx_sso_unit_grants_user" {
				kept = append(kept, index)
			}
		}
		table.Indexes = kept
		mutated.Tables["sso_unit_grants"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "missing required index")
	})
	t.Run("unexpected-grant-index", func(t *testing.T) {
		mutated := ssoOrder03CandidateFixture(control, "candidate")
		table := mutated.Tables["sso_unit_grants"]
		table.Indexes = append(table.Indexes, ssoIndexSchema{
			Name: "idx_unexpected", Definition: "CREATE INDEX idx_unexpected ON sso_unit_grants(role)",
		})
		mutated.Tables["sso_unit_grants"] = table
		require.ErrorContains(t, compareSSOOrder03Snapshots(control, mutated, ssoUpgradeOrder03ControlRevision, "candidate", ssoOrder03AddedTables, nil), "unexpected index")
	})
	t.Run("control-difference", func(t *testing.T) {
		mutated := cloneSSOSnapshot(control)
		table := mutated.Tables["unit_members"]
		table.Rows[0][2] = ssoCellValue{Kind: "string", Value: "maintainer"}
		mutated.Tables["unit_members"] = table
		require.ErrorContains(t, compareSSOOrder03HistoricalToControl(historical, mutated, "prior", ssoUpgradeOrder03ControlRevision), "original rows changed")
	})
}

func ssoOrder03ComparisonFixture() (*ssoSnapshot, *ssoSnapshot) {
	historical := &ssoSnapshot{Engine: "sqlite", Tables: map[string]ssoTableData{
		"kandev_meta": {
			Columns: []string{"key", "value"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "key", Type: "TEXT", Nullable: false},
				{Name: "value", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{{Kind: "string", Value: "kandev_version"}, {Kind: "string", Value: "prior"}}},
		},
		"auth_sso_mode": {
			Columns: []string{"id", "mode", "revision"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "mode", Type: "TEXT", Nullable: false},
				{Name: "revision", Type: "BIGINT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{
				{Kind: "int", Value: "1"},
				{Kind: "string", Value: "legacy"},
				{Kind: "int", Value: "1"},
			}},
		},
		"unit_members": {
			Columns: []string{"unit_id", "user_id", "role"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "unit_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "user_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 2},
				{Name: "role", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "unit-a"},
				{Kind: "string", Value: "member"},
				{Kind: "string", Value: "viewer"},
			}},
		},
		"auth_sessions": {
			Columns: []string{"id", "user_id", "credential_provenance"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "user_id", Type: "TEXT", Nullable: false},
				{Name: "credential_provenance", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "session-1"},
				{Kind: "string", Value: "admin"},
				{Kind: "string", Value: "legacy"},
			}},
		},
		"workspace_members": {
			Columns: []string{"workspace_id", "user_id", "role"},
			ColumnSchema: []ssoColumnSchema{
				{Name: "workspace_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
				{Name: "user_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 2},
				{Name: "role", Type: "TEXT", Nullable: false},
			},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "workspace-a"},
				{Kind: "string", Value: "member"},
				{Kind: "string", Value: "viewer"},
			}},
		},
	}, Files: map[string]string{"config.yaml": "mode:600:hash"}}
	control := cloneSSOSnapshot(historical)
	table := control.Tables["kandev_meta"]
	table.Rows[0][1] = ssoCellValue{Kind: "string", Value: ssoUpgradeOrder03ControlRevision}
	control.Tables["kandev_meta"] = table
	return historical, control
}

func ssoOrder03CandidateFixture(control *ssoSnapshot, revision string) *ssoSnapshot {
	candidate := cloneSSOSnapshot(control)
	meta := candidate.Tables["kandev_meta"]
	meta.Rows[0][1] = ssoCellValue{Kind: "string", Value: revision}
	candidate.Tables["kandev_meta"] = meta
	for name, expectation := range ssoOrder03TableExpectations {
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
			if candidate.Engine == "sqlite" {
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
		rows := [][]ssoCellValue{}
		if expectation.Marker {
			rows = [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "int", Value: "2"}}}
		}
		candidate.Tables[name] = ssoTableData{
			Columns: columns, ColumnSchema: schemas, Indexes: indexes, ForeignKeys: foreignKeys, Rows: rows,
		}
	}
	appendOrder04AddedTables(candidate)
	return candidate
}

func order03AuthSchemaV2(snapshot *ssoSnapshot) bool {
	if validateSSOOrder04Marker(snapshot, "auth_sso_schema_version", 3) == nil {
		return true
	}
	if _, ok := snapshot.Tables["auth_sso_user_watermarks"]; ok {
		return true
	}
	return validateSSOOrder04Marker(snapshot, "auth_sso_schema_version", 2) == nil
}

func order03AuthSchemaV3(snapshot *ssoSnapshot) bool {
	return validateSSOOrder04Marker(snapshot, "auth_sso_schema_version", 3) == nil
}

func order03OrgunitSchemaV2(snapshot *ssoSnapshot) bool {
	if _, ok := snapshot.Tables["sso_unit_rule_targets"]; ok {
		return true
	}
	return validateSSOOrder04Marker(snapshot, "sso_unit_grant_schema_version", 2) == nil
}

func TestSSOOrder03IndexMatches(t *testing.T) {
	cases := []struct {
		name, definition, table, column string
		want                            bool
	}{
		{"sqlite", "CREATE INDEX idx_sso_unit_grants_user ON sso_unit_grants(user_id)", "sso_unit_grants", "user_id", true},
		{"sqlite-if-not-exists", "CREATE INDEX IF NOT EXISTS idx_sso_unit_grants_user ON sso_unit_grants (user_id)", "sso_unit_grants", "user_id", true},
		{"sqlite-quoted", `CREATE INDEX "idx_sso_unit_grants_user" ON "sso_unit_grants" ("user_id")`, "sso_unit_grants", "user_id", true},
		{"sqlite-bracket", "CREATE INDEX [idx_sso_unit_grants_user] ON [sso_unit_grants] ([user_id])", "sso_unit_grants", "user_id", true},
		{"sqlite-schema", "CREATE INDEX idx ON tenant_one.sso_unit_grants(user_id)", "sso_unit_grants", "user_id", true},
		{"postgres-public", "CREATE INDEX idx_sso_unit_grants_user ON public.sso_unit_grants USING btree (user_id)", "sso_unit_grants", "user_id", true},
		{"postgres-non-public", "CREATE INDEX idx_sso_unit_grants_user ON tenant_one.sso_unit_grants USING btree (user_id)", "sso_unit_grants", "user_id", true},
		{"postgres-quoted", `CREATE INDEX "idx_sso_unit_grants_user" ON "tenant_one"."sso_unit_grants" USING btree ("user_id")`, "sso_unit_grants", "user_id", true},
		{"postgres-uppercase", "CREATE INDEX IDX ON PUBLIC.SSO_UNIT_GRANTS USING BTREE (USER_ID)", "sso_unit_grants", "user_id", true},
		{"postgres-token-schema", `CREATE INDEX idx ON "usingbtree"."sso_unit_grants" USING btree (user_id)`, "sso_unit_grants", "user_id", true},
		{"wrong-column", "CREATE INDEX idx ON public.sso_unit_grants USING btree (unit_id)", "sso_unit_grants", "user_id", false},
		{"quoted-uppercase-column", `CREATE INDEX idx ON "public"."sso_unit_grants" USING btree ("USER_ID")`, "sso_unit_grants", "user_id", false},
		{"wrong-table", "CREATE INDEX idx ON public.sso_unit_grants_archive USING btree (user_id)", "sso_unit_grants", "user_id", false},
		{"expression", "CREATE INDEX idx ON public.sso_unit_grants USING btree (lower(user_id))", "sso_unit_grants", "user_id", false},
		{"extra-key", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id, unit_id)", "sso_unit_grants", "user_id", false},
		{"include", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id) INCLUDE (unit_id)", "sso_unit_grants", "user_id", false},
		{"sqlite-include", "CREATE INDEX idx ON sso_unit_grants(user_id) INCLUDE (unit_id)", "sso_unit_grants", "user_id", false},
		{"unique", "CREATE UNIQUE INDEX idx ON public.sso_unit_grants USING btree (user_id)", "sso_unit_grants", "user_id", false},
		{"partial", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id) WHERE user_id IS NOT NULL", "sso_unit_grants", "user_id", false},
		{"non-btree", "CREATE INDEX idx ON public.sso_unit_grants USING hash (user_id)", "sso_unit_grants", "user_id", false},
		{"descending", "CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id DESC)", "sso_unit_grants", "user_id", false},
		{"collate", `CREATE INDEX idx ON public.sso_unit_grants USING btree (user_id COLLATE "C")`, "sso_unit_grants", "user_id", false},
		{"trailing-modifier", "CREATE INDEX idx ON sso_unit_grants(user_id) DESC", "sso_unit_grants", "user_id", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ssoOrder03IndexMatches(tc.definition, tc.table, tc.column), tc.definition)
		})
	}
	expected := map[string]string{
		"idx_sso_unit_grants_user": "user_id",
		"idx_sso_unit_grants_unit": "unit_id",
	}
	actual := ssoOrder03TableExpectations["sso_unit_grants"].Indexes
	require.Len(t, actual, len(expected))
	for name, column := range expected {
		require.Equal(t, column, actual[name])
		for _, definition := range []string{
			"CREATE INDEX " + name + " ON sso_unit_grants(" + column + ")",
			"CREATE INDEX " + name + " ON public.sso_unit_grants USING btree (" + column + ")",
			`CREATE INDEX "` + name + `" ON "tenant_one"."sso_unit_grants" USING btree ("` + column + `")`,
		} {
			require.True(t, ssoOrder03IndexMatches(definition, "sso_unit_grants", column), definition)
		}
	}
}
