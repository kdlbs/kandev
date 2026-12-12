package orgunit

import "testing"

func TestMaintainerInheritedMaximum(t *testing.T) {
	for _, tc := range []struct {
		roles []string
		want  string
	}{
		{[]string{"viewer", "maintainer", "collaborator"}, "maintainer"},
		{[]string{"maintainer", "owner"}, "owner"},
		{[]string{"unknown", "maintainer"}, "maintainer"},
	} {
		if got := strongest(tc.roles); got != tc.want {
			t.Errorf("strongest(%v) = %q, want %q", tc.roles, got, tc.want)
		}
	}
}
