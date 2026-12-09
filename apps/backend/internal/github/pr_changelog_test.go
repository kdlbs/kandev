package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type changelogInstallationProvider struct{ client Client }

func (p changelogInstallationProvider) ResolveInstallation(context.Context, *WorkspaceConnection, ResolveCredentialRequest) (*ResolvedCredential, error) {
	return &ResolvedCredential{
		Client: p.client, Capabilities: allTokenCapabilities(),
		Principal: AuthPrincipal{Kind: AuthPrincipalApp, Source: ConnectionSourceGitHubAppInstallation},
	}, nil
}

func TestPRChangelogHTTPUsesPersonalCredential(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := NewMockClient()
	automation := NewMockClient()
	automation.AddRepos("acme", []GitHubRepo{{FullName: "acme/widget"}})
	head := strings.Repeat("a", 40)
	fragmentPath := ".changelog/pr-42.json"
	client.AddPR(&PR{Number: 42, State: "open", RepoOwner: "acme", RepoName: "widget", HeadBranch: "feature", HeadSHA: head})
	client.SeedRepoFile("acme", "widget", "", ".github/pr-changelog", []byte("1\n"))
	client.SeedRepoFile("acme", "widget", "", fragmentPath, []byte(`{"schemaVersion":2,"summary":"Original"}`))
	client.AddPRFiles("acme", "widget", 42, []PRFile{{Filename: fragmentPath, Status: prChangelogAddedFile}})
	installationID := int64(42)
	connections := &fakeConnectionReader{
		workspaces: map[string]*WorkspaceConnection{
			"ws": {WorkspaceID: "ws", Source: ConnectionSourceGitHubAppInstallation, InstallationID: &installationID, AppRegistrationID: "app", Status: ConnectionStatusActive, CredentialGeneration: 1},
		},
		users: map[string]*UserConnection{},
	}
	svc := NewService(nil, AuthMethodNone, nil, nil, nil, testLogger(t))
	t.Cleanup(svc.Stop)
	svc.resolver = NewCredentialResolver(connections, nil)
	svc.resolver.SetUserProvider(fixedUserCredentialProvider{client: client})
	svc.resolver.SetInstallationProvider(changelogInstallationProvider{client: automation})
	router := gin.New()
	NewController(svc, testLogger(t)).RegisterHTTPRoutes(router)
	const endpoint = "/api/v1/github/prs/acme/widget/42/changelog?workspace_id=ws"
	put := func(expectedHead, fragment string, status int) *httptest.ResponseRecorder {
		t.Helper()
		body := fmt.Sprintf(`{"expected_head":%q,"fragment":%s}`, expectedHead, fragment)
		req := httptest.NewRequest(http.MethodPut, endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		require.Equal(t, status, response.Code, response.Body.String())
		return response
	}
	const entry = `{"schemaVersion":2,"summary":"Updated"}`
	put("invalid", entry, http.StatusBadRequest)
	put(head, entry, http.StatusForbidden)
	connections.users["ws:"+defaultGitHubUserID] = &UserConnection{
		WorkspaceID: "ws", UserID: defaultGitHubUserID, AppRegistrationID: "app", Login: "octocat",
		Status: ConnectionStatusActive, CredentialGeneration: 1,
	}
	updated := put(head, entry, http.StatusOK)
	var view PRChangelogView
	require.NoError(t, json.Unmarshal(updated.Body.Bytes(), &view))
	require.NotEqual(t, head, view.Head)
	require.NotNil(t, view.Fragment)
	require.Equal(t, "Updated", view.Fragment.Summary)
	put(head, entry, http.StatusConflict)
	removed := put(view.Head, "null", http.StatusOK)
	require.Contains(t, removed.Body.String(), `"fragment":null`)
}

func TestPRChangelogSharedFormat(t *testing.T) {
	raw, err := os.ReadFile("../../../../scripts/release/fixtures/pr-changelog.json")
	require.NoError(t, err)
	var fixtures []struct {
		Name, Raw string
		Valid     bool
	}
	require.NoError(t, json.Unmarshal(raw, &fixtures))
	for _, fixture := range fixtures {
		t.Run(fixture.Name, func(t *testing.T) {
			_, err := decodePRChangelog([]byte(fixture.Raw))
			require.Equal(t, fixture.Valid, err == nil)
		})
	}
}

const (
	fixtureChangelogHead    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	fixtureChangelogNewHead = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type stubChangelogProvider struct {
	Client
	t                                         *testing.T
	head, contents, permission, defaultBranch string
	commits                                   int
	reportedChanges                           int
	moveOnWrite                               bool
	lostResponse                              bool
}

func (stub *stubChangelogProvider) ListPRFiles(context.Context, string, string, int) ([]PRFile, error) {
	files := []PRFile{{Filename: "new.ts", OldPath: "old.ts", Status: "renamed"}, {Filename: "gone.ts", Status: "removed"}}
	if stub.contents != "" {
		files = append(files, PRFile{Filename: ".changelog/pr-42.json", Status: "added"})
	}
	return files, nil
}

func (stub *stubChangelogProvider) ExecuteGraphQL(_ context.Context, query string, vars map[string]any, out any) error {
	var payload string
	switch query {
	case prChangelogMetadataQuery:
		count := stub.reportedChanges
		if stub.contents != "" {
			count++
		}
		payload = fmt.Sprintf(`{"repository":{"optIn":{"__typename":"Blob"},"pullRequest":{
			"state":"OPEN","headRefOid":"%s","baseRefOid":"%s","changedFiles":%d,
			"headRefName":"feature","headRef":{"id":"fixture-fork-branch"},
			"headRepository":{"nameWithOwner":"fork/widget","viewerPermission":"%s","defaultBranchRef":{"name":"%s"}}
		}}}`, stub.head, fixtureChangelogNewHead, count, stub.permission, stub.defaultBranch)
	case prChangelogTreeQuery:
		require.Equal(stub.t, "fork", vars["owner"])
		require.Equal(stub.t, stub.head+":.changelog", vars["expression"])
		payload = `{"repository":{"object":null}}`
		if stub.contents != "" {
			payload = `{"repository":{"object":{"__typename":"Tree","entries":[{"name":"pr-42.json","mode":33188}]}}}`
		}
	case prChangelogBlobQuery:
		payload = fmt.Sprintf(`{"repository":{"object":{"byteSize":%d,"text":%s}}}`, len(stub.contents), jsonString(stub.contents))
	case prChangelogAdd, prChangelogRemove:
		return stub.write(query, vars, out)
	default:
		stub.t.Fatalf("unexpected provider operation %q", query)
	}
	return json.Unmarshal([]byte(`{"data":`+payload+`}`), out)
}

func jsonString(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func (stub *stubChangelogProvider) write(query string, vars map[string]any, out any) error {
	stub.commits++
	require.Equal(stub.t, "fixture-fork-branch", vars["ref"])
	require.Equal(stub.t, ".changelog/pr-42.json", vars["path"])
	if stub.moveOnWrite {
		stub.head = fixtureChangelogNewHead
	}
	if vars["head"] != stub.head {
		return errors.New("expectedHeadOid no longer matches")
	}
	stub.contents = ""
	if query == prChangelogAdd {
		raw, err := base64.StdEncoding.DecodeString(vars["contents"].(string))
		require.NoError(stub.t, err)
		stub.contents = string(raw)
	}
	stub.head = fixtureChangelogNewHead
	if stub.lostResponse {
		return context.DeadlineExceeded
	}
	return json.Unmarshal(fmt.Appendf(nil, `{"data":{"createCommitOnBranch":{"commit":{"oid":"%s"}}}}`, stub.head), out)
}

func readStubChangelog(t *testing.T, stub *stubChangelogProvider) (prChangelogRef, prChangelogPR, *PRChangelogView) {
	t.Helper()
	ctx := context.Background()
	ref := prChangelogRef{owner: "base", repo: "widget", number: 42}
	pr, err := readPRChangelogMetadata(ctx, stub, ref)
	require.NoError(t, err)
	view, err := loadPRChangelog(ctx, stub, stub, pr, ref)
	require.NoError(t, err)
	view.Writable = pr.writable()
	return ref, pr, view
}

func TestPRChangelogWriteProtection(t *testing.T) {
	valid := json.RawMessage(`{"schemaVersion":2,"summary":"Reconnected.","category":"breaking","media":{"url":"https://raw.githubusercontent.com/base/widget/main/screenshot.gif","alt":"Settings page"}}`)
	tests := []struct {
		name, permission, defaultBranch, expectedHead string
		moveOnWrite, lostResponse                     bool
		raw                                           json.RawMessage
		wantError                                     error
		wantWrites                                    int
		wantContent                                   bool
	}{
		{"entry and media on a fork", "WRITE", "main", fixtureChangelogHead, false, false, valid, nil, 1, true},
		{"fork is read-only", "READ", "main", fixtureChangelogHead, false, false, valid, errPRChangelogReadOnly, 0, false},
		{"default branch is read-only", "WRITE", "feature", fixtureChangelogHead, false, false, valid, errPRChangelogReadOnly, 0, false},
		{"stale editor", "WRITE", "main", fixtureChangelogNewHead, false, false, valid, errPRChangelogConflict, 0, false},
		{"head moves during write", "WRITE", "main", fixtureChangelogHead, true, false, valid, errPRChangelogConflict, 1, false},
		{"response lost after commit", "WRITE", "main", fixtureChangelogHead, false, true, valid, errPRChangelogConflict, 1, true},
		{"unknown category", "WRITE", "main", fixtureChangelogHead, false, false, json.RawMessage(strings.Replace(string(valid), "breaking", "other", 1)), errInvalidPRChangelog, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubChangelogProvider{t: t, head: fixtureChangelogHead, permission: tc.permission, defaultBranch: tc.defaultBranch,
				reportedChanges: 2, moveOnWrite: tc.moveOnWrite, lostResponse: tc.lostResponse}
			ref, pr, view := readStubChangelog(t, stub)
			next, err := savePRChangelog(t.Context(), stub, stub, ref, pr, view, prChangelogSave{ExpectedHead: tc.expectedHead, Fragment: tc.raw})
			require.ErrorIs(t, err, tc.wantError)
			require.Equal(t, tc.wantWrites, stub.commits)
			require.Equal(t, tc.wantContent, stub.contents != "")
			if err == nil {
				require.Equal(t, "Reconnected.", next.Fragment.Summary)
				require.Equal(t, "breaking", next.Fragment.Category)
				require.Equal(t, "Settings page", next.Fragment.Media.Alt)
			}
			if tc.lostResponse {
				_, _, refreshed := readStubChangelog(t, stub)
				require.Equal(t, "Reconnected.", refreshed.Fragment.Summary)
				require.Equal(t, tc.wantWrites, stub.commits)
			}
		})
	}
}

func TestPRChangelogRemoveUsesTheSameHeadGuard(t *testing.T) {
	stub := &stubChangelogProvider{t: t, head: fixtureChangelogHead, permission: "WRITE",
		defaultBranch: "main", reportedChanges: 2, contents: `{"schemaVersion":2,"summary":"Saved note"}`}
	ref, pr, view := readStubChangelog(t, stub)
	next, err := savePRChangelog(t.Context(), stub, stub, ref, pr, view,
		prChangelogSave{ExpectedHead: fixtureChangelogHead, Fragment: json.RawMessage("null")})
	require.NoError(t, err)
	require.Nil(t, next.Fragment)
	require.Empty(t, stub.contents)
	require.Equal(t, 1, stub.commits)
}

func TestPRChangelogRequiresCompleteChangedFiles(t *testing.T) {
	stub := &stubChangelogProvider{t: t, reportedChanges: 3}
	_, err := changelogChangedFiles(t.Context(), stub, prChangelogPR{ChangedFiles: 3}, prChangelogRef{})
	require.ErrorIs(t, err, errPRChangelogIncomplete)
}

func TestPRChangelogPATFollowsChangedFilePagination(t *testing.T) {
	client, requests := newLinkPaginatedPATServer(t, "/repos/acme/widget/pulls/42/files", []string{
		`[{"filename":"new.ts","previous_filename":"old.ts","status":"renamed"}]`,
		`[{"filename":"removed.ts","status":"removed"}]`,
	})

	files, err := client.ListPRFiles(t.Context(), "acme", "widget", 42)
	require.NoError(t, err)
	require.Len(t, *requests, 2)
	require.Len(t, files, 2)
	require.Equal(t, "old.ts", files[0].OldPath)
	require.Equal(t, "removed.ts", files[1].Filename)
}
