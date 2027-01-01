package shared

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNativeTaskTitleQualified(t *testing.T) {
	// An operator denial in the developer's shell must not fail the table.
	for _, suffix := range []string{"", "_CLAUDE_ACP", "_OPENCODE_ACP", "_CODEX_ACP"} {
		t.Setenv(nativeTaskTitleDisableEnv+suffix, "")
	}
	for _, tc := range []struct {
		agent, version string
		want           bool
	}{
		{"claude-acp", "0.120.1", true},
		{"claude-acp", "v0.121.0", true},
		{"claude-acp", "0.120.0", false},
		{"claude-acp", "", false},
		{"opencode-acp", "2.6.7", true},
		{"codex-acp", "2.18.0", false},
	} {
		require.Equal(t, tc.want, NativeTaskTitleQualified(tc.agent, tc.version), "%s %s", tc.agent, tc.version)
	}
}

func TestFeatureDisabled(t *testing.T) {
	const name = "KANDEV_DISABLE_TEST_FEATURE"
	require.False(t, FeatureDisabled(name, "claude-acp"))
	t.Setenv(name+"_CLAUDE_ACP", "true")
	require.True(t, FeatureDisabled(name, "claude-acp"))
	require.False(t, FeatureDisabled(name, "codex-acp"))
	t.Setenv(name, "1")
	t.Setenv(name+"_CODEX_ACP", "0")
	require.True(t, FeatureDisabled(name, "codex-acp"), "a global denial wins")
}
