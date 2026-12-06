package manifest

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateProviderUsage(t *testing.T) {
	tests := []struct {
		name    string
		managed bool
		usage   *ProviderUsage
		err     string
	}{
		{name: "omitted"},
		{name: "managed", managed: true, usage: &ProviderUsage{Providers: []string{"codex", "opencode-go"}}},
		{name: "remote", usage: &ProviderUsage{Providers: []string{"codex"}}, err: "requires runtime.type: binary"},
		{name: "empty", managed: true, usage: &ProviderUsage{}, err: "must contain at least one provider"},
		{name: "malformed", managed: true, usage: &ProviderUsage{Providers: []string{"Codex"}}, err: "identifiers must match"},
		{name: "duplicate", managed: true, usage: &ProviderUsage{Providers: []string{"codex", "codex"}}, err: "must contain unique provider identifiers"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := validManifest(t)
			if tc.managed {
				m = managedManifest(t)
			}
			m.ProviderUsage = tc.usage
			err := m.Validate()
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}
