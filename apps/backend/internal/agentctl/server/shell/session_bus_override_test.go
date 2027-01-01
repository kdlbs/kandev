package shell

import "testing"

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27
func TestShellEnvOverrideKeepsInheritedSessionBus(t *testing.T) {
	const key = "DBUS_SESSION_BUS_ADDRESS"
	const explicit = "unix:path=/tmp/inherited-user-bus"
	t.Setenv(key, explicit)
	env := buildShellEnv(t.TempDir(), map[string]string{key: "autolaunch:"})
	got := ""
	for _, entry := range env {
		if len(entry) > len(key) && entry[:len(key)+1] == key+"=" {
			got = entry[len(key)+1:]
		}
	}
	if got != explicit {
		t.Fatalf("shell session bus = %q, want inherited %q", got, explicit)
	}
}
