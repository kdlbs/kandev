package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.4
func TestIgnoredFilesRoutes(t *testing.T) {
	root := t.TempDir()
	initWorkspaceRootFilesGitRepo(t, root)
	for name, content := range map[string]string{".gitignore": "*.log\n", "run.log": "x"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	server := newWorkspaceRootFilesServer(t, root)

	response := workspaceRequest(t, server, http.MethodGet, "/api/v1/workspace/ignored", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", response.Code, response.Body.String())
	}
	listing := decodeWorkspaceBody[agentctltypes.WorkspaceIgnoredFiles](t, response)
	if len(listing.Entries) != 1 || listing.Entries[0].TreePath != "run.log" {
		t.Fatalf("listing = %+v", listing)
	}

	for url, wantIgnored := range map[string]bool{
		"/api/v1/workspace/tree?depth=1":                      false,
		"/api/v1/workspace/tree?depth=1&include_ignored=true": true,
	} {
		tree := decodeWorkspaceBody[agentctltypes.FileTreeResponse](
			t, workspaceRequest(t, server, http.MethodGet, url, nil))
		found := false
		for _, child := range tree.Root.Children {
			if child.Path == "run.log" {
				found = child.IsIgnored == wantIgnored
			}
		}
		if !found {
			t.Fatalf("%s: run.log ignored flag is not %v", url, wantIgnored)
		}
	}
}
