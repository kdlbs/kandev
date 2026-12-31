package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/common/logger"
)

const durableStateTestToken = "control-token"

func durableStateTestRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func durableStateServer(t *testing.T, root, owner string) *ControlServer {
	t.Helper()
	return NewControlServer(&config.Config{
		DurableStateRoot: root, DurableStateOwner: owner, AuthToken: durableStateTestToken,
	}, nil, logger.Default())
}

func doDurableStateRequest(t *testing.T, server *ControlServer, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+durableStateTestToken)
	recorder := httptest.NewRecorder()
	server.Router().ServeHTTP(recorder, req)
	return recorder
}

func durableStateInventory(t *testing.T, server *ControlServer) durableStateCandidatesResponse {
	t.Helper()
	recorder := doDurableStateRequest(t, server, http.MethodGet, "/api/v1/durable-state/candidates", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("candidates status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var inventory durableStateCandidatesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &inventory); err != nil {
		t.Fatal(err)
	}
	return inventory
}

func TestDurableStateReconcileRemovesOnlyFencedOrphans(t *testing.T) {
	root := durableStateTestRoot(t)
	keep := "00112233445566778899aabbccddeeff"
	orphan := "ffeeddccbbaa99887766554433221100"
	for _, name := range []string{keep, orphan, "unrelated", "not-a-hash"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	journal := filepath.Join(root, "agentctl-journals", "owner", "delivery.bbolt")
	if err := os.MkdirAll(filepath.Dir(journal), 0o700); err != nil {
		t.Fatal(err)
	}
	journalBytes := []byte("journal-bytes")
	if err := os.WriteFile(journal, journalBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	server := durableStateServer(t, root, "env-owner")
	inventory := durableStateInventory(t, server)
	recorder := doDurableStateRequest(t, server, http.MethodPost, "/api/v1/durable-state/reconcile",
		map[string]any{
			"owner": inventory.Owner, "generation": inventory.Generation,
			"candidates": inventory.Candidates, "keep_hashes": []string{keep},
		})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result durableStateReconcileResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	assertDurableOrphanOutcome(t, filepath.Join(root, orphan), orphan, result.Removed, result.Kept, result.Errors)
	if _, err := os.Stat(filepath.Join(root, keep)); err != nil {
		t.Fatalf("kept directory missing: %v", err)
	}
	for _, name := range []string{"unrelated", "not-a-hash"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("non-hash entry %s was removed: %v", name, err)
		}
	}
	gotJournal, err := os.ReadFile(journal)
	if err != nil || !bytes.Equal(gotJournal, journalBytes) {
		t.Fatalf("journal bytes changed: %v (%q)", err, gotJournal)
	}
}

// Removal needs Linux mount inspection. Other hosts refuse and keep the directory.
func assertDurableOrphanOutcome(t *testing.T, dir, orphan string, removed []string, kept int, errs []string) {
	t.Helper()
	_, statErr := os.Stat(dir)
	if runtime.GOOS == "linux" {
		if len(removed) != 1 || removed[0] != orphan || kept != 1 || len(errs) != 0 {
			t.Fatalf("removed = %v, kept = %d, errors = %v", removed, kept, errs)
		}
		if !os.IsNotExist(statErr) {
			t.Fatalf("orphan still present: %v", statErr)
		}
		return
	}
	if len(removed) != 0 || kept != 1 || len(errs) != 1 ||
		!strings.Contains(errs[0], orphan+": session state contains a nested mount") {
		t.Fatalf("reconciliation did not refuse unverifiable mount traversal: %v %d %v", removed, kept, errs)
	}
	if statErr != nil {
		t.Fatalf("refused orphan directory was changed: %v", statErr)
	}
}

func TestDurableStateReconcileRequiresAuthOwnerAndCompleteSets(t *testing.T) {
	root := durableStateTestRoot(t)
	hash := "00112233445566778899aabbccddeeff"
	if err := os.MkdirAll(filepath.Join(root, hash), 0o700); err != nil {
		t.Fatal(err)
	}
	server := durableStateServer(t, root, "env-owner")

	t.Run("unset auth is refused", func(t *testing.T) {
		unauthenticated := NewControlServer(&config.Config{
			DurableStateRoot: root, DurableStateOwner: "env-owner",
		}, nil, logger.Default())
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/durable-state/candidates", nil)
		unauthenticated.Router().ServeHTTP(recorder, req)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("invalid auth is rejected", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/durable-state/candidates", nil)
		req.Header.Set("Authorization", "Bearer wrong")
		server.Router().ServeHTTP(recorder, req)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d", recorder.Code)
		}
	})

	inventory := durableStateInventory(t, server)
	t.Run("missing keep set is rejected", func(t *testing.T) {
		recorder := doDurableStateRequest(t, server, http.MethodPost, "/api/v1/durable-state/reconcile",
			map[string]any{"owner": "env-owner", "generation": inventory.Generation, "candidates": inventory.Candidates})
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("owner mismatch is rejected", func(t *testing.T) {
		recorder := doDurableStateRequest(t, server, http.MethodPost, "/api/v1/durable-state/reconcile",
			map[string]any{
				"owner": "other", "generation": inventory.Generation,
				"candidates": inventory.Candidates, "keep_hashes": []string{},
			})
		if recorder.Code != http.StatusConflict {
			t.Fatalf("status = %d", recorder.Code)
		}
	})

	t.Run("stale inventory is rejected", func(t *testing.T) {
		recorder := doDurableStateRequest(t, server, http.MethodPost, "/api/v1/durable-state/reconcile",
			map[string]any{
				"owner": "env-owner", "generation": "stale",
				"candidates": inventory.Candidates, "keep_hashes": []string{},
			})
		if recorder.Code != http.StatusConflict {
			t.Fatalf("status = %d", recorder.Code)
		}
	})

	t.Run("authoritative empty set removes the candidate", func(t *testing.T) {
		recorder := doDurableStateRequest(t, server, http.MethodPost, "/api/v1/durable-state/reconcile",
			map[string]any{
				"owner": "env-owner", "generation": inventory.Generation,
				"candidates": inventory.Candidates, "keep_hashes": []string{},
			})
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	})
}

func TestDurableStateReconcileRejectsSymlinkedChildren(t *testing.T) {
	root := durableStateTestRoot(t)
	orphan := "ffeeddccbbaa99887766554433221100"
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, orphan)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	server := durableStateServer(t, root, "env-owner")
	inventory := durableStateInventory(t, server)
	recorder := doDurableStateRequest(t, server, http.MethodPost, "/api/v1/durable-state/reconcile",
		map[string]any{
			"owner": "env-owner", "generation": inventory.Generation,
			"candidates": inventory.Candidates, "keep_hashes": []string{},
		})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result durableStateReconcileResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) == 0 {
		t.Fatal("symlinked candidate did not report an error")
	}
	if _, err := os.Lstat(filepath.Join(root, orphan)); err != nil {
		t.Fatalf("symlink was removed: %v", err)
	}
}

func TestUnescapeMountInfo(t *testing.T) {
	cases := map[string]string{
		`/var/lib/kandev/sessions`:   `/var/lib/kandev/sessions`,
		`/tmp/with\040space`:         `/tmp/with space`,
		`/tmp/tab\011and\012newline`: "/tmp/tab\tand\nnewline",
		`/tmp/back\134slash`:         `/tmp/back\slash`,
	}
	for input, want := range cases {
		if got := unescapeMountInfo(input); got != want {
			t.Fatalf("unescapeMountInfo(%q) = %q, want %q", input, got, want)
		}
	}
}
