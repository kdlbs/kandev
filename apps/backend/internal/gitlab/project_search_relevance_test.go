package gitlab

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestPATClientSearchProjectsMatchesNamespacesByRelevance checks the GitLab
// request for a typed repository path: the namespace is searched, results are
// ordered by similarity, the limit is clamped to 100, and provider order is kept.
func TestPATClientSearchProjectsMatchesNamespacesByRelevance(t *testing.T) {
	tests := []struct {
		name    string
		limit   int
		wantPer string
	}{
		{name: "default limit", limit: 0, wantPer: "20"},
		{name: "maximum limit", limit: 100, wantPer: "100"},
		{name: "limit above maximum", limit: 500, wantPer: "100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var query map[string][]string
			host, stop := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/projects" {
					t.Errorf("path = %q, want /projects", r.URL.Path)
				}
				query = r.URL.Query()
				_ = json.NewEncoder(w).Encode([]rawProject{
					{ID: 2, PathWithNamespace: "group/project", Name: "project"},
					{ID: 1, PathWithNamespace: "other/project-api", Name: "project-api"},
				})
			}))
			t.Cleanup(stop)

			projects, err := NewPATClient(host, "tok").SearchProjects(t.Context(), "  group/project  ", tt.limit)
			if err != nil {
				t.Fatalf("SearchProjects: %v", err)
			}
			want := map[string]string{
				"membership": "true", "simple": "true", "per_page": tt.wantPer,
				"search": "group/project", "search_namespaces": "true", "order_by": "similarity",
			}
			for key, value := range want {
				if got := query[key]; len(got) != 1 || got[0] != value {
					t.Errorf("%s = %v, want %q", key, got, value)
				}
			}
			if len(projects) != 2 || projects[0].PathWithNamespace != "group/project" {
				t.Fatalf("projects = %+v, want provider order kept", projects)
			}
		})
	}
}

func TestPATClientSearchProjectsBlankQuerySendsNoSearchParameters(t *testing.T) {
	var query map[string][]string
	host, stop := newTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		_, _ = w.Write([]byte("[]"))
	}))
	t.Cleanup(stop)

	if _, err := NewPATClient(host, "tok").SearchProjects(t.Context(), "   ", 100); err != nil {
		t.Fatalf("SearchProjects: %v", err)
	}
	for _, key := range []string{"search", "search_namespaces", "order_by"} {
		if _, ok := query[key]; ok {
			t.Errorf("blank query sent %s", key)
		}
	}
}

// seedRecentProjects returns count projects, the first being the most recently
// active, named project-000 under group/.
func seedRecentProjects(count int) []Project {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	projects := make([]Project, 0, count)
	for i := range count {
		active := base.Add(-time.Duration(i) * time.Minute)
		name := fmt.Sprintf("project-%03d", i)
		projects = append(projects, Project{
			ID: int64(i + 1), PathWithNamespace: "group/" + name, Namespace: "group",
			Path: name, Name: name, LastActivityAt: &active, DefaultBranch: "main",
		})
	}
	return projects
}

func TestMockClientSeededProjectsRecentListAndSearch(t *testing.T) {
	mock := NewMockClient("https://gitlab.example.com")
	mock.SeedProjects(seedRecentProjects(101))

	recent, err := mock.ListUserProjects(t.Context())
	if err != nil {
		t.Fatalf("ListUserProjects: %v", err)
	}
	if len(recent) != 100 {
		t.Fatalf("recent list has %d projects, want the 100 most recent", len(recent))
	}
	for _, p := range recent {
		if p.PathWithNamespace == "group/project-100" {
			t.Fatal("recent list includes the 101st most recent project")
		}
	}

	found, err := mock.SearchProjects(t.Context(), "group/project-100", 100)
	if err != nil {
		t.Fatalf("SearchProjects: %v", err)
	}
	if len(found) != 1 || found[0].PathWithNamespace != "group/project-100" {
		t.Fatalf("search = %+v, want the 101st project", found)
	}

	mock.Reset()
	reset, _ := mock.ListUserProjects(t.Context())
	if len(reset) != 1 || reset[0].PathWithNamespace != "kandev/sample" {
		t.Fatalf("after reset = %+v, want kandev/sample", reset)
	}
}

func TestMockControllerSeedsProjectsForSearch(t *testing.T) {
	router, workspaceA, workspaceB := newMockControllerFixture(t)
	res := mockControlRequest(t, router, http.MethodPost,
		"/api/v1/gitlab/mock/projects?workspace_id=workspace-a",
		mockProjectsRequest{Projects: seedRecentProjects(101)})
	if res.Code != http.StatusOK {
		t.Fatalf("seed status=%d body=%s", res.Code, res.Body.String())
	}
	found, err := workspaceA.SearchProjects(t.Context(), "project-100", 100)
	if err != nil || len(found) != 1 {
		t.Fatalf("workspace A search = %+v, %v; want the seeded project", found, err)
	}
	other, err := workspaceB.SearchProjects(t.Context(), "project-100", 100)
	if err != nil || len(other) != 0 {
		t.Fatalf("workspace B search = %+v, %v; want no workspace A seed", other, err)
	}
}
