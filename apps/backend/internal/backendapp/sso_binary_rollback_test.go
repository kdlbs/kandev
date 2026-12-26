//go:build linux

package backendapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	ssoRollbackBaselineCommit = "2d07ee808dc921f337e3140f275a9f67c0155d0a"
	ssoRollbackReleaseCommit  = "a7cdfb9b4da941f5ae7008bbde3943a733da85f0"
)

// @covers AC-AUTH-ROLLBACK-001.3
func TestSSOBinaryRollbackBaseline(t *testing.T) {
	if os.Getenv("KANDEV_RUN_SSO_BINARY_BASELINE") != "1" {
		t.Skip("historical expectation is enabled only for the pinned baseline probe")
	}
	root := ssoRollbackRepoRoot(t)
	if got := ssoRollbackGitHead(t, root); got != ssoRollbackBaselineCommit {
		t.Fatalf("baseline probe requires %s, got %s", ssoRollbackBaselineCommit, got)
	}
	releaseBinary := ssoRollbackRequiredAbsPath(t, "KANDEV_RELEASE_BIN")
	candidateBinary := ssoRollbackRequiredAbsPath(t, "KANDEV_CANDIDATE_BIN")
	ssoRollbackRequireBinary(t, releaseBinary)
	ssoRollbackRequireBinary(t, candidateBinary)
	ssoRollbackVerifyRelease(t, releaseBinary)
	if err := ssoRollbackVerifyDigest(releaseBinary, os.Getenv("KANDEV_RELEASE_SHA256")); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KANDEV_TEST_POSTGRES_DSN") == "" {
		t.Fatal("KANDEV_TEST_POSTGRES_DSN is required; both engines are mandatory")
	}
	evidenceDir := os.Getenv("KANDEV_SSO_ROLLBACK_EVIDENCE_DIR")
	if evidenceDir == "" {
		evidenceDir = t.TempDir()
	}
	if err := os.MkdirAll(evidenceDir, 0o700); err != nil {
		t.Fatalf("create evidence directory: %v", err)
	}
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			target := ssoRollbackNewTarget(t, engine, os.Getenv("KANDEV_TEST_POSTGRES_DSN"))
			ssoRollbackBaselineEngine(t, root, target, releaseBinary, candidateBinary, evidenceDir)
		})
	}
}

type ssoRollbackTarget struct {
	identity   string
	session    string
	engine     string
	root       string
	homeDir    string
	dbPath     string
	pgConfig   *pgx.ConnConfig
	dbName     string
	serverHost string
	serverPort int
}

func ssoRollbackNewTarget(t *testing.T, engine, postgresDSN string) *ssoRollbackTarget {
	t.Helper()
	root := t.TempDir()
	target := &ssoRollbackTarget{
		engine: engine, root: root, dbPath: filepath.Join(root, "kandev.db"), serverHost: "127.0.0.1", serverPort: ssoRollbackFreePort(t),
	}
	if engine != "postgres" {
		return target
	}
	config, err := pgx.ParseConfig(postgresDSN)
	if err != nil {
		t.Fatalf("parse PostgreSQL test DSN: %v", err)
	}
	target.dbName = "sso_binary_rollback_" + ssoRollbackNonce(t)
	adminConfig := config.Copy()
	adminConfig.Database = "postgres"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatalf("connect PostgreSQL test service: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{target.dbName}.Sanitize()); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create disposable PostgreSQL database: %v", err)
	}
	if err := admin.Close(ctx); err != nil {
		t.Fatalf("close PostgreSQL setup connection: %v", err)
	}
	target.pgConfig = config.Copy()
	target.pgConfig.Database = target.dbName
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		cleanup, connectErr := pgx.ConnectConfig(cleanupCtx, adminConfig)
		if connectErr != nil {
			t.Errorf("connect PostgreSQL cleanup service: %v", connectErr)
			return
		}
		if _, dropErr := cleanup.Exec(cleanupCtx, "DROP DATABASE "+pgx.Identifier{target.dbName}.Sanitize()+" WITH (FORCE)"); dropErr != nil {
			t.Errorf("drop disposable PostgreSQL database: %v", dropErr)
		}
		if closeErr := cleanup.Close(cleanupCtx); closeErr != nil {
			t.Errorf("close PostgreSQL cleanup connection: %v", closeErr)
		}
	})
	return target
}

func ssoRollbackBaselineEngine(t *testing.T, root string, target *ssoRollbackTarget, releaseBinary, candidateBinary, evidenceDir string) {
	t.Helper()
	engineDir := filepath.Join(evidenceDir, target.engine)
	if err := os.MkdirAll(engineDir, 0o700); err != nil {
		t.Fatalf("create %s evidence directory: %v", target.engine, err)
	}
	target.homeDir = filepath.Join(engineDir, "home")
	if err := os.MkdirAll(target.homeDir, 0o700); err != nil {
		t.Fatalf("create %s isolated home: %v", target.engine, err)
	}
	account := newSSORollbackAccount(t)
	release := ssoRollbackProcessFor(t, root, target, releaseBinary, filepath.Join(engineDir, "01-release.log"), false)
	release.addSecrets(account.password)
	if err := release.start(); err != nil {
		t.Fatalf("release first start: %v", err)
	}
	client := ssoRollbackCookieClient(t)
	setup := ssoRollbackJSONRequest(t, client, http.MethodPost, release.baseURL+"/api/v1/auth/setup", map[string]string{
		"email": account.email, "password": account.password, "display_name": "Rollback operator",
	})
	if setup.StatusCode != http.StatusOK {
		t.Fatalf("release setup returned %d: %s", setup.StatusCode, strings.TrimSpace(string(setup.Body)))
	}
	account.cookieClient = client
	account.expectedUserID = ssoRollbackRequireIdentity(t, client, release.baseURL, account.email)
	pat, _ := ssoRollbackMintPAT(t, client, release.baseURL)
	account.pat = pat
	account.patClient = &http.Client{Timeout: 5 * time.Second, Transport: rollbackBearer(pat)}
	account.cookieValues = ssoRollbackCookieValues(t, client, release.baseURL)
	release.addSecrets(account.pat)
	release.addSecrets(account.cookieValues...)
	if got := ssoRollbackRequireIdentityWithPAT(t, account.patClient, release.baseURL, pat); got != account.expectedUserID {
		t.Fatalf("release PAT identity = %q, want %q", got, account.expectedUserID)
	}
	if err := release.stop(); err != nil {
		t.Fatalf("stop release after seed: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 1, 1)

	candidate := ssoRollbackProcessFor(t, root, target, candidateBinary, filepath.Join(engineDir, "02-candidate.log"), true)
	candidate.addSecrets(account.password, account.pat)
	candidate.addSecrets(account.cookieValues...)
	if err := candidate.start(); err != nil {
		t.Fatalf("candidate start: %v", err)
	}
	if got := ssoRollbackRequireIdentity(t, account.cookieClient, candidate.baseURL, account.email); got != account.expectedUserID {
		t.Fatalf("candidate cookie identity = %q, want %q", got, account.expectedUserID)
	}
	if got := ssoRollbackRequireIdentityWithPAT(t, account.patClient, candidate.baseURL, account.pat); got != account.expectedUserID {
		t.Fatalf("candidate PAT identity = %q, want %q", got, account.expectedUserID)
	}
	if err := candidate.stop(); err != nil {
		t.Fatalf("stop candidate before rollback: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 3, 2)

	returnedRelease := ssoRollbackProcessFor(t, root, target, releaseBinary, filepath.Join(engineDir, "03-release-return.log"), false)
	returnedRelease.addSecrets(account.password, account.pat)
	returnedRelease.addSecrets(account.cookieValues...)
	err := returnedRelease.start()
	if err == nil {
		_ = returnedRelease.stop()
		t.Fatal("v0.110.0 unexpectedly started after candidate preparation; baseline bug was not reproduced")
	}
	if !strings.Contains(returnedRelease.logText(), "unsupported SSO schema version 3") {
		t.Fatalf("release third start failed for an unrelated reason: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 3, 2)
	t.Logf("reproduced expected release -> candidate -> release rejection on %s using the same database; error class: unsupported SSO schema version 3", target.engine)
}

// @covers AC-AUTH-ROLLBACK-001.3
func TestSSOBinaryRollback(t *testing.T) {
	if os.Getenv("KANDEV_RELEASE_BIN") == "" && os.Getenv("KANDEV_CANDIDATE_BIN") == "" {
		t.Skip("requires the pinned release and candidate distribution")
	}
	root := ssoRollbackRepoRoot(t)
	releaseBinary := ssoRollbackRequiredAbsPath(t, "KANDEV_RELEASE_BIN")
	candidateBinary := ssoRollbackRequiredAbsPath(t, "KANDEV_CANDIDATE_BIN")
	ssoRollbackRequireBinary(t, releaseBinary)
	ssoRollbackRequireBinary(t, candidateBinary)
	ssoRollbackVerifyRelease(t, releaseBinary)
	if err := ssoRollbackVerifyDigest(releaseBinary, os.Getenv("KANDEV_RELEASE_SHA256")); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KANDEV_TEST_POSTGRES_DSN") == "" {
		t.Fatal("KANDEV_TEST_POSTGRES_DSN is required; both engines are mandatory")
	}
	evidenceDir := os.Getenv("KANDEV_SSO_ROLLBACK_EVIDENCE_DIR")
	if evidenceDir == "" {
		evidenceDir = t.TempDir()
	}
	if err := os.MkdirAll(evidenceDir, 0o700); err != nil {
		t.Fatalf("create evidence directory: %v", err)
	}
	candidateDigest, err := ssoRollbackFileSHA256(candidateBinary)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("release SHA-256 %s; candidate SHA-256 %s", os.Getenv("KANDEV_RELEASE_SHA256"), candidateDigest)
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			target := ssoRollbackNewTarget(t, engine, os.Getenv("KANDEV_TEST_POSTGRES_DSN"))
			ssoRollbackRoundtripEngine(t, root, target, releaseBinary, candidateBinary, evidenceDir)
		})
	}
}

type ssoRollbackWorkspace struct {
	ID      string `json:"id"`
	OwnerID string `json:"owner_id"`
}

type ssoRollbackTask struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Title       string `json:"title"`
}

func ssoRollbackRoundtripEngine(t *testing.T, root string, target *ssoRollbackTarget, releaseBinary, candidateBinary, evidenceDir string) {
	t.Helper()
	engineDir := filepath.Join(evidenceDir, "roundtrip", target.engine)
	if err := os.MkdirAll(engineDir, 0o700); err != nil {
		t.Fatalf("create %s evidence directory: %v", target.engine, err)
	}
	target.homeDir = filepath.Join(engineDir, "home")
	if err := os.MkdirAll(target.homeDir, 0o700); err != nil {
		t.Fatalf("create %s isolated home: %v", target.engine, err)
	}
	account := newSSORollbackAccount(t)
	release := ssoRollbackProcessFor(t, root, target, releaseBinary, filepath.Join(engineDir, "01-release.log"), false)
	release.addSecrets(account.password)
	if err := release.start(); err != nil {
		t.Fatalf("release first start: %v", err)
	}
	client := ssoRollbackCookieClient(t)
	setup := ssoRollbackJSONRequest(t, client, http.MethodPost, release.baseURL+"/api/v1/auth/setup", map[string]string{
		"email": account.email, "password": account.password, "display_name": "Rollback operator",
	})
	if setup.StatusCode != http.StatusOK {
		t.Fatalf("release setup returned %d: %s", setup.StatusCode, strings.TrimSpace(string(setup.Body)))
	}
	account.cookieClient = client
	account.expectedUserID = ssoRollbackRequireIdentity(t, client, release.baseURL, account.email)
	pat, patID := ssoRollbackMintPAT(t, client, release.baseURL)
	account.pat, account.patID = pat, patID
	account.patClient = &http.Client{Timeout: 5 * time.Second, Transport: rollbackBearer(pat)}
	account.cookieValues = ssoRollbackCookieValues(t, client, release.baseURL)
	release.addSecrets(account.pat)
	release.addSecrets(account.cookieValues...)
	if got := ssoRollbackRequireIdentityWithPAT(t, account.patClient, release.baseURL, pat); got != account.expectedUserID {
		t.Fatalf("release PAT identity = %q, want %q", got, account.expectedUserID)
	}
	ssoRollbackVerifyContinuity(t, account, release.baseURL, nil, nil)
	workspace := ssoRollbackCreateWorkspace(t, account.cookieClient, release.baseURL, "Release workspace")
	if workspace.OwnerID != account.expectedUserID {
		t.Fatal("release workspace owner differs from the authenticated user")
	}
	t.Logf("user=%s workspace=%s token_id=%s", account.expectedUserID, workspace.ID, account.patID)
	ssoRollbackVerifyContinuity(t, account, release.baseURL, &workspace, nil)
	workflowID := ssoRollbackWorkflowID(t, account.cookieClient, release.baseURL, workspace.ID)
	tasks := []ssoRollbackTask{ssoRollbackCreateTask(t, account.cookieClient, release.baseURL, workspace.ID, workflowID, "Release task")}
	ssoRollbackVerifyContinuity(t, account, release.baseURL, &workspace, tasks)
	if err := release.stop(); err != nil {
		t.Fatalf("stop release after seed: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 1, 1)

	candidate := ssoRollbackProcessFor(t, root, target, candidateBinary, filepath.Join(engineDir, "02-candidate.log"), true)
	candidate.addSecrets(account.password, account.pat)
	candidate.addSecrets(account.cookieValues...)
	if err := candidate.start(); err != nil {
		t.Fatalf("candidate first start: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 1, 1)
	ssoRollbackVerifyContinuity(t, account, candidate.baseURL, &workspace, tasks)
	tasks = append(tasks, ssoRollbackCreateTask(t, account.cookieClient, candidate.baseURL, workspace.ID, workflowID, "Candidate task"))
	ssoRollbackVerifyContinuity(t, account, candidate.baseURL, &workspace, tasks)
	if err := candidate.stop(); err != nil {
		t.Fatalf("stop candidate before release return: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 1, 1)

	returnedRelease := ssoRollbackProcessFor(t, root, target, releaseBinary, filepath.Join(engineDir, "03-release-return.log"), false)
	returnedRelease.addSecrets(account.password, account.pat)
	returnedRelease.addSecrets(account.cookieValues...)
	if err := returnedRelease.start(); err != nil {
		t.Fatalf("release return start: %v; log: %s", err, returnedRelease.logText())
	}
	ssoRollbackExpectVersions(t, target, 1, 1)
	ssoRollbackVerifyContinuity(t, account, returnedRelease.baseURL, &workspace, tasks)
	tasks = append(tasks, ssoRollbackCreateTask(t, account.cookieClient, returnedRelease.baseURL, workspace.ID, workflowID, "Returned release task"))
	ssoRollbackVerifyContinuity(t, account, returnedRelease.baseURL, &workspace, tasks)
	if err := returnedRelease.stop(); err != nil {
		t.Fatalf("stop release after return write: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 1, 1)

	finalCandidate := ssoRollbackProcessFor(t, root, target, candidateBinary, filepath.Join(engineDir, "04-candidate-return.log"), true)
	finalCandidate.addSecrets(account.password, account.pat)
	finalCandidate.addSecrets(account.cookieValues...)
	if err := finalCandidate.start(); err != nil {
		t.Fatalf("candidate final start: %v; log: %s", err, finalCandidate.logText())
	}
	ssoRollbackExpectVersions(t, target, 1, 1)
	ssoRollbackVerifyContinuity(t, account, finalCandidate.baseURL, &workspace, tasks)
	last := tasks[len(tasks)-1]
	updatedTitle := "Returned release task edited by candidate"
	updated := ssoRollbackJSONRequest(t, account.cookieClient, http.MethodPatch, finalCandidate.baseURL+"/api/v1/tasks/"+last.ID, map[string]string{"title": updatedTitle})
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("final candidate task update returned %d", updated.StatusCode)
	}
	tasks[len(tasks)-1].Title = updatedTitle
	ssoRollbackVerifyContinuity(t, account, finalCandidate.baseURL, &workspace, tasks)
	if err := finalCandidate.stop(); err != nil {
		t.Fatalf("stop final candidate: %v", err)
	}
	ssoRollbackExpectVersions(t, target, 1, 1)
	t.Logf("verified release -> candidate -> release -> candidate continuity on the same %s database", target.engine)
}

func ssoRollbackCreateWorkspace(t *testing.T, client *http.Client, baseURL, name string) ssoRollbackWorkspace {
	t.Helper()
	response := ssoRollbackJSONRequest(t, client, http.MethodPost, baseURL+"/api/v1/workspaces", map[string]string{"name": name})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("create workspace returned %d", response.StatusCode)
	}
	var workspace ssoRollbackWorkspace
	if err := json.Unmarshal(response.Body, &workspace); err != nil || workspace.ID == "" {
		t.Fatalf("decode created workspace: %v", err)
	}
	return workspace
}

func ssoRollbackWorkflowID(t *testing.T, client *http.Client, baseURL, workspaceID string) string {
	t.Helper()
	response := ssoRollbackJSONRequest(t, client, http.MethodGet, baseURL+"/api/v1/workspaces/"+workspaceID+"/workflows", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("list workspace workflows returned %d", response.StatusCode)
	}
	var body struct {
		Workflows []struct {
			ID string `json:"id"`
		} `json:"workflows"`
	}
	if err := json.Unmarshal(response.Body, &body); err != nil || len(body.Workflows) == 0 || body.Workflows[0].ID == "" {
		t.Fatalf("decode workspace workflow: %v", err)
	}
	return body.Workflows[0].ID
}

func ssoRollbackCreateTask(t *testing.T, client *http.Client, baseURL, workspaceID, workflowID, title string) ssoRollbackTask {
	t.Helper()
	response := ssoRollbackJSONRequest(t, client, http.MethodPost, baseURL+"/api/v1/tasks", map[string]string{
		"workspace_id": workspaceID, "workflow_id": workflowID, "title": title,
	})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("create task %q returned %d: %s", title, response.StatusCode, string(response.Body))
	}
	var task ssoRollbackTask
	if err := json.Unmarshal(response.Body, &task); err != nil || task.ID == "" || task.WorkspaceID != workspaceID {
		t.Fatalf("decode created task %q: %v", title, err)
	}
	return task
}

type rollbackBearer string

func (token rollbackBearer) RoundTrip(req *http.Request) (*http.Response, error) {
	request := req.Clone(req.Context())
	request.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(request)
}

func ssoRollbackVerifyContinuity(t *testing.T, account ssoRollbackAccount, baseURL string, workspace *ssoRollbackWorkspace, tasks []ssoRollbackTask) {
	t.Helper()
	if !slices.Equal(account.cookieValues, ssoRollbackCookieValues(t, account.cookieClient, baseURL)) {
		t.Fatal("original session cookie changed")
	}
	if got := ssoRollbackRequireIdentity(t, account.cookieClient, baseURL, account.email); got != account.expectedUserID {
		t.Fatalf("original cookie identity = %q, want %q", got, account.expectedUserID)
	}
	if got := ssoRollbackRequireIdentityWithPAT(t, account.patClient, baseURL, account.pat); got != account.expectedUserID {
		t.Fatalf("original PAT identity = %q, want %q", got, account.expectedUserID)
	}
	tokens := ssoRollbackJSONRequest(t, account.cookieClient, http.MethodGet, baseURL+"/api/v1/auth/tokens", nil)
	if tokens.StatusCode != http.StatusOK {
		t.Fatalf("original cookie token list returned %d", tokens.StatusCode)
	}
	var tokenList struct {
		Tokens []struct {
			ID string `json:"id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(tokens.Body, &tokenList); err != nil {
		t.Fatalf("decode original token list: %v", err)
	}
	foundToken := false
	for _, token := range tokenList.Tokens {
		foundToken = foundToken || token.ID == account.patID
	}
	if !foundToken {
		t.Fatal("original browser session does not list the original personal token")
	}
	for _, credential := range []string{"cookie", "PAT"} {
		request, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/workspaces", nil)
		if err != nil {
			t.Fatal(err)
		}
		if credential == "PAT" {
			request.Header.Set("Authorization", "Bearer kandev_pat_invalid")
		} else {
			for _, cookie := range account.cookieClient.Jar.Cookies(request.URL) {
				request.AddCookie(&http.Cookie{Name: cookie.Name, Value: "invalid"})
			}
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("invalid %s workspace read returned %d", credential, response.StatusCode)
		}
	}
	if workspace != nil {
		for _, client := range []*http.Client{account.cookieClient, account.patClient} {
			response := ssoRollbackJSONRequest(t, client, http.MethodGet, baseURL+"/api/v1/workspaces/"+workspace.ID, nil)
			if response.StatusCode != http.StatusOK {
				t.Fatalf("workspace read returned %d", response.StatusCode)
			}
			var got ssoRollbackWorkspace
			if err := json.Unmarshal(response.Body, &got); err != nil || got.ID != workspace.ID || got.OwnerID != workspace.OwnerID {
				t.Fatalf("workspace changed across binary switch: %+v err=%v", got, err)
			}
		}
	}
	for _, expected := range tasks {
		for _, client := range []*http.Client{account.cookieClient, account.patClient} {
			response := ssoRollbackJSONRequest(t, client, http.MethodGet, baseURL+"/api/v1/tasks/"+expected.ID, nil)
			if response.StatusCode != http.StatusOK {
				t.Fatalf("task %s read returned %d", expected.ID, response.StatusCode)
			}
			var got ssoRollbackTask
			if err := json.Unmarshal(response.Body, &got); err != nil || got.ID != expected.ID || got.WorkspaceID != expected.WorkspaceID || got.Title != expected.Title {
				t.Fatalf("task changed across binary switch: got=%+v want=%+v err=%v", got, expected, err)
			}
		}
	}
}

type ssoRollbackAccount struct {
	email          string
	password       string
	pat            string
	patID          string
	expectedUserID string
	cookieClient   *http.Client
	patClient      *http.Client
	cookieValues   []string
}

func ssoRollbackAccountForTest(email, password string) ssoRollbackAccount {
	return ssoRollbackAccount{email: email, password: password}
}

func newSSORollbackAccount(t *testing.T) ssoRollbackAccount {
	t.Helper()
	suffix := ssoRollbackNonce(t)
	return ssoRollbackAccountForTest("rollback-"+suffix+"@example.test", "RollbackPass-"+suffix)
}

func ssoRollbackCookieClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	return &http.Client{Jar: jar, Timeout: 5 * time.Second}
}

func ssoRollbackCookieValues(t *testing.T, client *http.Client, baseURL string) []string {
	t.Helper()
	parsedURL, err := http.NewRequest(http.MethodGet, baseURL, nil)
	if err != nil {
		t.Fatalf("parse cookie origin: %v", err)
	}
	values := []string{}
	for _, cookie := range client.Jar.Cookies(parsedURL.URL) {
		values = append(values, cookie.Value)
	}
	if len(values) == 0 {
		t.Fatal("setup did not preserve the original session cookie")
	}
	return values
}

func ssoRollbackMintPAT(t *testing.T, client *http.Client, baseURL string) (string, string) {
	t.Helper()
	response := ssoRollbackJSONRequest(t, client, http.MethodPost, baseURL+"/api/v1/auth/tokens", map[string]string{"name": "rollback continuity"})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create PAT returned %d", response.StatusCode)
	}
	var body struct {
		Token  string `json:"token"`
		Record struct {
			ID string `json:"id"`
		} `json:"record"`
	}
	if err := json.Unmarshal(response.Body, &body); err != nil || body.Token == "" || body.Record.ID == "" {
		t.Fatalf("decode PAT response: %v", err)
	}
	return body.Token, body.Record.ID
}

type ssoRollbackHTTPResponse struct {
	StatusCode int
	Body       []byte
}

func ssoRollbackJSONRequest(t *testing.T, client *http.Client, method, url string, body any) ssoRollbackHTTPResponse {
	t.Helper()
	var requestBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode request: %v", err)
		}
		requestBody = strings.NewReader(string(data))
	}
	request, err := http.NewRequest(method, url, requestBody)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, request.URL.Path, err)
	}
	defer func() { _ = response.Body.Close() }()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatalf("read %s response: %v", request.URL.Path, err)
	}
	return ssoRollbackHTTPResponse{StatusCode: response.StatusCode, Body: responseBody}
}

func ssoRollbackRequireIdentity(t *testing.T, client *http.Client, baseURL, expectedEmail string) string {
	t.Helper()
	response := ssoRollbackJSONRequest(t, client, http.MethodGet, baseURL+"/api/v1/auth/me", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("cookie auth/me returned %d", response.StatusCode)
	}
	return ssoRollbackUserID(t, response.Body, expectedEmail)
}

func ssoRollbackRequireIdentityWithPAT(t *testing.T, client *http.Client, baseURL, token string) string {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/auth/me", nil)
	if err != nil {
		t.Fatalf("create PAT auth/me request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("PAT auth/me request: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatalf("read PAT auth/me response: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("PAT auth/me returned %d", response.StatusCode)
	}
	return ssoRollbackUserID(t, body, "")
}

func ssoRollbackUserID(t *testing.T, data []byte, expectedEmail string) string {
	t.Helper()
	var body struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
		Authenticated bool `json:"authenticated"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode auth/me response: %v", err)
	}
	if !body.Authenticated || body.User.ID == "" || (expectedEmail != "" && body.User.Email != expectedEmail) {
		t.Fatalf("auth/me did not return the expected authenticated user")
	}
	return body.User.ID
}
