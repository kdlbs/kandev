package utility

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func TestApplyCopilotProbeTokenUsesPrivateChildEnvironment(t *testing.T) {
	cmd := exec.Command("copilot")
	cmd.Env = []string{"PATH=/usr/bin", "COPILOT_GITHUB_TOKEN=stale", "KANDEV_COPILOT_APP_GRANT=cpg"}
	applyCopilotProbeToken(cmd, "ghu_probe_sentinel")
	environment := map[string]string{}
	for _, entry := range cmd.Env {
		for index := 0; index < len(entry); index++ {
			if entry[index] == '=' {
				environment[entry[:index]] = entry[index+1:]
				break
			}
		}
	}
	if environment["COPILOT_GITHUB_TOKEN"] != "ghu_probe_sentinel" {
		t.Fatalf("COPILOT_GITHUB_TOKEN = %q", environment["COPILOT_GITHUB_TOKEN"])
	}
	if _, ok := environment["KANDEV_COPILOT_APP_GRANT"]; ok {
		t.Fatal("selector remained in child environment")
	}
}

func TestApplyCopilotProbeTokenPreservesLegacyToken(t *testing.T) {
	cmd := exec.Command("copilot")
	cmd.Env = []string{"PATH=/usr/bin", "COPILOT_GITHUB_TOKEN=legacy-host-token"}
	applyCopilotProbeToken(cmd, "")
	if envMapForTest(cmd.Env)["COPILOT_GITHUB_TOKEN"] != "legacy-host-token" {
		t.Fatal("legacy host token was removed when no managed token was supplied")
	}
}

func envMapForTest(env []string) map[string]string {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		for index := 0; index < len(entry); index++ {
			if entry[index] == '=' {
				values[entry[:index]] = entry[index+1:]
				break
			}
		}
	}
	return values
}

func TestProbeCopilotTokenRequiresExactInstance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler("", nil, zap.NewNop())
	handler.authenticatedControl = func(*gin.Context) bool { return true }
	handler.SetInstanceID(probeDiagnosticTestInstanceID)
	handler.acpExecutor = failingProbeExecutor{err: errors.New("probe reached executor")}
	router := gin.New()
	handler.RegisterRoutes(router.Group("/api/v1"))
	body, err := json.Marshal(ProbeRequest{AgentID: "managed-acp", CopilotAppToken: "ghu_probe_sentinel"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		header string
		status int
	}{
		{name: "missing", header: "", status: http.StatusForbidden},
		{name: "mismatch", header: "44444444-4444-4444-8444-444444444444", status: http.StatusForbidden},
		{name: "matching", header: probeDiagnosticTestInstanceID, status: http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v1/inference/probe", bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			if tc.header != "" {
				request.Header.Set(instanceIDHeader, tc.header)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("probe status = %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
		})
	}
}

func TestProbeLegacyCopilotTokenRemainsInEnvironment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler("", nil, zap.NewNop())
	handler.acpExecutor = failingProbeExecutor{err: errors.New("probe reached executor")}
	router := gin.New()
	handler.RegisterRoutes(router.Group("/api/v1"))
	body, err := json.Marshal(ProbeRequest{
		AgentID: "managed-acp",
		InferenceConfig: &InferenceConfigDTO{
			Env: map[string]string{"COPILOT_GITHUB_TOKEN": "ghu_legacy_sentinel"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/inference/probe", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code == http.StatusForbidden {
		t.Fatalf("legacy probe token was rejected without instance identity: %s", response.Body.String())
	}
}

func TestProbeCopilotTokenRejectsNonUUIDInstanceIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler("", nil, zap.NewNop())
	handler.authenticatedControl = func(*gin.Context) bool { return true }
	handler.SetInstanceID("not-a-uuid")
	router := gin.New()
	handler.RegisterRoutes(router.Group("/api/v1"))
	body, err := json.Marshal(ProbeRequest{AgentID: "managed-acp", CopilotAppToken: "ghu_probe_sentinel"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/inference/probe", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(instanceIDHeader, "not-a-uuid")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-UUID instance probe = %d %s", response.Code, response.Body.String())
	}
}
