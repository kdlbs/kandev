package client

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"

	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
	"testing"
)

func TestAgentctlProfileClientPathsAndRedirect(t *testing.T) {
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected = true }))
	defer target.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/debug/pprof/heap" {
			_, _ = io.WriteString(w, "heap")
			return
		}
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer upstream.Close()
	c := &Client{baseURL: upstream.URL, httpClient: upstream.Client()}
	resp, err := c.AgentctlProfile(t.Context(), "heap")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	resp, err = c.AgentctlProfile(t.Context(), "allocs")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if redirected || resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatal("profile request followed redirect")
	}
	if _, err := c.AgentctlProfile(t.Context(), "../cmdline"); err == nil {
		t.Fatal("unexpected profile accepted")
	}
}

func TestAgentctlProfileUsesConfiguredAuthorization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-profile-token" {
			t.Errorf("missing helper authorization")
		}
		if r.URL.Path != "/api/v1/debug/memory" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, "{}")
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(u.Hostname(), port, log, WithAuthToken("test-profile-token"))
	response, err := client.AgentctlProfile(t.Context(), "memory")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
}
