package launcher

import (
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
)

func TestRemoteCLIOpenAPIEntryPointWorksOffline(t *testing.T) {
	clearLauncherConfigurationEnvironment(t)
	t.Chdir(t.TempDir())
	var code int
	output := captureLauncherStdout(t, func() {
		code = Run([]string{"remote", "openapi"}, BuildInfo{})
	})
	if code != 0 {
		t.Fatalf("Run(remote openapi) = %d, want 0", code)
	}
	if output != string(apiv1.OpenAPISpec()) {
		t.Fatal("remote openapi did not export the embedded canonical schema")
	}
}

func TestRemoteCLIHelpEntryPoint(t *testing.T) {
	var code int
	output := captureLauncherStdout(t, func() {
		code = Run([]string{"remote", "--help"}, BuildInfo{})
	})
	if code != 0 || !strings.Contains(output, "kandev remote tasks create") {
		t.Fatalf("Run(remote --help) = %d, %q", code, output)
	}
}
