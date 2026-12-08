package hostusage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCommitFileSnapshotInstallsCandidateWhenSnapshotIsCurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	expected := []byte(`{"version":1}`)
	candidate := []byte(`{"version":2}`)
	if err := os.WriteFile(path, expected, 0o600); err != nil {
		t.Fatal(err)
	}
	live, committed, err := commitFileSnapshot(path, expected, candidate, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if !committed || !bytes.Equal(live, candidate) {
		t.Fatalf("commit = %q, committed=%v", live, committed)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, candidate) {
		t.Fatalf("stored login = %q, %v", got, err)
	}
}

func TestCommitFileSnapshotRestoresHostLoginWrittenDuringExchange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	expected := []byte(`{"version":1}`)
	candidate := []byte(`{"version":2}`)
	host := []byte(`{"version":3}`)
	if err := os.WriteFile(path, expected, 0o600); err != nil {
		t.Fatal(err)
	}
	beforeSnapshotExchange = func() {
		if err := os.WriteFile(path, host, 0o600); err != nil {
			t.Errorf("write host login: %v", err)
		}
	}
	t.Cleanup(func() { beforeSnapshotExchange = nil })

	live, committed, err := commitFileSnapshot(path, expected, candidate, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if committed {
		t.Fatal("commit overwrote a host login written after the snapshot check")
	}
	if !bytes.Equal(live, host) {
		t.Fatalf("returned login = %q, want host login %q", live, host)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, host) {
		t.Fatalf("stored login = %q, %v; want host login", got, err)
	}
}
