package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/stretchr/testify/require"
)

func writeUIOnlySource(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "ui"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, manifestFileName), []byte(`package_kind: ui-only
api_version: 2
id: outline
version: 1.0.0
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ui", "index.js"), []byte("export default '1.0.0'"), 0o644))
	return dir
}

func TestUIOnlyRejectsInPackageSymbolicLinks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wantErr string
		setup   func(t *testing.T, dir string)
	}{
		{
			name:    "linked manifest",
			wantErr: "invalid UI-only manifest source",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Rename(filepath.Join(dir, manifestFileName), filepath.Join(dir, "manifest-real.yaml")))
				require.NoError(t, os.Symlink("manifest-real.yaml", filepath.Join(dir, manifestFileName)))
			},
		},
		{
			name:    "linked bundle",
			wantErr: `invalid UI-only source "ui/index.js"`,
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "ui", "z.js"), []byte("export default '1.0.0'"), 0o644))
				require.NoError(t, os.Remove(filepath.Join(dir, "ui", "index.js")))
				require.NoError(t, os.Symlink("z.js", filepath.Join(dir, "ui", "index.js")))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeUIOnlySource(t)
			tc.setup(t, dir)

			err := packWithPolicy(dir, io.Discard, PackOptions{}, pkgtar.UIOnlyPolicy{Floor: "9.0.0"})
			require.Error(t, err)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
