package pkgtar

import (
	"bytes"
	"errors"
	"testing"
)

func packageWithUnlistedSignature(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	withSignature := make(map[string][]byte, len(files)+2)
	for name, data := range files {
		withSignature[name] = data
	}
	withSignature[checksumsFileName] = checksumsFor(files)
	withSignature["checksums.txt.sig"] = []byte("unlisted signature data")
	return buildRawPackage(t, withSignature)
}

// @covers AC-PLUGINS-PACKAGE-INTEGRITY-001.1
func TestInstallRejectsUnlistedChecksumSignature(t *testing.T) {
	destRoot := t.TempDir()
	archive := packageWithUnlistedSignature(t, buildValidFiles("1.0.0"))
	_, err := Install(bytes.NewReader(archive), destRoot)
	if !errors.Is(err, ErrUnlistedFile) {
		t.Fatalf("Install() error = %v, want ErrUnlistedFile", err)
	}
	assertNoPartialInstall(t, destRoot, "kandev-plugin-hello")
}

// @covers AC-PLUGINS-PACKAGE-INTEGRITY-001.1
func TestVerifyRejectsUnlistedChecksumSignature(t *testing.T) {
	archive := packageWithUnlistedSignature(t, buildValidFiles("1.0.0"))
	_, err := Verify(bytes.NewReader(archive))
	if !errors.Is(err, ErrUnlistedFile) {
		t.Fatalf("Verify() error = %v, want ErrUnlistedFile", err)
	}
}
