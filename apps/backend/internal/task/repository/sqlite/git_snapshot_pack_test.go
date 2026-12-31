package sqlite

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSummarizeGitSnapshotFilesKeepsFileEntriesAndRemovesDiffs(t *testing.T) {
	original := `{"diff":{"path":"diff","status":"added","additions":1,"diff":"whole file"},"src/main.go":{"status":"modified","additions":2,"deletions":1,"diff":"@@ patch","staged_change":{"status":"modified","diff":"staged"},"unstaged_change":{"status":"modified","diff":"unstaged"}}}`
	summary, err := summarizeGitSnapshotFiles(original)
	if err != nil {
		t.Fatalf("summarizeGitSnapshotFiles: %v", err)
	}
	var parsed map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(summary), &parsed); err != nil {
		t.Fatalf("summary is not a file object: %v (%s)", err, summary)
	}
	if _, ok := parsed["diff"]; !ok {
		t.Fatalf("summary dropped a file path named diff: %s", summary)
	}
	if _, ok := parsed["diff"]["diff"]; ok {
		t.Fatalf("summary kept diff text on the diff file: %s", summary)
	}
	if _, ok := parsed["src/main.go"]["diff"]; ok {
		t.Fatalf("summary kept diff text on the modified file: %s", summary)
	}
	for _, facet := range []string{"staged_change", "unstaged_change"} {
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(parsed["src/main.go"][facet], &nested); err != nil {
			t.Fatalf("unmarshal %s: %v", facet, err)
		}
		if _, ok := nested["diff"]; ok {
			t.Fatalf("summary kept diff text in %s: %s", facet, summary)
		}
	}
	var originalParsed map[string]interface{}
	if err := json.Unmarshal([]byte(original), &originalParsed); err != nil {
		t.Fatal(err)
	}
	if got, ok := originalParsed["src/main.go"].(map[string]interface{})["diff"].(string); !ok || got != "@@ patch" {
		t.Fatalf("original diff changed in memory: %v", originalParsed)
	}
}

func TestPackedGitSnapshotCorrupt(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedSessionForGit(t, repo, "task-pack-corrupt", "session-pack-corrupt")
	original := map[string]interface{}{
		"src/main.go": map[string]interface{}{
			"status": "modified", "additions": float64(3), "deletions": float64(1),
			"diff": strings.Repeat("+line\n", 64),
		},
	}
	snapshot := &models.GitSnapshot{
		ID: "snap-pack-corrupt", SessionID: "session-pack-corrupt",
		SnapshotType: models.SnapshotTypeArchive, Branch: "main", Files: original,
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	if err := repo.CreateGitSnapshot(ctx, snapshot); err != nil {
		t.Fatalf("CreateGitSnapshot: %v", err)
	}
	originalJSON, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	summary, packed, err := packGitSnapshotFiles(string(originalJSON))
	if err != nil {
		t.Fatalf("packGitSnapshotFiles: %v", err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`
		UPDATE task_session_git_snapshots SET files = ?, files_packed = ? WHERE id = ?`),
		summary, packed, snapshot.ID); err != nil {
		t.Fatalf("store packed snapshot: %v", err)
	}
	got, err := repo.GetLatestGitSnapshot(ctx, "session-pack-corrupt")
	if err != nil {
		t.Fatalf("read packed snapshot: %v", err)
	}
	assertJSONMapEqual(t, "Files", got.Files, original)

	cases := []struct {
		name     string
		corrupt  func([]byte) []byte
		sentinel bool
	}{
		{"truncated header", func([]byte) []byte { return []byte{1, 2, 3} }, true},
		{"digest mismatch", func(in []byte) []byte {
			out := append([]byte(nil), in...)
			out[0] ^= 0xff
			return out
		}, true},
		{"size mismatch", func(in []byte) []byte {
			out := append([]byte(nil), in...)
			binary.BigEndian.PutUint64(out[32:40], uint64(len(originalJSON)+100))
			return out
		}, true},
		{"gzip damaged", func(in []byte) []byte {
			out := append([]byte(nil), in...)
			out[len(out)-1] ^= 0xff
			return out
		}, true},
		{"invalid original JSON", func([]byte) []byte {
			bad, encodeErr := encodePackedGitSnapshot([]byte("{not-json"))
			if encodeErr != nil {
				t.Fatalf("encode invalid JSON payload: %v", encodeErr)
			}
			return bad
		}, false},
		{"empty original JSON", func([]byte) []byte {
			bad, encodeErr := encodePackedGitSnapshot(nil)
			if encodeErr != nil {
				t.Fatalf("encode empty payload: %v", encodeErr)
			}
			return bad
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := repo.db.Exec(repo.db.Rebind(`
				UPDATE task_session_git_snapshots SET files = ?, files_packed = ? WHERE id = ?`),
				summary, tc.corrupt(packed), snapshot.ID); err != nil {
				t.Fatalf("store corrupt snapshot: %v", err)
			}
			if got, err := repo.GetLatestGitSnapshot(ctx, "session-pack-corrupt"); err == nil || got != nil {
				t.Fatalf("GetLatestGitSnapshot returned (%+v, %v), want error", got, err)
			} else if tc.sentinel && !errors.Is(err, ErrPackedGitSnapshotCorrupt) {
				t.Fatalf("error %v does not wrap ErrPackedGitSnapshotCorrupt", err)
			}
			if rows, err := repo.GetGitSnapshotsBySession(ctx, "session-pack-corrupt", 0); err == nil || rows != nil {
				t.Fatalf("GetGitSnapshotsBySession returned (%+v, %v), want error", rows, err)
			}
		})
	}
}

func TestPackGitSnapshotFilesRejectsMismatchedPackedBytes(t *testing.T) {
	original := `{"src/main.go":{"status":"modified","diff":"@@ patch"}}`
	summary, packed, err := packGitSnapshotFilesWithEncoder(original, func(original []byte) ([]byte, error) {
		packed, encodeErr := encodePackedGitSnapshot(original)
		if encodeErr != nil {
			return nil, encodeErr
		}
		packed[0] ^= 0xff
		return packed, nil
	})
	if err == nil || !errors.Is(err, ErrPackedGitSnapshotCorrupt) {
		t.Fatalf("packGitSnapshotFilesWithEncoder error = %v, want ErrPackedGitSnapshotCorrupt", err)
	}
	if summary != "" || packed != nil {
		t.Fatalf("mismatched pack returned summary=%q packed=%v", summary, packed)
	}
}
