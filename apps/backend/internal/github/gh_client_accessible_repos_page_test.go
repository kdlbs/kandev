package github

import (
	"context"
	"testing"
)

func TestGHClient_ListAccessibleReposPageArgv(t *testing.T) {
	calls := newFakeGH(t, ghResponse{Prefix: "api /user/repos", Stdout: `[]`})

	repos, err := NewGHClient().ListAccessibleReposPage(context.Background(), 4)
	if err != nil {
		t.Fatalf("ListAccessibleReposPage: %v", err)
	}
	assertGHArgv(t, calls(t), 0, []string{
		"api", "/user/repos?affiliation=owner,collaborator,organization_member&sort=full_name&per_page=100&page=4",
	})
	if len(repos) != 0 {
		t.Fatalf("repos = %#v, want the empty page", repos)
	}
}
