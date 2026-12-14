package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/review"
)

func TestReviewChangeSourceExecutionFailures(t *testing.T) {
	tests := []struct {
		name   string
		source *ReviewChangeSource
		want   string
	}{
		{name: "lookup missing", source: NewReviewChangeSource(nil, nil), want: "no execution lookup configured"},
		{name: "lookup error", source: NewReviewChangeSource(&mockExecutionLookup{ensureErr: errors.New("database unavailable")}, nil), want: "execution for session s: database unavailable"},
		{name: "execution missing client", source: NewReviewChangeSource(&mockExecutionLookup{executions: map[string]*lifecycle.AgentExecution{"s": {}}}, nil), want: "session s workspace is not ready"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.source.UncommittedFiles(context.Background(), "s")
			if err == nil || err.Error() != tt.want {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestReviewChangeSourceDoesNotFallbackWhenSessionExecIsDenied(t *testing.T) {
	denied := errors.New("session execution denied")
	lookup := &mockExecutionLookup{ensureErr: denied, execAccessErr: denied}
	reader := &localReviewReaderStub{files: map[string]any{"secret.go": "local"}}
	source := NewReviewChangeSource(lookup, reader)

	files, err := source.UncommittedFiles(context.Background(), "s")

	if !errors.Is(err, denied) {
		t.Fatalf("UncommittedFiles error = %v, want session.exec denial", err)
	}
	if files != nil {
		t.Fatalf("files = %#v, want no local files", files)
	}
	if reader.calls != 0 {
		t.Fatalf("local reader calls = %d, want 0 after authorization denial", reader.calls)
	}
	if lookup.execAccessCalls != 1 {
		t.Fatalf("session.exec checks = %d, want 1", lookup.execAccessCalls)
	}
}

func TestReviewChangeSourceFallsBackForAuthorizedUnavailableRuntime(t *testing.T) {
	lookup := &mockExecutionLookup{ensureErr: errors.New("runtime unavailable")}
	reader := &localReviewReaderStub{files: map[string]any{"main.go": "local"}}
	source := NewReviewChangeSource(lookup, reader)

	files, err := source.UncommittedFiles(context.Background(), "s")

	if err != nil {
		t.Fatalf("UncommittedFiles: %v", err)
	}
	if files["main.go"] != "local" || reader.calls != 1 {
		t.Fatalf("files = %#v, local reader calls = %d", files, reader.calls)
	}
	if lookup.execAccessCalls != 1 {
		t.Fatalf("session.exec checks = %d, want 1", lookup.execAccessCalls)
	}
}

type localReviewReaderStub struct {
	calls int
	files map[string]any
	err   error
}

func (*localReviewReaderStub) GetSessionBaseCommit(context.Context, string) string { return "" }
func (*localReviewReaderStub) GetSessionBaseBranch(context.Context, string) string { return "" }
func (r *localReviewReaderStub) LocalReviewFiles(context.Context, string, bool) (map[string]any, error) {
	r.calls++
	return r.files, r.err
}

func TestReviewChangeSourceUncommittedFiles(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		want       map[string]any
		wantErr    string
	}{
		{name: "files", statusCode: http.StatusOK, body: `{"success":true,"status_state":"ready","files_complete":true,"detail_state":"ready","files":{"main.go":{"status":"modified"}}}`, want: map[string]any{"main.go": map[string]any{"status": "modified"}}},
		{name: "unavailable details", statusCode: http.StatusOK, body: `{"success":false,"status_state":"unavailable","files_complete":false,"detail_state":"unavailable","error_code":"status_unavailable"}`, wantErr: "git status for session s:"},
		{name: "dependency error", statusCode: http.StatusBadGateway, body: `broken`, wantErr: "git status for session s:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := reviewSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/git/status" {
					t.Errorf("path = %s", r.URL.Path)
				}
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			})
			got, err := source.UncommittedFiles(context.Background(), "s")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("UncommittedFiles: %v", err)
			}
			if !deepEqualJSON(got, tt.want) {
				t.Fatalf("files = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// @covers AC-AGENTS-NATIVE-CODE-REVIEW-001.7, AC-PLATFORM-GIT-CAPTURE-RECOVERY-001.5
func TestReviewChangeSourceCollectsScopedFilesWithRepositoryIdentity(t *testing.T) {
	const repoScope = "owner/repo"
	const rootUnavailable = `{"success":false,"status_state":"unavailable","detail_state":"unavailable","error_code":"repository_unavailable"}`
	const scopedStatus = `{"success":true,"status_state":"ready","files_complete":true,"detail_state":"ready","repository_name":"owner/repo","files":{"src/main.go":{"path":"src/main.go","diff":"review diff","status":"modified"}}}`
	source := reviewSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.URL.Path {
		case "/api/v1/git/status":
			if r.URL.Query().Get("repo") == "" {
				body = rootUnavailable
			} else {
				if got := r.URL.Query().Get("repo"); got != repoScope {
					t.Errorf("repo scope = %q, want %q", got, repoScope)
				}
				body = scopedStatus
			}
		case "/api/v1/git/turn-changes/scopes":
			body = `{"scopes":["owner/repo"]}`
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	})

	files, err := review.CollectChanges(context.Background(), source, "s", "")
	if err != nil {
		t.Fatalf("CollectChanges: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("changed files = %+v, want one file", files)
	}
	if files[0].RepositoryName != repoScope || files[0].Key() != repoScope+"\x00src/main.go" {
		t.Fatalf("changed file identity = (%q, %q), want repository-scoped key", files[0].RepositoryName, files[0].Key())
	}
}

func TestReviewChangeSourceCommittedFilesUsesSessionBase(t *testing.T) {
	var query url.Values
	source := reviewSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		_, _ = w.Write([]byte(`{"files":{"a.go":{"additions":3}}}`))
	})
	source.sessionReader = &mockSessionReader{baseCommits: map[string]string{"s": "abc123"}, baseBranches: map[string]string{"s": "main"}}

	files, err := source.CommittedFiles(context.Background(), "s")
	if err != nil {
		t.Fatalf("CommittedFiles: %v", err)
	}
	if query.Get("base") != "abc123" || query.Get("target_branch") != "main" {
		t.Fatalf("query = %v", query)
	}
	if !deepEqualJSON(files, map[string]any{"a.go": map[string]any{"additions": float64(3)}}) {
		t.Fatalf("files = %#v", files)
	}
}

func TestReviewChangeSourceCommittedFilesFallsBackToStatusBase(t *testing.T) {
	requests := 0
	source := reviewSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.URL.Path {
		case "/api/v1/git/status":
			_, _ = w.Write([]byte(`{"success":true,"status_state":"ready","files_complete":true,"detail_state":"ready","base_commit":"fallback"}`))
		case "/api/v1/git/cumulative-diff":
			if r.URL.Query().Get("base") != "fallback" {
				t.Errorf("base = %q", r.URL.Query().Get("base"))
			}
			_, _ = w.Write([]byte(`null`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	files, err := source.CommittedFiles(context.Background(), "s")
	if err != nil || files != nil || requests != 2 {
		t.Fatalf("CommittedFiles = (%#v, %v), requests=%d", files, err, requests)
	}
}

func TestReviewChangeSourceCommittedFilesReturnsEmptyWithoutBase(t *testing.T) {
	for _, body := range []string{`null`, `{}`, `broken`} {
		t.Run(body, func(t *testing.T) {
			source := reviewSourceServer(t, func(w http.ResponseWriter, _ *http.Request) {
				if body == "broken" {
					w.WriteHeader(http.StatusInternalServerError)
				}
				_, _ = w.Write([]byte(body))
			})
			files, err := source.CommittedFiles(context.Background(), "s")
			if err != nil || files != nil {
				t.Fatalf("CommittedFiles = (%#v, %v)", files, err)
			}
		})
	}
}

func TestReviewChangeSourceCommittedFilesWrapsDiffFailure(t *testing.T) {
	source := reviewSourceServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("broken"))
	})
	source.sessionReader = &mockSessionReader{baseCommits: map[string]string{"s": "base"}}
	_, err := source.CommittedFiles(context.Background(), "s")
	if err == nil || !strings.Contains(err.Error(), "cumulative diff for session s:") {
		t.Fatalf("error = %v", err)
	}
}

func TestReviewChangeSourceCommittedFilesFallsBackOnUnavailableComparisonResult(t *testing.T) {
	server := reviewSourceServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/git/status":
			_, _ = w.Write([]byte(`{"success":true,"base_commit":"base"}`))
		case "/api/v1/git/cumulative-diff":
			_, _ = w.Write([]byte(`{"success":false,"files":{},"error":"comparison target unavailable","error_code":"comparison_target_ref_unavailable"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	reader := &localReviewReaderStub{files: map[string]any{"committed.go": "local"}}
	server.sessionReader = reader

	files, err := server.CommittedFiles(context.Background(), "s")

	if err != nil {
		t.Fatalf("CommittedFiles: %v", err)
	}
	if files["committed.go"] != "local" || reader.calls != 1 {
		t.Fatalf("files = %#v, local reader calls = %d", files, reader.calls)
	}
}

func reviewSourceServer(t *testing.T, handler http.HandlerFunc) *ReviewChangeSource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	client := agentctl.NewClient(u.Hostname(), port, newTestLogger())
	execution := &lifecycle.AgentExecution{SessionID: "s"}
	execution.SetAgentCtlClientForTesting(client)
	lookup := &mockExecutionLookup{executions: map[string]*lifecycle.AgentExecution{"s": execution}}
	return NewReviewChangeSource(lookup, nil)
}

func deepEqualJSON(got, want any) bool {
	return reflect.DeepEqual(got, want)
}
