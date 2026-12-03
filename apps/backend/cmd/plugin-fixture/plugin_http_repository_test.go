package main

import (
	"encoding/json"
	"testing"
)

func TestFixtureRepositoryDispatch(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		wantMatched  bool
		wantHost     string
		wantCloneURL string
	}{
		{
			name: "HTTP fixture repository", url: "http://forge-fixture.internal:3000/team/http-repo",
			wantMatched: true, wantHost: "http://forge-fixture.internal:3000",
			wantCloneURL: "http://forge-fixture.internal:3000/team/http-repo.git",
		},
		{
			name: "existing HTTPS fixture repository", url: "https://bitbucket.example.test/projects/TEAM/repos/fixture",
			wantMatched: true, wantHost: "bitbucket.example.test",
			wantCloneURL: "https://bitbucket.example.test/scm/TEAM/fixture.git",
		},
		{name: "unrelated authority", url: "https://unrelated.example.test/team/repo"},
		{name: "HTTP fixture host without its port", url: "http://forge-fixture.internal/team/http-repo"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"url": test.url})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			response, err := (&fixturePlugin{}).inspectRepository(body)
			if err != nil {
				t.Fatalf("inspectRepository() error = %v", err)
			}
			var payload struct {
				Matched    bool `json:"matched"`
				Repository struct {
					ProviderHost string `json:"provider_host"`
					CloneURL     string `json:"clone_url"`
				} `json:"repository"`
			}
			if err := json.Unmarshal(response.Body, &payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			matched := payload.Matched || payload.Repository.ProviderHost != ""
			if matched != test.wantMatched {
				t.Fatalf("matched = %v, want %v (body: %s)", matched, test.wantMatched, response.Body)
			}
			if !test.wantMatched {
				return
			}
			if payload.Repository.ProviderHost != test.wantHost ||
				payload.Repository.CloneURL != test.wantCloneURL {
				t.Fatalf("repository = %+v, want host %q clone %q", payload.Repository, test.wantHost, test.wantCloneURL)
			}
		})
	}
}

func TestFixtureRepositoryURL(t *testing.T) {
	for url, want := range map[string]bool{
		"http://forge-fixture.internal:3000/team/http-repo": true,
		"https://bitbucket.example.test/team/repo":          true,
		"http://forge-fixture.internal/team/http-repo":      false,
		"https://unrelated.example.test/team/repo":          false,
	} {
		if got := fixtureRepositoryURL(url); got != want {
			t.Fatalf("fixtureRepositoryURL(%q) = %v, want %v", url, got, want)
		}
	}
}
