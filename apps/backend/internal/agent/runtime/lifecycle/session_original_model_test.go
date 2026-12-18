package lifecycle

import "testing"

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1
func TestOriginalStartupModel(t *testing.T) {
	provider := &CachedModelState{CurrentModelID: "provider-default"}
	cases := []struct {
		name, profile, runtime, settled string
		provider                        *CachedModelState
		want                            string
	}{
		{"profile model without runtime override", "profile-a", "", "profile-a", provider, "profile-a"},
		{"settled value without runtime override", "", "", "", provider, ""},
		{"runtime override keeps the profile model", "profile-a", "runtime-b", "", provider, "profile-a"},
		{"runtime override without a profile model uses the provider default", "", "runtime-b", "", provider, "provider-default"},
		{"runtime override with no provider state", "", "runtime-b", "", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := originalStartupModel(tc.profile, tc.runtime, tc.settled, tc.provider); got != tc.want {
				t.Fatalf("originalStartupModel() = %q, want %q", got, tc.want)
			}
		})
	}
}
