package backendapp

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSSOUpgradeBuildPriorHelper builds the pinned prior helper for jobs that
// need it without running the upgrade matrix.
func TestSSOUpgradeBuildPriorHelper(t *testing.T) {
	if os.Getenv("KANDEV_SSO_BUILD_PRIOR_HELPER") != "1" {
		t.Skip("set KANDEV_SSO_BUILD_PRIOR_HELPER=1 to build the pinned prior helper")
	}
	require.NotEmpty(t, os.Getenv(ssoUpgradePriorBinaryOutputEnv), "helper output directory is required")
	harness := &ssoUpgradeHarness{
		order: ssoUpgradeSelectedOrder(),
		prior: ssoUpgradeBuild{Name: "prior", Revision: ssoUpgradeSelectedPriorRevision()},
	}
	harness.preparePriorBinary(t)
}
