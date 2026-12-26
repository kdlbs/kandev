package backendapp

import (
	"testing"

	"github.com/stretchr/testify/require"

	authstore "github.com/kandev/kandev/internal/auth/store"
)

var ssoOrder02Tables = map[string]bool{
	"auth_mutation_guard":          true,
	"auth_sso_audit_events":        true,
	"auth_sso_attempts":            true,
	"auth_sso_binding_revisions":   true,
	"auth_sso_bindings":            true,
	"auth_sso_browser_generations": true,
	"auth_sso_links":               true,
	"auth_sso_mode":                true,
	"auth_sso_schema_version":      true,
}

var ssoOrder02SessionColumns = map[string]bool{
	"sso_browser_sha256":    true,
	"sso_generation":        true,
	"credential_provenance": true,
}

func (h *ssoUpgradeHarness) runSSOExpansionUpgradeCell(t *testing.T, cell ssoUpgradeCell) {
	t.Helper()
	baseline, probes := h.capturePriorBaseline(t, cell)
	cellReport := &ssoUpgradeCellReport{
		Engine: cell.Engine, EngineVersion: probes.EngineVersion,
		Checkpoints: map[string]*ssoUpgradeCheck{}, BaselineProbes: probes,
	}
	h.report.Cells[cell.Name] = cellReport
	h.recordCheckpoint(t, cellReport, "baseline", h.prior, baseline, baseline.snapshot(t), probes, true, nil)
	controlSnapshots, historicalSnapshots := h.captureMainlineControls(t, cell, baseline.snapshot(t), 3, cellReport)
	h.runSSONormalBoots(t, cell, baseline, controlSnapshots, probes, cellReport)
	h.runSSOUnsupportedOptIn(t, cell, baseline, controlSnapshots, probes, cellReport)
	h.runSSOMatchedPriorRestore(t, cell, baseline, probes, historicalSnapshots, cellReport)
	h.runSSOSchemaFaults(t, cell, baseline, controlSnapshots, probes, cellReport)
}

func (h *ssoUpgradeHarness) capturePriorBaseline(t *testing.T, cell ssoUpgradeCell) (*ssoUpgradeTarget, *ssoCellProbes) {
	t.Helper()
	baseline := newSSOUpgradeTarget(t, cell.Engine)
	baseline.applyPriorSchema(t)
	h.runPriorAction(t, baseline, cell, "seed-snapshot")
	snapshot := baseline.snapshot(t)
	require.NotEmpty(t, ssoTableDigests(snapshot))
	baseline.assertSchemaVersion(t, h.prior.Revision)
	probeTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, probeTarget, cell, snapshot)
	probes := h.runPriorAction(t, probeTarget, cell, "probe")
	return baseline, probes
}

func (h *ssoUpgradeHarness) runSSONormalBoots(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	labels := []string{"upgrade", "restart-1", "restart-2"}
	for index, label := range labels {
		target := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
		for range index {
			runtime, err := h.boot(t.Context(), h.candidate, target, cell)
			require.NoError(t, err)
			require.NoError(t, runtime.close())
		}
		runtime, err := h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		h.assertSSOUpgradeMatches(t, baseline, controls[index+1], target, baselineProbes, runtime, cell, nil)
		require.NoError(t, runtime.close())
		h.recordCheckpoint(t, report, label, h.candidate, target, target.snapshot(t), baselineProbes, true,
			map[string]string{"sso_schema_version": "3", "sso_mode": "legacy"})
	}
}

func (h *ssoUpgradeHarness) runSSOUnsupportedOptIn(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
	extraFiles := target.seedDeclaredV2Plugin(t)
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	h.assertSSOUpgradeMatches(t, baseline, controls[1], target, baselineProbes, runtime, cell, extraFiles)
	require.NoError(t, runtime.close())
	h.recordCheckpoint(t, report, "unsupported-opt-in", h.candidate, target, target.snapshot(t), baselineProbes, true,
		map[string]string{"declared_v2_files": "1", "legacy_login_unchanged": "true", "plugin_files": "excluded from baseline comparison"})
	require.NotEmpty(t, extraFiles)
}

func (h *ssoUpgradeHarness) runSSOMatchedPriorRestore(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget,
	baselineProbes *ssoCellProbes, historicalSnapshots map[int]*ssoSnapshot, report *ssoUpgradeCellReport,
) {
	t.Helper()
	restored := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, restored, cell, baseline.snapshot(t))
	h.runPriorAction(t, restored, cell, "snapshot")
	restored.assertSchemaVersion(t, h.prior.Revision)
	restoredSnapshot := restored.snapshot(t)
	require.NoError(t, compareSSOUpgradeSnapshots(historicalSnapshots[1], restoredSnapshot,
		h.prior.Revision, h.prior.Revision, nil, nil, nil),
		"matched prior restore differs from the prior snapshot at the same startup count")
	probeTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, probeTarget, cell, restoredSnapshot)
	probes := h.runPriorAction(t, probeTarget, cell, "probe")
	require.Equal(t, baselineProbes, probes)
	restoreDetails := ssoMatchedPriorRestoreCheckpointDetails(h.order, historicalSnapshots[1])
	h.recordCheckpoint(t, report, "matched-prior-restore", h.prior, restored, restoredSnapshot, probes, true,
		restoreDetails)
}

func TestSSOOrder06MatchedPriorRestoreDetailsBindTheReferenceSnapshot(t *testing.T) {
	snapshot := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sessions": {
			Columns: []string{"id", "user_id"},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "session-1"},
				{Kind: "string", Value: "user-1"},
			}},
		},
	}}

	order06Details := ssoMatchedPriorRestoreCheckpointDetails("06", snapshot)
	require.Equal(t, ssoOrder06PriorReferenceDetails(snapshot, 2), order06Details)
	require.NotContains(t, ssoMatchedPriorRestoreCheckpointDetails("05", snapshot), "prior_reference_table_digest",
		"older orders keep their existing restore report shape")

	changed := cloneSSOSnapshot(snapshot)
	table := changed.Tables["auth_sessions"]
	table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "user-2"}
	changed.Tables["auth_sessions"] = table
	require.NotEqual(t, order06Details, ssoMatchedPriorRestoreCheckpointDetails("06", changed),
		"the same-startup reference must include named session values")
}

func ssoMatchedPriorRestoreCheckpointDetails(order string, snapshot *ssoSnapshot) map[string]string {
	if order == "06" {
		return ssoOrder06PriorReferenceDetails(snapshot, 2)
	}
	return map[string]string{
		"comparison":       "strict prior snapshot after the same startup count",
		"matched_startups": "2",
	}
}

func (h *ssoUpgradeHarness) runSSOSchemaFaults(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	interrupted := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, interrupted, cell, baseline.snapshot(t))
	installSSOVersionFailure(t, interrupted)
	_, err := authstore.New(interrupted.rawDB(t), interrupted.rawDB(t))
	require.Error(t, err, "version check must fail after all additive DDL is staged")
	assertSSOExpansionRolledBack(t, interrupted, baseline.snapshot(t))
	h.recordCheckpoint(t, report, "interrupt-before-commit", h.candidate, interrupted,
		interrupted.snapshot(t), nil, false, map[string]string{"failure": "SSO schema version constraint"})
	removeSSOVersionFailure(t, interrupted)
	first, err := authstore.New(interrupted.rawDB(t), interrupted.rawDB(t))
	require.NoError(t, err)
	require.NotNil(t, first)
	interrupted.assertSSOExpansion(t, baseline.snapshot(t), h.prior.Revision, ssoOrder02Tables, nil)
	interrupted.assertSchemaVersion(t, h.prior.Revision)
	h.recordCheckpoint(t, report, "interrupt-retry-1", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true, map[string]string{"sso_schema_version": "3", "outer_version": h.prior.Revision})
	second, err := authstore.New(interrupted.rawDB(t), interrupted.rawDB(t))
	require.NoError(t, err)
	require.NotNil(t, second)
	interrupted.assertSSOExpansion(t, baseline.snapshot(t), h.prior.Revision, ssoOrder02Tables, nil)
	h.recordCheckpoint(t, report, "interrupt-retry-2", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true, map[string]string{"sso_schema_version": "3", "duplicate_rows": "0"})
	retryRuntime, err := h.boot(t.Context(), h.candidate, interrupted, cell)
	require.NoError(t, err)
	require.NoError(t, retryRuntime.close())

	h.runSSOPostCommitRetries(t, cell, baseline, controls, baselineProbes, report)
}

func (h *ssoUpgradeHarness) runSSOPostCommitRetries(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
	committed, err := authstore.New(target.rawDB(t), target.rawDB(t))
	require.NoError(t, err)
	require.NotNil(t, committed)
	target.assertSSOExpansion(t, baseline.snapshot(t), h.prior.Revision, ssoOrder02Tables, nil)
	target.assertSchemaVersion(t, h.prior.Revision)
	h.recordCheckpoint(t, report, "interrupt-after-commit-before-version-ack", h.candidate, target,
		target.snapshot(t), nil, true, map[string]string{"sso_schema_version": "3", "outer_version": h.prior.Revision})
	for index, name := range []string{"post-commit-retry-1", "post-commit-retry-2"} {
		runtime, err := h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		if index == 0 {
			target.assertSSOExpansion(t, controls[1], h.control.Revision, ssoOrder02Tables, nil)
			target.assertSchemaVersion(t, h.candidate.Revision)
		} else {
			h.assertSSOUpgradeMatches(t, baseline, controls[2], target, baselineProbes, runtime, cell, nil)
		}
		require.NoError(t, runtime.close())
		h.recordCheckpoint(t, report, name, h.candidate, target, target.snapshot(t), baselineProbes, true,
			map[string]string{"sso_schema_version": "3", "outer_version": h.candidate.Revision})
	}
}

func (h *ssoUpgradeHarness) assertSSOUpgradeMatches(
	t *testing.T, baseline *ssoUpgradeTarget, control *ssoSnapshot, target *ssoUpgradeTarget, baselineProbes *ssoCellProbes,
	runtime *ssoUpgradeRuntime, cell ssoUpgradeCell, allowedExtraFiles map[string]bool,
) {
	t.Helper()
	target.assertSSOExpansion(t, control, h.control.Revision, ssoOrder02Tables, allowedExtraFiles)
	target.assertSchemaVersion(t, h.candidate.Revision)
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "legacy behavior changed after SSO expansion")
}

func (target *ssoUpgradeTarget) assertSSOExpansion(
	t *testing.T, expected *ssoSnapshot, expectedRevision string, addedTables, allowedExtraFiles map[string]bool,
) {
	t.Helper()
	current := target.snapshot(t)
	_, hasOrder03Schema := current.Tables["sso_unit_grant_schema_version"]
	_, hasAuthV2 := current.Tables["auth_sso_user_watermarks"]
	addedColumns := ssoCandidateAddedColumns
	if hasAuthV2 {
		addedColumns = ssoOrder04AddedColumnsWithBase(addedColumns)
	}
	if hasOrder03Schema {
		addedTables = ssoOrder03AddedTablesWithBase(addedTables)
	} else if hasAuthV2 {
		combined := map[string]bool{}
		for name := range addedTables {
			combined[name] = true
		}
		combined["auth_sso_user_watermarks"] = true
		combined["auth_sso_retired_subjects"] = true
		addedTables = combined
	}
	if ssoSnapshotHasCoverageColumn(current) {
		addedColumns = ssoWithCoverageColumns(addedColumns)
	}
	require.NoError(t, compareSSOUpgradeSnapshots(expected, current, expectedRevision, target.schemaVersion(t),
		addedTables, addedColumns, allowedExtraFiles))
	assertSSOTablesComplete(t, target)
	if hasOrder03Schema {
		for name := range ssoOrder03AddedTables {
			require.NoError(t, validateSSOOrder03AddedTable(name, current.Tables[name], current.Engine))
		}
		assertSSOOrder03TablesComplete(t, target)
	}
	assertSSOSessionsPreserved(t, target, expected)
}

func projectSSOSessionColumns(table ssoTableData) ssoTableData {
	return projectColumns(table, ssoOrder02SessionColumns)
}

func projectColumns(table ssoTableData, ignored map[string]bool) ssoTableData {
	keep := make([]int, 0, len(table.Columns))
	columns := make([]string, 0, len(table.Columns))
	for index, column := range table.Columns {
		if ignored[column] {
			continue
		}
		keep = append(keep, index)
		columns = append(columns, column)
	}
	rows := make([][]ssoCellValue, len(table.Rows))
	schema := make([]ssoColumnSchema, 0, len(table.ColumnSchema))
	for _, definition := range table.ColumnSchema {
		if !ignored[definition.Name] {
			schema = append(schema, definition)
		}
	}
	for rowIndex, row := range table.Rows {
		rows[rowIndex] = make([]ssoCellValue, len(keep))
		for index, source := range keep {
			rows[rowIndex][index] = row[source]
		}
	}
	return ssoTableData{Columns: columns, ColumnSchema: schema, Indexes: table.Indexes, ForeignKeys: table.ForeignKeys, Rows: rows}
}

func assertSSOTablesComplete(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	var count, version int
	require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM auth_sso_schema_version`))
	require.Equal(t, 1, count)
	require.NoError(t, raw.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`))
	require.Equal(t, 3, version)
	var mode string
	var revision, modeRows, guardRows int
	require.NoError(t, raw.Get(&modeRows, `SELECT COUNT(*) FROM auth_sso_mode`))
	require.Equal(t, 1, modeRows)
	require.NoError(t, raw.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`))
	require.Equal(t, "legacy", mode)
	require.NoError(t, raw.Get(&revision, `SELECT revision FROM auth_sso_mode WHERE id = 1`))
	require.Equal(t, 1, revision)
	require.NoError(t, raw.Get(&guardRows, `SELECT COUNT(*) FROM auth_mutation_guard`))
	require.Equal(t, 1, guardRows)
	for _, table := range []string{
		"auth_sso_bindings", "auth_sso_binding_revisions", "auth_sso_browser_generations",
		"auth_sso_attempts", "auth_sso_links", "auth_sso_audit_events",
		"auth_sso_user_watermarks", "auth_sso_retired_subjects",
	} {
		var rows int
		require.NoError(t, raw.Get(&rows, "SELECT COUNT(*) FROM "+table), table)
		require.Zero(t, rows, table)
	}
	for _, table := range []string{"sso_unit_rule_targets", "org_deletions"} {
		var exists int
		if target.engine == "sqlite" {
			require.NoError(t, raw.Get(&exists, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table))
		} else {
			require.NoError(t, raw.Get(&exists, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`, table))
		}
		if exists > 0 {
			var rows int
			require.NoError(t, raw.Get(&rows, "SELECT COUNT(*) FROM "+table), table)
			require.Zero(t, rows, table)
		}
	}
}

func assertSSOSessionsPreserved(t *testing.T, target *ssoUpgradeTarget, baseline *ssoSnapshot) {
	t.Helper()
	original := len(baseline.Tables["auth_sessions"].Rows)
	var upgraded int
	raw := target.rawDB(t)
	require.NoError(t, raw.Get(&upgraded, `SELECT COUNT(*) FROM auth_sessions`))
	require.Equal(t, original, upgraded)
	var nonLegacy int
	require.NoError(t, raw.Get(&nonLegacy, `SELECT COUNT(*) FROM auth_sessions
		WHERE sso_browser_sha256 <> '' OR sso_generation <> 0 OR credential_provenance <> 'legacy'`))
	require.Zero(t, nonLegacy)
}

func assertSSOSessionSnapshotPreserved(t *testing.T, snapshot, baseline *ssoSnapshot) {
	t.Helper()
	sessions := snapshot.Tables["auth_sessions"]
	require.Equal(t, baseline.Tables["auth_sessions"], projectSSOSessionColumns(sessions))
	columns := make(map[string]int, len(sessions.Columns))
	for index, column := range sessions.Columns {
		columns[column] = index
	}
	for _, column := range []string{"sso_browser_sha256", "sso_generation", "credential_provenance"} {
		require.Contains(t, columns, column)
	}
	for _, row := range sessions.Rows {
		require.Equal(t, ssoCellValue{Kind: "string"}, row[columns["sso_browser_sha256"]])
		require.Equal(t, ssoCellValue{Kind: "int", Value: "0"}, row[columns["sso_generation"]])
		require.Equal(t, ssoCellValue{Kind: "string", Value: "legacy"}, row[columns["credential_provenance"]])
	}
}

func installSSOVersionFailure(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	_, err := raw.Exec(`CREATE TABLE auth_sso_schema_version (
		id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL CHECK (version = 0))`)
	require.NoError(t, err)
	_, err = raw.Exec(`INSERT INTO auth_sso_schema_version (id, version) VALUES (1, 0)`)
	require.NoError(t, err)
}

func assertSSOExpansionRolledBack(t *testing.T, target *ssoUpgradeTarget, baseline *ssoSnapshot) {
	t.Helper()
	current := target.snapshot(t)
	assertSSOOrder03TablesEquivalent(t, baseline, current, "pre-commit rollback")
	var version, rows int
	require.NoError(t, target.rawDB(t).Get(&rows, `SELECT COUNT(*) FROM auth_sso_schema_version`))
	require.Equal(t, 1, rows)
	require.NoError(t, target.rawDB(t).Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`))
	require.Zero(t, version)
	for table := range ssoOrder02Tables {
		if table == "auth_sso_schema_version" {
			continue
		}
		require.NotContains(t, current.Tables, table, "pre-commit rollback retained %s", table)
	}
	for _, table := range []string{"auth_sso_user_watermarks", "auth_sso_retired_subjects", "sso_unit_rule_targets", "org_deletions"} {
		require.NotContains(t, current.Tables, table, "pre-commit rollback retained %s", table)
	}
	for table, columns := range ssoOrder04AddedColumns {
		actual, ok := current.Tables[table]
		if !ok {
			continue
		}
		for column := range columns {
			require.NotContains(t, actual.Columns, column, "pre-commit rollback retained %s.%s", table, column)
		}
	}
	require.Equal(t, baseline.Files, current.Files)
	columns := projectSSOSessionColumns(current.Tables["auth_sessions"])
	require.Equal(t, baseline.Tables["auth_sessions"], columns)
}

func removeSSOVersionFailure(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	_, err := target.rawDB(t).Exec(`DROP TABLE auth_sso_schema_version`)
	require.NoError(t, err)
}
