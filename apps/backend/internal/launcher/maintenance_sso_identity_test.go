package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSSOPrepareFileIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "host.sqlite")
	for _, invalid := range []string{dir, path} {
		if _, _, ok := stableFileIdentity(invalid); ok {
			t.Fatalf("accepted non-file %s", invalid)
		}
	}
	write := func() {
		t.Helper()
		if err := os.WriteFile(path, []byte("same content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	volume, id, ok := stableFileIdentity(path)
	if !ok {
		t.Fatal("no stable identity for regular file")
	}
	if v, n, ok := stableFileIdentity(path); !ok || v != volume || n != id {
		t.Fatal("identity changed on reopening the same file")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	write()
	if v, n, ok := stableFileIdentity(path); !ok || (v == volume && n == id) {
		t.Fatal("replacement at same path was not distinguished")
	}
}
