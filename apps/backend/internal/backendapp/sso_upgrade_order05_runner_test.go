package backendapp

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	authstore "github.com/kandev/kandev/internal/auth/store"
)

func (h *ssoUpgradeHarness) runSSOOrder05UpgradeCell(t *testing.T, cell ssoUpgradeCell) {
	t.Helper()
	baseline, probes := h.capturePriorBaseline(t, cell)
	cellReport := &ssoUpgradeCellReport{
		Engine: cell.Engine, EngineVersion: probes.EngineVersion,
		Checkpoints: map[string]*ssoUpgradeCheck{}, BaselineProbes: probes,
	}
	h.report.Cells[cell.Name] = cellReport
	h.recordCheckpoint(t, cellReport, "baseline", h.prior, baseline, baseline.snapshot(t), probes, true, nil)
	controlSnapshots, historicalSnapshots := h.captureMainlineControls(t, cell, baseline.snapshot(t), 3, cellReport)
	h.runSSOOrder05NormalBoots(t, cell, baseline, controlSnapshots, probes, cellReport)
	h.runSSOOrder05UnsupportedOptIn(t, cell, baseline, controlSnapshots, probes, cellReport)
	h.runSSOMatchedPriorRestore(t, cell, baseline, probes, historicalSnapshots, cellReport)
	h.runSSOOrder05AuthFaults(t, cell, baseline, controlSnapshots, probes, cellReport)
}

func (h *ssoUpgradeHarness) runSSOOrder05NormalBoots(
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
		h.assertSSOOrder05Matches(t, baseline, controls[index+1], target, baselineProbes, runtime, cell, nil)
		require.NoError(t, runtime.close())
		details := map[string]string{
			"auth_sso_schema_version":       "3",
			"sso_unit_grant_schema_version": "2",
			"sso_mode":                      "legacy",
		}
		if h.order == "06" {
			details["oidc_plugin_installed"] = "false"
		}
		h.recordCheckpoint(t, report, label, h.candidate, target, target.snapshot(t), baselineProbes, true, details)
	}
}

func (h *ssoUpgradeHarness) runSSOOrder05UnsupportedOptIn(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
	extraFiles := target.seedDeclaredV2Plugin(t)
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	h.assertSSOOrder05Matches(t, baseline, controls[1], target, baselineProbes, runtime, cell, extraFiles)
	require.NoError(t, runtime.close())
	details := map[string]string{
		"declared_v2_files":             "1",
		"legacy_login_unchanged":        "true",
		"auth_sso_schema_version":       "3",
		"sso_unit_grant_schema_version": "2",
	}
	if h.order == "06" {
		details["oidc_plugin_installed"] = "false"
	}
	h.recordCheckpoint(t, report, "unsupported-opt-in", h.candidate, target, target.snapshot(t), baselineProbes, true, details)
	require.NotEmpty(t, extraFiles)
}

func (h *ssoUpgradeHarness) assertSSOOrder05Matches(
	t *testing.T, baseline *ssoUpgradeTarget, control *ssoSnapshot, target *ssoUpgradeTarget,
	baselineProbes *ssoCellProbes, runtime *ssoUpgradeRuntime, cell ssoUpgradeCell, allowedExtraFiles map[string]bool,
) {
	t.Helper()
	current := target.snapshot(t)
	if h.order == "06" {
		require.Empty(t, allowedExtraFiles, "Order 06 retry checkpoints do not allow unapproved home files")
		require.NoError(t, compareSSOOrder06Snapshots(
			control, current, h.control.Revision, target.schemaVersion(t), nil,
		))
	} else {
		require.NoError(t, compareSSOOrder05Snapshots(
			control, current, h.control.Revision, target.schemaVersion(t), allowedExtraFiles,
		))
	}
	assertSSOOrder05TablesComplete(t, target)
	target.assertSchemaVersion(t, h.candidate.Revision)
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "legacy behavior changed after order 05 schema expansion")
}

func assertSSOOrder05TablesComplete(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	for table, want := range map[string]int{"auth_sso_schema_version": 3, "sso_unit_grant_schema_version": 2} {
		var count, version int
		require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM `+table), table)
		require.Equal(t, 1, count, table)
		require.NoError(t, raw.Get(&version, `SELECT version FROM `+table+` WHERE id = 1`), table)
		require.Equal(t, want, version, table)
	}
	var coverageDefault string
	var nullable string
	var dataType string
	err := raw.QueryRow(`SELECT dflt_value, "notnull", type FROM pragma_table_info('auth_sso_binding_revisions')
		WHERE name = 'coverage_sha256'`).Scan(&coverageDefault, &nullable, &dataType)
	if target.engine == "postgres" {
		err = raw.QueryRow(`SELECT COALESCE(column_default, ''), is_nullable, data_type
			FROM information_schema.columns WHERE table_name = 'auth_sso_binding_revisions'
			AND column_name = 'coverage_sha256'`).Scan(&coverageDefault, &nullable, &dataType)
		require.NoError(t, err)
		require.Equal(t, "NO", nullable)
		require.Equal(t, "text", dataType)
	} else {
		require.NoError(t, err)
		require.Equal(t, "1", nullable)
		require.Equal(t, "TEXT", dataType)
	}
	require.Contains(t, coverageDefault, "''")
	var populated int
	require.NoError(t, raw.Get(&populated, `SELECT COUNT(*) FROM auth_sso_binding_revisions
		WHERE coverage_sha256 <> ''`))
	require.Zero(t, populated, "pre-05 revision rows must not be backfilled")
}

func (h *ssoUpgradeHarness) runSSOOrder05AuthFaults(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	baselineSnapshot := baseline.snapshot(t)
	interrupted := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, interrupted, cell, baselineSnapshot)
	if h.order == "06" {
		rewindSSOOrder06AuthExpansion(t, interrupted, cell.Engine)
	}
	installAuthOrder05VersionFailure(t, interrupted)
	raw := interrupted.rawDB(t)
	_, err := authstore.New(raw, raw)
	require.ErrorContains(t, err, "injected SSO v3 version failure")
	assertSSOOrder05AuthRolledBack(t, interrupted, baselineSnapshot)
	h.recordCheckpoint(t, report, "auth-interrupt-before-commit", h.candidate, interrupted,
		interrupted.snapshot(t), nil, false,
		map[string]string{
			"failure": "SSO schema version constraint", "auth_sso_schema_version": "2",
			"outer_version": h.prior.Revision, "retry": "pending",
		})
	if h.order == "06" {
		recordSSOOrder06RetryEffect(t, report, "auth-interrupt-before-commit", interrupted)
	}
	removeAuthOrder05VersionFailure(t, interrupted)
	first, err := authstore.New(raw, raw)
	require.NoError(t, err)
	require.NotNil(t, first)
	assertSSOOrder05TablesComplete(t, interrupted)
	interrupted.assertSchemaVersion(t, h.prior.Revision)
	h.recordCheckpoint(t, report, "auth-interrupt-retry-1", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true,
		map[string]string{"auth_sso_schema_version": "3", "outer_version": h.prior.Revision, "table_present": "true"})
	if h.order == "06" {
		recordSSOOrder06RetryEffect(t, report, "auth-interrupt-retry-1", interrupted)
	}
	second, err := authstore.New(raw, raw)
	require.NoError(t, err)
	require.NotNil(t, second)
	assertSSOOrder05TablesComplete(t, interrupted)
	h.recordCheckpoint(t, report, "auth-interrupt-retry-2", h.candidate, interrupted,
		interrupted.snapshot(t), nil, true,
		map[string]string{"auth_sso_schema_version": "3", "outer_version": h.prior.Revision, "duplicate_rows": "0"})
	if h.order == "06" {
		recordSSOOrder06RetryEffect(t, report, "auth-interrupt-retry-2", interrupted)
	}
	h.runSSOOrder05PostCommitRetries(t, cell, baseline, controls, baselineProbes, report)
}

func (h *ssoUpgradeHarness) runSSOOrder05PostCommitRetries(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport,
) {
	t.Helper()
	baselineSnapshot := baseline.snapshot(t)
	for index, name := range []string{"auth-post-commit-retry-1", "auth-post-commit-retry-2"} {
		// Login probes write rows. Each replay needs its own copy so its startup
		// count and probe history match the control being compared.
		target := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, target, cell, baselineSnapshot)
		if h.order == "06" {
			rewindSSOOrder06AuthExpansion(t, target, cell.Engine)
		}
		raw := target.rawDB(t)
		committed, err := authstore.New(raw, raw)
		require.NoError(t, err)
		require.NotNil(t, committed)
		assertSSOOrder05TablesComplete(t, target)
		target.assertSchemaVersion(t, h.prior.Revision)
		if index == 0 {
			h.recordCheckpoint(t, report, "auth-interrupt-after-commit-before-version-ack", h.candidate, target,
				target.snapshot(t), nil, true,
				map[string]string{"auth_sso_schema_version": "3", "outer_version": h.prior.Revision, "table_present": "true"})
			if h.order == "06" {
				recordSSOOrder06RetryEffect(t, report, "auth-interrupt-after-commit-before-version-ack", target)
			}
		}
		for range index {
			runtime, err := h.boot(t.Context(), h.candidate, target, cell)
			require.NoError(t, err)
			require.NoError(t, runtime.close())
		}
		runtime, err := h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		checkpointSnapshot := target.snapshot(t)
		h.assertSSOOrder05Matches(t, baseline, controls[index+1], target, baselineProbes, runtime, cell, nil)
		require.NoError(t, runtime.close())
		if h.order != "06" {
			checkpointSnapshot = target.snapshot(t)
		}
		details := map[string]string{
			"auth_sso_schema_version": "3", "sso_unit_grant_schema_version": "2",
			"outer_version": h.candidate.Revision, "duplicate_rows": "0",
		}
		h.recordCheckpoint(t, report, name, h.candidate, target, checkpointSnapshot, baselineProbes, true, details)
		if h.order == "06" {
			recordSSOOrder06RetryEffect(t, report, name, target)
		}
	}
}

func installAuthOrder05VersionFailure(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	if target.engine == "sqlite" {
		_, err := raw.Exec(`CREATE TRIGGER auth_sso_v3_version_failure
			BEFORE UPDATE ON auth_sso_schema_version
			WHEN NEW.version = 3
			BEGIN SELECT RAISE(ABORT, 'injected SSO v3 version failure'); END`)
		require.NoError(t, err)
		return
	}
	_, err := raw.Exec(`CREATE OR REPLACE FUNCTION auth_sso_v3_version_failure() RETURNS trigger AS $$
		BEGIN
			IF NEW.version = 3 THEN RAISE EXCEPTION 'injected SSO v3 version failure'; END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql`)
	require.NoError(t, err)
	_, err = raw.Exec(`CREATE TRIGGER auth_sso_v3_version_failure
		BEFORE UPDATE ON auth_sso_schema_version
		FOR EACH ROW EXECUTE FUNCTION auth_sso_v3_version_failure()`)
	require.NoError(t, err)
}

func removeAuthOrder05VersionFailure(t *testing.T, target *ssoUpgradeTarget) {
	t.Helper()
	raw := target.rawDB(t)
	if target.engine == "sqlite" {
		_, err := raw.Exec(`DROP TRIGGER auth_sso_v3_version_failure`)
		require.NoError(t, err)
		return
	}
	_, err := raw.Exec(`DROP TRIGGER auth_sso_v3_version_failure ON auth_sso_schema_version`)
	require.NoError(t, err)
	_, err = raw.Exec(`DROP FUNCTION auth_sso_v3_version_failure()`)
	require.NoError(t, err)
}

func assertSSOOrder05AuthRolledBack(t *testing.T, target *ssoUpgradeTarget, baseline *ssoSnapshot) {
	t.Helper()
	current := target.snapshot(t)
	require.NoError(t, compareSSOOrder05RollbackTables(baseline, current))
	require.NoError(t, validateSSOOrder04Marker(current, "auth_sso_schema_version", 2))
	require.NoError(t, validateSSOOrder04Marker(current, "sso_unit_grant_schema_version", 2))
	require.NotContains(t, current.Tables["auth_sso_binding_revisions"].Columns, "coverage_sha256")
	require.Equal(t, baseline.Files, current.Files)
	var version int
	raw := target.rawDB(t)
	require.NoError(t, raw.Get(&version, `SELECT version FROM auth_sso_schema_version WHERE id = 1`))
	require.Equal(t, 2, version)
	if target.engine == "sqlite" {
		var count int
		require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM pragma_table_info('auth_sso_binding_revisions')
			WHERE name = 'coverage_sha256'`))
		require.Zero(t, count)
	} else {
		var count int
		require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM information_schema.columns
			WHERE table_name = 'auth_sso_binding_revisions' AND column_name = 'coverage_sha256'`))
		require.Zero(t, count)
	}
}

func compareSSOOrder05RollbackTables(baseline, current *ssoSnapshot) error {
	for name, original := range baseline.Tables {
		if name == "auth_sso_schema_version" {
			continue
		}
		actual, ok := current.Tables[name]
		if !ok {
			return fmt.Errorf("v3 pre-commit rollback removed table %s", name)
		}
		if err := compareSSOTableWithAdditions(name, original, actual, nil); err != nil {
			return fmt.Errorf("v3 pre-commit rollback changed %s: %w", name, err)
		}
		if err := compareSSOIndexSet(name, original.Indexes, actual.Indexes, nil); err != nil {
			return fmt.Errorf("v3 pre-commit rollback changed indexes on %s: %w", name, err)
		}
		if err := compareSSOForeignKeySet(name, original.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return fmt.Errorf("v3 pre-commit rollback changed foreign keys on %s: %w", name, err)
		}
	}
	return nil
}
