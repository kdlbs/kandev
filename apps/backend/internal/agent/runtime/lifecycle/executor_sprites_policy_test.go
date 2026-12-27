package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSpritesCreateInstanceStopsWhenPolicyIsRejected(t *testing.T) {
	const (
		token       = "fixture-policy-token"
		privateBody = "Bearer fixture-policy-token denied by provider"
	)
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests = append(requests, req.Method+" "+req.URL.Path)
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/v1/sprites":
			var body struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Errorf("decode create request: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"name":%q}`, body.Name)
		case req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/v1/sprites/"):
			name := strings.TrimPrefix(req.URL.Path, "/v1/sprites/")
			_, _ = fmt.Fprintf(w, `{"name":%q,"status":"running","backend":"sprites_2"}`, name)
		case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/policy/network"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(privateBody))
		case req.Method == http.MethodDelete && strings.HasPrefix(req.URL.Path, "/v1/sprites/"):
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected provider request %s %s", req.Method, req.URL.Path)
			http.NotFound(w, req)
		}
	}))
	defer server.Close()

	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var progress []PrepareStep
	instance, err := exec.CreateInstance(ctx, &ExecutorCreateRequest{
		InstanceID: "policy-check-task",
		TaskID:     "task-policy-check",
		SessionID:  "session-policy-check",
		Env:        map[string]string{"SPRITES_API_TOKEN": token},
		Metadata: map[string]interface{}{
			"sprites_network_policy_rules": `[{"domain":"example.test","action":"allow"}]`,
		},
		OnProgress: func(step PrepareStep, _, _ int) { progress = append(progress, step) },
	})
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), privateBody) {
		t.Fatalf("CreateInstance error = %v, want sanitized policy rejection", err)
	}
	if instance != nil {
		t.Fatalf("CreateInstance returned an instance after policy rejection: %#v", instance)
	}
	if len(requests) != 4 || requests[0] != "POST /v1/sprites" || requests[1] != "GET /v1/sprites/kandev-policy-check" || requests[2] != "POST /v1/sprites/kandev-policy-check/policy/network" || requests[3] != "DELETE /v1/sprites/kandev-policy-check" {
		t.Fatalf("provider requests after policy rejection = %q, want create, identity, policy, cleanup only", requests)
	}
	for _, request := range requests {
		if strings.Contains(request, "/control") || strings.Contains(request, "/proxy") || strings.Contains(request, "/fs/") {
			t.Fatalf("policy rejection reached file or agent transport: %q", request)
		}
	}
	if len(progress) == 0 || progress[len(progress)-1].Status != PrepareStepFailed {
		t.Fatalf("policy progress = %#v, want a terminal failed step", progress)
	}
}

func TestSpritesV2NetworkPolicyUsesVersionedSDK(t *testing.T) {
	const token = "fixture-policy-token"
	var gotRules []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/v1/sprites/kandev-policy/policy/network" {
			t.Errorf("unexpected policy request %s %s", req.Method, req.URL.Path)
		}
		if req.Header.Get("Sprites-Api-Version") != spritesAPIVersion {
			t.Errorf("Sprite API version = %q, want %q", req.Header.Get("Sprites-Api-Version"), spritesAPIVersion)
		}
		if req.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("policy authorization = %q, want configured credential", req.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(req.Body).Decode(&struct {
			Rules *[]map[string]any `json:"rules"`
		}{Rules: &gotRules}); err != nil {
			t.Errorf("decode policy: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"rules":[]}`))
	}))
	defer server.Close()

	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	err := exec.applyNetworkPolicy(context.Background(), nil, token, spriteBackendV2, "kandev-policy", &ExecutorCreateRequest{
		Metadata: map[string]interface{}{
			"sprites_network_policy_rules": `[{"domain":"example.test","action":"allow"},{"address":"10.0.0.0/8","action":"deny","protocol":"tcp","port":443}]`,
		},
	})
	if err != nil {
		t.Fatalf("apply Sprite 2 network policy: %v", err)
	}
	if len(gotRules) != 2 || gotRules[0]["domain"] != "example.test" || gotRules[1]["address"] != "10.0.0.0/8" {
		t.Fatalf("Sprite 2 policy rules = %#v, want both domain and address rules", gotRules)
	}
}
