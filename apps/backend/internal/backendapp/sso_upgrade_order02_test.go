package backendapp

import (
	"testing"

	"github.com/stretchr/testify/require"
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
	require.Equal(t, 1, version)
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
	} {
		var rows int
		require.NoError(t, raw.Get(&rows, "SELECT COUNT(*) FROM "+table), table)
		require.Zero(t, rows, table)
	}
	require.False(t, ssoSnapshotHasCoverageColumn(target.snapshot(t)))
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
