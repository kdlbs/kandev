package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
)

func writeTestPackage(t *testing.T, id, version string) (string, string) {
	t.Helper()
	platform := runtime.GOOS + "-" + runtime.GOARCH
	manifest := fmt.Sprintf(`id: %q
api_version: 1
version: %q
display_name: "Verifier fixture"
runtime:
  type: binary
  executables:
    %s: "server/plugin-%s"
`, id, version, platform, platform)
	var archive bytes.Buffer
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml":             []byte(manifest),
		"server/plugin-" + platform: []byte("binary"),
	}); err != nil {
		t.Fatalf("WritePackage() error: %v", err)
	}
	archivePath := filepath.Join(t.TempDir(), id+"-"+version+".tar.gz")
	if err := os.WriteFile(archivePath, archive.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	sum := sha256.Sum256(archive.Bytes())
	return archivePath, hex.EncodeToString(sum[:])
}

func TestRunVerifiesExpectedIdentityAndEmitsDigest(t *testing.T) {
	archivePath, wantDigest := writeTestPackage(t, "kandev-plugin-test", "1.2.3")
	var stdout, stderr bytes.Buffer

	exitCode := run([]string{
		"--archive", archivePath,
		"--expected-id", "kandev-plugin-test",
		"--expected-version", "1.2.3",
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run() exit = %d, stderr = %q", exitCode, stderr.String())
	}
	var got output
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("json.Unmarshal() error: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(stdout.Bytes(), &fields); err != nil {
		t.Fatalf("json.Unmarshal() output fields: %v", err)
	}
	if _, exists := fields["signed"]; exists {
		t.Fatalf("output contains retired signed field: %s", stdout.String())
	}
	if got.ID != "kandev-plugin-test" || got.Version != "1.2.3" || got.SHA256 != wantDigest {
		t.Fatalf("output = %+v, want verified identity and digest %s", got, wantDigest)
	}
}

func TestRunRejectsManifestVersionMismatch(t *testing.T) {
	archivePath, _ := writeTestPackage(t, "kandev-plugin-test", "1.2.3")
	var stdout, stderr bytes.Buffer

	exitCode := run([]string{
		"--archive", archivePath,
		"--expected-id", "kandev-plugin-test",
		"--expected-version", "1.2.4",
	}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("run() exit = 0, stdout = %q", stdout.String())
	}
	if got := stderr.String(); got == "" {
		t.Fatal("run() emitted no mismatch evidence")
	}
}

// @covers AC-PLUGINS-UI-ONLY-001.1
func TestUIOnlyArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outline.tar.gz")
	var archive bytes.Buffer
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{"manifest.yaml": []byte(`package_kind: ui-only
api_version: 2
id: outline
version: 1.0.0
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`), "ui/index.js": []byte("export default {}")}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"ui-only", "plugin", "theme"} {
		t.Run(kind, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := runWithPolicy([]string{"-archive", path, "-expected-id", "outline", "-expected-version", "1.0.0", "-expected-kind", kind}, &out, &stderr, pkgtar.UIOnlyPolicy{Floor: "9.0.0"})
			if kind == "ui-only" {
				if code != 0 || !bytes.Contains(out.Bytes(), []byte(`"kind":"ui-only"`)) {
					t.Fatalf("%d: %s %s", code, stderr.String(), out.String())
				}
			} else if code != 1 || !bytes.Contains(stderr.Bytes(), []byte("package kind ui-only")) {
				t.Fatalf("%d: %s", code, stderr.String())
			}
		})
	}
}
