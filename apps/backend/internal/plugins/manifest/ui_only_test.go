package manifest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const portableYAML = `package_kind: ui-only
api_version: 2
id: outline
version: 1.0.0
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`

// @covers AC-PLUGINS-UI-ONLY-001.1
func TestUIOnlyProfile(t *testing.T) {
	for _, invalid := range []string{"null", "''", "binary", "unknown"} {
		t.Run(invalid, func(t *testing.T) {
			_, err := Parse([]byte("package_kind: " + invalid + "\n" + validManifestYAML))
			require.Error(t, err)
		})
	}
	for _, extra := range []string{"runtime: {}", "capabilities: null", "base_url: ''", "  styles: []", "  unknown: true", "---\nid: shadow", "<<: {}", "id: duplicate", "author: &a test\ndescription: *a"} {
		t.Run(extra, func(t *testing.T) { _, err := Parse([]byte(portableYAML + extra)); require.Error(t, err) })
	}
	m, err := Parse([]byte(strings.TrimSpace(portableYAML)))
	require.NoError(t, err)
	require.False(t, m.IsManaged())
	require.Error(t, m.Validate())
	require.NoError(t, m.ValidateUIOnly("9.0.0"))
	require.Error(t, m.ValidateUIOnly(""))
	require.Error(t, m.ValidateUIOnly("9.0.1"))
	for _, change := range []func(*Manifest){
		func(m *Manifest) { m.Runtime.Type = "binary" },
		func(m *Manifest) { m.UI.Styles = []string{} },
		func(m *Manifest) { m.BaseURL = "https://example.com" },
		func(m *Manifest) { m.DisplayName = " " },
		func(m *Manifest) { m.Version = "dev" },
		func(m *Manifest) { m.MinKandevVersion = "v9.0.0" },
		func(m *Manifest) { m.RepoURL = "https://" },
	} {
		copy := *m
		change(&copy)
		require.Error(t, copy.ValidateUIOnly("9.0.0"))
		require.False(t, copy.IsManaged())
	}
	for _, path := range []string{"", "ui/app.js", "/ui/../x.js", "/ui/a.b.js", "/ui/a.js?x", "//ui/a.js"} {
		m.UI.Bundle = path
		require.Error(t, m.ValidateUIOnly("9.0.0"), path)
	}
}
