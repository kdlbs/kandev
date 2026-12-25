package backendapp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/orgunit"
)

func (h *ssoUpgradeHarness) runSSOOrder04UpgradeCell(t *testing.T, cell ssoUpgradeCell) {
	t.Helper()
	baseline, probes := h.capturePriorBaseline(t, cell)
	cellReport := &ssoUpgradeCellReport{
		Engine: cell.Engine, EngineVersion: probes.EngineVersion,
		Checkpoints: map[string]*ssoUpgradeCheck{}, BaselineProbes: probes,
	}
	h.report.Cells[cell.Name] = cellReport
	h.recordCheckpoint(t, cellReport, "baseline", h.prior, baseline, baseline.snapshot(t), probes, true, nil)
	controlSnapshots, historicalSnapshots := h.captureMainlineControls(t, cell, baseline.snapshot(t), 3, cellReport)
	h.runSSOOrder04NormalBoots(t, cell, baseline, controlSnapshots, probes, cellReport)
	h.runSSOOrder04UnsupportedOptIn(t, cell, baseline, controlSnapshots, probes, cellReport)
	h.runSSOMatchedPriorRestore(t, cell, baseline, probes, historicalSnapshots, cellReport)
	h.runSSOOrder04SchemaFaults(t, cell, baseline, controlSnapshots, probes, cellReport)
}

func (h *ssoUpgradeHarness) runSSOOrder04NormalBoots(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	for index, label := range []string{"upgrade", "restart-1", "restart-2"} {
		target := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
		for range index {
			runtime, err := h.boot(t.Context(), h.candidate, target, cell)
			require.NoError(t, err)
			require.NoError(t, runtime.close())
		}
		runtime, err := h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		h.assertSSOOrder04Matches(t, baseline, controls[index+1], target, baselineProbes, runtime, cell, nil)
		require.NoError(t, runtime.close())
		h.recordCheckpoint(t, report, label, h.candidate, target, target.snapshot(t), baselineProbes, true,
			map[string]string{
				"auth_sso_schema_version":       "3",
				"sso_unit_grant_schema_version": "2",
				"sso_mode":                      "legacy",
			})
	}
}

func (h *ssoUpgradeHarness) runSSOOrder04UnsupportedOptIn(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
	extraFiles := target.seedDeclaredV2Plugin(t)
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	h.assertSSOOrder04Matches(t, baseline, controls[1], target, baselineProbes, runtime, cell, extraFiles)
	require.NoError(t, runtime.close())
	h.recordCheckpoint(t, report, "unsupported-opt-in", h.candidate, target, target.snapshot(t), baselineProbes, true,
		map[string]string{
			"declared_v2_files":             "1",
			"legacy_login_unchanged":        "true",
			"auth_sso_schema_version":       "3",
			"sso_unit_grant_schema_version": "2",
		})
	require.NotEmpty(t, extraFiles)
}

func (h *ssoUpgradeHarness) assertSSOOrder04Matches(
	t *testing.T, baseline *ssoUpgradeTarget, control *ssoSnapshot, target *ssoUpgradeTarget,
	baselineProbes *ssoCellProbes, runtime *ssoUpgradeRuntime, cell ssoUpgradeCell, allowedExtraFiles map[string]bool,
) {
	t.Helper()
	current := target.snapshot(t)
	require.NoError(t, compareSSOOrder04Snapshots(control, current, h.control.Revision, target.schemaVersion(t), allowedExtraFiles))
	assertSSOOrder04TablesComplete(t, target)
	target.assertSchemaVersion(t, h.candidate.Revision)
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "legacy behavior changed after order 04 schema expansion")
}

func assertSSOOrder04TablesComplete(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	for table, want := range map[string]int{
		"auth_sso_schema_version": 3, "sso_unit_grant_schema_version": 2,
	} {
		var count, version int
		require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM `+table), table)
		require.Equal(t, 1, count, table)
		require.NoError(t, raw.Get(&version, `SELECT version FROM `+table+` WHERE id = 1`), table)
		require.Equal(t, want, version, table)
	}
	for table := range ssoOrder04AddedTables {
		var rows int
		require.NoError(t, raw.Get(&rows, "SELECT COUNT(*) FROM "+table), table)
		require.Zero(t, rows, table)
	}
}

func (h *ssoUpgradeHarness) runSSOOrder04SchemaFaults(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	h.runSSOOrder04AuthFaults(t, cell, baseline, controls, baselineProbes, report)
	h.runSSOOrder04OrgunitFaults(t, cell, baseline, controls, baselineProbes, report)
}

func installAuthOrder04VersionFailure(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	_, err := raw.Exec(`DROP TABLE IF EXISTS auth_sso_schema_version`)
	require.NoError(t, err)
	_, err = raw.Exec(`CREATE TABLE auth_sso_schema_version (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		version INTEGER NOT NULL CHECK (version = 0))`)
	require.NoError(t, err)
	_, err = raw.Exec(`INSERT INTO auth_sso_schema_version (id, version) VALUES (1, 0)`)
	require.NoError(t, err)
}

func installOrgunitOrder04VersionFailure(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	_, err := raw.Exec(`DROP TABLE IF EXISTS sso_unit_grant_schema_version`)
	require.NoError(t, err)
	_, err = raw.Exec(`CREATE TABLE sso_unit_grant_schema_version (
		id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
		version INTEGER NOT NULL CHECK (version = 0))`)
	require.NoError(t, err)
	_, err = raw.Exec(`INSERT INTO sso_unit_grant_schema_version (id, version) VALUES (1, 0)`)
	require.NoError(t, err)
}

func (h *ssoUpgradeHarness) runSSOOrder04AuthFaults(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	interrupted := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, interrupted, cell, baseline.snapshot(t))
	installAuthOrder04VersionFailure(t, interrupted)
	raw := interrupted.rawDB(t)
	_, err := authstore.New(raw, raw)
	require.Error(t, err, "auth schema version check must fail after v2 DDL is staged")
	assertSSOOrder04MigrationRolledBack(t, interrupted, baseline.snapshot(t), "auth")
	h.recordCheckpoint(t, report, "auth-interrupt-before-commit", h.candidate, interrupted,
		interrupted.snapshot(t), nil, false,
		map[string]string{
			"failure": "SSO schema version constraint", "auth_sso_schema_version": "0",
			"outer_version": h.prior.Revision, "retry": "pending",
		})
	_, err = raw.Exec(`DROP TABLE auth_sso_schema_version`)
	require.NoError(t, err)
	first, err := authstore.New(raw, raw)
	require.NoError(t, err)
	require.NotNil(t, first)
	assertSSOOrder04AuthCommitted(t, interrupted)
	interrupted.assertSchemaVersion(t, h.prior.Revision)
	h.recordCheckpoint(t, report, "auth-interrupt-retry-1", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true,
		map[string]string{"auth_sso_schema_version": "3", "outer_version": h.prior.Revision})
	second, err := authstore.New(raw, raw)
	require.NoError(t, err)
	require.NotNil(t, second)
	assertSSOOrder04AuthCommitted(t, interrupted)
	h.recordCheckpoint(t, report, "auth-interrupt-retry-2", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true,
		map[string]string{"auth_sso_schema_version": "3", "outer_version": h.prior.Revision, "duplicate_rows": "0"})

	// Commit the auth migration before the outer startup marker acknowledgement.
	for index, name := range []string{"auth-post-commit-retry-1", "auth-post-commit-retry-2"} {
		committed := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, committed, cell, baseline.snapshot(t))
		committedRaw := committed.rawDB(t)
		_, err = authstore.New(committedRaw, committedRaw)
		require.NoError(t, err)
		assertSSOOrder04AuthCommitted(t, committed)
		committed.assertSchemaVersion(t, h.prior.Revision)
		if index == 0 {
			h.recordCheckpoint(t, report, "auth-interrupt-after-commit-before-version-ack", h.candidate, committed,
				committed.snapshot(t), nil, true,
				map[string]string{"auth_sso_schema_version": "3", "outer_version": h.prior.Revision, "table_present": "true"})
		}
		for range index {
			runtime, err := h.boot(t.Context(), h.candidate, committed, cell)
			require.NoError(t, err)
			require.NoError(t, runtime.close())
		}
		runtime, err := h.boot(t.Context(), h.candidate, committed, cell)
		require.NoError(t, err)
		h.assertSSOOrder04Matches(t, baseline, controls[index+1], committed, baselineProbes, runtime, cell, nil)
		require.NoError(t, runtime.close())
		h.recordCheckpoint(t, report, name, h.candidate, committed, committed.snapshot(t), baselineProbes, true,
			map[string]string{
				"auth_sso_schema_version":       "3",
				"sso_unit_grant_schema_version": "2",
				"outer_version":                 h.candidate.Revision,
				"duplicate_rows":                "0",
			})
	}
}

func (h *ssoUpgradeHarness) runSSOOrder04OrgunitFaults(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	interrupted := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, interrupted, cell, baseline.snapshot(t))
	installOrgunitOrder04VersionFailure(t, interrupted)
	raw := interrupted.rawDB(t)
	_, err := orgunit.NewStore(db.NewPool(raw, raw))
	require.Error(t, err, "unit grant schema version check must fail after v2 DDL is staged")
	assertSSOOrder04MigrationRolledBack(t, interrupted, baseline.snapshot(t), "orgunit")
	h.recordCheckpoint(t, report, "orgunit-interrupt-before-commit", h.candidate, interrupted,
		interrupted.snapshot(t), nil, false,
		map[string]string{
			"failure": "SSO unit grant schema version constraint", "auth_sso_schema_version": "1",
			"sso_unit_grant_schema_version": "0", "outer_version": h.prior.Revision, "retry": "pending",
		})
	_, err = raw.Exec(`DROP TABLE sso_unit_grant_schema_version`)
	require.NoError(t, err)
	first, err := orgunit.NewStore(db.NewPool(raw, raw))
	require.NoError(t, err)
	require.NotNil(t, first)
	assertSSOOrder04OrgunitCommitted(t, interrupted)
	interrupted.assertSchemaVersion(t, h.prior.Revision)
	h.recordCheckpoint(t, report, "orgunit-interrupt-retry-1", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true,
		map[string]string{
			"auth_sso_schema_version": "1", "sso_unit_grant_schema_version": "2",
			"outer_version": h.prior.Revision,
		})
	second, err := orgunit.NewStore(db.NewPool(raw, raw))
	require.NoError(t, err)
	require.NotNil(t, second)
	assertSSOOrder04OrgunitCommitted(t, interrupted)
	h.recordCheckpoint(t, report, "orgunit-interrupt-retry-2", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true,
		map[string]string{
			"auth_sso_schema_version": "1", "sso_unit_grant_schema_version": "2",
			"outer_version": h.prior.Revision, "duplicate_rows": "0",
		})

	for index, name := range []string{"orgunit-post-commit-retry-1", "orgunit-post-commit-retry-2"} {
		committed := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, committed, cell, baseline.snapshot(t))
		committedRaw := committed.rawDB(t)
		_, err = orgunit.NewStore(db.NewPool(committedRaw, committedRaw))
		require.NoError(t, err)
		assertSSOOrder04OrgunitCommitted(t, committed)
		committed.assertSchemaVersion(t, h.prior.Revision)
		if index == 0 {
			h.recordCheckpoint(t, report, "orgunit-interrupt-after-commit-before-version-ack", h.candidate, committed,
				committed.snapshot(t), nil, true,
				map[string]string{
					"auth_sso_schema_version": "1", "sso_unit_grant_schema_version": "2",
					"outer_version": h.prior.Revision, "table_present": "true",
				})
		}
		for range index {
			runtime, err := h.boot(t.Context(), h.candidate, committed, cell)
			require.NoError(t, err)
			require.NoError(t, runtime.close())
		}
		runtime, err := h.boot(t.Context(), h.candidate, committed, cell)
		require.NoError(t, err)
		h.assertSSOOrder04Matches(t, baseline, controls[index+1], committed, baselineProbes, runtime, cell, nil)
		require.NoError(t, runtime.close())
		h.recordCheckpoint(t, report, name, h.candidate, committed, committed.snapshot(t), baselineProbes, true,
			map[string]string{
				"auth_sso_schema_version":       "3",
				"sso_unit_grant_schema_version": "2",
				"outer_version":                 h.candidate.Revision,
				"duplicate_rows":                "0",
			})
	}
}

func compareSSOOrder04RollbackTables(baseline, current *ssoSnapshot, markerTable string) error {
	for name, original := range baseline.Tables {
		if name == markerTable {
			continue
		}
		actual, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("pre-commit rollback removed table %s", name)
		}
		if err := compareSSOTableWithAdditions(name, original, actual, nil); err != nil {
			return fmt.Errorf("pre-commit rollback changed %s: %w", name, err)
		}
		if err := compareSSOIndexSet(name, original.Indexes, actual.Indexes, nil); err != nil {
			return fmt.Errorf("pre-commit rollback changed indexes on %s: %w", name, err)
		}
		if err := compareSSOForeignKeySet(name, original.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return fmt.Errorf("pre-commit rollback changed foreign keys on %s: %w", name, err)
		}
	}
	return nil
}

func assertSSOOrder04MigrationRolledBack(t *testing.T, target *ssoUpgradeTarget, baseline *ssoSnapshot, scope string) {
	t.Helper()
	current := target.snapshot(t)
	markerTable, version := "auth_sso_schema_version", 0
	if scope == "orgunit" {
		markerTable = "sso_unit_grant_schema_version"
	}
	require.NoError(t, compareSSOOrder04RollbackTables(baseline, current, markerTable))
	for name := range ssoOrder04AddedTables {
		require.NotContains(t, current.Tables, name, "pre-commit rollback retained %s", name)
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
	require.NoError(t, validateSSOOrder04Marker(current, markerTable, version))
}

func assertSSOOrder04AuthCommitted(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	snapshot := target.snapshot(t)
	require.NoError(t, validateSSOOrder04Marker(snapshot, "auth_sso_schema_version", 3))
	require.Contains(t, snapshot.Tables["auth_sso_binding_revisions"].Columns, "coverage_sha256")
	for _, table := range []string{"auth_sso_user_watermarks", "auth_sso_retired_subjects"} {
		require.NoError(t, validateSSOOrder04AddedTable(table, snapshot.Tables[table], snapshot.Engine))
	}
	for table, columns := range ssoOrder04AddedColumns {
		if !strings.HasPrefix(table, "auth_") {
			continue
		}
		data, ok := snapshot.Tables[table]
		require.True(t, ok, "auth table %s missing", table)
		for column := range columns {
			require.Contains(t, data.Columns, column, "auth table %s missing %s", table, column)
		}
	}
	require.NotContains(t, snapshot.Tables, "sso_unit_rule_targets")
	require.NotContains(t, snapshot.Tables, "org_deletions")
}

func assertSSOOrder04OrgunitCommitted(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	snapshot := target.snapshot(t)
	require.NoError(t, validateSSOOrder04Marker(snapshot, "sso_unit_grant_schema_version", 2))
	require.NoError(t, validateSSOOrder04AddedTable("sso_unit_rule_targets",
		snapshot.Tables["sso_unit_rule_targets"], snapshot.Engine))
	authority, ok := snapshot.Tables["sso_unit_link_authority"]
	require.True(t, ok)
	require.Contains(t, authority.Columns, "mapped_org_admin")
	require.NoError(t, validateSSOOrder04Marker(snapshot, "auth_sso_schema_version", 1))
	require.NotContains(t, snapshot.Tables, "auth_sso_user_watermarks")
	require.NotContains(t, snapshot.Tables, "auth_sso_retired_subjects")
	require.NotContains(t, snapshot.Tables, "org_deletions")
}

func TestSSOCandidateSchemaAdditionsClassifyOrder04Tables(t *testing.T) {
	order02Rollback := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sso_schema_version":   {},
		"auth_sso_user_watermarks":  {},
		"auth_sso_retired_subjects": {},
	}}
	tables, columns := ssoCandidateSchemaAdditions(order02Rollback)
	require.True(t, tables["auth_sso_schema_version"])
	require.True(t, tables["auth_sso_user_watermarks"])
	require.True(t, tables["auth_sso_retired_subjects"])
	require.False(t, tables["sso_unit_rule_targets"])
	require.Contains(t, columns, "auth_sso_bindings")
	require.True(t, columns["auth_sso_bindings"]["suspended"].HasDefault)
	require.NotContains(t, columns, "sso_unit_link_authority")

	full := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sso_schema_version":       {},
		"auth_sso_user_watermarks":      {},
		"auth_sso_retired_subjects":     {},
		"sso_unit_grant_schema_version": {},
		"sso_unit_rule_targets":         {},
		"org_deletions":                 {},
	}}
	tables, columns = ssoCandidateSchemaAdditions(full)
	for _, name := range []string{"auth_sso_user_watermarks", "sso_unit_rule_targets", "org_deletions"} {
		require.True(t, tables[name], name)
	}
	require.Contains(t, columns, "sso_unit_link_authority")
	require.True(t, columns["sso_unit_link_authority"]["mapped_org_admin"].HasDefault)
}
