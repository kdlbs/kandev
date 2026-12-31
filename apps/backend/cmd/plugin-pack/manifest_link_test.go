package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPackManifestLinkForms(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, dir string) string
	}{
		{
			name: "relative link",
			setup: func(t *testing.T, dir string) string {
				require.NoError(t, os.Rename(filepath.Join(dir, manifestFileName), filepath.Join(dir, "shared.yaml")))
				require.NoError(t, os.Symlink("shared.yaml", filepath.Join(dir, manifestFileName)))
				return dir
			},
		},
		{
			name: "absolute link into same folder",
			setup: func(t *testing.T, dir string) string {
				target := filepath.Join(dir, "shared.yaml")
				require.NoError(t, os.Rename(filepath.Join(dir, manifestFileName), target))
				require.NoError(t, os.Symlink(target, filepath.Join(dir, manifestFileName)))
				return dir
			},
		},
		{
			name: "link through linked parent folder",
			setup: func(t *testing.T, dir string) string {
				real := filepath.Join(dir, "real")
				require.NoError(t, os.Mkdir(real, 0o755))
				require.NoError(t, os.Rename(filepath.Join(dir, manifestFileName), filepath.Join(real, manifestFileName)))
				require.NoError(t, os.Symlink("real", filepath.Join(dir, "linked")))
				require.NoError(t, os.Symlink("linked/"+manifestFileName, filepath.Join(dir, manifestFileName)))
				return dir
			},
		},
		{
			name: "link to a link",
			setup: func(t *testing.T, dir string) string {
				require.NoError(t, os.Rename(filepath.Join(dir, manifestFileName), filepath.Join(dir, "final.yaml")))
				require.NoError(t, os.Symlink("final.yaml", filepath.Join(dir, "middle.yaml")))
				require.NoError(t, os.Symlink("middle.yaml", filepath.Join(dir, manifestFileName)))
				return dir
			},
		},
		{
			name: "package folder reached through a link",
			setup: func(t *testing.T, dir string) string {
				linked := filepath.Join(t.TempDir(), "package-link")
				require.NoError(t, os.Symlink(dir, linked))
				return linked
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTestPackageDir(t)
			packDir := tc.setup(t, dir)

			var buf bytes.Buffer
			require.NoError(t, Pack(packDir, &buf, PackOptions{}))

			names := tarEntryNames(t, buf.Bytes())
			require.Contains(t, names, manifestFileName)
			require.Contains(t, names, "server/plugin-"+runtime.GOOS+"-"+runtime.GOARCH)
		})
	}
}

func TestPackManifestLinkRejections(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, dir string)
	}{
		{
			name: "target outside package",
			setup: func(t *testing.T, dir string) {
				outside := filepath.Join(t.TempDir(), "outside.yaml")
				data, err := os.ReadFile(filepath.Join(dir, manifestFileName))
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(outside, data, 0o644))
				require.NoError(t, os.Remove(filepath.Join(dir, manifestFileName)))
				require.NoError(t, os.Symlink(outside, filepath.Join(dir, manifestFileName)))
			},
		},
		{
			name: "target relative outside package",
			setup: func(t *testing.T, dir string) {
				outside := filepath.Join(filepath.Dir(dir), "outside.yaml")
				data, err := os.ReadFile(filepath.Join(dir, manifestFileName))
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(outside, data, 0o644))
				require.NoError(t, os.Remove(filepath.Join(dir, manifestFileName)))
				require.NoError(t, os.Symlink("../outside.yaml", filepath.Join(dir, manifestFileName)))
			},
		},
		{
			name: "target is a folder",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Mkdir(filepath.Join(dir, "folder"), 0o755))
				require.NoError(t, os.Remove(filepath.Join(dir, manifestFileName)))
				require.NoError(t, os.Symlink("folder", filepath.Join(dir, manifestFileName)))
			},
		},
		{
			name: "target is missing",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Remove(filepath.Join(dir, manifestFileName)))
				require.NoError(t, os.Symlink("missing.yaml", filepath.Join(dir, manifestFileName)))
			},
		},
		{
			name: "link loop",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Remove(filepath.Join(dir, manifestFileName)))
				require.NoError(t, os.Symlink("second.yaml", filepath.Join(dir, manifestFileName)))
				require.NoError(t, os.Symlink(manifestFileName, filepath.Join(dir, "second.yaml")))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTestPackageDir(t)
			tc.setup(t, dir)

			var buf bytes.Buffer
			err := Pack(dir, &buf, PackOptions{})
			require.Error(t, err)
			require.Zero(t, buf.Len())
		})
	}
}
