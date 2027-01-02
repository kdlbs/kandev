package copilotplugins

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestExecRunnerStripsControlCredentials(t *testing.T) {
	if os.Getenv("KANDEV_RUNNER_ENV_CHILD") == "1" {
		fmt.Printf("desktop-health-token=%s", os.Getenv("KANDEV_DESKTOP_HEALTH_TOKEN"))
		return
	}

	t.Setenv("KANDEV_DESKTOP_HEALTH_TOKEN", "inherited-health-token")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		profileEnv map[string]string
	}{
		{name: "inherited"},
		{name: "profile override", profileEnv: map[string]string{"KANDEV_DESKTOP_HEALTH_TOKEN": "profile-health-token"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			env := map[string]string{"KANDEV_RUNNER_ENV_CHILD": "1"}
			for key, value := range test.profileEnv {
				env[key] = value
			}
			result, err := (ExecRunner{}).Run(context.Background(), []string{
				executable, "-test.run=^TestExecRunnerStripsControlCredentials$",
			}, env, t.TempDir())
			if err != nil {
				t.Fatalf("run child: %v", err)
			}
			if result.ExitCode != 0 {
				t.Fatalf("child exit code = %d, stderr = %q", result.ExitCode, result.Stderr)
			}
			output := string(result.Stdout)
			if !strings.Contains(output, "desktop-health-token=") {
				t.Fatalf("child output = %q, want environment probe", output)
			}
			for _, token := range []string{"inherited-health-token", "profile-health-token"} {
				if strings.Contains(output, token) {
					t.Fatalf("control credential reached child output: %q", output)
				}
			}
		})
	}
}
