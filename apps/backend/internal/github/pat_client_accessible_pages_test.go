package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPATClientListAccessibleReposPageRequestsInventoryPage checks that a
// personal token reads one inventory page sorted by full name, and that an
// installation token reads the installation endpoint with the same page size.
func TestPATClientListAccessibleReposPageRequestsInventoryPage(t *testing.T) {
	var gotPath, gotSort, gotPage, gotPerPage string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotSort = r.URL.Query().Get("sort")
		gotPage = r.URL.Query().Get("page")
		gotPerPage = r.URL.Query().Get("per_page")
		_, _ = w.Write([]byte(`[{"full_name":"acme/widget","owner":{"login":"acme"},"name":"widget"}]`))
	}))
	t.Cleanup(srv.Close)

	c := newPATClientPointingAt(t, srv.URL)
	repos, err := c.ListAccessibleReposPage(context.Background(), 3)
	if err != nil {
		t.Fatalf("ListAccessibleReposPage: %v", err)
	}
	if gotPath != "/user/repos" || gotSort != "full_name" || gotPage != "3" || gotPerPage != "100" {
		t.Fatalf("request path=%q sort=%q page=%q per_page=%q", gotPath, gotSort, gotPage, gotPerPage)
	}
	if len(repos) != 1 || repos[0].FullName != "acme/widget" {
		t.Fatalf("repos = %+v", repos)
	}
}

func TestPATClientListAccessibleReposPageInstallationEndpoint(t *testing.T) {
	var gotPath, gotPage string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotPage = r.URL.Query().Get("page")
		_, _ = w.Write([]byte(`{"repositories":[{"full_name":"acme/widget","owner":{"login":"acme"},"name":"widget"}]}`))
	}))
	t.Cleanup(srv.Close)

	c := NewTokenClient("installation-token", TokenPrincipal{Kind: TokenCredentialInstallation})
	c.httpClient = &http.Client{Transport: &rewriteTransport{base: srv.URL}}
	repos, err := c.ListAccessibleReposPage(context.Background(), 2)
	if err != nil {
		t.Fatalf("ListAccessibleReposPage: %v", err)
	}
	if gotPath != "/installation/repositories" || gotPage != "2" || len(repos) != 1 {
		t.Fatalf("path=%q page=%q repos=%+v", gotPath, gotPage, repos)
	}
}
