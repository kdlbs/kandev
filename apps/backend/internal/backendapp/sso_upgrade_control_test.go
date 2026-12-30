package backendapp

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSOUpgradeManifestPinsHistoricalRevision(t *testing.T) {
	cases := []struct {
		name            string
		priorRevision   string
		fixtureRevision string
	}{
		{name: "01", priorRevision: ssoUpgradePriorRevision, fixtureRevision: "upgrade-01-prior-1"},
		{name: "02", priorRevision: ssoUpgradeOrder02PriorRevision, fixtureRevision: "upgrade-02-prior-1"},
		{name: "03", priorRevision: ssoUpgradeOrder03PriorRevision, fixtureRevision: "upgrade-03-prior-1"},
		{name: "04", priorRevision: ssoUpgradeOrder04PriorRevision, fixtureRevision: "upgrade-04-prior-1"},
		{name: "05", priorRevision: ssoUpgradeOrder05PriorRevision, fixtureRevision: "upgrade-05-prior-1"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manifestPath, fixtureRevision := ssoUpgradeManifestForOrder(t, testCase.name)
			data, err := os.ReadFile(manifestPath)
			require.NoError(t, err)
			var manifest struct {
				FixtureRevision string `json:"fixture_revision"`
				SourceRevision  string `json:"source_revision"`
			}
			require.NoError(t, json.Unmarshal(data, &manifest))
			require.Equal(t, testCase.fixtureRevision, fixtureRevision)
			require.Equal(t, testCase.fixtureRevision, manifest.FixtureRevision)
			require.Equal(t, testCase.priorRevision, manifest.SourceRevision)
		})
	}
}

func (h *ssoUpgradeHarness) prepareControlBinary(t *testing.T) {
	t.Helper()
	repoRoot, err := runGitCommand("rev-parse", "--show-toplevel")
	require.NoError(t, err)
	repoRoot = strings.TrimSpace(repoRoot)
	sourceDir := t.TempDir()
	archive := filepath.Join(t.TempDir(), "control-source.tar")
	archiveCommand := exec.Command("git", "archive", "--format=tar", "--output", archive,
		h.control.Revision, "apps/backend", "pluginsdk")
	archiveCommand.Dir = repoRoot
	if output, err := archiveCommand.CombinedOutput(); err != nil {
		t.Fatalf("archive base-control source %s: %v\n%s", h.control.Revision, err, output)
	}
	extractCommand := exec.Command("tar", "-xf", archive, "-C", sourceDir)
	if output, err := extractCommand.CombinedOutput(); err != nil {
		t.Fatalf("extract base-control source: %v\n%s", err, output)
	}
	assertSSOEditorStoreSourceMatchesCandidate(t, sourceDir, "base-control")
	h.control.SourceDir = sourceDir
	packageDir, err := os.Getwd()
	require.NoError(t, err)
	packageDir, err = filepath.Abs(packageDir)
	require.NoError(t, err)
	sourcePackageDir := filepath.Join(sourceDir, "apps/backend/internal/backendapp")
	testFiles := []string{
		"sso_upgrade_access_test.go", "sso_upgrade_candidate_schema_test.go",
		"sso_upgrade_cells_test.go", "sso_upgrade_comparison_test.go",
		"sso_upgrade_ordinary_profiles_test.go",
		"sso_upgrade_control_test.go", "sso_upgrade_harness_test.go", "sso_upgrade_legacy_test.go",
		"sso_upgrade_environment_setup_test.go", "sso_upgrade_order02_test.go",
		"sso_upgrade_order03_fullstartup_test.go", "sso_upgrade_order03_test.go",
		"sso_upgrade_order04_runner_test.go", "sso_upgrade_order04_test.go", "sso_upgrade_precommit_test.go",
		"sso_upgrade_order05_runner_test.go", "sso_upgrade_order05_test.go",
		"sso_upgrade_prior_runner_test.go", "sso_upgrade_seed_test.go", "sso_upgrade_snapshot_test.go",
	}
	replace := make(map[string]string, len(testFiles))
	for _, name := range testFiles {
		replace[filepath.Join(sourcePackageDir, name)] = filepath.Join(packageDir, name)
	}
	replace[filepath.Join(sourceDir, "apps/backend/internal/editors/store/sqlite.go")] =
		ssoUpgradeEditorOverlaySource(t)
	overlayPath := filepath.Join(t.TempDir(), "control-overlay.json")
	overlayBytes, err := json.Marshal(struct {
		Replace map[string]string
	}{Replace: replace})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(overlayPath, overlayBytes, 0o600))
	buildDir := t.TempDir()
	if outputDir := strings.TrimSpace(os.Getenv(ssoUpgradeControlBinaryOutputEnv)); outputDir != "" {
		require.NoError(t, os.MkdirAll(outputDir, 0o700))
		buildDir = outputDir
	}
	h.controlBinary = filepath.Join(buildDir, "base-control-backendapp.test")
	command := exec.Command("go", "test", "-p=1", "-trimpath", "-tags", "fts5", "-overlay", overlayPath,
		"-c", "-o", h.controlBinary, "./internal/backendapp")
	command.Dir = filepath.Join(sourceDir, "apps/backend")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("compile base-control backendapp helper (%s): %v\n%s", h.control.Revision, err, output)
	}
}

func (h *ssoUpgradeHarness) captureMainlineControls(
	t *testing.T, cell ssoUpgradeCell, historical *ssoSnapshot, bootCount int, report *ssoUpgradeCellReport,
) (map[int]*ssoSnapshot, map[int]*ssoSnapshot) {
	t.Helper()
	historicalTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, historicalTarget, cell, historical)
	controlTarget := newSSOUpgradeTarget(t, cell.Engine)
	h.restoreSnapshot(t, controlTarget, cell, historical)
	controls := make(map[int]*ssoSnapshot, bootCount)
	historicalSnapshots := make(map[int]*ssoSnapshot, bootCount)
	for count := 1; count <= bootCount; count++ {
		h.runPriorAction(t, historicalTarget, cell, "snapshot")
		historicalAtBoot := historicalTarget.snapshot(t)
		h.runControlAction(t, controlTarget, cell, "snapshot")
		controlTarget.assertSchemaVersion(t, h.control.Revision)
		control := controlTarget.snapshot(t)
		compare := compareSSOHistoricalToControl
		comparison := "strict rows after matching historical and control startup counts, plus exact #5943, #5953, #5978 and #5983 schema additions"
		if h.order == "03" {
			compare = compareSSOOrder03HistoricalToControl
			comparison = "strict rows and schema after matching historical and control startup counts; the order 03 control baseline adds no schema"
		}
		if h.order == "04" {
			compare = compareSSOOrder04HistoricalToControl
			comparison = "strict rows and schema after matching historical and control startup counts; the order 04 control baseline adds no schema"
		}
		if h.order == "05" {
			compare = compareSSOOrder05HistoricalToControl
			comparison = "strict rows and schema after matching historical and control startup counts; the order 05 control baseline adds no schema"
		}
		require.NoError(t, compare(
			historicalAtBoot, control, h.prior.Revision, h.control.Revision,
		))
		controls[count] = control
		historicalSnapshots[count] = historicalAtBoot
		checkpoint := "base-control"
		if count > 1 {
			checkpoint = fmt.Sprintf("base-control-restart-%d", count-1)
		}
		details := map[string]string{
			"comparison":       comparison,
			"matched_startups": fmt.Sprint(count),
		}
		if h.order != "03" && h.order != "04" && h.order != "05" {
			details["empty_added_tables"] = strings.Join(sortedSSOKeys(ssoMainlineAddedTables), ",")
		}
		h.recordCheckpoint(t, report, checkpoint, h.control, controlTarget, control, nil, true, details)
	}
	return controls, historicalSnapshots
}
