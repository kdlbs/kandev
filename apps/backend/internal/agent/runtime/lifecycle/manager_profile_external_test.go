//go:build profile_integration

package lifecycle

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	debughandlers "github.com/kandev/kandev/internal/debug"
	"go.uber.org/zap"
)

func profileTestPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func TestAgentctlProfileWithExternalHelper(t *testing.T) {
	binary := os.Getenv("KANDEV_TEST_AGENTCTL_BINARY")
	if binary == "" {
		t.Fatal("KANDEV_TEST_AGENTCTL_BINARY is required")
	}
	controlPort, instancePort := profileTestPort(t), profileTestPort(t)
	if controlPort == instancePort {
		t.Fatal("control and instance ports collided")
	}
	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-port", strconv.Itoa(controlPort), "-workdir", home)
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if strings.HasPrefix(key, "AGENTCTL_") || strings.HasPrefix(key, "KANDEV_") {
			continue
		}
		cmd.Env = append(cmd.Env, value)
	}
	cmd.Env = append(cmd.Env, "KANDEV_HOME_DIR="+home, "KANDEV_DEBUG_PPROF_ENABLED=true", "AGENTCTL_AUTH_TOKEN=profile-fixture-token", "AGENTCTL_INSTANCE_PORT_BASE="+strconv.Itoa(instancePort), "AGENTCTL_INSTANCE_PORT_MAX="+strconv.Itoa(instancePort))
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	base := fmt.Sprintf("http://127.0.0.1:%d", controlPort)
	httpClient := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err := httpClient.Get(base + "/health")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("isolated helper did not become ready")
		}
		time.Sleep(25 * time.Millisecond)
	}
	payload, _ := json.Marshal(map[string]any{"workspace_path": home, "id": "profile-fixture"})
	request, err := http.NewRequest(http.MethodPost, base+"/api/v1/instances", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer profile-fixture-token")
	response, err := httpClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("isolated instance create: %s", response.Status)
	}
	var created struct {
		Port int `json:"port"`
	}
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil || created.Port == 0 {
		t.Fatalf("instance response: %v", err)
	}
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t)
	execution := &AgentExecution{ID: "profile-execution", SessionID: "profile-session", agentctl: agentctlclient.NewClient("127.0.0.1", created.Port, log, agentctlclient.WithAuthToken("profile-fixture-token"))}
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "test", Role: authn.RoleAdmin})
		c.Next()
	})
	debughandlers.RegisterAgentctlProfileRoutes(router.Group("/debug", authn.RequireAdmin()), manager, nil)
	for _, profile := range []string{"heap", "allocs", "memory"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/debug/agentctl/sessions/profile-session/"+profile, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", profile, rec.Code)
		}
		if output := os.Getenv("KANDEV_TEST_PROFILE_OUTPUT"); output != "" {
			if err := os.WriteFile(filepath.Join(output, profile+".profile"), rec.Body.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if profile == "memory" {
			var value map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil || value["heap_alloc_mb"] == nil {
				t.Fatalf("memory: %v", err)
			}
			continue
		}
		reader, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil || len(data) == 0 {
			t.Fatalf("profile: %v", err)
		}
	}
}
