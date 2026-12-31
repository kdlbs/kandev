package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func readTarEntry(t *testing.T, archive []byte, name string) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	require.NoError(t, err)
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			t.Fatalf("archive entry %q not found", name)
		}
		require.NoError(t, err)
		if hdr.Name != name {
			continue
		}
		require.Equal(t, byte(tar.TypeReg), hdr.Typeflag)
		data, err := io.ReadAll(tr)
		require.NoError(t, err)
		return data
	}
}

func TestPackOtherFileLinkInsideStoredAsRegular(t *testing.T) {
	dir := writeTestPackageDir(t)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "assets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "assets", "real.txt"), []byte("shared data"), 0o644))
	require.NoError(t, os.Symlink("real.txt", filepath.Join(dir, "assets", "link.txt")))

	var buf bytes.Buffer
	require.NoError(t, Pack(dir, &buf, PackOptions{}))
	require.Equal(t, []byte("shared data"), readTarEntry(t, buf.Bytes(), "assets/link.txt"))
}

func TestPackOtherFileLinkOutsideRejected(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, dir, outside string)
	}{
		{
			name: "absolute link",
			setup: func(t *testing.T, dir, outside string) {
				require.NoError(t, os.Symlink(outside, filepath.Join(dir, "ui", "secret.txt")))
			},
		},
		{
			name: "relative link",
			setup: func(t *testing.T, dir, outside string) {
				rel, err := filepath.Rel(filepath.Join(dir, "ui"), outside)
				require.NoError(t, err)
				require.NoError(t, os.Symlink(rel, filepath.Join(dir, "ui", "secret.txt")))
			},
		},
		{
			name: "link chain to outside",
			setup: func(t *testing.T, dir, outside string) {
				middle := outside + ".middle"
				require.NoError(t, os.Symlink(outside, middle))
				require.NoError(t, os.Symlink(middle, filepath.Join(dir, "ui", "secret.txt")))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTestPackageDir(t)
			outside := filepath.Join(t.TempDir(), "private-key.pem")
			require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
			tc.setup(t, dir, outside)

			var buf bytes.Buffer
			err := Pack(dir, &buf, PackOptions{})
			require.Error(t, err)
			require.Contains(t, err.Error(), "ui/secret.txt")
			require.Contains(t, err.Error(), "link points outside the package")
			require.Zero(t, buf.Len())
		})
	}
}

func TestPackOtherFileLinkToMissingOrLoopRejected(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, dir string)
	}{
		{
			name: "missing",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Symlink("missing.txt", filepath.Join(dir, "ui", "link.txt")))
			},
		},
		{
			name: "loop",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Symlink("second.txt", filepath.Join(dir, "ui", "link.txt")))
				require.NoError(t, os.Symlink("link.txt", filepath.Join(dir, "ui", "second.txt")))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTestPackageDir(t)
			tc.setup(t, dir)

			var buf bytes.Buffer
			require.Error(t, Pack(dir, &buf, PackOptions{}))
			require.Zero(t, buf.Len())
		})
	}
}
