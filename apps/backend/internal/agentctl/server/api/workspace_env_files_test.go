package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

func TestEnvFileRoutesListAndEdit(t *testing.T) {
	root := t.TempDir()
	initWorkspaceRootFilesGitRepo(t, root)
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := newWorkspaceRootFilesServer(t, root)

	listed := workspaceRequest(t, server, http.MethodGet, "/api/v1/workspace/env-files", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list status = %d (%s)", listed.Code, listed.Body.String())
	}
	listing := decodeWorkspaceBody[agentctltypes.EnvFileListing](t, listed)
	if len(listing.Files) != 1 || listing.Files[0].Path != ".env" || listing.Files[0].Entries[0].Value != "1" {
		t.Fatalf("listing = %+v", listing)
	}

	edit := agentctltypes.EnvFileEditRequest{
		Path: ".env", ExpectedSHA256: listing.Files[0].SHA256, ExpectedKind: listing.Files[0].Kind,
		Ops: []envfile.Op{{Op: envfile.OpSet, Key: "A", Value: "2"}},
	}
	edited := workspaceRequest(t, server, http.MethodPost, "/api/v1/workspace/env-files/edit", edit)
	if edited.Code != http.StatusOK {
		t.Fatalf("edit status = %d (%s)", edited.Code, edited.Body.String())
	}
	if body := decodeWorkspaceBody[agentctltypes.EnvFileEditResponse](t, edited); body.File == nil || body.File.Entries[0].Value != "2" {
		t.Fatalf("edit body = %+v", body)
	}

	stale := workspaceRequest(t, server, http.MethodPost, "/api/v1/workspace/env-files/edit", edit)
	assertEnvFileError(t, stale, http.StatusConflict, agentctltypes.EnvFileCodeConflict)

	edit.Path = "../escape/.env"
	escaped := workspaceRequest(t, server, http.MethodPost, "/api/v1/workspace/env-files/edit", edit)
	assertEnvFileError(t, escaped, http.StatusForbidden, agentctltypes.EnvFileCodeNotEditable)

	bad := workspaceRequest(t, server, http.MethodPost, "/api/v1/workspace/env-files/edit", "{")
	assertEnvFileError(t, bad, http.StatusBadRequest, agentctltypes.EnvFileCodeInvalid)
}

func assertEnvFileError(t *testing.T, rec interface {
	Result() *http.Response
}, status int, code string) {
	t.Helper()
	response := rec.Result()
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != status {
		t.Fatalf("status = %d, want %d", response.StatusCode, status)
	}
	body := decodeEnvFileResponse(t, response)
	if body.Code != code {
		t.Fatalf("code = %q, want %q", body.Code, code)
	}
}

func decodeEnvFileResponse(t *testing.T, response *http.Response) agentctltypes.EnvFileEditResponse {
	t.Helper()
	var body agentctltypes.EnvFileEditResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}
