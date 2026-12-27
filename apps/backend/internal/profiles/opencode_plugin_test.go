package profiles

import "testing"

func TestRetiredAgentDefaultsAreAbsentFromEveryShippedProfile(t *testing.T) {
	defaults, err := FeatureFlagDefaults()
	if err != nil {
		t.Fatalf("FeatureFlagDefaults: %v", err)
	}
	for _, key := range []string{"acp_v2", "opencode_plugin"} {
		if _, ok := defaults[key]; ok {
			t.Fatalf("profiles.yaml still defines retired default %q", key)
		}
	}
}
