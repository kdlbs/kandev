package backendapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kandev/kandev/internal/common/config"
	pluginmanifest "github.com/kandev/kandev/internal/plugins/manifest"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
)

func ssoUpgradeCells() []ssoUpgradeCell {
	var cells []ssoUpgradeCell
	for _, engine := range []string{"sqlite", "postgres"} {
		cells = append(cells,
			ssoUpgradeCell{Name: engine + "/auth-off/no-tenancy", Engine: engine, Mode: ssoUpgradeMode{UsageHistory: true}},
			ssoUpgradeCell{Name: engine + "/local/tenancy-off", Engine: engine, Mode: ssoUpgradeMode{Auth: true, UsageHistory: true}},
			ssoUpgradeCell{Name: engine + "/local/tenancy-on", Engine: engine, Mode: ssoUpgradeMode{Auth: true, MultiTenancy: true, UsageHistory: true}},
			ssoUpgradeCell{Name: engine + "/legacy-plugin/tenancy-off", Engine: engine, Mode: ssoUpgradeMode{Auth: true, LegacyPlugin: true, UsageHistory: true}},
			ssoUpgradeCell{Name: engine + "/legacy-plugin/tenancy-on", Engine: engine, Mode: ssoUpgradeMode{Auth: true, MultiTenancy: true, LegacyPlugin: true, UsageHistory: true}},
		)
	}
	return cells
}

func setSSOUpgradeFeatureEnvironment(t *testing.T, mode ssoUpgradeMode) {
	t.Helper()
	for name, enabled := range map[string]bool{
		"KANDEV_FEATURES_AUTH":          mode.Auth,
		"KANDEV_FEATURES_MULTI_TENANCY": mode.MultiTenancy,
		"KANDEV_FEATURES_USAGE_HISTORY": mode.UsageHistory,
	} {
		t.Setenv(name, strconv.FormatBool(enabled))
	}
}

func TestSSOUpgradeBootRejectsEnvironmentOverridesThatDoNotMatchCell(t *testing.T) {
	cases := []struct {
		name string
		cell ssoUpgradeCell
		env  string
	}{
		{
			name: "auth",
			cell: ssoUpgradeCell{Name: "sqlite/local/tenancy-off", Engine: "sqlite", Mode: ssoUpgradeMode{Auth: true, UsageHistory: true}},
			env:  "KANDEV_FEATURES_AUTH",
		},
		{
			name: "multi tenancy",
			cell: ssoUpgradeCell{Name: "sqlite/local/tenancy-on", Engine: "sqlite", Mode: ssoUpgradeMode{Auth: true, MultiTenancy: true, UsageHistory: true}},
			env:  "KANDEV_FEATURES_MULTI_TENANCY",
		},
		{
			name: "usage history",
			cell: ssoUpgradeCell{Name: "sqlite/local/tenancy-off", Engine: "sqlite", Mode: ssoUpgradeMode{Auth: true, UsageHistory: true}},
			env:  "KANDEV_FEATURES_USAGE_HISTORY",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			setSSOUpgradeFeatureEnvironment(t, testCase.cell.Mode)
			t.Setenv(testCase.env, "false")
			target := newSSOUpgradeTarget(t, "sqlite")
			harness := &ssoUpgradeHarness{}
			_, err := harness.boot(
				context.Background(),
				ssoUpgradeBuild{Name: "candidate", Revision: strings.Repeat("a", 40)},
				target,
				testCase.cell,
			)
			require.ErrorContains(t, err, "resolved feature flags do not match selected SSO upgrade cell")
		})
	}
}

func selectSSOUpgradeCells(cells []ssoUpgradeCell, requested string) ([]ssoUpgradeCell, error) {
	if requested == "" {
		return append([]ssoUpgradeCell(nil), cells...), nil
	}
	for _, cell := range cells {
		if cell.Name == requested {
			return []ssoUpgradeCell{cell}, nil
		}
	}
	return nil, fmt.Errorf("unknown SSO upgrade cell %q", requested)
}

func TestSSOUpgradeCellSelectorIsOptInAndExact(t *testing.T) {
	cells := ssoUpgradeCells()
	all, err := selectSSOUpgradeCells(cells, "")
	require.NoError(t, err)
	require.Len(t, all, 10, "the default matrix must preserve all ten cells")

	selected, err := selectSSOUpgradeCells(cells, "sqlite/local/tenancy-off")
	require.NoError(t, err)
	require.Equal(t, []ssoUpgradeCell{cells[1]}, selected)

	_, err = selectSSOUpgradeCells(cells, "sqlite/unknown")
	require.ErrorContains(t, err, "unknown SSO upgrade cell")
}

// ssoCandidateSchemaAdditions classifies the additive auth and orgunit schema
// present in a candidate snapshot so earlier order comparators can allow only
// the verified additions without widening historical comparisons.
func ssoCandidateSchemaAdditions(snapshot *ssoSnapshot) (map[string]bool, map[string]map[string]ssoColumnExpectation) {
	authVersion, _, authErr := ssoMarkerVersionFromSnapshot(snapshot, "auth_sso_schema_version")
	grantVersion, _, grantErr := ssoMarkerVersionFromSnapshot(snapshot, "sso_unit_grant_schema_version")
	if authErr != nil || grantErr != nil {
		return nil, nil
	}
	addedTables := map[string]bool{}
	var addedColumns map[string]map[string]ssoColumnExpectation
	if authVersion >= 1 && authVersion <= 3 {
		for name := range ssoOrder02Tables {
			addedTables[name] = true
		}
		addedColumns = cloneSSOColumnExpectations(ssoCandidateAddedColumns)
	}
	if authVersion >= 2 && authVersion <= 3 {
		addedTables["auth_sso_user_watermarks"] = true
		addedTables["auth_sso_retired_subjects"] = true
		addedColumns = ssoOrder04AddedColumnsWithBase(addedColumns)
		if grantVersion < 2 {
			delete(addedColumns, "sso_unit_link_authority")
		}
	}
	if grantVersion >= 1 && grantVersion <= 2 {
		for name := range ssoOrder03V1AddedTables {
			addedTables[name] = true
		}
	}
	if grantVersion == 2 {
		addedTables["sso_unit_rule_targets"] = true
		addedColumns = ssoOrder04AddedColumnsWithBase(addedColumns)
	}
	if authVersion == 3 {
		addedColumns = ssoWithCoverageColumns(addedColumns)
	}
	return addedTables, addedColumns
}

func ssoWithCoverageColumns(base map[string]map[string]ssoColumnExpectation) map[string]map[string]ssoColumnExpectation {
	combined := make(map[string]map[string]ssoColumnExpectation, len(base)+1)
	for table, columns := range base {
		copied := make(map[string]ssoColumnExpectation, len(columns))
		for name, expectation := range columns {
			copied[name] = expectation
		}
		combined[table] = copied
	}
	for table, columns := range ssoOrder05CoverageColumn {
		if combined[table] == nil {
			combined[table] = make(map[string]ssoColumnExpectation, len(columns))
		}
		for name, expectation := range columns {
			combined[table][name] = expectation
		}
	}
	return combined
}

func ssoSnapshotHasCoverageColumn(snapshot *ssoSnapshot) bool {
	table, ok := snapshot.Tables["auth_sso_binding_revisions"]
	if !ok {
		return false
	}
	for _, column := range table.Columns {
		if column == "coverage_sha256" {
			return true
		}
	}
	return false
}

// Pinned control binaries compile the shared harness without candidate migration APIs.
type prepareFixtureFunc func(*testing.T, *ssoUpgradeTarget)

func testSSOUpgradeCompatibility(t *testing.T, prepare ...prepareFixtureFunc) {
	dsn := os.Getenv("KANDEV_TEST_POSTGRES_DSN")
	requestedCell := strings.TrimSpace(os.Getenv(ssoUpgradeCellEnv))
	if dsn == "" && requestedCell == "" {
		t.Skip("KANDEV_TEST_POSTGRES_DSN is required; set it to run both engines without skips")
	}
	if strings.TrimSpace(os.Getenv(ssoUpgradePriorSourceEnv)) == "" {
		t.Skip("pinned prior-build proof requires an extracted source tree via " + ssoUpgradePriorSourceEnv)
	}
	order := ssoUpgradeSelectedOrder()
	priorRevision := ssoUpgradeSelectedPriorRevision()
	manifestPath, fixtureRevision := ssoUpgradeManifestForOrder(t, order)
	manifestData, err := os.ReadFile(manifestPath)
	require.NoError(t, err)
	var manifest struct {
		FixtureRevision string `json:"fixture_revision"`
		SourceRevision  string `json:"source_revision"`
		Engines         map[string]struct {
			Fixture string `json:"fixture"`
			SHA256  string `json:"sha256"`
		} `json:"engines"`
	}
	require.NoError(t, json.Unmarshal(manifestData, &manifest))
	require.Equal(t, fixtureRevision, manifest.FixtureRevision)
	require.Equal(t, priorRevision, manifest.SourceRevision)
	for _, engine := range []string{"sqlite", "postgres"} {
		fixture, ok := manifest.Engines[engine]
		require.True(t, ok, "manifest is missing %s schema fixture", engine)
		data, err := os.ReadFile(filepath.Join(filepath.Dir(manifestPath), filepath.FromSlash(fixture.Fixture)))
		require.NoError(t, err, "%s schema fixture", engine)
		if fixture.SHA256 != "" {
			digest := sha256.Sum256(data)
			require.Equal(t, fixture.SHA256, hex.EncodeToString(digest[:]), "%s schema fixture digest", engine)
		}
	}

	cells, err := selectSSOUpgradeCells(ssoUpgradeCells(), requestedCell)
	require.NoError(t, err)
	if requestedCell == "" {
		require.Len(t, cells, 10, "order %s requires all ten engine/mode cells", order)
	} else {
		require.Len(t, cells, 1, "focused upgrade selection must include exactly one cell")
		if cells[0].Engine == "postgres" && dsn == "" {
			t.Fatalf("KANDEV_TEST_POSTGRES_DSN is required for selected PostgreSQL cell %q", requestedCell)
		}
	}
	expectedNames := map[string]bool{
		"sqlite/auth-off/no-tenancy":         true,
		"sqlite/local/tenancy-off":           true,
		"sqlite/local/tenancy-on":            true,
		"sqlite/legacy-plugin/tenancy-off":   true,
		"sqlite/legacy-plugin/tenancy-on":    true,
		"postgres/auth-off/no-tenancy":       true,
		"postgres/local/tenancy-off":         true,
		"postgres/local/tenancy-on":          true,
		"postgres/legacy-plugin/tenancy-off": true,
		"postgres/legacy-plugin/tenancy-on":  true,
	}
	seen := map[string]bool{}
	for _, cell := range cells {
		require.True(t, expectedNames[cell.Name], "unexpected cell %q", cell.Name)
		require.False(t, seen[cell.Name], "duplicate cell %q", cell.Name)
		seen[cell.Name] = true
	}
	if requestedCell == "" {
		require.Equal(t, len(expectedNames), len(seen))
	}

	controlRevision := ssoUpgradeSelectedControlRevision()
	harness := &ssoUpgradeHarness{
		order:           order,
		prior:           ssoUpgradeBuild{Name: "prior", Revision: manifest.SourceRevision},
		control:         ssoUpgradeBuild{Name: "base-control", Revision: controlRevision},
		candidate:       ssoUpgradeBuild{Name: "candidate", Revision: ssoCurrentRevision(t)},
		fixtureRevision: manifest.FixtureRevision,
		report: &ssoUpgradeReport{
			FixtureRevision: manifest.FixtureRevision,
			PriorRevision:   manifest.SourceRevision,
			ControlRevision: controlRevision,
			Cells:           make(map[string]*ssoUpgradeCellReport),
		},
	}
	harness.preparePriorBinary(t)
	harness.prepareControlBinary(t)
	if order == "06" {
		harness.recordSSOOrder06BuildProvenance(t)
	}
	for _, cell := range cells {
		cell := cell
		t.Run(cell.Name, func(t *testing.T) {
			setSSOUpgradeFeatureEnvironment(t, cell.Mode)
			if order == "06" {
				harness.runSSOOrder06UpgradeCell(t, cell)
				return
			}
			if order == "01" {
				harness.runUpgradeCell(t, cell)
				return
			}
			require.Len(t, prepare, 1)
			harness.runSSOOrdinaryCompatibilityCell(t, cell, prepare[0])
		})
	}
	harness.report.CandidateRev = harness.candidate.Revision
	if path := os.Getenv("KANDEV_SSO_UPGRADE_REPORT"); path != "" {
		encoded, err := json.MarshalIndent(harness.report, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, encoded, 0o600))
	}
}

func ssoCurrentRevision(t *testing.T) string {
	t.Helper()
	commit, err := runGitCommand("rev-parse", "HEAD")
	if err != nil {
		return "working-tree"
	}
	status, _ := runGitCommand("status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		return strings.TrimSpace(commit) + "-dirty"
	}
	return strings.TrimSpace(commit)
}

func runGitCommand(args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = filepath.Join("..", "..", "..")
	output, err := command.Output()
	return string(output), err
}

func (h *ssoUpgradeHarness) runUpgradeCell(t *testing.T, cell ssoUpgradeCell) {
	t.Helper()
	ctx := t.Context()

	baselineTarget := newSSOUpgradeTarget(t, cell.Engine)
	baselineTarget.applyPriorSchema(t)
	h.runPriorAction(t, baselineTarget, cell, "seed-snapshot")
	baselineSnapshot := baselineTarget.snapshot(t)
	baselineTables := ssoTableDigests(baselineSnapshot)
	require.NotEmpty(t, baselineTables)
	baselineTarget.assertSchemaVersion(t, h.prior.Revision)
	probeTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, probeTarget, cell, baselineSnapshot)
	baselineProbes := h.runPriorAction(t, probeTarget, cell, "probe")
	baselineProbeDigest := ssoProbeDigest(baselineProbes)
	cellReport := &ssoUpgradeCellReport{
		Engine: cell.Engine, EngineVersion: baselineProbes.EngineVersion,
		Checkpoints: map[string]*ssoUpgradeCheck{}, BaselineProbes: baselineProbes,
	}
	h.report.Cells[cell.Name] = cellReport
	h.recordCheckpoint(t, cellReport, "baseline", h.prior, baselineTarget, baselineSnapshot, baselineProbes, true, nil)
	controlSnapshots, historicalSnapshots := h.captureMainlineControls(t, cell, baselineSnapshot, 3, cellReport)

	assertSnapshotMatches := func(label string, target *ssoUpgradeTarget, snapshot, expected *ssoSnapshot,
		allowedExtra map[string]bool, expectedVersion, version string, missingExpectedTables map[string]bool) {
		t.Helper()
		adjustedExpected := expected
		if len(missingExpectedTables) != 0 {
			adjustedExpected = cloneSSOSnapshot(expected)
			for table := range missingExpectedTables {
				if _, ok := adjustedExpected.Tables[table]; !ok {
					t.Fatalf("%s cannot omit non-baseline table %s", label, table)
				}
				if _, ok := snapshot.Tables[table]; ok {
					t.Fatalf("%s unexpectedly restored table %s", label, table)
				}
				delete(adjustedExpected.Tables, table)
			}
		}
		_, hasOrder02Schema := snapshot.Tables["auth_sso_schema_version"]
		_, hasOrder03Schema := snapshot.Tables["sso_unit_grant_schema_version"]
		addedTables, addedColumns := ssoCandidateSchemaAdditions(snapshot)
		if err := compareSSOUpgradeSnapshots(adjustedExpected, snapshot, expectedVersion, version,
			addedTables, addedColumns, allowedExtra); err != nil {
			t.Fatalf("%s comparison failed: %v", label, err)
		}
		if hasOrder02Schema {
			assertSSOTablesComplete(t, target)
			assertSSOSessionSnapshotPreserved(t, snapshot, expected)
		}
		if hasOrder03Schema {
			for name := range ssoOrder03V1AddedTables {
				if name == "org_deletions" {
					continue
				}
				require.NoError(t, validateSSOGrantTable(name, snapshot.Tables[name], snapshot.Engine, "1"))
			}
			assertSSOOrder03TablesComplete(t, target)
		}
		target.assertSchemaVersion(t, version)
	}
	assertMatches := func(label string, target *ssoUpgradeTarget, snapshot, expected *ssoSnapshot,
		probes *ssoCellProbes, allowedExtra map[string]bool, expectedVersion, version string) {
		t.Helper()
		assertSnapshotMatches(label, target, snapshot, expected, allowedExtra, expectedVersion, version, nil)
		require.Equal(t, baselineProbes, probes, "%s probe drift", label)
		require.Equal(t, baselineProbeDigest, ssoProbeDigest(probes))
	}

	// Login and workspace probes mutate the database. Start each sequence
	// from its own prior backup, then reopen the same upgraded installation
	// for every restart so indexes, constraints and triggers survive.
	for restarts, label := range []string{"upgrade", "restart-1", "restart-2"} {
		target := newSSOUpgradeTarget(t, cell.Engine)
		h.restoreSnapshot(t, target, cell, baselineSnapshot)
		for range restarts {
			rt, err := h.boot(ctx, h.candidate, target, cell)
			require.NoError(t, err)
			require.NoError(t, rt.close())
			target.assertSchemaVersion(t, h.candidate.Revision)
		}
		rt, err := h.boot(ctx, h.candidate, target, cell)
		require.NoError(t, err)
		snapshot := target.snapshot(t)
		probes := rt.probes(t, cell)
		assertMatches(label, target, snapshot, controlSnapshots[restarts+1], probes, nil, h.control.Revision, h.candidate.Revision)
		require.NoError(t, rt.close())
		h.recordCheckpoint(t, cellReport, label, h.candidate, target, snapshot, probes, true, nil)
	}

	// Unsupported opt-in: a declaration alone cannot enable v2 or change legacy behavior.
	optInTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, optInTarget, cell, baselineSnapshot)
	extraFiles := optInTarget.seedDeclaredV2Plugin(t)
	optInRT, err := h.boot(ctx, h.candidate, optInTarget, cell)
	require.NoError(t, err)
	optInSnapshot := optInTarget.snapshot(t)
	optInProbes := optInRT.probes(t, cell)
	assertMatches("unsupported opt-in", optInTarget, optInSnapshot, controlSnapshots[1], optInProbes, extraFiles,
		h.control.Revision, h.candidate.Revision)
	require.NoError(t, optInRT.close())
	h.recordCheckpoint(t, cellReport, "unsupported-opt-in", h.candidate, optInTarget, optInSnapshot, optInProbes, true,
		map[string]string{"declared_v2_files": "1", "legacy_login_unchanged": "true"})

	// Matched prior-build restore into a fresh empty target.
	restoreTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, restoreTarget, cell, baselineSnapshot)
	h.runPriorAction(t, restoreTarget, cell, "snapshot")
	restoreSnapshot := restoreTarget.snapshot(t)
	restoreTarget.assertSchemaVersion(t, h.prior.Revision)
	restoreProbeTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, restoreProbeTarget, cell, restoreSnapshot)
	restoreProbes := h.runPriorAction(t, restoreProbeTarget, cell, "probe")
	assertMatches("restore", restoreTarget, restoreSnapshot, historicalSnapshots[1], restoreProbes, nil,
		h.prior.Revision, h.prior.Revision)
	restoreDetails := map[string]string{
		"comparison":       "strict prior snapshot after the same startup count",
		"matched_startups": "2",
	}
	if h.order == "06" {
		restoreDetails = ssoOrder06PriorReferenceDetails(historicalSnapshots[1], 2)
	}
	h.recordCheckpoint(t, cellReport, "matched-prior-restore", h.prior, restoreTarget, restoreSnapshot, restoreProbes, true,
		restoreDetails)

	// Roll back the real expansion before commit, then retry startup twice. The
	// fresh copy lacks the latest applicable expansion table, so the retries
	// prove it completes once and remains duplicate-free.
	interruptTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, interruptTarget, cell, baselineSnapshot)
	interruptTarget.dropAuthExternalGrantExpansion(t)
	interruptTarget.assertExpansionAbsent(t)
	interruptTarget.rollbackRealAuthExpansionBeforeCommit(t)
	interruptTarget.assertExpansionAbsent(t)
	interruptTarget.assertSchemaVersion(t, h.prior.Revision)
	interruptedSnapshot := interruptTarget.snapshot(t)
	assertSnapshotMatches("pre-commit rollback", interruptTarget, interruptedSnapshot, baselineSnapshot, nil,
		h.prior.Revision, h.prior.Revision, map[string]bool{"auth_external_agent_grants": true})
	h.recordCheckpoint(t, cellReport, "interrupt-before-commit", h.candidate, interruptTarget, interruptedSnapshot, nil, false,
		map[string]string{"interruption": "explicit transaction rollback", "expansion_reached": "true", "table_present": "false", "retry": "pending"})
	h.recordCheckpoint(t, cellReport, "expansion-before-commit", h.candidate, interruptTarget, interruptedSnapshot, nil, false,
		map[string]string{"schema_version": h.prior.Revision, "table_present_in_transaction": "true", "table_present_after_rollback": "false"})

	retryTarget := interruptTarget
	retryRT, err := h.boot(ctx, h.candidate, retryTarget, cell)
	require.NoError(t, err)
	retryCurrent := retryTarget.snapshot(t)
	retryTarget.assertExpansionComplete(t, baselineTables["auth_external_agent_grants"])
	assertSnapshotMatches("interrupt-retry-1", retryTarget, retryCurrent, controlSnapshots[1], nil,
		h.control.Revision, h.candidate.Revision, nil)
	require.NoError(t, retryRT.close())
	h.recordCheckpoint(t, cellReport, "interrupt-retry-1", h.candidate, retryTarget, retryCurrent, nil, true, nil)
	h.recordCheckpoint(t, cellReport, "expansion-after-commit", h.candidate, retryTarget, retryCurrent, nil, true,
		map[string]string{"schema_version": h.candidate.Revision, "duplicate_rows": "0"})

	expansionRetryRT, err := h.boot(ctx, h.candidate, retryTarget, cell)
	require.NoError(t, err)
	expansionRetrySnapshot := retryTarget.snapshot(t)
	retryTarget.assertExpansionComplete(t, baselineTables["auth_external_agent_grants"])
	expansionRetryProbes := expansionRetryRT.probes(t, cell)
	assertMatches("expansion-retry", retryTarget, expansionRetrySnapshot, controlSnapshots[2], expansionRetryProbes, nil,
		h.control.Revision, h.candidate.Revision)
	require.NoError(t, expansionRetryRT.close())
	h.recordCheckpoint(t, cellReport, "interrupt-retry-2", h.candidate, retryTarget, expansionRetrySnapshot, expansionRetryProbes, true, nil)
	h.recordCheckpoint(t, cellReport, "expansion-retry", h.candidate, retryTarget, expansionRetrySnapshot, expansionRetryProbes, true,
		map[string]string{"schema_version": h.candidate.Revision, "duplicate_rows": "0"})

	// Stop after repository expansion commits but before the version marker is
	// recorded. A restart must acknowledge the candidate exactly once.
	postCommitTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, postCommitTarget, cell, baselineSnapshot)
	postCommitTarget.dropAuthExternalGrantExpansion(t)
	postCommitTarget.assertExpansionAbsent(t)
	postCommitCfg := &config.Config{HomeDir: postCommitTarget.home}
	postCommitCfg.Database = postCommitTarget.cfg.Database
	postCommitCfg.Features.Auth = cell.Mode.Auth
	postCommitCfg.Features.MultiTenancy = cell.Mode.MultiTenancy
	postCommitCfg.Features.UsageHistory = cell.Mode.UsageHistory
	postCommitCfg.Auth.SessionTTLHours = 720
	_, _, postCommitCleanups, err := provideRepositories(ctx, postCommitCfg, newTestLogger(), h.candidate.Revision)
	require.NoError(t, err)
	postCommitTarget.assertExpansionComplete(t, baselineTables["auth_external_agent_grants"])
	postCommitTarget.assertSchemaVersion(t, h.prior.Revision)
	postCommitSnapshot := postCommitTarget.snapshot(t)
	assertSnapshotMatches("interrupt-after-commit", postCommitTarget, postCommitSnapshot, controlSnapshots[1], nil,
		h.control.Revision, h.prior.Revision, nil)
	h.recordCheckpoint(t, cellReport, "interrupt-after-commit-before-version-ack", h.candidate, postCommitTarget, postCommitSnapshot, nil, true,
		map[string]string{"startup": "repository initialization stopped before version acknowledgement", "table_present": "true"})
	for index := len(postCommitCleanups) - 1; index >= 0; index-- {
		if postCommitCleanups[index] != nil {
			require.NoError(t, postCommitCleanups[index]())
		}
	}
	postCommitTarget.waitForBackupRollover(t, h.prior.Revision)

	postCommitRetryRT, err := h.boot(ctx, h.candidate, postCommitTarget, cell)
	require.NoError(t, err)
	postCommitRetrySnapshot := postCommitTarget.snapshot(t)
	postCommitTarget.assertExpansionComplete(t, baselineTables["auth_external_agent_grants"])
	assertSnapshotMatches("post-commit-retry-1", postCommitTarget, postCommitRetrySnapshot, controlSnapshots[2], nil,
		h.control.Revision, h.candidate.Revision, nil)
	require.NoError(t, postCommitRetryRT.close())
	h.recordCheckpoint(t, cellReport, "post-commit-retry-1", h.candidate, postCommitTarget, postCommitRetrySnapshot, nil, true,
		map[string]string{"schema_version": h.candidate.Revision, "duplicate_rows": "0"})

	postCommitRestartRT, err := h.boot(ctx, h.candidate, postCommitTarget, cell)
	require.NoError(t, err)
	postCommitRestartSnapshot := postCommitTarget.snapshot(t)
	postCommitTarget.assertExpansionComplete(t, baselineTables["auth_external_agent_grants"])
	postCommitRestartProbes := postCommitRestartRT.probes(t, cell)
	assertMatches("post-commit-retry-2", postCommitTarget, postCommitRestartSnapshot, controlSnapshots[3],
		postCommitRestartProbes, nil, h.control.Revision, h.candidate.Revision)
	require.NoError(t, postCommitRestartRT.close())
	h.recordCheckpoint(t, cellReport, "post-commit-retry-2", h.candidate, postCommitTarget, postCommitRestartSnapshot, postCommitRestartProbes, true,
		map[string]string{"schema_version": h.candidate.Revision, "duplicate_rows": "0"})
}

func (h *ssoUpgradeHarness) recordCheckpoint(t *testing.T, cell *ssoUpgradeCellReport, name string,
	build ssoUpgradeBuild, target *ssoUpgradeTarget, snapshot *ssoSnapshot, probes *ssoCellProbes,
	match bool, details map[string]string) {
	t.Helper()
	digests := ssoTableDigests(snapshot)
	if h.order == "06" {
		digests = ssoOrder06TableDigests(snapshot)
	}
	probeDigest := ""
	if probes != nil {
		probeDigest = ssoProbeDigest(probes)
	}
	check := &ssoUpgradeCheck{
		Revision: build.Revision, SchemaVersion: target.schemaVersion(t), TableCount: len(digests), TableDigest: ssoOverallDigest(digests),
		FileDigest: ssoOverallDigest(snapshot.Files), ProbeDigest: probeDigest,
		MatchBaseline: match, Details: details,
	}
	if h.order == "06" && (name == "upgrade" || name == "upgrade-installed") {
		check.tableDigests = digests
		check.tableRowCounts = make(map[string]int, len(snapshot.Tables))
		for table, data := range snapshot.Tables {
			check.tableRowCounts[table] = len(data.Rows)
		}
	}
	if check.Details == nil {
		check.Details = map[string]string{}
	}
	if h.order == "01" && (name == "upgrade" || name == "restart-1" || name == "restart-2" || name == "unsupported-opt-in") {
		h.assertOrdinarySSOProfile(t, target, 1, 1)
		require.False(t, ssoSnapshotHasCoverageColumn(snapshot))
		check.Details["auth_sso_schema_version"] = "1"
		check.Details["sso_unit_grant_schema_version"] = "1"
		check.Details["sso_mode"] = "legacy"
		check.Details["coverage_column"] = "absent"
	}
	check.Details["build"] = build.Name
	check.Details["engine"] = target.engine
	if h.order == "06" && h.report != nil && h.report.Provenance != nil {
		var source ssoUpgradeBuildProvenance
		switch build.Name {
		case "prior":
			source = h.report.Provenance.Prior
			check.Details["prior_source_digest"] = source.SourceDigest
		case "base-control":
			source = h.report.Provenance.Control
		case "candidate":
			source = h.report.Provenance.Candidate
		default:
			t.Fatalf("unknown Order 06 checkpoint build %q", build.Name)
		}
		check.Details["source_tree"] = source.SourceTree
		check.Details["binary_sha256"] = source.BinarySHA256
		check.Details["editor_overlay_sha256"] = h.report.Provenance.EditorOverlaySHA
		switch build.Name {
		case "prior":
			check.Details["build_overlay_sha256"] = h.report.Provenance.PriorHelperOverlaySHA
		case "base-control":
			check.Details["build_overlay_sha256"] = h.report.Provenance.ControlHelperOverlaySHA
		case "candidate":
			check.Details["build_overlay_sha256"] = h.report.Provenance.CandidateOverlaySHA
		}
	}
	cell.Checkpoints[name] = check
}

func (target *ssoUpgradeTarget) seedDeclaredV2Plugin(t *testing.T) map[string]bool {
	t.Helper()
	pluginID := "declared-v2-plugin"
	version := "1.0.0"
	installPath := filepath.Join(target.home, "plugins", pluginID, version)
	require.NoError(t, os.MkdirAll(filepath.Join(installPath, "server"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(installPath, "server", "plugin"), []byte("declared-v2-no-runtime-start"), 0o755))
	record := &pluginstore.Record{
		Manifest: pluginmanifest.Manifest{
			ID: pluginID, APIVersion: pluginmanifest.CurrentAPIVersion, Version: version,
			DisplayName: "Declared V2 Only", Capabilities: pluginmanifest.Capabilities{Auth: true},
			AuthContract: pluginmanifest.AuthContractV2,
			Runtime:      pluginmanifest.Runtime{Type: "binary", Executables: map[string]string{"linux-amd64": "server/plugin"}},
		},
		Status: pluginstore.StatusActive, InstallationID: "declared-v2-installation",
		AgentToolPolicyVersion: "declared-v2-revision", InstallPath: installPath, InstalledAt: ssoSeedTime(),
	}
	require.NoError(t, record.Validate())
	data, err := yaml.Marshal(record)
	require.NoError(t, err)
	recordRel := filepath.ToSlash(filepath.Join("plugins", pluginID+".yml"))
	require.NoError(t, os.WriteFile(filepath.Join(target.home, filepath.FromSlash(recordRel)), data, 0o600))
	return map[string]bool{
		recordRel: true,
		filepath.ToSlash(filepath.Join("plugins", pluginID, version, "server", "plugin")): true,
	}
}

func (target *ssoUpgradeTarget) dropAuthExternalGrantExpansion(t *testing.T) {
	t.Helper()
	raw := target.rawDB(t)
	_, err := raw.Exec(`DROP TABLE auth_external_agent_grants`)
	if err != nil && target.engine == "postgres" {
		_, err = raw.Exec(`DROP TABLE public.auth_external_agent_grants`)
	}
	require.NoError(t, err)
}

func (target *ssoUpgradeTarget) assertExpansionAbsent(t *testing.T) {
	t.Helper()
	raw := target.rawDB(t)
	var count int
	var err error
	if target.engine == "sqlite" {
		err = raw.Get(&count, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'auth_external_agent_grants'`)
	} else {
		err = raw.Get(&count, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'auth_external_agent_grants'`)
	}
	require.NoError(t, err)
	require.Zero(t, count)
}

func (target *ssoUpgradeTarget) assertExpansionComplete(t *testing.T, baselineDigest string) {
	t.Helper()
	raw := target.rawDB(t)
	var count int
	require.NoError(t, raw.Get(&count, `SELECT COUNT(*) FROM auth_external_agent_grants`))
	require.Zero(t, count)
	var tableCount int
	if target.engine == "sqlite" {
		require.NoError(t, raw.Get(&tableCount, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'auth_external_agent_grants'`))
	} else {
		require.NoError(t, raw.Get(&tableCount, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'auth_external_agent_grants'`))
	}
	require.Equal(t, 1, tableCount)
	snapshot := target.snapshot(t)
	require.Equal(t, baselineDigest, ssoTableDigests(snapshot)["auth_external_agent_grants"])
}
