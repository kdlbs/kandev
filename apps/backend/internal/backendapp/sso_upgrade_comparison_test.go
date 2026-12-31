package backendapp

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var ssoMainlineAddedTables = map[string]bool{
	"task_session_launch_environments": true,
	"agent_projects":                   true,
	"project_worker_reviews":           true,
	"project_worker_reports":           true,
	"project_worker_events":            true,
	"project_queue_receipts":           true,
	"project_worker_actions":           true,
	"project_worker_handoffs":          true,
	"user_repository_recent_use":       true,
	"usage_collection_snapshot_grants": true,
	"usage_collection_snapshot_pins":   true,
	"usage_ownership_namespaces":       true,
	"usage_ownership_scope_state":      true,
	"usage_ownership_outputs":          true,
	"usage_ownership_generations":      true,
	"usage_ownership_manifest_pages":   true,
	"usage_ownership_manifests":        true,
	"usage_ownership_chunks":           true,
	"usage_ownership_claims":           true,
}

var ssoMainlineAddedColumns = map[string]map[string]ssoColumnExpectation{
	"tasks": {
		"agent_project_id":         {Type: "text", Nullable: true},
		"agent_project_tier":       {Type: "text", Nullable: false, Default: "''", HasDefault: true},
		"agent_project_profile_id": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	},
	"task_session_background_work": {
		"command":           {Type: "text", Nullable: false, Default: "''", HasDefault: true},
		"source_provenance": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	},
	"usage_collection_snapshots": {
		"created_at": {
			Type: "timestamp", AltType: "timestamp without time zone",
			Nullable: false, Default: "'1970-01-01 00:00:00'", HasDefault: true,
		},
	},
}

var ssoMainlineAddedIndexes = map[string]bool{
	"idx_tasks_agent_project_id":          true,
	"idx_tasks_agent_project_coordinator": true,
}

var ssoCandidateAddedColumns = map[string]map[string]ssoColumnExpectation{
	"auth_sessions": {
		"sso_browser_sha256":    {Type: "text", Nullable: false, Default: "''", HasDefault: true},
		"sso_generation":        {Type: "bigint", Nullable: false, Default: "0", HasDefault: true},
		"credential_provenance": {Type: "text", Nullable: false, Default: "'legacy'", HasDefault: true},
	},
}

// These tables are created by full application startup. The auth-store-only
// fault probes run without the task and Office repository migrations.
var ssoCandidateFullStartupTables = map[string]bool{
	"agent_provider_mcp_bindings":          true,
	"github_workspace_connection_versions": true,
	"office_usage_delivery_receipts":       true,
	"task_builtin_mcp_applications":        true,
	"task_usage_corrections":               true,
	"task_usage_counters":                  true,
	"task_usage_native_turn_modes":         true,
	"task_usage_office_obligations":        true,
	"task_usage_pending_observations":      true,
	"task_usage_pending_writes":            true,
	"task_session_detail_packs":            true,
	"task_usage_receipts":                  true,
	"task_usage_turn_bindings":             true,
	"usage_ownership_aggregate_splits":     true,
}

var ssoCandidateUsageColumns = map[string]ssoColumnExpectation{
	"provider_account_id": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	"provider_epoch":      {Type: "text", Nullable: false, Default: "''", HasDefault: true},
}

var ssoRetryProfileColumns = map[string]ssoColumnExpectation{
	"failed_route_auto_retry_enabled": {Type: "integer", Default: "0", HasDefault: true},
	"failed_route_auto_retry_max":     {Type: "integer", Default: "1", HasDefault: true},
}

type ssoColumnExpectation struct {
	Type       string
	AltType    string
	Nullable   bool
	Default    string
	HasDefault bool
	Backfill   string
}

func compareSSOHistoricalToControl(historical, control *ssoSnapshot, historicalRevision, controlRevision string) error {
	if historical.Engine != control.Engine {
		return fmt.Errorf("engine changed from %s to %s", historical.Engine, control.Engine)
	}
	if err := compareSSOVersionMarker(historical, historicalRevision); err != nil {
		return fmt.Errorf("historical marker: %w", err)
	}
	if err := compareSSOVersionMarker(control, controlRevision); err != nil {
		return fmt.Errorf("control marker: %w", err)
	}
	if err := compareSSOTableSet(historical.Tables, control.Tables, ssoMainlineAddedTables); err != nil {
		return fmt.Errorf("base table set: %w", err)
	}
	for name, original := range historical.Tables {
		upgraded := control.Tables[name]
		allowedColumns := ssoMainlineAddedColumns[name]
		if err := compareSSOComparisonTable(name, original, upgraded, allowedColumns); err != nil {
			return err
		}
		allowedIndexes := map[string]bool(nil)
		if name == "tasks" {
			allowedIndexes = ssoMainlineAddedIndexes
		}
		if err := compareSSOIndexSet(name, original.Indexes, upgraded.Indexes, allowedIndexes); err != nil {
			return err
		}
		allowedForeignKeys := []ssoForeignKeySchema(nil)
		if name == "tasks" {
			allowedForeignKeys = []ssoForeignKeySchema{{
				Columns: []string{"agent_project_id"}, ReferencedTable: "agent_projects",
				ReferencedColumns: []string{"id"}, OnDelete: "RESTRICT",
			}}
		}
		if err := compareSSOForeignKeySet(name, original.ForeignKeys, upgraded.ForeignKeys, allowedForeignKeys); err != nil {
			return err
		}
		if err := checkSSOMainlineBackfill(name, original, upgraded); err != nil {
			return err
		}
	}
	for name := range ssoMainlineAddedTables {
		if rows := control.Tables[name].Rows; len(rows) != 0 {
			return fmt.Errorf("new base table %s is expected empty, found %d rows", name, len(rows))
		}
	}
	if !reflect.DeepEqual(historical.Files, control.Files) {
		return fmt.Errorf("home files changed during base upgrade")
	}
	return nil
}

func compareSSOUpgradeSnapshots(
	expected, current *ssoSnapshot, expectedRevision, currentRevision string,
	addedTables map[string]bool, addedColumns map[string]map[string]ssoColumnExpectation, allowedExtraFiles map[string]bool,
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
	expected, err = ssoExpectedCandidateTemplateSnapshot(expected, current, expectedRevision, featureTables)
	if err != nil {
		return err
	}
	addedTables = mergeSSOTableSets(addedTables, featureTables)
	if err := compareSSOCandidateTableSet(expected, current, expectedRevision, addedTables); err != nil {
		return fmt.Errorf("added table set: %w", err)
	}
	fullStartup := expectedRevision == ssoUpgradeControlRevision
	authV2 := addedTables["auth_sso_user_watermarks"]
	for name, expectedTable := range expected.Tables {
		actual := current.Tables[name]
		allowedColumns := mergeSSOColumnAdditions(addedColumns[name], featureColumns[name])
		if environmentSetupTokenColumnAdded(expectedTable, actual) {
			allowedColumns = mergeSSOColumnAdditions(allowedColumns, ssoEnvironmentSetupTokenColumns)
		}
		// Full candidate startup adds these columns after the pinned control.
		// Historical restores and auth-only fault probes keep the old profile schema.
		if fullStartup {
			switch name {
			case "dynamic_agent_profiles":
				allowedColumns = ssoRetryProfileColumns
			case "task_usage_events":
				allowedColumns = mergeSSOColumnAdditions(allowedColumns, ssoCandidateUsageColumns)
			}
		}
		if name == "auth_sso_schema_version" && validateSSOOrder04Marker(current, "auth_sso_schema_version", 3) == nil {
			if err := compareSSOTableWithAdditionsIgnoringSchemaMarkers(name, expectedTable, actual, allowedColumns); err != nil {
				return err
			}
		} else if err := compareSSOComparisonTable(name, expectedTable, actual, allowedColumns); err != nil {
			return err
		}
		if authV2 && name == "auth_sso_audit_events" {
			if err := compareOrder04IndexSet(name, expectedTable.Indexes, actual.Indexes); err != nil {
				return err
			}
		} else if err := compareSSOCandidateIndexSet(name, expectedTable.Indexes, actual.Indexes, current.Engine); err != nil {
			return err
		}
		if err := checkOrder04AddedColumnValues(name, actual, featureColumns[name]); err != nil {
			return err
		}
		if err := compareSSOForeignKeySet(name, expectedTable.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return err
		}
		if err := checkSSOCandidateColumnDefaults(name, actual, allowedColumns); err != nil {
			return err
		}
		if v2Columns := ssoOrder04AddedColumns[name]; len(v2Columns) > 0 && allowedColumns != nil {
			filtered := map[string]ssoColumnExpectation{}
			for column, expectation := range v2Columns {
				if _, ok := allowedColumns[column]; ok {
					filtered[column] = expectation
				}
			}
			if err := checkOrder04AddedColumnValues(name, actual, filtered); err != nil {
				return err
			}
		}
		if coverageColumns := ssoOrder05CoverageColumn[name]; len(coverageColumns) > 0 && allowedColumns != nil {
			filtered := map[string]ssoColumnExpectation{}
			for column, expectation := range coverageColumns {
				if _, ok := allowedColumns[column]; ok {
					filtered[column] = expectation
				}
			}
			if err := checkOrder04AddedColumnValues(name, actual, filtered); err != nil {
				return err
			}
		}
	}
	for name := range addedTables {
		if _, ok := ssoOrder04TableExpectations[name]; !ok {
			continue
		}
		if err := validateSSOOrder04AddedTable(name, current.Tables[name], current.Engine); err != nil {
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

// compareSSOComparisonTable compares kandev_meta after the caller validates the
// version marker. Auth and orgunit marker rows stay strict unless a dedicated
// upgrade comparator validates both marker values first.
func compareSSOComparisonTable(
	name string, expected, actual ssoTableData, additions map[string]ssoColumnExpectation,
) error {
	if name == "kandev_meta" {
		return compareSSOTableWithAdditionsIgnoringSchemaMarkers(name, expected, actual, additions)
	}
	return compareSSOTableWithAdditions(name, expected, actual, additions)
}

func compareSSOTableWithAdditions(name string, expected, actual ssoTableData, additions map[string]ssoColumnExpectation) error {
	return compareSSOTableWithAdditionsRows(name, expected, actual, additions, false)
}

// compareSSOTableWithAdditionsIgnoringSchemaMarkers is reserved for upgrade
// comparisons that explicitly validate both marker values. Strict rollback
// comparisons use compareSSOTableWithAdditions to preserve every metadata row.
func compareSSOTableWithAdditionsIgnoringSchemaMarkers(
	name string, expected, actual ssoTableData, additions map[string]ssoColumnExpectation,
) error {
	return compareSSOTableWithAdditionsRows(name, expected, actual, additions, true)
}

func compareSSOTableWithAdditionsRows(
	name string, expected, actual ssoTableData, additions map[string]ssoColumnExpectation, ignoreMarkers bool,
) error {
	allowed := make(map[string]bool, len(additions))
	for column := range additions {
		allowed[column] = true
	}
	if err := compareSSOColumnNames(name, expected.Columns, actual.Columns, allowed); err != nil {
		return err
	}
	actualSchema := ssoColumnSchemaByName(actual.ColumnSchema)
	expectedSchema := ssoColumnSchemaByName(expected.ColumnSchema)
	if len(actualSchema) != len(actual.ColumnSchema) || len(expectedSchema) != len(expected.ColumnSchema) {
		return fmt.Errorf("table %s has duplicate column metadata", name)
	}
	for _, column := range expected.ColumnSchema {
		if got, ok := actualSchema[column.Name]; !ok || got != column {
			return fmt.Errorf("table %s column %s schema changed: want %+v, got %+v", name, column.Name, column, got)
		}
	}
	for column, expectation := range additions {
		got, ok := actualSchema[column]
		if !ok {
			return fmt.Errorf("table %s is missing expected added column %s", name, column)
		}
		if err := compareSSOColumnExpectation(name, got, expectation); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(
		ssoProjectedRows(name, expected, expected.Columns, ignoreMarkers),
		ssoProjectedRows(name, actual, expected.Columns, ignoreMarkers),
	) {
		return fmt.Errorf("table %s original rows changed", name)
	}
	if len(actualSchema) != len(expectedSchema)+len(additions) {
		return fmt.Errorf("table %s has unexpected column metadata", name)
	}
	return nil
}

func compareSSOColumnNames(table string, expected, actual []string, additions map[string]bool) error {
	want := make(map[string]bool, len(expected)+len(additions))
	for _, column := range expected {
		want[column] = true
	}
	for column := range additions {
		if want[column] {
			return fmt.Errorf("table %s addition %s already exists in baseline", table, column)
		}
		want[column] = true
	}
	got := make(map[string]bool, len(actual))
	for _, column := range actual {
		if got[column] {
			return fmt.Errorf("table %s repeats column %s", table, column)
		}
		got[column] = true
	}
	if !reflect.DeepEqual(want, got) {
		return fmt.Errorf("table %s columns changed: expected %v, got %v", table, sortedSSOKeys(want), sortedSSOKeys(got))
	}
	return nil
}

func compareSSOColumnExpectation(table string, actual ssoColumnSchema, expected ssoColumnExpectation) error {
	actualType := strings.ToLower(actual.Type)
	typeMatches := actualType == expected.Type || (expected.AltType != "" && actualType == expected.AltType)
	if !typeMatches || actual.Nullable != expected.Nullable ||
		actual.HasDefault != expected.HasDefault || normalizeSSODefault(actual.Default) != expected.Default {
		return fmt.Errorf("table %s added column %s has unexpected definition: %+v", table, actual.Name, actual)
	}
	if actual.PrimaryKeyOrder != 0 {
		return fmt.Errorf("table %s added column %s unexpectedly participates in a primary key", table, actual.Name)
	}
	return nil
}

func normalizeSSODefault(value string) string {
	value = strings.TrimSpace(value)
	if cast := strings.Index(value, "::"); cast >= 0 {
		value = strings.TrimSpace(value[:cast])
	}
	return strings.ToLower(value)
}

func ssoColumnSchemaByName(columns []ssoColumnSchema) map[string]ssoColumnSchema {
	byName := make(map[string]ssoColumnSchema, len(columns))
	for _, column := range columns {
		byName[column.Name] = column
	}
	return byName
}

func ssoProjectedRows(table string, data ssoTableData, columns []string, ignoreMarkers bool) [][]ssoCellValue {
	positions := make([]int, len(columns))
	byName := make(map[string]int, len(data.Columns))
	for index, column := range data.Columns {
		byName[column] = index
	}
	for index, column := range columns {
		positions[index] = byName[column]
	}
	rows := make([][]ssoCellValue, 0, len(data.Rows))
	for _, row := range data.Rows {
		if ignoreMarkers && ssoIsSchemaVersionRow(table, data.Columns, row) {
			continue
		}
		projected := make([]ssoCellValue, len(positions))
		for index, position := range positions {
			projected[index] = row[position]
		}
		rows = append(rows, projected)
	}
	sort.Slice(rows, func(i, j int) bool { return ssoEncodedRowKey(rows[i]) < ssoEncodedRowKey(rows[j]) })
	return rows
}

// Candidate startup can create a SQLite backup receipt tied to its local file
// and timestamp. Restore and rollback comparisons use the original snapshots.
func ssoSnapshotWithoutLocalBackupReceipt(snapshot *ssoSnapshot) *ssoSnapshot {
	if snapshot.Engine != "sqlite" {
		return snapshot
	}
	meta := snapshot.Tables["kandev_meta"]
	key := slices.Index(meta.Columns, "key")
	if key < 0 {
		return snapshot
	}
	for index, row := range meta.Rows {
		if row[key] == (ssoCellValue{Kind: "string", Value: "pre_migration_backup"}) {
			comparison := *snapshot
			comparison.Tables = maps.Clone(snapshot.Tables)
			meta.Rows = slices.Delete(slices.Clone(meta.Rows), index, index+1)
			comparison.Tables["kandev_meta"] = meta
			return &comparison
		}
	}
	return snapshot
}

func checkSSOMainlineBackfill(table string, historical, control ssoTableData) error {
	for column, expected := range map[string]ssoCellValue{
		"agent_project_id":         {Kind: "nil"},
		"agent_project_tier":       {Kind: "string", Value: ""},
		"agent_project_profile_id": {Kind: "string", Value: ""},
		"command":                  {Kind: "string", Value: ""},
		"source_provenance":        {Kind: "string", Value: ""},
	} {
		if _, ok := ssoMainlineAddedColumns[table][column]; !ok {
			continue
		}
		position := -1
		for index, name := range control.Columns {
			if name == column {
				position = index
				break
			}
		}
		if position < 0 || len(historical.Rows) != len(control.Rows) {
			return fmt.Errorf("table %s added column %s is missing or changed row count", table, column)
		}
		for rowIndex, row := range control.Rows {
			if row[position] != expected {
				return fmt.Errorf("table %s row %d added column %s has value %+v, want %+v", table, rowIndex, column, row[position], expected)
			}
		}
	}
	return nil
}

func compareSSOIndexSet(table string, expected, actual []ssoIndexSchema, additions map[string]bool) error {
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
		if !additions[name] {
			return fmt.Errorf("table %s has unexpected index %s", table, name)
		}
		if table != "tasks" || !strings.Contains(strings.ToLower(index.Definition), "agent_project_id") {
			return fmt.Errorf("table %s added index %s has unexpected definition %q", table, name, index.Definition)
		}
		if err := checkSSOMainlineIndex(name, index); err != nil {
			return err
		}
	}
	for name := range additions {
		if _, ok := got[name]; !ok {
			return fmt.Errorf("table %s is missing expected index %s", table, name)
		}
	}
	return nil
}

func compareSSOForeignKeySet(table string, expected, actual, additions []ssoForeignKeySchema) error {
	want := make(map[string]ssoForeignKeySchema, len(expected))
	for _, key := range expected {
		want[ssoForeignKeyKey(key)] = key
	}
	got := make(map[string]ssoForeignKeySchema, len(actual))
	for _, key := range actual {
		got[ssoForeignKeyKey(key)] = key
	}
	for key, value := range want {
		if actualValue, ok := got[key]; !ok || !reflect.DeepEqual(actualValue, value) {
			return fmt.Errorf("table %s foreign key changed: %+v", table, value)
		}
	}
	matched := make(map[string]bool, len(additions))
	for key, value := range got {
		if _, exists := want[key]; exists {
			continue
		}
		additionKey, ok := ssoForeignKeyAllowed(value, additions)
		if !ok {
			return fmt.Errorf("table %s has unexpected foreign key %+v", table, value)
		}
		matched[additionKey] = true
	}
	for _, addition := range additions {
		if !matched[ssoForeignKeyKey(addition)] {
			return fmt.Errorf("table %s is missing expected foreign key %+v", table, addition)
		}
	}
	return nil
}

func checkSSOMainlineIndex(table string, index ssoIndexSchema) error {
	switch index.Name {
	case "idx_tasks_agent_project_id":
		if index.Unique || index.Partial || normalizeSSOIndexDefinition(index.Definition) !=
			"createindexidx_tasks_agent_project_idontasksagent_project_id" {
			return fmt.Errorf("table %s index %s has unexpected definition %q", table, index.Name, index.Definition)
		}
	case "idx_tasks_agent_project_coordinator":
		if !index.Unique || !index.Partial || normalizeSSOIndexDefinition(index.Definition) !=
			"createuniqueindexidx_tasks_agent_project_coordinatorontasksagent_project_idwhereagent_project_idisnotnullandparent_id=''" {
			return fmt.Errorf("table %s index %s has unexpected definition %q", table, index.Name, index.Definition)
		}
	default:
		return fmt.Errorf("table %s has unclassified added index %s", table, index.Name)
	}
	return nil
}

func normalizeSSOIndexDefinition(definition string) string {
	definition = strings.ToLower(definition)
	definition = strings.ReplaceAll(definition, "public.", "")
	definition = strings.ReplaceAll(definition, "using btree", "")
	definition = strings.ReplaceAll(definition, "::text", "")
	definition = strings.ReplaceAll(definition, "\"", "")
	definition = strings.ReplaceAll(definition, "if not exists", "")
	definition = strings.ReplaceAll(definition, ";", "")
	definition = strings.NewReplacer(" ", "", "\t", "", "\n", "", "\r", "", "(", "", ")", "").Replace(definition)
	return definition
}

func ssoForeignKeyKey(key ssoForeignKeySchema) string {
	return strings.Join(key.Columns, ",") + "->" + key.ReferencedTable + "(" + strings.Join(key.ReferencedColumns, ",") + ")"
}

func ssoForeignKeyAllowed(actual ssoForeignKeySchema, allowed []ssoForeignKeySchema) (string, bool) {
	for _, expected := range allowed {
		if !reflect.DeepEqual(actual.Columns, expected.Columns) || actual.ReferencedTable != expected.ReferencedTable ||
			!reflect.DeepEqual(actual.ReferencedColumns, expected.ReferencedColumns) || normalizeSSOAction(actual.OnDelete) != expected.OnDelete ||
			normalizeSSOAction(actual.OnUpdate) != "NO ACTION" || (actual.Match != "" && actual.Match != "NONE") {
			continue
		}
		return ssoForeignKeyKey(expected), true
	}
	return "", false
}

func normalizeSSOAction(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "r", "restrict":
		return "RESTRICT"
	case "a", "no action":
		return "NO ACTION"
	case "c", "cascade":
		return "CASCADE"
	case "n", "set null":
		return "SET NULL"
	case "d", "set default":
		return "SET DEFAULT"
	default:
		return strings.ToUpper(value)
	}
}

// Full repository startup may create these empty tables after the pinned
// control revision. Auth-store-only retries keep their prior schema.
func compareSSOCandidateTableSet(expected, current *ssoSnapshot, revision string, additions map[string]bool) error {
	environmentTables, err := ssoEnvironmentSetupTableAdditions(expected, current)
	if err != nil {
		return err
	}
	additions = mergeSSOTableSets(additions, environmentTables)
	if revision == ssoUpgradeControlRevision {
		fullStartupTables, err := ssoCandidateFullStartupTableAdditions(expected, current)
		if err != nil {
			return err
		}
		additions = mergeSSOTableSets(additions, fullStartupTables)
	}
	return compareSSOTableSet(expected.Tables, current.Tables, additions)
}

func compareSSOTableSet(expected, actual map[string]ssoTableData, additions map[string]bool) error {
	for name := range expected {
		if _, ok := actual[name]; !ok {
			return fmt.Errorf("table %s was removed", name)
		}
	}
	added := map[string]bool{}
	for name := range actual {
		if _, ok := expected[name]; !ok {
			added[name] = true
		}
	}
	if !sameStringSet(additions, added) {
		return fmt.Errorf("added table set changed: expected %v, got %v", sortedSSOKeys(additions), sortedSSOKeys(added))
	}
	for name := range additions {
		if _, ok := actual[name]; !ok {
			return fmt.Errorf("expected table %s is missing", name)
		}
	}
	return nil
}

func sameStringSet(left, right map[string]bool) bool {
	if len(left) != len(right) {
		return false
	}
	for value := range left {
		if !right[value] {
			return false
		}
	}
	return true
}

func compareSSOVersionMarker(snapshot *ssoSnapshot, expected string) error {
	data, ok := snapshot.Tables["kandev_meta"]
	if !ok {
		return fmt.Errorf("kandev_meta is missing")
	}
	position := -1
	for index, column := range data.Columns {
		if column == "value" {
			position = index
		}
	}
	if position < 0 {
		return fmt.Errorf("kandev_meta.value is missing")
	}
	count := 0
	for _, row := range data.Rows {
		if !ssoIsSchemaVersionRow("kandev_meta", data.Columns, row) {
			continue
		}
		count++
		if row[position] != (ssoCellValue{Kind: "string", Value: expected}) {
			return fmt.Errorf("schema marker is %+v, want %q", row[position], expected)
		}
	}
	if count != 1 {
		return fmt.Errorf("schema marker row count is %d, want 1", count)
	}
	return nil
}

func checkSSOCandidateColumnDefaults(table string, candidate ssoTableData, expectations map[string]ssoColumnExpectation) error {
	for column, expectation := range expectations {
		if err := compareSSOColumnExpectation(table, ssoColumnSchemaByName(candidate.ColumnSchema)[column], expectation); err != nil {
			return err
		}
	}
	return nil
}

func sortedSSOKeys(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestSSOUpgradeComparatorRejectsUnapprovedDifferences(t *testing.T) {
	historical, control := ssoComparisonFixture()
	require.NoError(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision))
	t.Run("changed historical data", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		control.Tables["tasks"] = appendColumn(control.Tables["tasks"], "title", ssoCellValue{Kind: "string", Value: "changed"})
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "original rows changed")
	})
	t.Run("local upgrade backup receipt", func(t *testing.T) {
		historical, _ := ssoComparisonFixture()
		historical.Tables = map[string]ssoTableData{"kandev_meta": historical.Tables["kandev_meta"]}
		withReceipt := cloneSSOSnapshot(historical)
		meta := withReceipt.Tables["kandev_meta"]
		meta.Rows = append(meta.Rows, []ssoCellValue{
			{Kind: "string", Value: "pre_migration_backup"}, {Kind: "string", Value: "local receipt"},
		})
		withReceipt.Tables["kandev_meta"] = meta
		changedReceipt := cloneSSOSnapshot(withReceipt)
		changedReceipt.Tables["kandev_meta"].Rows[1][1].Value = "changed receipt"
		for _, pair := range [][2]*ssoSnapshot{
			{historical, withReceipt}, {withReceipt, historical}, {withReceipt, changedReceipt},
		} {
			require.ErrorContains(t, compareSSOUpgradeSnapshots(pair[0], pair[1], "prior", "prior", nil, nil, nil),
				"table kandev_meta original rows changed")
		}
		require.NoError(t, compareSSOUpgradeSnapshots(historical, ssoSnapshotWithoutLocalBackupReceipt(withReceipt),
			"prior", "prior", nil, nil, nil))
		meta.Rows[1][0].Value = "unrelated_key"
		require.ErrorContains(t, compareSSOUpgradeSnapshots(historical, ssoSnapshotWithoutLocalBackupReceipt(withReceipt),
			"prior", "prior", nil, nil, nil), "table kandev_meta original rows changed")
	})
	t.Run("startup row changes require matching boot counts", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		control.Tables["ssh_connection_lock"] = appendColumn(control.Tables["ssh_connection_lock"], "revision",
			ssoCellValue{Kind: "int", Value: "2"})
		require.ErrorContains(t,
			compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision),
			"table ssh_connection_lock original rows changed",
		)
	})
	t.Run("wrong default", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		columns := ssoColumnSchemaByName(control.Tables["tasks"].ColumnSchema)
		column := columns["agent_project_tier"]
		column.Default = "'wrong'"
		control.Tables["tasks"] = replaceColumnSchema(control.Tables["tasks"], column)
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "unexpected definition")
	})
	t.Run("wrong existing-row value", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		tasks := control.Tables["tasks"]
		tasks.Rows[0][3] = ssoCellValue{Kind: "string", Value: "unexpected"}
		control.Tables["tasks"] = tasks
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "added column agent_project_tier has value")
	})
	t.Run("background command backfill", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		work := control.Tables["task_session_background_work"]
		work.Rows[0][5] = ssoCellValue{Kind: "string", Value: "unexpected"}
		control.Tables["task_session_background_work"] = work
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision),
			"added column command has value")
	})
	t.Run("background source provenance backfill", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		work := control.Tables["task_session_background_work"]
		work.Rows[0][6] = ssoCellValue{Kind: "string", Value: "unexpected"}
		control.Tables["task_session_background_work"] = work
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision),
			"added column source_provenance has value")
	})
	t.Run("background command default", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		work := control.Tables["task_session_background_work"]
		column := ssoColumnSchemaByName(work.ColumnSchema)["command"]
		column.Default = "'wrong'"
		control.Tables["task_session_background_work"] = replaceColumnSchema(work, column)
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision),
			"unexpected definition")
	})
	t.Run("unexpected schema", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		control.Tables["unexpected_table"] = ssoTableData{}
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "added table set changed")
	})
	t.Run("unexpected table contents", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		control.Tables["agent_projects"] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "project-1"}}}}
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "expected empty")
	})
	t.Run("unexpected added index definition", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		tasks := control.Tables["tasks"]
		tasks.Indexes[1].Definition = "CREATE UNIQUE INDEX idx_tasks_agent_project_coordinator ON tasks(agent_project_id) WHERE parent_id = ''"
		control.Tables["tasks"] = tasks
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "unexpected definition")
	})
	t.Run("unexpected column", func(t *testing.T) {
		historical, control := ssoComparisonFixture()
		tasks := control.Tables["tasks"]
		control.Tables["tasks"] = appendColumns(tasks, []ssoColumnSchema{{Name: "unexpected", Type: "TEXT", Nullable: true}}, []ssoCellValue{{Kind: "nil"}})
		require.ErrorContains(t, compareSSOHistoricalToControl(historical, control, "prior", ssoUpgradeControlRevision), "columns changed")
	})
	t.Run("order03", testSSOOrder03Comparator)
	t.Run("order04", testSSOOrder04Comparator)
	t.Run("order05", testSSOOrder05Comparator)
}

func ssoComparisonFixture() (*ssoSnapshot, *ssoSnapshot) {
	historical := &ssoSnapshot{Engine: "sqlite", Tables: map[string]ssoTableData{
		"kandev_meta": {Columns: []string{"key", "value"}, ColumnSchema: []ssoColumnSchema{
			{Name: "key", Type: "TEXT", Nullable: false}, {Name: "value", Type: "TEXT", Nullable: false},
		}, Rows: [][]ssoCellValue{{{Kind: "string", Value: "kandev_version"}, {Kind: "string", Value: "prior"}}}},
		"tasks": {Columns: []string{"id", "title"}, ColumnSchema: []ssoColumnSchema{
			{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1}, {Name: "title", Type: "TEXT", Nullable: false},
		}, Rows: [][]ssoCellValue{{{Kind: "string", Value: "task-1"}, {Kind: "string", Value: "original"}}}},
		"task_session_background_work": {Columns: []string{"id", "task_id", "session_id", "state", "output"}, ColumnSchema: []ssoColumnSchema{
			{Name: "id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 2},
			{Name: "task_id", Type: "TEXT", Nullable: false},
			{Name: "session_id", Type: "TEXT", Nullable: false, PrimaryKeyOrder: 1},
			{Name: "state", Type: "TEXT", Nullable: false},
			{Name: "output", Type: "TEXT", Nullable: false},
		}, Rows: [][]ssoCellValue{{
			{Kind: "string", Value: "seed-background-work"},
			{Kind: "string", Value: "seed-task"},
			{Kind: "string", Value: "seed-session"},
			{Kind: "string", Value: "completed"},
			{Kind: "string", Value: "seed output"},
		}}},
		"ssh_connection_lock": {Columns: []string{"id", "revision"}, ColumnSchema: []ssoColumnSchema{
			{Name: "id", Type: "INTEGER", Nullable: false, PrimaryKeyOrder: 1},
			{Name: "revision", Type: "BIGINT", Nullable: false},
		}, Rows: [][]ssoCellValue{{{Kind: "int", Value: "1"}, {Kind: "int", Value: "1"}}}},
	}, Files: map[string]string{"config.yml": "mode:600:hash"}}
	control := cloneSSOSnapshot(historical)
	control.Tables["kandev_meta"] = appendColumn(control.Tables["kandev_meta"], "value", ssoCellValue{Kind: "string", Value: ssoUpgradeControlRevision})
	control.Tables["tasks"] = appendColumns(control.Tables["tasks"], []ssoColumnSchema{
		{Name: "agent_project_id", Type: "TEXT", Nullable: true},
		{Name: "agent_project_tier", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
		{Name: "agent_project_profile_id", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
	}, []ssoCellValue{{Kind: "nil"}, {Kind: "string", Value: ""}, {Kind: "string", Value: ""}})
	control.Tables["task_session_background_work"] = appendColumns(control.Tables["task_session_background_work"], []ssoColumnSchema{
		{Name: "command", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
		{Name: "source_provenance", Type: "TEXT", Nullable: false, Default: "''", HasDefault: true},
	}, []ssoCellValue{{Kind: "string", Value: ""}, {Kind: "string", Value: ""}})
	tasks := control.Tables["tasks"]
	tasks.Indexes = []ssoIndexSchema{
		{Name: "idx_tasks_agent_project_id", Definition: "CREATE INDEX idx_tasks_agent_project_id ON tasks(agent_project_id)"},
		{Name: "idx_tasks_agent_project_coordinator", Definition: "CREATE UNIQUE INDEX idx_tasks_agent_project_coordinator ON tasks(agent_project_id) WHERE agent_project_id IS NOT NULL AND parent_id = ''", Unique: true, Partial: true},
	}
	tasks.ForeignKeys = []ssoForeignKeySchema{{
		Columns: []string{"agent_project_id"}, ReferencedTable: "agent_projects", ReferencedColumns: []string{"id"},
		OnUpdate: "NO ACTION", OnDelete: "RESTRICT", Match: "NONE",
	}}
	control.Tables["tasks"] = tasks
	for name := range ssoMainlineAddedTables {
		control.Tables[name] = ssoTableData{}
	}
	return historical, control
}

func cloneSSOSnapshot(source *ssoSnapshot) *ssoSnapshot {
	clone := &ssoSnapshot{Engine: source.Engine, Tables: make(map[string]ssoTableData, len(source.Tables)), Files: make(map[string]string, len(source.Files))}
	for name, table := range source.Tables {
		copyTable := table
		copyTable.Columns = append([]string(nil), table.Columns...)
		copyTable.ColumnSchema = append([]ssoColumnSchema(nil), table.ColumnSchema...)
		copyTable.Indexes = append([]ssoIndexSchema(nil), table.Indexes...)
		copyTable.ForeignKeys = append([]ssoForeignKeySchema(nil), table.ForeignKeys...)
		copyTable.Rows = make([][]ssoCellValue, len(table.Rows))
		for index, row := range table.Rows {
			copyTable.Rows[index] = append([]ssoCellValue(nil), row...)
		}
		clone.Tables[name] = copyTable
	}
	for name, digest := range source.Files {
		clone.Files[name] = digest
	}
	return clone
}

func appendColumn(table ssoTableData, column string, value ssoCellValue) ssoTableData {
	for rowIndex := range table.Rows {
		for position, name := range table.Columns {
			if name == column {
				table.Rows[rowIndex][position] = value
			}
		}
	}
	return table
}

func appendColumns(table ssoTableData, columns []ssoColumnSchema, values []ssoCellValue) ssoTableData {
	for _, column := range columns {
		table.Columns = append(table.Columns, column.Name)
		table.ColumnSchema = append(table.ColumnSchema, column)
	}
	for rowIndex := range table.Rows {
		table.Rows[rowIndex] = append(table.Rows[rowIndex], values...)
	}
	return table
}

func replaceColumnSchema(table ssoTableData, replacement ssoColumnSchema) ssoTableData {
	for index, column := range table.ColumnSchema {
		if column.Name == replacement.Name {
			table.ColumnSchema[index] = replacement
		}
	}
	return table
}

func TestSSOUpgradeCandidateTablesOnlyAppearEmptyOnFullBoot(t *testing.T) {
	prior, control := ssoComparisonFixture()
	verify := func(before, after *ssoSnapshot, revision string) error {
		return compareSSOUpgradeSnapshots(before, after, revision, revision, ssoOrder02Tables, nil, nil)
	}
	withAuth := func(source *ssoSnapshot) *ssoSnapshot {
		snapshot := cloneSSOSnapshot(source)
		for name := range ssoOrder02Tables {
			snapshot.Tables[name] = ssoTableData{}
		}
		return snapshot
	}
	authOnly := withAuth(prior)
	require.NoError(t, verify(prior, authOnly, "prior"))
	candidate := withAuth(control)
	require.NoError(t, verify(control, candidate, ssoUpgradeControlRevision))
	fullStartupTables := sortedSSOKeys(ssoCandidateFullStartupTables)
	for _, name := range fullStartupTables {
		fullStartup := cloneSSOSnapshot(candidate)
		fullStartup.Tables[name] = ssoTableData{}
		require.NoError(t, verify(control, fullStartup, ssoUpgradeControlRevision))
		dirty := cloneSSOSnapshot(candidate)
		dirty.Tables[name] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "unexpected"}}}}
		require.ErrorContains(t, verify(control, dirty, ssoUpgradeControlRevision),
			"new full-startup table "+name+" must be empty")
		wrongAuth := cloneSSOSnapshot(authOnly)
		wrongAuth.Tables[name] = ssoTableData{}
		require.Error(t, verify(prior, wrongAuth, "prior"))
	}
	candidate.Tables["unknown"] = ssoTableData{}
	require.Error(t, verify(control, candidate, ssoUpgradeControlRevision))

	existing := cloneSSOSnapshot(control)
	existing.Tables["plugin_cost_estimates"] = ssoTableData{}
	require.NoError(t, verify(existing, withAuth(existing), ssoUpgradeControlRevision))
}
