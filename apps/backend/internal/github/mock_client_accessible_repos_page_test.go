package github

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestMockClient_ListAccessibleReposPage(t *testing.T) {
	m := NewMockClient()
	repos := make([]GitHubRepo, 0, 101)
	for i := 100; i >= 0; i-- {
		name := fmt.Sprintf("repo-%03d", i)
		repos = append(repos, GitHubRepo{Owner: "acme", Name: name, FullName: "acme/" + name})
	}
	m.AddRepos("acme", repos)

	page1, err := m.ListAccessibleReposPage(context.Background(), 1)
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if len(page1) != 100 || page1[0].FullName != "acme/repo-000" || page1[99].FullName != "acme/repo-099" {
		t.Fatalf("page 1 len=%d first=%q last=%q, want 100 sorted items", len(page1), page1[0].FullName, page1[len(page1)-1].FullName)
	}

	page2, err := m.ListAccessibleReposPage(context.Background(), 2)
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(page2) != 1 || page2[0].FullName != "acme/repo-100" {
		t.Fatalf("page 2 = %v, want only acme/repo-100", fullNames(page2))
	}

	page3, err := m.ListAccessibleReposPage(context.Background(), 3)
	if err != nil {
		t.Fatalf("page 3: %v", err)
	}
	if len(page3) != 0 {
		t.Fatalf("page 3 = %v, want empty final page", fullNames(page3))
	}

	m.SetReposUnavailable(true)
	if _, err := m.ListAccessibleReposPage(context.Background(), 1); !errors.Is(err, ErrNoClient) {
		t.Fatalf("unavailable err = %v, want ErrNoClient", err)
	}
}

func TestNoopClient_ListAccessibleReposPage(t *testing.T) {
	c := &NoopClient{}
	repos, err := c.ListAccessibleReposPage(context.Background(), 1)
	if !errors.Is(err, ErrNoClient) {
		t.Fatalf("err = %v, want ErrNoClient", err)
	}
	if repos != nil {
		t.Fatalf("repos = %v, want nil", repos)
	}
}
