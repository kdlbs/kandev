package journal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenExistingEmptyJournalFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("empty retained journal opened successfully")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("open empty retained journal error = %v, want ErrJournalCorrupt", err)
	}
	assertOpenReason(t, err, OpenReasonCorrupt)
	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Size() != 0 {
		t.Fatalf("empty retained journal was rewritten to %d bytes", info.Size())
	}
}

func TestOpenMissingOwnedJournalRequiresFreshInitialization(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "owner")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ownerMarkerName), []byte("owner\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "delivery.bbolt")
	opened, err := Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("missing retained journal initialized without fresh-start authorization")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("open missing owned journal error = %v, want ErrJournalCorrupt", err)
	}
	assertOpenReason(t, err, OpenReasonCorrupt)
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("missing owned journal was recreated: %v", statErr)
	}

	if err := os.WriteFile(filepath.Join(dir, InitializeMarkerName), []byte("foreign-owner\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err = Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("mismatched initialization marker authorized creation")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("open mismatched initialization marker error = %v, want ErrJournalCorrupt", err)
	}
	if err := os.WriteFile(filepath.Join(dir, InitializeMarkerName), []byte("owner\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err = Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, InitializeMarkerName)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("fresh initialization marker was not consumed: %v", statErr)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	opened, err = Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("removed retained journal was reinitialized")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("reopen removed retained journal error = %v, want ErrJournalCorrupt", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	opened, err = Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("removed retained journal directory was reinitialized")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("reopen removed retained directory error = %v, want ErrJournalCorrupt", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("removed retained journal directory was recreated: %v", statErr)
	}
}

func TestOpenStandardOwnerPathRequiresPreparedMarkers(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agentctl-journals")
	path := filepath.Join(root, "owner", "delivery.bbolt")
	opened, err := Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("unprepared standard owner path initialized a journal")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("open unprepared standard owner path error = %v, want ErrJournalCorrupt", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("unprepared standard owner path created a journal: %v", statErr)
	}
	if err := PrepareFreshOwner(path); err != nil {
		t.Fatal(err)
	}
	opened, err = Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	opened, err = Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("removed standard owner journal was reinitialized")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("reopen removed standard owner journal error = %v, want ErrJournalCorrupt", err)
	}
}

func TestPrepareFreshOwnerPreservesExistingDirectoryOnRejection(t *testing.T) {
	for _, tc := range []string{"existing-journal", "foreign-owner", "foreign-init", "lost-marker"} {
		t.Run(tc, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "agentctl-journals", "owner")
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			// A restrictive umask can strip the group bits during MkdirAll.
			if err := os.Chmod(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "delivery.bbolt")
			switch tc {
			case "existing-journal":
				if err := os.WriteFile(path, []byte("retained journal"), 0o640); err != nil {
					t.Fatal(err)
				}
			case "foreign-owner", "foreign-init":
				marker := ownerMarkerName
				if tc == "foreign-init" {
					marker = InitializeMarkerName
					if err := os.WriteFile(filepath.Join(dir, ownerMarkerName), []byte("owner\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(dir, marker), []byte("foreign\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "lost-marker":
				if err := os.WriteFile(filepath.Join(dir, lostMarkerName), []byte("lost\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := PrepareFreshOwner(path); err == nil {
				t.Fatalf("fresh owner preparation accepted %s", tc)
			}
			info, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o750 {
				t.Fatalf("rejected preparation changed directory mode to %o, want 750", info.Mode().Perm())
			}
			if tc == "existing-journal" {
				content, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if string(content) != "retained journal" {
					t.Fatalf("rejected preparation changed journal contents to %q", content)
				}
			}
		})
	}
}

func TestPrepareFreshOwnerRejectsExistingJournal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agentctl-journals")
	path := filepath.Join(root, "owner", "delivery.bbolt")
	if err := PrepareFreshOwner(path); err != nil {
		t.Fatal(err)
	}
	store, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := PrepareFreshOwner(path); err == nil {
		t.Fatal("fresh owner preparation accepted an existing journal")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := PrepareFreshOwner(path); err == nil {
		t.Fatal("fresh owner preparation reauthorized an initialized journal after database loss")
	}
	foreignRoot := filepath.Join(t.TempDir(), "agentctl-journals", "owner")
	if err := os.MkdirAll(foreignRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreignRoot, ".owner"), []byte("foreign\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrepareFreshOwner(filepath.Join(foreignRoot, "delivery.bbolt")); err == nil {
		t.Fatal("fresh owner preparation accepted a foreign owner marker")
	}
}

func TestOpenExistingOwnedJournalValidatesOwnerState(t *testing.T) {
	for _, tc := range []string{"foreign-owner", "lost-marker", "missing-owner"} {
		t.Run(tc, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "agentctl-journals", "owner", "delivery.bbolt")
			if err := PrepareFreshOwner(path); err != nil {
				t.Fatal(err)
			}
			store, err := Open(Config{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(path)
			switch tc {
			case "foreign-owner":
				if err := os.WriteFile(filepath.Join(dir, ownerMarkerName), []byte("foreign\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "lost-marker":
				if err := os.WriteFile(filepath.Join(dir, lostMarkerName), []byte("lost\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "missing-owner":
				if err := os.Remove(filepath.Join(dir, ownerMarkerName)); err != nil {
					t.Fatal(err)
				}
			}
			opened, err := Open(Config{Path: path})
			if err == nil {
				_ = opened.Close()
				t.Fatalf("open existing journal accepted %s", tc)
			}
			if !errors.Is(err, ErrJournalCorrupt) {
				t.Fatalf("open existing journal with %s error = %v, want ErrJournalCorrupt", tc, err)
			}
		})
	}
}

func TestOpenExplicitExistingOnlyRefusesStaleInitializationMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agentctl-journals", "owner", "delivery.bbolt")
	if err := PrepareFreshOwner(path); err != nil {
		t.Fatal(err)
	}
	store, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), InitializeMarkerName), []byte("owner\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(Config{Path: path, ExistingOnly: true})
	if err == nil {
		_ = opened.Close()
		t.Fatal("existing-only open accepted a stale initialization marker")
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("existing-only open created a replacement database: %v", statErr)
	}
}

func TestOpenTruncatedRetainedJournalFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.bbolt")
	store, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Append(context.Background(), Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "incarnation:g1", Type: "message", Payload: []byte("retained"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(Config{Path: path})
	if err == nil {
		_ = opened.Close()
		t.Fatal("truncated retained journal opened successfully")
	}
	if !errors.Is(err, ErrJournalCorrupt) {
		t.Fatalf("open truncated retained journal error = %v, want ErrJournalCorrupt", err)
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Size() != 0 {
		t.Fatalf("truncated retained journal was reinitialized to %d bytes", info.Size())
	}
}

func TestOpenUnownedJournalDoesNotWriteOutsideDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "writable")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0555); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chmod(root, 0700); err != nil {
			t.Error(err)
		}
	}()
	path := filepath.Join(dir, "delivery.bbolt")
	store, err := Open(Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(journalInitializedMarkerPath(path)); !os.IsNotExist(err) {
		t.Fatalf("unowned journal wrote to parent: %v", err)
	}
}
