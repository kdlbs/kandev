package backendapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const ssoControlOverlayCompileEnv = "KANDEV_TEST_SSO_CONTROL_OVERLAY_COMPILE"

func TestSSOUpgradeControlOverlayCompiles(t *testing.T) {
	if os.Getenv(ssoControlOverlayCompileEnv) != "1" {
		t.Skipf("set %s=1 to compile the historical control overlay", ssoControlOverlayCompileEnv)
	}
	if strings.TrimSpace(os.Getenv(ssoUpgradeEditorOverlaySourceEnv)) == "" {
		t.Fatalf("deterministic editor store overlay is required; set %s", ssoUpgradeEditorOverlaySourceEnv)
	}

	for _, revision := range []string{
		ssoUpgradeControlRevision,
		ssoUpgradeOrder03ControlRevision,
		ssoUpgradeOrder04ControlRevision,
		ssoUpgradeOrder05ControlRevision,
		ssoUpgradeOrder06ControlRevision,
	} {
		t.Run(revision, func(t *testing.T) {
			h := &ssoUpgradeHarness{control: ssoUpgradeBuild{Revision: revision}}
			h.prepareControlBinary(t)
			require.FileExists(t, h.controlBinary)
		})
	}
}

func TestSSOUpgradeHistoricalOverlaySourcesAreTestOnly(t *testing.T) {
	priorFiles := ssoUpgradePriorOverlayTestFiles()
	for _, name := range priorFiles {
		require.True(t, strings.HasSuffix(name, "_test.go"), "historical overlay includes non-test source %q", name)
		require.NotEqual(t, "sso_upgrade_cells_test.go", name, "historical overlay includes candidate cell dispatch")
		require.NotEqual(t, "sso_upgrade_comparison_test.go", name, "historical overlay includes candidate comparator")
		require.NotEqual(t, "sso_upgrade_order06_test.go", name, "historical overlay includes candidate Order 06 logic")
		require.NotEqual(t, "sso_upgrade_order06_runner_test.go", name, "historical overlay includes candidate Order 06 runner")
	}
	for _, testCase := range []struct{ order, revision string }{
		{order: "01", revision: ssoUpgradeControlRevision},
		{order: "02", revision: ssoUpgradeControlRevision},
		{order: "03", revision: ssoUpgradeOrder03ControlRevision},
		{order: "04", revision: ssoUpgradeOrder04ControlRevision},
		{order: "05", revision: ssoUpgradeOrder05ControlRevision},
		{order: "06", revision: ssoUpgradeOrder06ControlRevision},
	} {
		require.Equal(t, testCase.revision, ssoUpgradeControlRevisionForOrder(testCase.order))
	}

	const sourceDir = "/historical"
	const packageDir = "/candidate/internal/backendapp"
	const editorOverlay = "/candidate/editors-store-fixed-time.go"
	replacements := ssoUpgradeTestOverlayReplacements(sourceDir, packageDir, priorFiles, editorOverlay)
	editorPath := filepath.Join(sourceDir, "apps/backend/internal/editors/store/sqlite.go")
	require.Equal(t, editorOverlay, replacements[editorPath])
	require.Len(t, replacements, len(priorFiles)+1)
	for historicalPath, candidatePath := range replacements {
		if historicalPath == editorPath {
			continue
		}
		require.True(t, strings.HasSuffix(historicalPath, "_test.go"), "historical production source was replaced: %s", historicalPath)
		require.True(t, strings.HasSuffix(candidatePath, "_test.go"), "candidate production source was injected: %s", candidatePath)
	}
}
