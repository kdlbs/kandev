package config

import "testing"

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27
func TestAgentEnvOverrideKeepsInheritedSessionBus(t *testing.T) {
	const key = "DBUS_SESSION_BUS_ADDRESS"
	const explicit = "unix:path=/tmp/inherited-user-bus"
	for _, value := range []string{"", "autolaunch:"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv(key, explicit)
			env := CollectAgentEnv(map[string]string{key: value})
			got := ""
			for _, entry := range env {
				if len(entry) > len(key) && entry[:len(key)+1] == key+"=" {
					got = entry[len(key)+1:]
				}
			}
			if got != explicit {
				t.Fatalf("child session bus = %q, want inherited %q", got, explicit)
			}
		})
	}
}
