package subproc

import (
	"maps"
	"testing"
)

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.27
func TestWithoutAutolaunchSessionBusRemovesUnsetSelections(t *testing.T) {
	const explicit = "unix:path=/tmp/explicit-user-bus"
	for _, tc := range []struct {
		name      string
		overrides map[string]string
		wantSet   bool
		wantValue string
	}{
		{name: "absent", overrides: map[string]string{"OTHER": "1"}},
		{name: "empty", overrides: map[string]string{ghSessionBusAddressEnv: ""}},
		{name: "autolaunch", overrides: map[string]string{ghSessionBusAddressEnv: ghAutolaunchSessionBusAddress}},
		{name: "explicit", overrides: map[string]string{ghSessionBusAddressEnv: explicit}, wantSet: true, wantValue: explicit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := maps.Clone(tc.overrides)
			got := WithoutAutolaunchSessionBus(tc.overrides)
			value, ok := got[ghSessionBusAddressEnv]
			if ok != tc.wantSet || value != tc.wantValue {
				t.Fatalf("override = (%q, %v), want (%q, %v)", value, ok, tc.wantValue, tc.wantSet)
			}
			if !maps.Equal(tc.overrides, before) {
				t.Fatal("caller's override map was modified")
			}
		})
	}
}
