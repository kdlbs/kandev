package backendapp

import (
	"crypto/sha256"
	"encoding/hex"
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
		controlRevision string
		fixtureRevision string
	}{
		{name: "01", priorRevision: ssoUpgradePriorRevision, fixtureRevision: "upgrade-01-prior-1"},
		{name: "02", priorRevision: ssoUpgradeOrder02PriorRevision, fixtureRevision: "upgrade-02-prior-1"},
		{name: "03", priorRevision: ssoUpgradeOrder03PriorRevision, fixtureRevision: "upgrade-03-prior-1"},
		{name: "04", priorRevision: ssoUpgradeOrder04PriorRevision, fixtureRevision: "upgrade-04-prior-1"},
		{name: "05", priorRevision: ssoUpgradeOrder05PriorRevision, fixtureRevision: "upgrade-05-prior-1"},
		{
			name: "06", priorRevision: ssoUpgradeOrder06PriorRevision,
			controlRevision: ssoUpgradeOrder06ControlRevision, fixtureRevision: ssoUpgradeOrder06FixtureRevision,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manifestPath, fixtureRevision := ssoUpgradeManifestForOrder(t, testCase.name)
			data, err := os.ReadFile(manifestPath)
			require.NoError(t, err)
			var manifest struct {
				FixtureRevision string `json:"fixture_revision"`
				SourceRevision  string `json:"source_revision"`
				ControlRevision string `json:"control_revision"`
				Engines         map[string]struct {
					Fixture string `json:"fixture"`
					SHA256  string `json:"sha256"`
				} `json:"engines"`
			}
			require.NoError(t, json.Unmarshal(data, &manifest))
			require.Equal(t, testCase.fixtureRevision, fixtureRevision)
			require.Equal(t, testCase.fixtureRevision, manifest.FixtureRevision)
			require.Equal(t, testCase.priorRevision, manifest.SourceRevision)
			if testCase.controlRevision != "" {
				require.Equal(t, testCase.controlRevision, manifest.ControlRevision)
				require.Equal(t, map[string]struct {
					Fixture string `json:"fixture"`
					SHA256  string `json:"sha256"`
				}{
					"sqlite":   {Fixture: "../upgrade-01/prior-sqlite.sql", SHA256: "6c2606a998f18be8b3d65cfc47c1fcfee0773bc0709169084b75a349f4b0263a"},
					"postgres": {Fixture: "../upgrade-01/prior-postgres.sql", SHA256: "0bbffc00237b88139608266b448d4036fd8f7e6a46fabc83a94726767e792114"},
				}, manifest.Engines)
				for engine, expected := range manifest.Engines {
					fixturePath := filepath.Join(filepath.Dir(manifestPath), expected.Fixture)
					fixture, err := os.ReadFile(fixturePath)
					require.NoError(t, err, "%s fixture", engine)
					digest := sha256.Sum256(fixture)
					require.Equal(t, expected.SHA256, hex.EncodeToString(digest[:]), "%s fixture digest", engine)
				}
				require.Len(t, ssoUpgradeOrder06PriorSourceDigests, 3)
			}
		})
	}
}

func TestSSOUpgradePriorSourceDigestValidation(t *testing.T) {
	const relative = "pluginsdk/plugin.go"
	source := []byte("pinned historical plugin SDK source")
	sourceDir := t.TempDir()
	path := filepath.Join(sourceDir, filepath.FromSlash(relative))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, source, 0o600))
	digest := sha256.Sum256(source)
	pins := map[string]string{relative: hex.EncodeToString(digest[:])}
	require.NoError(t, validateSSOUpgradePriorSourceDigests(sourceDir, pins))

	wrongPins := map[string]string{relative: strings.Repeat("0", hex.EncodedLen(len(digest)))}
	require.ErrorContains(t, validateSSOUpgradePriorSourceDigests(sourceDir, wrongPins),
		"prior source mismatch at "+relative)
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
	buildDir := t.TempDir()
	if outputDir := strings.TrimSpace(os.Getenv(ssoUpgradeControlBinaryOutputEnv)); outputDir != "" {
		require.NoError(t, os.MkdirAll(outputDir, 0o700))
		buildDir = outputDir
	}
	testFiles := ssoUpgradePriorOverlayTestFiles()
	replace := ssoUpgradeTestOverlayReplacements(sourceDir, packageDir, testFiles, ssoUpgradeEditorOverlaySource(t))
	overlayPath := filepath.Join(buildDir, "control-overlay.json")
	overlayBytes, err := json.Marshal(struct {
		Replace map[string]string
	}{Replace: replace})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(overlayPath, overlayBytes, 0o600))
	h.controlOverlayPath = overlayPath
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
		comparison, compareErr := compareSSOUpgradeMainlineAtBoot(h.order, historicalAtBoot, control,
			h.prior.Revision, h.control.Revision)
		require.NoError(t, compareErr)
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
		if h.order == "06" {
			details["schema_delta"] = "0"
		}
		if h.order != "03" && h.order != "04" && h.order != "05" && h.order != "06" {
			details["empty_added_tables"] = strings.Join(sortedSSOKeys(ssoMainlineAddedTables), ",")
		}
		h.recordCheckpoint(t, report, checkpoint, h.control, controlTarget, control, nil, true, details)
	}
	return controls, historicalSnapshots
}

func compareSSOUpgradeMainlineAtBoot(
	order string, historical, control *ssoSnapshot, priorRevision, controlRevision string,
) (string, error) {
	compare := compareSSOHistoricalToControl
	comparison := "strict rows after matching historical and control startup counts, plus exact #5943, #5953, #5978 and #5983 schema additions"
	switch order {
	case "03":
		compare = compareSSOOrder03HistoricalToControl
		comparison = "strict rows and schema after matching historical and control startup counts; the order 03 control baseline adds no schema"
	case "04":
		compare = compareSSOOrder04HistoricalToControl
		comparison = "strict rows and schema after matching historical and control startup counts; the order 04 control baseline adds no schema"
	case "05":
		compare = compareSSOOrder05HistoricalToControl
		comparison = "strict rows and schema after matching historical and control startup counts; the order 05 control baseline adds no schema"
	case "06":
		compare = func(historical, control *ssoSnapshot, prior, current string) error {
			return compareSSOOrder06Snapshots(historical, control, prior, current, nil)
		}
		comparison = "strict post-05 table, marker, index, foreign-key and home-file parity after matching startup counts; zero schema delta"
	}
	return comparison, compare(historical, control, priorRevision, controlRevision)
}
