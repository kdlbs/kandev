//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process"
	commonopencode "github.com/kandev/kandev/internal/common/opencode"
)

func assertOpenCodeQualificationLayers(t *testing.T, manager *process.Manager, spec proxyQualificationCase, routeID string) {
	t.Helper()
	content := qualificationChildEnvValue(t, manager, "OPENCODE_CONFIG_CONTENT")
	if content == "" {
		t.Fatal("OpenCode child environment is missing OPENCODE_CONFIG_CONTENT")
	}
	var document map[string]any
	if err := json.Unmarshal([]byte(content), &document); err != nil {
		t.Fatalf("decode OpenCode child config: %v", err)
	}
	if spec.OpenCodeRuntime.Family == commonopencode.FamilyV2 {
		if _, ok := document["providers"]; !ok {
			t.Fatal("OpenCode V2 child config is missing the providers overlay")
		}
		providerID := strings.TrimPrefix(routeID, "/opencode/")
		provider, _ := document["providers"].(map[string]any)[providerID].(map[string]any)
		settings, _ := provider["settings"].(map[string]any)
		if baseURL, _ := settings["baseURL"].(string); !strings.Contains(baseURL, routeProviderPath(routeID)) {
			t.Fatalf("OpenCode V2 provider base URL %q does not target %s", baseURL, routeProviderPath(routeID))
		}
	}
	if _, ok := document["provider"]; !ok {
		t.Fatal("OpenCode child config is missing the provider overlay")
	}
	if !spec.OpenCodePluginOn {
		return
	}
	plugins, _ := json.Marshal(document["plugins"])
	if !bytes.Contains(plugins, []byte("opencode-plugin")) {
		t.Fatalf("OpenCode V2 child config is missing the integration plugin: %s", plugins)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if manager.OpenCodePluginReady() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("OpenCode integration plugin did not complete its readiness handshake")
}

func routeProviderPath(routeID string) string {
	switch routeID {
	case "/opencode/openai":
		return "/opencode/openai"
	case "/opencode/anthropic":
		return "/opencode/anthropic"
	default:
		return routeID
	}
}

func qualificationChildEnvValue(t *testing.T, manager *process.Manager, key string) string {
	t.Helper()
	data := qualificationChildEnvironment(t, manager)
	for _, entry := range strings.Split(string(data), "\x00") {
		if strings.HasPrefix(entry, key+"=") {
			return strings.TrimPrefix(entry, key+"=")
		}
	}
	return ""
}

func qualificationChildEnvironment(t *testing.T, manager *process.Manager) []byte {
	t.Helper()
	pid := manager.AgentPID()
	if pid <= 0 {
		t.Fatal("qualification agent PID is unavailable")
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		t.Fatalf("read qualification child environment: %v", err)
	}
	return data
}

func qualificationRequiresModel(method, path string) bool {
	if method != "POST" {
		return false
	}
	return strings.HasSuffix(path, "/responses") ||
		strings.HasSuffix(path, "/chat/completions") ||
		strings.HasSuffix(path, "/messages")
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func qualificationDebugLogsPresent(t *testing.T, root string) bool {
	t.Helper()
	count := 0
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatalf("read qualification debug log root: %v", err)
	}
	if count == 0 {
		t.Fatal("qualification debug logging produced no auditable files")
	}
	return true
}
