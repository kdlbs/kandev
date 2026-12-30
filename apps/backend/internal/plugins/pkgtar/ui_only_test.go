package pkgtar

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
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
func TestUIOnlyArchive(t *testing.T) {
	files := map[string][]byte{manifestFileName: []byte(portableYAML), "ui/index.js": []byte("export default {}")}
	data := buildRawPackageWithChecksums(t, files)
	policy := UIOnlyPolicy{Floor: "9.0.0"}
	_, err := policy.Verify(bytes.NewReader(data))
	require.NoError(t, err)
	root := t.TempDir()
	_, err = Install(bytes.NewReader(data), root)
	require.Error(t, err)
	_, err = Verify(bytes.NewReader(data))
	require.Error(t, err)
	for _, host := range []string{"dev", "", "8.9.9"} {
		_, err = policy.Extract(bytes.NewReader(data), filepath.Join(root, "payload"), host)
		require.Error(t, err)
	}
	require.Empty(t, mustEntries(t, root))
	files[checksumsFileName] = checksumsFor(files)
	for name, mutate := range map[string]func(map[string][]byte){
		"missing":          func(f map[string][]byte) { delete(f, "ui/index.js"); f[checksumsFileName] = checksumsFor(f) },
		"empty":            func(f map[string][]byte) { f["ui/index.js"] = nil; f[checksumsFileName] = checksumsFor(f) },
		"extra":            func(f map[string][]byte) { f["server/plugin"] = []byte("x"); f[checksumsFileName] = checksumsFor(f) },
		"changed":          func(f map[string][]byte) { f["ui/index.js"] = []byte("changed") },
		"duplicate digest": func(f map[string][]byte) { f[checksumsFileName] = bytes.Repeat(f[checksumsFileName], 2) },
		"digest alias": func(f map[string][]byte) {
			f[checksumsFileName] = bytes.ReplaceAll(f[checksumsFileName], []byte("ui/"), []byte("./ui/"))
		},
		"missing digest": func(f map[string][]byte) { f[checksumsFileName] = bytes.Split(f[checksumsFileName], []byte("\n"))[0] },
	} {
		t.Run(name, func(t *testing.T) {
			f := maps.Clone(files)
			mutate(f)
			rejectArchive(t, policy, buildRawPackage(t, f))
		})
	}
	for name, h := range map[string]tar.Header{
		"alias":      {Name: "./ui/index.js"},
		"traversal":  {Name: "x/../ui/index.js"},
		"executable": {Mode: 0755},
		"symlink":    {Typeflag: tar.TypeSymlink},
		"hardlink":   {Typeflag: tar.TypeLink},
		"fifo":       {Typeflag: tar.TypeFifo},
		"duplicate":  {},
		"metadata":   {Format: tar.FormatPAX, PAXRecords: map[string]string{"comment": "extra header"}},
	} {
		t.Run(name, func(t *testing.T) { rejectArchive(t, policy, withHeader(t, files, h, name == "duplicate")) })
	}
	t.Run("expanded limit", func(t *testing.T) {
		withSmallSizeCaps(t, 1024, 200)
		rejectArchive(t, policy, data)
	})
}

func withHeader(t *testing.T, files map[string][]byte, h tar.Header, duplicate bool) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if h.Name == "" {
		h.Name = "ui/index.js"
	}
	if h.Typeflag == 0 {
		h.Typeflag = tar.TypeReg
		h.Size = int64(len(files["ui/index.js"]))
	}
	require.NoError(t, tw.WriteHeader(&h))
	if h.Size > 0 {
		_, err := tw.Write(files["ui/index.js"])
		require.NoError(t, err)
	}
	for path, data := range files {
		if duplicate || path != "ui/index.js" {
			writeRawEntry(t, tw, path, data, tar.TypeReg)
		}
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func mustEntries(t *testing.T, root string) []os.DirEntry {
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	return entries
}

func rejectArchive(t *testing.T, p UIOnlyPolicy, data []byte) {
	root := t.TempDir()
	_, err := p.Verify(bytes.NewReader(data))
	require.Error(t, err)
	_, err = p.Extract(bytes.NewReader(data), filepath.Join(root, "payload"), "9.0.0")
	require.Error(t, err)
	require.Empty(t, mustEntries(t, root))
	t.Logf("sha256=%x rejected=%v destination empty", sha256.Sum256(data), err)
}

// @covers AC-PLUGINS-UI-ONLY-001.2
func TestUIOnlyLegacyMatrix(t *testing.T) {
	const base = "id: outline\nversion: 1.0.0\napi_version: 2\ndisplay_name: Outline\n"
	missing := buildValidFiles("1.0.0")
	delete(missing, "server/plugin-"+hostPlatformKey)
	for _, tc := range []struct {
		name             string
		files            map[string][]byte
		inspect, install bool
	}{
		{"managed", buildValidFiles("1.0.0"), true, true},
		{"theme", themeFiles(), true, true},
		{"missing-host", missing, true, false},
		{"no-kind", map[string][]byte{manifestFileName: []byte(strings.TrimPrefix(portableYAML, "package_kind: ui-only\n")), "ui/index.js": []byte("export default {}")}, false, false},
		{"remote", map[string][]byte{manifestFileName: []byte(base + "base_url: https://example.com\nendpoints: {health: /health, events: /events, webhooks: '/webhooks/{webhook_key}'}\n")}, true, false},
		{"static", map[string][]byte{manifestFileName: []byte(base + "ui:\n  web_apps: [{key: main, title: Board, entry: ui/index.html, placements: [task-canvas]}]\n"), "ui/index.html": []byte("Board")}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := buildRawPackageWithChecksums(t, tc.files)
			_, err := Inspect(bytes.NewReader(data))
			require.Equal(t, tc.inspect, err == nil, "%v", err)
			_, err = Verify(bytes.NewReader(data))
			require.Equal(t, tc.install, err == nil, "%v", err)
			_, err = Install(bytes.NewReader(data), t.TempDir())
			require.Equal(t, tc.install, err == nil, "%v", err)
			t.Logf("inspect=%t verify/install=%t", tc.inspect, tc.install)
		})
	}
}

func TestUIOnlyPortableNames(t *testing.T) {
	policy := UIOnlyPolicy{Floor: "9.0.0"}
	for _, stem := range []string{"Con", "NUL", "lPt9", "com1", "aux", "prn", strings.Repeat("x", 253), strings.Repeat("x", 252)} {
		t.Run(stem, func(t *testing.T) {
			files := map[string][]byte{manifestFileName: []byte(strings.Replace(portableYAML, "index", stem, 1)), "ui/" + stem + ".js": []byte("export default {}")}
			data := buildRawPackageWithChecksums(t, files)
			if len(stem) != 252 {
				rejectArchive(t, policy, data)
				return
			}
			_, err := policy.Verify(bytes.NewReader(data))
			require.NoError(t, err)
			_, err = policy.Extract(bytes.NewReader(data), filepath.Join(t.TempDir(), "payload"), "9.0.0")
			require.NoError(t, err)
		})
	}
}

func TestUIOnlyTrailer(t *testing.T) {
	policy := UIOnlyPolicy{Floor: "9.0.0"}
	data := buildRawPackageWithChecksums(t, map[string][]byte{manifestFileName: []byte(portableYAML), "ui/index.js": []byte("export default {}")})
	gz, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	raw, err := io.ReadAll(gz)
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	for _, cut := range []int{1200, 1024, 512, 1, 0, -512} {
		t.Run(fmt.Sprint(cut), func(t *testing.T) {
			var buf bytes.Buffer
			writer := gzip.NewWriter(&buf)
			_, err := writer.Write(append(raw, make([]byte, 512)...)[:len(raw)-cut])
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			if cut > 0 {
				rejectArchive(t, policy, buf.Bytes())
				return
			}
			_, err = policy.Verify(bytes.NewReader(buf.Bytes()))
			require.NoError(t, err)
			buf.Bytes()[buf.Len()-8] ^= 1
			rejectArchive(t, policy, buf.Bytes())
		})
	}
}

func TestUIOnlyOrphanMetadata(t *testing.T) {
	policy := UIOnlyPolicy{Floor: "9.0.0"}
	data := buildRawPackageWithChecksums(t, map[string][]byte{manifestFileName: []byte(portableYAML), "ui/index.js": []byte("export default {}")})
	gz, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	raw, err := io.ReadAll(gz)
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	var metadata bytes.Buffer
	tw := tar.NewWriter(&metadata)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: strings.Repeat("x", 130), Format: tar.FormatPAX, Typeflag: tar.TypeReg, Size: 1}))
	for _, end := range []int{0, 1024} {
		t.Run(fmt.Sprint(end), func(t *testing.T) {
			var buf bytes.Buffer
			writer := gzip.NewWriter(&buf)
			_, err := writer.Write(raw[:len(raw)-1024])
			require.NoError(t, err)
			_, err = writer.Write(metadata.Bytes()[:1024])
			require.NoError(t, err)
			_, err = writer.Write(make([]byte, end))
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			rejectArchive(t, policy, buf.Bytes())
		})
	}
}

func TestUIOnlyInterMemberPadding(t *testing.T) {
	policy := UIOnlyPolicy{Floor: "9.0.0"}
	data := buildRawPackageWithChecksums(t, map[string][]byte{manifestFileName: []byte(portableYAML), "ui/index.js": []byte("export default {}")})
	gz, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	raw, err := io.ReadAll(gz)
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	// Mutate a padding byte right after the first member's payload (block 0 is header, block 1 is payload).
	tr := tar.NewReader(bytes.NewReader(raw))
	h1, err := tr.Next()
	require.NoError(t, err)
	padOffset := 512 + h1.Size
	require.NotZero(t, (512-h1.Size%512)%512, "first member must have alignment padding: %s", h1.Name)
	raw[padOffset] = 0x5a
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	_, err = writer.Write(raw)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	rejectArchive(t, policy, buf.Bytes())
}
