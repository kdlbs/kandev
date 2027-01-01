package launcher

import (
	"strings"
	"testing"
)

func TestRunMaintenanceAuthRecoveryShowsHelpWithoutOpeningDatabase(t *testing.T) {
	output := captureLauncherStdout(t, func() {
		if code := runMaintenance([]string{"auth", "recover", "--help"}, BuildInfo{}); code != 0 {
			t.Fatalf("runMaintenance(auth recover --help) code = %d, want 0", code)
		}
	})
	if !strings.Contains(output, "kandev maintenance auth recover") || !strings.Contains(output, "--user-id") {
		t.Fatalf("help output = %q, want recovery command and immutable user ID", output)
	}
}

func TestParseMaintenanceAuthRecoveryArgsRequiresOneImmutableUserID(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing ID", args: nil, want: "requires --user-id"},
		{name: "duplicate ID", args: []string{"--user-id", "user-a", "--user-id=user-b"}, want: "may be provided once"},
		{name: "padded ID", args: []string{"--user-id", " user-a"}, want: "unpadded"},
		{name: "empty ID", args: []string{"--user-id="}, want: "cannot be empty"},
		{name: "unknown flag", args: []string{"--user-id", "user-a", "--password", "secret"}, want: "unknown maintenance auth recover flag"},
		{name: "missing value", args: []string{"--user-id"}, want: "requires a value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseMaintenanceAuthRecoveryArgs(tt.args)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("parseMaintenanceAuthRecoveryArgs(%v) error = %v, want substring %q", tt.args, err, tt.want)
			}
		})
	}
}
