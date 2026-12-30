package process

import "testing"

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27
func TestMergeEnvKeepsInheritedSessionBus(t *testing.T) {
	const key = "DBUS_SESSION_BUS_ADDRESS"
	const explicit = "unix:path=/tmp/inherited-user-bus"
	t.Setenv(key, explicit)
	merged := mergeEnvWithStrip(map[string]string{key: "autolaunch:"}, nil)
	got := ""
	for _, entry := range merged {
		if len(entry) > len(key) && entry[:len(key)+1] == key+"=" {
			got = entry[len(key)+1:]
		}
	}
	if got != explicit {
		t.Fatalf("process session bus = %q, want inherited %q", got, explicit)
	}
}
