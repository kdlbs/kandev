package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	llmproxytypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func TestLLMProxyAdmission(t *testing.T) {
	owner := llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 2}
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "missing capability", status: http.StatusOK, body: `{"capabilities":["agent-survival.v1"]}`, wantErr: true},
		{name: "malformed identity", status: http.StatusOK, body: `{`, wantErr: true},
		{name: "success", status: http.StatusOK, body: `{"capabilities":["llm_proxy.v1"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/identity" {
					t.Errorf("path = %s", r.URL.Path)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client := clientForServer(t, server.URL)
			err := client.RequireCapability(context.Background(), llmproxytypes.Capability)
			if tc.wantErr != (err != nil) {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/llm-proxy/binding" {
			t.Errorf("path = %s", r.URL.Path)
			return
		}
		if got := r.Header.Get(llmproxytypes.HeaderSessionID); got != owner.SessionID {
			t.Errorf("session header = %q", got)
			return
		}
		if got := r.Header.Get(llmproxytypes.HeaderExecutionID); got != owner.ExecutionID {
			t.Errorf("execution header = %q", got)
			return
		}
		if got := r.Header.Get(llmproxytypes.HeaderHarnessGeneration); got != strconv.FormatUint(owner.HarnessGeneration, 10) {
			t.Errorf("harness header = %q", got)
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(llmproxytypes.BindingStatus{Installed: true, Owner: owner, Generation: 1})
	}))
	defer server.Close()
	status, err := clientForServer(t, server.URL).ProbeLLMProxyBinding(context.Background(), owner)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if !status.Installed || status.Generation != 1 {
		t.Fatalf("status = %+v", status)
	}

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	if _, err := clientForServer(t, redirect.URL).ProbeLLMProxyBinding(context.Background(), owner); err == nil {
		t.Fatal("redirect was followed or accepted")
	}

	authRequired := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer authRequired.Close()
	if _, err := clientForServer(t, authRequired.URL).ProbeLLMProxyBinding(context.Background(), owner); !errors.Is(err, ErrLLMProxyControlAuthRequired) {
		t.Fatalf("plain 401 error = %v, want control auth", err)
	}

	bindingAuth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"auth_required"}`))
	}))
	defer bindingAuth.Close()
	if _, err := clientForServer(t, bindingAuth.URL).ProbeLLMProxyBinding(context.Background(), owner); !errors.Is(err, ErrLLMProxyBindingAuthRequired) {
		t.Fatalf("structured binding auth error = %v", err)
	}
}

func clientForServer(t *testing.T, rawURL string) *Client {
	t.Helper()
	return newClient(rawURL, logger.Default())
}
