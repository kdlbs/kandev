package backendapp

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

var ssoOrder03V1AddedTables = map[string]bool{
	"sso_unit_grant_schema_version":   true,
	"sso_unit_grants":                 true,
	"sso_unit_link_authority":         true,
	"sso_unit_user_grant_generations": true,
	"org_deletions":                   true,
}

func (h *ssoUpgradeHarness) runSSOOrdinaryCompatibilityCell(t *testing.T, cell ssoUpgradeCell, prepare prepareFixtureFunc) {
	t.Helper()
	baseline, probes := h.capturePriorBaseline(t, cell)
	baselineSnapshot := baseline.snapshot(t)
	cellReport := &ssoUpgradeCellReport{
		Engine: cell.Engine, EngineVersion: probes.EngineVersion,
		Checkpoints: map[string]*ssoUpgradeCheck{}, BaselineProbes: probes,
	}
	h.report.Cells[cell.Name] = cellReport
	h.recordCheckpoint(t, cellReport, "baseline", h.prior, baseline, baselineSnapshot, probes, true, nil)
	controls, historical := h.captureMainlineControls(t, cell, baselineSnapshot, 3, cellReport)

	wantAuth, wantGrants, addedTables, addedColumns := ssoOrdinaryProfileForOrder(h.order, controls[1])
	for index, label := range []string{"upgrade", "restart-1", "restart-2"} {
		target := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, target, cell, baselineSnapshot)
		if index == 0 && (h.order == "02" || h.order == "03") {
			prepare(t, target)
		}
		for range index {
			runtime, err := h.boot(t.Context(), h.candidate, target, cell)
			require.NoError(t, err)
			target.assertSchemaVersion(t, h.candidate.Revision)
			h.assertOrdinarySSOProfile(t, target, wantAuth, wantGrants)
			require.NoError(t, runtime.close())
		}
		runtime, err := h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		h.assertOrdinarySSOUpgradeMatches(t, controls[index+1], target, probes, runtime, cell, wantAuth, wantGrants,
			addedTables, addedColumns, nil)
		require.NoError(t, runtime.close())
		details := map[string]string{
			"auth_sso_schema_version":       strconv.Itoa(wantAuth),
			"sso_unit_grant_schema_version": strconv.Itoa(wantGrants),
			"sso_mode":                      "legacy",
		}
		if wantAuth < 3 {
			details["coverage_column"] = "absent"
		}
		h.recordCheckpoint(t, cellReport, label, h.candidate, target, target.snapshot(t), probes, true, details)
	}

	unsupported := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, unsupported, cell, baselineSnapshot)
	extraFiles := unsupported.seedDeclaredV2Plugin(t)
	runtime, err := h.boot(t.Context(), h.candidate, unsupported, cell)
	require.NoError(t, err)
	h.assertOrdinarySSOUpgradeMatches(t, controls[1], unsupported, probes, runtime, cell, wantAuth, wantGrants,
		addedTables, addedColumns, extraFiles)
	require.NoError(t, runtime.close())
	h.recordCheckpoint(t, cellReport, "unsupported-opt-in", h.candidate, unsupported, unsupported.snapshot(t), probes, true,
		map[string]string{
			"declared_v2_files":             "1",
			"legacy_login_unchanged":        "true",
			"auth_sso_schema_version":       strconv.Itoa(wantAuth),
			"sso_unit_grant_schema_version": strconv.Itoa(wantGrants),
		})
	require.NotEmpty(t, extraFiles)

	h.runSSOMatchedPriorRestore(t, cell, baseline, probes, historical, cellReport)
	if h.order == "04" || h.order == "05" {
		h.checkPreparedRestarts(t, cell, prepare, baselineSnapshot, controls, probes, cellReport)
	}
}

func (h *ssoUpgradeHarness) checkPreparedRestarts(t *testing.T, cell ssoUpgradeCell, prepare prepareFixtureFunc, baselineSnapshot *ssoSnapshot, controls map[int]*ssoSnapshot, probes *ssoCellProbes, cellReport *ssoUpgradeCellReport) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baselineSnapshot)
	prepare(t, target)
	target.assertSchemaVersion(t, h.prior.Revision)
	for count, label := range []string{"prepared", "prepared-restart"} {
		rt, err := h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		snapshot := target.snapshot(t)
		compare := compareSSOOrder04Snapshots
		if h.order == "05" {
			compare = compareSSOOrder05Snapshots
		}
		require.NoError(t, compare(ssoSnapshotWithoutLocalBackupReceipt(controls[count+1]),
			ssoSnapshotWithoutLocalBackupReceipt(snapshot), h.control.Revision, h.candidate.Revision, nil))
		h.assertOrdinarySSOProfile(t, target, 3, 2)
		assertSSOOrder05TablesComplete(t, target)
		h.recordCheckpoint(t, cellReport, label, h.candidate, target, snapshot, nil, true, map[string]string{
			"auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2", "coverage_column": "present", "sso_mode": "legacy",
		})
		if count == 1 {
			require.Equal(t, probes, rt.probes(t, cell))
		}
		require.NoError(t, rt.close())
	}
}

func ssoOrdinaryProfileForOrder(order string, baseline *ssoSnapshot) (int, int, map[string]bool, map[string]map[string]ssoColumnExpectation) {
	var authVersion, grantVersion int
	tables := map[string]bool{}
	columns := map[string]map[string]ssoColumnExpectation{}
	switch order {
	case "02":
		authVersion, grantVersion = 1, 1
		for name := range ssoOrder02Tables {
			tables[name] = true
		}
		for name := range ssoOrder03V1AddedTables {
			tables[name] = true
		}
		columns = cloneSSOColumnExpectations(ssoCandidateAddedColumns)
	case "03":
		authVersion, grantVersion = 1, 1
		for name := range ssoOrder03V1AddedTables {
			tables[name] = true
		}
	case "04":
		authVersion, grantVersion = 1, 1
		// The tenant deletion fence is independent of the managed grant schema.
		tables["org_deletions"] = true
	case "05":
		authVersion, grantVersion = 2, 2
	default:
		panic("unsupported ordinary SSO profile order " + order)
	}
	for name := range tables {
		if _, present := baseline.Tables[name]; present {
			delete(tables, name)
		}
	}
	for table, expected := range columns {
		baselineTable, present := baseline.Tables[table]
		if !present {
			continue
		}
		for name := range expected {
			for _, existing := range baselineTable.Columns {
				if name == existing {
					delete(expected, name)
					break
				}
			}
		}
		if len(expected) == 0 {
			delete(columns, table)
		}
	}
	return authVersion, grantVersion, tables, columns
}

func ssoOrdinaryProfileStartupAdditions(
	order string, expected, current *ssoSnapshot,
) (map[string]bool, map[string]map[string]ssoColumnExpectation, error) {
	if order == "03" {
		return ssoOrder03FullStartupAdditions(expected, current)
	}
	tables, err := ssoCandidateFullStartupTableAdditions(expected, current)
	return tables, nil, err
}

func TestSSOOrdinaryProfileStartupAdditions(t *testing.T) {
	expected := &ssoSnapshot{Tables: map[string]ssoTableData{"existing": {}}}
	current := cloneSSOSnapshot(expected)
	current.Tables["github_workspace_connection_versions"] = ssoTableData{}

	tables, columns, err := ssoOrdinaryProfileStartupAdditions("04", expected, current)
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"github_workspace_connection_versions": true}, tables)
	require.Nil(t, columns)

	current.Tables["github_workspace_connection_versions"] = ssoTableData{Rows: [][]ssoCellValue{{{Kind: "string", Value: "unexpected"}}}}
	_, _, err = ssoOrdinaryProfileStartupAdditions("04", expected, current)
	require.ErrorContains(t, err, "new full-startup table github_workspace_connection_versions must be empty")
}

func cloneSSOColumnExpectations(source map[string]map[string]ssoColumnExpectation) map[string]map[string]ssoColumnExpectation {
	cloned := make(map[string]map[string]ssoColumnExpectation, len(source))
	for table, columns := range source {
		cloned[table] = make(map[string]ssoColumnExpectation, len(columns))
		for name, expectation := range columns {
			cloned[table][name] = expectation
		}
	}
	return cloned
}

func (h *ssoUpgradeHarness) assertOrdinarySSOUpgradeMatches(
	t *testing.T, expected *ssoSnapshot, target *ssoUpgradeTarget, baselineProbes *ssoCellProbes,
	runtime *ssoUpgradeRuntime, cell ssoUpgradeCell, authVersion, grantVersion int,
	addedTables map[string]bool, addedColumns map[string]map[string]ssoColumnExpectation, extraFiles map[string]bool,
) {
	t.Helper()
	current := target.snapshot(t)
	tables, columns, err := ssoOrdinaryProfileStartupAdditions(h.order, expected, current)
	require.NoError(t, err)
	addedTables = mergeSSOTableSets(addedTables, tables)
	if h.order == "03" {
		addedColumns = columns
	}
	require.NoError(t, compareSSOUpgradeSnapshots(ssoSnapshotWithoutLocalBackupReceipt(expected),
		ssoSnapshotWithoutLocalBackupReceipt(current), h.control.Revision, h.candidate.Revision, addedTables, addedColumns, extraFiles))
	require.False(t, ssoSnapshotHasCoverageColumn(current))
	h.assertOrdinarySSOProfile(t, target, authVersion, grantVersion)
	if authVersion == 1 {
		assertSSOTablesComplete(t, target)
		assertSSOOrder03TablesComplete(t, target)
	}
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "legacy behavior changed during ordinary SSO startup")
}

func (h *ssoUpgradeHarness) assertOrdinarySSOProfile(t *testing.T, target *ssoUpgradeTarget, authVersion, grantVersion int) {
	t.Helper()
	raw := target.rawDB(t)
	var gotAuthVersion, gotGrantVersion int
	require.NoError(t, raw.Get(&gotAuthVersion, `SELECT version FROM auth_sso_schema_version WHERE id = 1`))
	require.NoError(t, raw.Get(&gotGrantVersion, `SELECT version FROM sso_unit_grant_schema_version WHERE id = 1`))
	require.Equal(t, authVersion, gotAuthVersion)
	require.Equal(t, grantVersion, gotGrantVersion)
	var mode string
	require.NoError(t, raw.Get(&mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`))
	require.Equal(t, "legacy", mode)
}

func ssoMarkerVersionFromSnapshot(snapshot *ssoSnapshot, table string) (int, bool, error) {
	data, ok := snapshot.Tables[table]
	if !ok {
		return 0, false, nil
	}
	versionIndex, idIndex := -1, -1
	for index, column := range data.Columns {
		switch column {
		case "version":
			versionIndex = index
		case "id":
			idIndex = index
		}
	}
	if versionIndex < 0 || idIndex < 0 || len(data.Rows) != 1 || len(data.Rows[0]) != len(data.Columns) ||
		data.Rows[0][idIndex] != (ssoCellValue{Kind: "int", Value: "1"}) || data.Rows[0][versionIndex].Kind != "int" {
		return 0, true, fmt.Errorf("%s marker shape is invalid", table)
	}
	version, err := strconv.Atoi(data.Rows[0][versionIndex].Value)
	if err != nil {
		return 0, true, fmt.Errorf("%s marker version is invalid: %w", table, err)
	}
	return version, true, nil
}

func ssoSchemaMarkerSnapshot(version int) ssoTableData {
	return ssoTableData{
		Columns: []string{"id", "version"},
		Rows: [][]ssoCellValue{{
			{Kind: "int", Value: "1"},
			{Kind: "int", Value: strconv.Itoa(version)},
		}},
	}
}
