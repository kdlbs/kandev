package backendapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/stretchr/testify/require"
)

func TestSSOOrder06CandidateInstallationCheckpoint(t *testing.T) {
	if os.Getenv("KANDEV_SSO_OIDC_INTEGRATION") != "1" {
		t.Skip("only run by the explicit OIDC archive integration job")
	}
	cell := ssoUpgradeCell{Name: "sqlite/local/tenancy-off", Engine: "sqlite", Mode: ssoUpgradeMode{Auth: true, UsageHistory: true}}
	setSSOUpgradeFeatureEnvironment(t, cell.Mode)
	harness := &ssoUpgradeHarness{order: "06", candidate: ssoUpgradeBuild{Name: "candidate", Revision: strings.Repeat("a", 40)}}
	t.Run("inactive-profiles", func(t *testing.T) {
		report := &ssoUpgradeCellReport{Checkpoints: map[string]*ssoUpgradeCheck{}}
		harness.runSSOOrder06InactivePackageProfiles(t, cell, report)
		require.Len(t, report.Checkpoints, 8)
	})
	target := harness.newSSOOrder06ProfileTarget(t, cell, 1, 1)
	require.NoError(t, prepareSSOOrder06Pair(t, target, 3, 2, ""))
	runtime, err := harness.boot(t.Context(), harness.candidate, target, cell)
	require.NoError(t, err)
	harness.assertOrdinarySSOProfile(t, target, 3, 2)
	t.Cleanup(func() { require.NoError(t, runtime.close()) })
	control := cloneSSOSnapshot(target.snapshot(t))
	control.Tables["kandev_meta"] = setSSOOrder06Version(control.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision)

	installRoot, installFiles, archiveDigest := installSSOOrder06Package(t, runtime)
	candidate := target.snapshot(t)
	ledgerPath := filepath.Join(target.home, "plugins", "approvals.json")
	if err := compareSSOOrder06InstalledCheckpoint(ledgerPath, control, candidate,
		ssoUpgradeOrder06ControlRevision, harness.candidate.Revision, installFiles); err != nil {
		t.Logf("candidate files: %#v", candidate.Files)
		t.Logf("control files: %#v", control.Files)
		t.Fatalf("compare candidate installation: %v", err)
	}
	checkpoints := &ssoUpgradeCellReport{Checkpoints: map[string]*ssoUpgradeCheck{}}
	harness.recordCheckpoint(t, checkpoints, "upgrade-installed", harness.candidate, target, candidate, nil, true,
		order06InstalledDetails(archiveDigest))
	checkpoint := checkpoints.Checkpoints["upgrade-installed"]
	require.Equal(t, harness.candidate.Revision, checkpoint.Revision)
	require.Equal(t, harness.candidate.Revision, checkpoint.SchemaVersion)
	require.True(t, checkpoint.MatchBaseline)
	require.Equal(t, "true", checkpoint.Details["oidc_plugin_installed"])
	require.Equal(t, "true", checkpoint.Details["oidc_approval_ledger_empty"])
	require.Equal(t, sso06PinnedArchiveSHA256, checkpoint.Details["oidc_archive_sha256"])
	require.Equal(t, sso06PinnedPackageTreeDigest, checkpoint.Details["oidc_package_tree"])
	require.NotEmpty(t, checkpoint.FileDigest)
	require.NotEmpty(t, installRoot)
	assertSSOOrder06DraftCapability(t, runtime, true)
}

func (h *ssoUpgradeHarness) runSSOOrder06UpgradeCell(t *testing.T, cell ssoUpgradeCell) {
	t.Helper()
	baseline, baselineProbes := h.capturePriorBaseline(t, cell)
	cellReport := &ssoUpgradeCellReport{
		Engine: cell.Engine, EngineVersion: baselineProbes.EngineVersion,
		Checkpoints: map[string]*ssoUpgradeCheck{}, BaselineProbes: baselineProbes,
		RetryEffects: map[string]int{},
	}
	h.report.Cells[cell.Name] = cellReport
	h.recordCheckpoint(t, cellReport, "baseline", h.prior, baseline, baseline.snapshot(t), baselineProbes, true, nil)
	controlSnapshots, historicalSnapshots := h.captureMainlineControls(t, cell, baseline.snapshot(t), 3, cellReport)
	h.runSSOOrder06AbsentBoots(t, cell, baseline, controlSnapshots, baselineProbes, cellReport)
	h.runSSOOrder06UnsupportedOptIn(t, cell, baseline, controlSnapshots, baselineProbes, cellReport)
	h.runSSOMatchedPriorRestore(t, cell, baseline, baselineProbes, historicalSnapshots, cellReport)
	h.runSSOOrder06PreparationRetries(t, cell, cellReport)
	if cell.Name == cell.Engine+"/local/tenancy-off" {
		h.runSSOOrder06InactivePackageProfiles(t, cell, cellReport)
	}
	h.runSSOOrder06InstalledPackage(t, cell, baseline, controlSnapshots, historicalSnapshots, baselineProbes, cellReport)
}

func (h *ssoUpgradeHarness) newSSOOrder06ProfileTarget(
	t *testing.T, cell ssoUpgradeCell, authVersion, grantVersion int,
) *ssoUpgradeTarget {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	target.applyPriorSchema(t)
	target.seed(t, cell)
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	require.NoError(t, runtime.close())
	if cell.Mode.Auth {
		h.assertOrdinarySSOProfile(t, target, 1, 1)
	} else {
		require.NoError(t, initializeSSOOrder06Pair(t, target))
	}
	if authVersion != 1 || grantVersion != 1 {
		require.NoError(t, prepareSSOOrder06Pair(t, target, authVersion, grantVersion, ""))
	}
	h.assertOrdinarySSOProfile(t, target, authVersion, grantVersion)
	return target
}

func initializeSSOOrder06Pair(t *testing.T, target *ssoUpgradeTarget) error {
	t.Helper()
	tx, err := target.rawDB(t).BeginTxx(t.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := authstore.PrepareSSOSchemaInTransaction(t.Context(), tx, 1); err != nil {
		return err
	}
	if err := orgunit.PrepareUnitGrantSchemaInTransaction(t.Context(), tx, 1); err != nil {
		return err
	}
	return tx.Commit()
}

func prepareSSOOrder06Pair(
	t *testing.T, target *ssoUpgradeTarget, authVersion, grantVersion int, failAfter string,
) error {
	t.Helper()
	tx, err := target.rawDB(t).BeginTxx(t.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := authstore.LockAuthMutation(t.Context(), tx); err != nil {
		return err
	}
	if err := authstore.PrepareSSOSchemaInTransaction(t.Context(), tx, authVersion); err != nil {
		return err
	}
	if failAfter == "auth" {
		return fmt.Errorf("injected offline preparation failure after auth")
	}
	if err := orgunit.PrepareUnitGrantSchemaInTransaction(t.Context(), tx, grantVersion); err != nil {
		return err
	}
	if failAfter == "grants" {
		return fmt.Errorf("injected offline preparation failure after grants")
	}
	return tx.Commit()
}

func (h *ssoUpgradeHarness) runSSOOrder06PreparationRetries(
	t *testing.T, cell ssoUpgradeCell, report *ssoUpgradeCellReport,
) {
	t.Helper()
	first := h.newSSOOrder06ProfileTarget(t, cell, 2, 2)
	beforeFailure := first.snapshot(t)
	err := prepareSSOOrder06Pair(t, first, 3, 2, "auth")
	require.ErrorContains(t, err, "injected offline preparation failure after auth")
	afterFailure := first.snapshot(t)
	require.Equal(t, ssoOrder06TableDigests(beforeFailure), ssoOrder06TableDigests(afterFailure),
		"failed explicit preparation must roll back every table and row")
	require.Equal(t, beforeFailure.Files, afterFailure.Files,
		"failed explicit preparation must not change host files")
	h.recordSSOOrder06PreparationCheckpoint(t, report, "auth-interrupt-before-commit", first, false,
		map[string]string{"failure": "injected precommit failure after auth"})

	require.NoError(t, prepareSSOOrder06Pair(t, first, 3, 2, ""))
	h.recordSSOOrder06PreparationCheckpoint(t, report, "auth-interrupt-retry-1", first, true, nil)
	firstRetry := first.snapshot(t)
	require.NoError(t, prepareSSOOrder06Pair(t, first, 3, 2, ""))
	secondRetry := first.snapshot(t)
	require.Equal(t, ssoOrder06TableDigests(firstRetry), ssoOrder06TableDigests(secondRetry),
		"repeating explicit preparation must not add rows or alter table contents")
	require.Equal(t, firstRetry.Files, secondRetry.Files,
		"repeating explicit preparation must not alter host files")
	h.recordSSOOrder06PreparationCheckpoint(t, report, "auth-interrupt-retry-2", first, true, nil)

	postCommit := h.newSSOOrder06ProfileTarget(t, cell, 2, 2)
	require.NoError(t, prepareSSOOrder06Pair(t, postCommit, 3, 2, ""))
	h.recordSSOOrder06PreparationCheckpoint(t, report, "auth-interrupt-after-commit-before-version-ack", postCommit, true,
		map[string]string{"acknowledgement": "lost-after-commit"})
	committed := postCommit.snapshot(t)
	for _, name := range []string{"auth-post-commit-retry-1", "auth-post-commit-retry-2"} {
		require.NoError(t, prepareSSOOrder06Pair(t, postCommit, 3, 2, ""))
		current := postCommit.snapshot(t)
		require.Equal(t, ssoOrder06TableDigests(committed), ssoOrder06TableDigests(current),
			"post-commit preparation retry must be idempotent")
		require.Equal(t, committed.Files, current.Files,
			"post-commit preparation retry must preserve host files")
		h.recordSSOOrder06PreparationCheckpoint(t, report, name, postCommit, true, nil)
	}
}

func (h *ssoUpgradeHarness) recordSSOOrder06PreparationCheckpoint(
	t *testing.T, report *ssoUpgradeCellReport, name string, target *ssoUpgradeTarget, matchBaseline bool,
	extra map[string]string,
) {
	t.Helper()
	authVersion := 3
	if name == "auth-interrupt-before-commit" {
		authVersion = 2
	}
	h.assertOrdinarySSOProfile(t, target, authVersion, 2)
	details := map[string]string{
		"auth_sso_schema_version":       strconv.Itoa(authVersion),
		"sso_unit_grant_schema_version": "2",
		"sso_mode":                      "legacy",
		"outer_version":                 h.candidate.Revision,
		"preparation":                   "explicit-offline",
		"schema_profile":                "prepared-3/2",
		"retry_origin":                  "isolated-offline-preparation-v2-v2-copy",
	}
	if authVersion == 2 {
		details["schema_profile"] = "preparation-source-2/2"
	}
	if name == "auth-interrupt-retry-2" || name == "auth-post-commit-retry-1" || name == "auth-post-commit-retry-2" {
		details["duplicate_rows"] = "0"
	}
	for key, value := range extra {
		details[key] = value
	}
	h.recordCheckpoint(t, report, name, h.candidate, target, target.snapshot(t), nil, matchBaseline, details)
	recordSSOOrder06RetryEffect(t, report, name, target)
}

func (h *ssoUpgradeHarness) runSSOOrder06InactivePackageProfiles(
	t *testing.T, cell ssoUpgradeCell, report *ssoUpgradeCellReport,
) {
	t.Helper()
	for _, profile := range []struct {
		name         string
		authVersion  int
		grantVersion int
	}{
		{name: "1-1", authVersion: 1, grantVersion: 1},
		{name: "2-2", authVersion: 2, grantVersion: 2},
	} {
		base := h.newSSOOrder06ProfileTarget(t, cell, profile.authVersion, profile.grantVersion)
		fixture := base.snapshot(t)
		control := base
		controlRuntime, err := h.boot(t.Context(), h.candidate, control, cell)
		require.NoError(t, err)
		h.assertOrdinarySSOProfile(t, control, profile.authVersion, profile.grantVersion)
		controlFirst := control.snapshot(t)
		h.recordSSOOrder06InactiveProfileCheckpoint(t, report, "inactive-"+profile.name+"-control", control,
			controlFirst, profile.authVersion, profile.grantVersion, false, "")
		require.NoError(t, controlRuntime.close())

		installed := h.newSSOOrder06ProfileTarget(t, cell, profile.authVersion, profile.grantVersion)
		installed.restoreSnapshotData(t, fixture)
		installedRuntime, err := h.boot(t.Context(), h.candidate, installed, cell)
		require.NoError(t, err)
		h.assertOrdinarySSOProfile(t, installed, profile.authVersion, profile.grantVersion)
		installRoot, installFiles, archiveDigest := installSSOOrder06Package(t, installedRuntime)
		require.NoError(t, validateSSOOrder06EmptyApprovalLedger(filepath.Join(installed.home, "plugins", "approvals.json")))
		installedFirst := installed.snapshot(t)
		require.NoError(t, compareSSOOrder06ProfileSnapshots(
			controlFirst, installedFirst, h.candidate.Revision, h.candidate.Revision,
			profile.authVersion, profile.grantVersion, installFiles,
		))
		h.recordSSOOrder06InactiveProfileCheckpoint(t, report, "inactive-"+profile.name+"-installed", installed,
			installedFirst, profile.authVersion, profile.grantVersion, true, archiveDigest)
		require.NotEmpty(t, installRoot)
		require.NoError(t, installedRuntime.close())

		controlRuntime, err = h.boot(t.Context(), h.candidate, control, cell)
		require.NoError(t, err)
		h.assertOrdinarySSOProfile(t, control, profile.authVersion, profile.grantVersion)
		controlRestart := control.snapshot(t)
		h.recordSSOOrder06InactiveProfileCheckpoint(t, report, "inactive-"+profile.name+"-control-restart", control,
			controlRestart, profile.authVersion, profile.grantVersion, false, "")
		require.NoError(t, controlRuntime.close())

		installedRuntime, err = h.boot(t.Context(), h.candidate, installed, cell)
		require.NoError(t, err)
		installedRuntime.pluginSv.StartActivePlugins(t.Context())
		require.Equal(t, sso06PinnedPackageTreeDigest, mustSSOOrder06PackageDigest(t, installedRuntime))
		h.assertOrdinarySSOProfile(t, installed, profile.authVersion, profile.grantVersion)
		require.NoError(t, validateSSOOrder06EmptyApprovalLedger(filepath.Join(installed.home, "plugins", "approvals.json")))
		installedRestart := installed.snapshot(t)
		require.NoError(t, compareSSOOrder06ProfileSnapshots(
			controlRestart, installedRestart, h.candidate.Revision, h.candidate.Revision,
			profile.authVersion, profile.grantVersion, installFiles,
		))
		h.recordSSOOrder06InactiveProfileCheckpoint(t, report, "inactive-"+profile.name+"-installed-restart", installed,
			installedRestart, profile.authVersion, profile.grantVersion, true, archiveDigest)
		assertSSOOrder06DraftCapability(t, installedRuntime, false)
		require.NoError(t, installedRuntime.close())
	}
}

func assertSSOOrder06DraftCapability(t *testing.T, runtime *ssoUpgradeRuntime, want bool) {
	t.Helper()
	const ip = "127.0.0.1"
	user, token, err := runtime.authSvc.Login(t.Context(), "admin@example.test", ssoUpgradeSeedPassword, "oidc-profile-probe", ip)
	require.NoError(t, err)
	require.Equal(t, ssoSeedAdminUserID, user.ID)
	identity, valid, err := runtime.authSvc.ResolveSessionToken(t.Context(), token, ip)
	require.NoError(t, err)
	require.True(t, valid)
	require.Equal(t, want, runtime.authSvc.SSOAdminCapability(t.Context(), identity))
}

func (h *ssoUpgradeHarness) recordSSOOrder06InactiveProfileCheckpoint(
	t *testing.T, report *ssoUpgradeCellReport, name string, target *ssoUpgradeTarget, snapshot *ssoSnapshot,
	authVersion, grantVersion int, installed bool, archiveDigest string,
) {
	t.Helper()
	details := map[string]string{
		"auth_sso_schema_version":       strconv.Itoa(authVersion),
		"sso_unit_grant_schema_version": strconv.Itoa(grantVersion),
		"sso_mode":                      "legacy",
		"oidc_plugin_installed":         strconv.FormatBool(installed),
		"schema_profile":                fmt.Sprintf("inactive-%d/%d", authVersion, grantVersion),
	}
	if installed {
		for key, value := range order06InstalledDetails(archiveDigest) {
			details[key] = value
		}
		details["auth_sso_schema_version"] = strconv.Itoa(authVersion)
		details["sso_unit_grant_schema_version"] = strconv.Itoa(grantVersion)
		details["schema_profile"] = fmt.Sprintf("inactive-%d/%d", authVersion, grantVersion)
	}
	h.recordCheckpoint(t, report, name, h.candidate, target, snapshot, nil, true, details)
}

func (h *ssoUpgradeHarness) recordSSOOrder06BuildProvenance(t *testing.T) {
	t.Helper()
	candidateBinary, err := os.Executable()
	require.NoError(t, err)
	candidateEvidencePath := strings.TrimSpace(os.Getenv(ssoUpgradeCandidateBinaryOutputEnv))
	require.NotEmpty(t, candidateEvidencePath, "candidate build evidence path is required")
	persistSSOOrder06CandidateBinary(t, candidateBinary, candidateEvidencePath)
	priorDigest := ssoOverallDigest(ssoUpgradeOrder06PriorSourceDigests)
	editorOverlaySHA := ssoFileSHA256(t, ssoUpgradeEditorOverlaySource(t))
	candidateOverlayPath := strings.TrimSpace(os.Getenv("KANDEV_SSO_EDITOR_OVERLAY_FILE"))
	require.NotEmpty(t, candidateOverlayPath, "candidate Go overlay path is required")
	h.report.Provenance = &ssoUpgradeReportProvenance{
		Prior: ssoUpgradeBuildProvenance{
			Revision: h.prior.Revision, SourceTree: ssoGitTree(t, h.prior.Revision),
			SourceDigest: priorDigest, BinarySHA256: ssoFileSHA256(t, h.priorBinary),
		},
		Control: ssoUpgradeBuildProvenance{
			Revision: h.control.Revision, SourceTree: ssoGitTree(t, h.control.Revision),
			BinarySHA256: ssoFileSHA256(t, h.controlBinary),
		},
		Candidate: ssoUpgradeBuildProvenance{
			Revision: h.candidate.Revision, SourceTree: ssoGitTree(t, h.candidate.Revision),
			BinarySHA256: ssoFileSHA256(t, candidateEvidencePath),
		},
		EditorOverlaySHA:        editorOverlaySHA,
		PriorHelperOverlaySHA:   ssoFileSHA256(t, h.priorOverlayPath),
		ControlHelperOverlaySHA: ssoFileSHA256(t, h.controlOverlayPath),
		CandidateOverlaySHA:     ssoFileSHA256(t, candidateOverlayPath),
		OIDCArchiveSHA:          sso06PinnedArchiveSHA256,
		OIDCArchiveBytes:        sso06PinnedArchiveBytes,
		OIDCPackageTree:         sso06PinnedPackageTreeDigest,
	}
}

func persistSSOOrder06CandidateBinary(t *testing.T, source, destination string) {
	t.Helper()
	require.NotEmpty(t, source)
	require.NotEmpty(t, destination)
	require.NoError(t, os.MkdirAll(filepath.Dir(destination), 0o700))
	input, err := os.Open(source)
	require.NoError(t, err)
	defer func() { require.NoError(t, input.Close()) }()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	require.NoError(t, copyErr)
	require.NoError(t, closeErr)
}

func ssoGitTree(t *testing.T, revision string) string {
	t.Helper()
	tree, err := runGitCommand("rev-parse", revision+"^{tree}")
	require.NoError(t, err)
	return strings.TrimSpace(tree)
}

func ssoFileSHA256(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err, path)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func (h *ssoUpgradeHarness) runSSOOrder06AbsentBoots(
	t *testing.T,
	cell ssoUpgradeCell,
	baseline *ssoUpgradeTarget,
	controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes,
	report *ssoUpgradeCellReport,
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
		snapshot, probes := h.assertSSOOrder06Candidate(t, controls[index+1], target, runtime, cell, baselineProbes, nil)
		require.NoError(t, runtime.close())
		details := map[string]string{
			"auth_sso_schema_version":       "3",
			"sso_unit_grant_schema_version": "2",
			"sso_mode":                      "legacy",
			"schema_profile":                "prepared-3/2",
			"oidc_plugin_installed":         "false",
		}
		h.recordCheckpoint(t, report, label, h.candidate, target, snapshot, probes, true, details)
	}
}

func (h *ssoUpgradeHarness) runSSOOrder06UnsupportedOptIn(
	t *testing.T,
	cell ssoUpgradeCell,
	baseline *ssoUpgradeTarget,
	controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes,
	report *ssoUpgradeCellReport,
) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	baselineSnapshot := baseline.snapshot(t)
	h.restoreSnapshot(t, target, cell, baselineSnapshot)
	extraFiles := target.seedDeclaredV2Plugin(t)
	preBoot := target.snapshot(t)
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	snapshot := target.snapshot(t)
	require.NoError(t, compareSSOOrder06UnsupportedOptIn(controls[1], baselineSnapshot, preBoot, snapshot,
		h.prior.Revision, h.control.Revision, h.candidate.Revision, extraFiles))
	target.assertSchemaVersion(t, h.candidate.Revision)
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "unsupported v2 declaration changed legacy behavior")
	require.NoError(t, runtime.close())
	h.recordCheckpoint(t, report, "unsupported-opt-in", h.candidate, target, snapshot, probes, true,
		map[string]string{
			"declared_v2_files":             "1",
			"legacy_login_unchanged":        "true",
			"auth_sso_schema_version":       "3",
			"sso_unit_grant_schema_version": "2",
			"schema_profile":                "prepared-3/2",
			"oidc_plugin_installed":         "false",
		})
	require.NotEmpty(t, extraFiles)
}

func (h *ssoUpgradeHarness) runSSOOrder06InstalledPackage(
	t *testing.T,
	cell ssoUpgradeCell,
	baseline *ssoUpgradeTarget,
	controls, historical map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes,
	report *ssoUpgradeCellReport,
) {
	t.Helper()
	checkpoints := []struct {
		name         string
		startupCount int
	}{
		{name: "upgrade-installed", startupCount: 1},
		{name: "restart-1-installed", startupCount: 2},
		{name: "restart-2-installed", startupCount: 3},
	}
	var finalTarget *ssoUpgradeTarget
	var finalCandidate *ssoSnapshot
	var finalProbes *ssoCellProbes
	var finalInstallRoot string
	var finalInstallFiles map[string]string
	var finalArchiveDigest string
	for _, checkpoint := range checkpoints {
		target, candidate, probes, installRoot, installFiles, archiveDigest := h.runSSOOrder06InstalledCheckpoint(
			t, cell, baseline, controls, baselineProbes, report, checkpoint.name, checkpoint.startupCount,
		)
		if finalTarget != nil {
			require.Equal(t, finalArchiveDigest, archiveDigest)
			require.Equal(t, finalInstallFiles, installFiles)
		}
		finalTarget, finalCandidate, finalProbes = target, candidate, probes
		finalInstallRoot, finalInstallFiles, finalArchiveDigest = installRoot, installFiles, archiveDigest
	}
	require.NotNil(t, finalTarget)
	h.verifySSOOrder06PersistedLocalSession(t, cell, baseline)

	archivePath := strings.TrimSpace(os.Getenv("OIDC_ARCHIVE"))
	checkpointMap := map[string]*ssoUpgradeCheck{
		"upgrade":           report.Checkpoints["upgrade"],
		"upgrade-installed": report.Checkpoints["upgrade-installed"],
	}
	priorSourceDigest := ssoOverallDigest(ssoUpgradeOrder06PriorSourceDigests)
	overlaySource, err := os.ReadFile(ssoUpgradeEditorOverlaySource(t))
	require.NoError(t, err)
	overlayDigestBytes := sha256.Sum256(overlaySource)
	installRecord, err := runtimePluginRecord(finalTarget, sso06PluginID)
	require.NoError(t, err)
	evidence := ssoOrder06Evidence{
		PriorRevision: h.prior.Revision, ControlRevision: h.control.Revision, CandidateRevision: h.candidate.Revision,
		PriorSourceDigest: priorSourceDigest, OverlayDigest: hex.EncodeToString(overlayDigestBytes[:]),
		ArchivePath: archivePath, ArchiveLength: sso06PinnedArchiveBytes, ArchiveDigest: finalArchiveDigest,
		InstallRoot: finalInstallRoot, ApprovalLedgerPath: filepath.Join(finalTarget.home, "plugins", "approvals.json"),
		PluginRecordPresent: installRecord, PluginID: sso06PluginID, PluginVersion: "0.1.0",
		Historical: historical[1], Control: controls[1], CandidateControl: controls[3], Candidate: finalCandidate,
		CellName: cell.Name, Engine: cell.Engine,
		BaselineProbes: baselineProbes, ObservedProbes: finalProbes, Checkpoints: checkpointMap,
		RetryEffects: report.RetryEffects,
	}
	expected := ssoOrder06Expected{
		PriorRevision: h.prior.Revision, ControlRevision: h.control.Revision, CandidateRevision: h.candidate.Revision,
		PriorSourceDigest: priorSourceDigest, OverlayDigest: hex.EncodeToString(overlayDigestBytes[:]),
		ArchiveLength: sso06PinnedArchiveBytes, ArchiveDigest: sso06PinnedArchiveSHA256,
		InstallDigest: sso06PinnedPackageTreeDigest, PluginID: sso06PluginID, PluginVersion: "0.1.0",
		CellName: cell.Name, Engine: cell.Engine,
	}
	require.NoError(t, validateSSOOrder06Evidence(evidence, expected))
}

func (h *ssoUpgradeHarness) runSSOOrder06InstalledCheckpoint(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget, controls map[int]*ssoSnapshot,
	baselineProbes *ssoCellProbes, report *ssoUpgradeCellReport, name string, startupCount int,
) (*ssoUpgradeTarget, *ssoSnapshot, *ssoCellProbes, string, map[string]string, string) {
	t.Helper()
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	preInstall := target.snapshot(t)
	require.NoError(t, compareSSOOrder06Snapshots(
		controls[1], preInstall, h.control.Revision, h.candidate.Revision, nil,
	), "candidate boot before OIDC installation must match the one-boot control")
	target.assertSchemaVersion(t, h.candidate.Revision)
	installRoot, installFiles, archiveDigest := installSSOOrder06Package(t, runtime)
	snapshot := h.assertSSOOrder06InstalledCheckpointState(t, controls[1], target, installFiles)
	for boot := 1; boot < startupCount; boot++ {
		require.NoError(t, runtime.close())
		runtime, err = h.boot(t.Context(), h.candidate, target, cell)
		require.NoError(t, err)
		runtime.pluginSv.StartActivePlugins(t.Context())
		require.Equal(t, sso06PinnedPackageTreeDigest, mustSSOOrder06PackageDigest(t, runtime))
		snapshot = h.assertSSOOrder06InstalledCheckpointState(t, controls[boot+1], target, installFiles)
	}
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "OIDC package changed the populated legacy probe results")
	h.recordCheckpoint(t, report, name, h.candidate, target, snapshot, probes, true, order06InstalledDetails(archiveDigest))
	require.NoError(t, runtime.close())
	return target, snapshot, probes, installRoot, installFiles, archiveDigest
}

func (h *ssoUpgradeHarness) assertSSOOrder06InstalledCheckpointState(
	t *testing.T, control *ssoSnapshot, target *ssoUpgradeTarget, installFiles map[string]string,
) *ssoSnapshot {
	t.Helper()
	snapshot := target.snapshot(t)
	ledgerPath := filepath.Join(target.home, "plugins", "approvals.json")
	require.NoError(t, compareSSOOrder06InstalledCheckpoint(
		ledgerPath, control, snapshot, h.control.Revision, h.candidate.Revision, installFiles,
	))
	target.assertSchemaVersion(t, h.candidate.Revision)
	return snapshot
}

func (h *ssoUpgradeHarness) verifySSOOrder06PersistedLocalSession(
	t *testing.T, cell ssoUpgradeCell, baseline *ssoUpgradeTarget,
) {
	t.Helper()
	if !cell.Mode.Auth {
		return
	}
	target := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, target, cell, baseline.snapshot(t))
	runtime, err := h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	_, _, _ = installSSOOrder06Package(t, runtime)
	user, token, err := runtime.authSvc.Login(t.Context(), "admin@example.test", ssoUpgradeSeedPassword,
		"order06-restart-probe", "127.0.0.1")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, ssoSeedAdminUserID, user.ID)
	require.NoError(t, runtime.close())
	runtime, err = h.boot(t.Context(), h.candidate, target, cell)
	require.NoError(t, err)
	runtime.pluginSv.StartActivePlugins(t.Context())
	defer func() { require.NoError(t, runtime.close()) }()
	require.Equal(t, sso06PinnedPackageTreeDigest, mustSSOOrder06PackageDigest(t, runtime))
	identity, valid, err := runtime.authSvc.ResolveSessionToken(t.Context(), token, "127.0.0.1")
	require.NoError(t, err)
	require.True(t, valid, "local session created before restart must remain valid")
	require.Equal(t, ssoSeedAdminUserID, identity.UserID)
}

func recordSSOOrder06RetryEffect(t *testing.T, report *ssoUpgradeCellReport, name string, target *ssoUpgradeTarget) {
	t.Helper()
	var markerRows int
	require.NoError(t, target.rawDB(t).Get(&markerRows,
		`SELECT COUNT(*) FROM auth_sso_schema_version WHERE version = 3`))
	expected := 1
	if name == "auth-interrupt-before-commit" {
		expected = 0
	}
	require.Equal(t, expected, markerRows, "%s must leave the expected number of v3 marker rows", name)
	checkpoint := report.Checkpoints[name]
	require.NotNil(t, checkpoint, name)
	if checkpoint.Details == nil {
		checkpoint.Details = map[string]string{}
	}
	checkpoint.Details["auth_sso_v3_marker_rows"] = strconv.Itoa(markerRows)
	checkpoint.Details["retry_origin"] = "isolated-offline-preparation-v2-v2-copy"
	report.RetryEffects[name] = markerRows
}

func (h *ssoUpgradeHarness) assertSSOOrder06Candidate(
	t *testing.T,
	control *ssoSnapshot,
	target *ssoUpgradeTarget,
	runtime *ssoUpgradeRuntime,
	cell ssoUpgradeCell,
	baselineProbes *ssoCellProbes,
	installFiles map[string]string,
) (*ssoSnapshot, *ssoCellProbes) {
	t.Helper()
	snapshot := target.snapshot(t)
	require.NoError(t, compareSSOOrder06Snapshots(control, snapshot, h.control.Revision, h.candidate.Revision, installFiles))
	target.assertSchemaVersion(t, h.candidate.Revision)
	probes := runtime.probes(t, cell)
	require.Equal(t, baselineProbes, probes, "OIDC package changed the populated legacy probe results")
	return snapshot, probes
}

func installSSOOrder06Package(t *testing.T, runtime *ssoUpgradeRuntime) (string, map[string]string, string) {
	t.Helper()
	archivePath := strings.TrimSpace(os.Getenv("OIDC_ARCHIVE"))
	require.NotEmpty(t, archivePath, "OIDC_ARCHIVE is required for the order 06 package checkpoint")
	archive, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	require.Equal(t, sso06PinnedArchiveBytes, int64(len(archive)))
	digest := sha256.Sum256(archive)
	archiveDigest := hex.EncodeToString(digest[:])
	require.Equal(t, sso06PinnedArchiveSHA256, archiveDigest)

	var installPath string
	install := func(reader io.Reader) error {
		record, err := runtime.pluginSv.Install(t.Context(), reader)
		if err != nil {
			return err
		}
		installPath = record.InstallPath
		return nil
	}
	require.NoError(t, installVerifiedArchiveBuffer(bytes.NewReader(archive), sso06PinnedArchiveBytes, sso06PinnedArchiveSHA256, install))
	require.NotEmpty(t, installPath)
	record, err := runtime.pluginSv.Get(sso06PluginID)
	require.NoError(t, err)
	require.Equal(t, "0.1.0", record.Version)
	require.Equal(t, installPath, record.InstallPath)
	packageDigest, err := pkgtar.DigestTree(installPath)
	require.NoError(t, err)
	require.Equal(t, sso06PinnedPackageTreeDigest, packageDigest)
	require.Equal(t, packageDigest, mustSSOOrder06PackageDigest(t, runtime))

	files, err := ssoCaptureFiles(installPath)
	require.NoError(t, err)
	require.NotEmpty(t, files)
	qualified := make(map[string]string, len(files))
	for relative, fileDigest := range files {
		qualified[filepath.ToSlash(filepath.Join("plugins", sso06PluginID, record.Version, relative))] = fileDigest
	}
	return installPath, qualified, archiveDigest
}

func mustSSOOrder06PackageDigest(t *testing.T, runtime *ssoUpgradeRuntime) string {
	t.Helper()
	digest, err := runtime.pluginSv.SSOV2PackageDigest(sso06PluginID)
	require.NoError(t, err)
	require.Equal(t, sso06PinnedPackageTreeDigest, digest)
	return digest
}

func order06InstalledDetails(archiveDigest string) map[string]string {
	return map[string]string{
		"auth_sso_schema_version":       "3",
		"sso_unit_grant_schema_version": "2",
		"sso_mode":                      "legacy",
		"schema_profile":                "prepared-3/2",
		"oidc_plugin_installed":         "true",
		"oidc_approval_ledger_empty":    "true",
		"oidc_archive_bytes":            strconv.FormatInt(sso06PinnedArchiveBytes, 10),
		"oidc_archive_sha256":           archiveDigest,
		"oidc_package_tree":             sso06PinnedPackageTreeDigest,
	}
}

func runtimePluginRecord(target *ssoUpgradeTarget, pluginID string) (bool, error) {
	path := filepath.Join(target.home, "plugins", pluginID+".yml")
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return !info.IsDir(), nil
}
