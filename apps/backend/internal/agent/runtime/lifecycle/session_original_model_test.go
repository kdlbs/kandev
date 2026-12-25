package lifecycle

import "testing"

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
func TestOriginalConfigurationSnapshot_RuntimeOverrideKeepsStartingModel(t *testing.T) {
	providerState := &CachedModelState{CurrentModelID: "provider-default"}
	applied := &CachedModelState{CurrentModelID: "runtime-b"}
	cases := []struct {
		name, settled, runtime, preRule string
		want                            string
	}{
		{"profile model without runtime override", "profile-a", "", "profile-a", "profile-a"},
		{"runtime override keeps the profile model", "runtime-b", "runtime-b", "profile-a", "profile-a"},
		{"runtime override without a profile model keeps the provider default", "runtime-b", "runtime-b", "", "provider-default"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, state := originalConfigurationSnapshot(tc.settled, tc.runtime, tc.preRule, providerState, applied)
			got := model
			if got == "" && state != nil {
				got = state.CurrentModelID
			}
			if got != tc.want {
				t.Fatalf("original model = %q, want %q", got, tc.want)
			}
		})
	}
}
