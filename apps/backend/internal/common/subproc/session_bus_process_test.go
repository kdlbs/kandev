package subproc

import (
	"os"
	"os/exec"
	"path"
	"runtime"
	"testing"
)

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27
func TestPreventSessionBusAutolaunchReachesChildren(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("session bus autolaunch is guarded on Linux only")
	}
	previous := suppliedSessionBusAddress
	t.Cleanup(func() { suppliedSessionBusAddress = previous })
	implicit := selectGHSessionBusAddress(nil, ghRuntimeDirectory())
	const explicit = "unix:path=/tmp/explicit-user-bus"
	for _, tc := range []struct {
		name  string
		value string
		unset bool
		want  string
	}{
		{name: "missing", unset: true, want: implicit},
		{name: "empty", want: implicit},
		{name: "autolaunch", value: ghAutolaunchSessionBusAddress, want: implicit},
		{name: "explicit", value: explicit, want: explicit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(ghSessionBusAddressEnv, tc.value)
			if tc.unset {
				if err := os.Unsetenv(ghSessionBusAddressEnv); err != nil {
					t.Fatal(err)
				}
			}
			if err := PreventSessionBusAutolaunch(); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command("sh", "-c", `printf %s "$DBUS_SESSION_BUS_ADDRESS"`).Output()
			if err != nil {
				t.Fatal(err)
			}
			if got := string(out); got != tc.want {
				t.Fatalf("child bus address = %q, want %q", got, tc.want)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.21
func TestManagedGHRediscoversOnlySuppliedBusAddress(t *testing.T) {
	runtimeDir := t.TempDir()
	const legacy = "unix:path=/tmp/legacy-bus"
	contents := ghSessionBusAssignmentPrefix + legacy + "\n"
	if err := os.WriteFile(path.Join(runtimeDir, "dbus-session"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	standard := "unix:path=" + path.Join(runtimeDir, "bus")
	env := []string{ghSessionBusAssignmentPrefix + standard}
	previous := suppliedSessionBusAddress
	t.Cleanup(func() { suppliedSessionBusAddress = previous })

	suppliedSessionBusAddress = standard
	if got := managedGHSessionBusAddress(env, runtimeDir); got != legacy {
		t.Fatalf("supplied address: got %q, want later legacy bus %q", got, legacy)
	}
	suppliedSessionBusAddress = ""
	if got := managedGHSessionBusAddress(env, runtimeDir); got != standard {
		t.Fatalf("explicit address: got %q, want %q", got, standard)
	}
}
