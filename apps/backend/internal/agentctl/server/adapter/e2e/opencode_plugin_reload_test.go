//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	commonopencodeplugin "github.com/kandev/kandev/internal/common/opencodeplugin"
)

// TestOpenCodePluginPackagedReload proves that a plugin file change reloads the
// packaged plugin in the same OpenCode server process and that a job started
// after the reload reaches the delivery journal.
func TestOpenCodePluginPackagedReload(t *testing.T) {
	requireOpenCodeRealE2EOptIn(t)
	minimum := commonopencodeplugin.MinimumRuntimeVersion
	managedDefault, err := agents.DefaultManagedNPMRuntimeVersion(managedruntime.OpenCodeV2Package)
	if err != nil {
		t.Fatalf("resolve managed OpenCode v2 default: %v", err)
	}
	versions := []string{minimum}
	if managedDefault != minimum {
		versions = append(versions, managedDefault)
	}
	for _, version := range versions {
		t.Run("v"+version, func(t *testing.T) {
			runOpenCodePluginPackagedReload(t, version)
		})
	}
}

func runOpenCodePluginPackagedReload(t *testing.T, version string) {
	binary := installPluginConformanceCLI(t, version)
	provider := newOpenCodeReloadProvider(t)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	home := filepath.Join(root, "home")
	configPath := filepath.Join(home, ".config", "opencode", "opencode.json")
	writeOpenCodeV2BuiltinE2EConfig(t, configPath, provider.server.URL)
	env := isolatedOpenCodeE2EEnv(home, configPath, filepath.Join(root, "opencode.db"))
	logPath := filepath.Join(root, "manager.log")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	manager := startOpenCodePluginManagerLogging(
		t, ctx, binary, version, workspace, home, root, env, logPath,
	)
	adpt := manager.GetAdapter()
	if err := adpt.Initialize(ctx); err != nil {
		t.Fatalf("OpenCode v2 initialize failed: %v", err)
	}
	if _, err := adpt.NewSession(ctx, nil); err != nil {
		t.Fatalf("OpenCode v2 session/new failed: %v", err)
	}
	selectOpenCodeE2EModel(t, ctx, adpt, "openai/gpt-4o-mini")
	waitForPluginActivationCount(t, logPath, 1)
	pidBefore := manager.AgentPID()
	if pidBefore <= 0 {
		t.Fatalf("OpenCode server PID = %d, want a running process", pidBefore)
	}
	if err := adpt.Prompt(ctx, "Finish the first prompt.", nil, 1); err != nil {
		t.Fatalf("OpenCode v2 first prompt failed: %v", err)
	}

	manifest, err := opencodeplugin.ArtifactManifestValue()
	if err != nil {
		t.Fatalf("read plugin artifact manifest: %v", err)
	}
	pluginPath := filepath.Join(home, "opencode-plugin", "artifacts", manifest.SHA256, opencodeplugin.ArtifactEntrypoint)
	info, err := os.Stat(pluginPath)
	if err != nil {
		t.Fatalf("stat staged plugin: %v", err)
	}
	changed := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(pluginPath, changed, changed); err != nil {
		t.Fatalf("update plugin modification time: %v", err)
	}
	waitForPluginActivationCount(t, logPath, 2)
	pidAfter := manager.AgentPID()
	if pidAfter != pidBefore {
		t.Fatalf("OpenCode server PID changed across reload: before=%d after=%d", pidBefore, pidAfter)
	}
	t.Logf("packaged reload version=%s server_pid=%d activations=2", version, pidAfter)

	if err := adpt.Prompt(ctx, "Start the background command.", nil, 2); err != nil {
		t.Fatalf("OpenCode v2 reload prompt failed: %v", err)
	}
	deliveryJournal, err := manager.DeliveryJournal()
	if err != nil {
		t.Fatalf("delivery journal unavailable: %v", err)
	}
	outcome, found := waitForPluginReloadOutcome(t, deliveryJournal, manager.DeliveryStreamID())
	if !found {
		t.Fatalf("no failed background outcome after reload; stderr: %v", manager.GetRecentStderr())
	}
	if outcome.Type != streams.EventTypeBackgroundWorkUpdated || outcome.BackgroundWork == nil {
		t.Fatalf("journal event = %#v, want background work", outcome)
	}
	work := outcome.BackgroundWork
	if work.State != streams.RunStateFailed || work.ExitCode == nil || *work.ExitCode != 3 {
		t.Fatalf("workload = %#v, want failed exit 3", work)
	}
	t.Logf("packaged reload journal outcome version=%s work_id=%s state=%s exit=%d",
		version, work.WorkID, work.State, *work.ExitCode)
}

type openCodeReloadProvider struct {
	server *httptest.Server
}

func newOpenCodeReloadProvider(t *testing.T) *openCodeReloadProvider {
	t.Helper()
	provider := &openCodeReloadProvider{}
	provider.server = httptest.NewServer(http.HandlerFunc(provider.handle))
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *openCodeReloadProvider) handle(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/models") {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"object":"list","data":[{"id":"gpt-4o-mini","object":"model","created":1,"owned_by":"kandev-e2e"}]}`))
		return
	}
	if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/chat/completions") {
		http.NotFound(writer, request)
		return
	}
	body, err := ioReadAll(request)
	if err != nil {
		http.Error(writer, "request body unavailable", http.StatusBadRequest)
		return
	}
	var payload struct {
		Stream bool   `json:"stream"`
		Model  string `json:"model"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(writer, "invalid chat request", http.StatusBadRequest)
		return
	}
	if bytes.Contains(body, []byte(`"role":"tool"`)) {
		writeOpenCodePlainAnswer(writer, payload.Stream, payload.Model, "Background command started.")
		return
	}
	if bytes.Contains(body, []byte("Start the background command.")) {
		writeOpenCodeToolCall(writer, payload.Stream, payload.Model)
		return
	}
	writeOpenCodePlainAnswer(writer, payload.Stream, payload.Model, "First prompt complete.")
}

func waitForPluginActivationCount(t *testing.T, logPath string, count int) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(logPath)
		if err == nil && strings.Count(string(raw), "opencode plugin activated") >= count {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	raw, _ := os.ReadFile(logPath)
	t.Fatalf("timed out waiting for %d plugin activations; manager log:\n%s", count, raw)
}

func waitForPluginReloadOutcome(
	t *testing.T, deliveryJournal *journal.Journal, streamID string,
) (adapter.AgentEvent, bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	var firstSeen time.Time
	for time.Now().Before(deadline) {
		events, _, err := deliveryJournal.Replay(context.Background(), streamID, 0, 1000)
		if errors.Is(err, journal.ErrStreamNotFound) {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if err != nil {
			t.Fatalf("replay journal: %v", err)
		}
		workIDs := make(map[string]bool)
		var outcomes []adapter.AgentEvent
		for _, event := range events {
			var payload adapter.AgentEvent
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				continue
			}
			if payload.Type != streams.EventTypeBackgroundWorkUpdated || payload.BackgroundWork == nil {
				continue
			}
			outcome := payload.BackgroundWork
			if outcome.State != streams.RunStateFailed {
				continue
			}
			if outcome.ExitCode == nil || *outcome.ExitCode != 3 {
				details, _ := json.Marshal(payload)
				t.Fatalf("failed background outcome = %s, want exit 3", details)
			}
			workIDs[outcome.WorkID] = true
			outcomes = append(outcomes, payload)
		}
		if len(workIDs) > 1 {
			details, _ := json.Marshal(outcomes)
			t.Fatalf("journal contains %d failed workloads, want 1: %s", len(workIDs), details)
		}
		if len(outcomes) > 0 {
			if firstSeen.IsZero() {
				firstSeen = time.Now()
			}
			// The default runtime can add a consumed update for the same shell,
			// so keep checking the journal for a second workload.
			if time.Since(firstSeen) >= 300*time.Millisecond {
				return outcomes[0], true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return adapter.AgentEvent{}, false
}
