package controller

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/hostutility"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

var (
	errNativeCheckCredentialProbe = errors.New("native check resolved a credential")
	errNativeCheckUtilityProbe    = errors.New("native check ran an authenticated utility probe")
)

// nativeCheckCredentialProbe records every credential resolution attempt and
// fails it. The native check path must never call it.
type nativeCheckCredentialProbe struct {
	profileSecretStore
	mu    sync.Mutex
	calls int
}

func (p *nativeCheckCredentialProbe) record() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
}

func (p *nativeCheckCredentialProbe) Get(context.Context, string) (*secrets.Secret, error) {
	p.record()
	return nil, errNativeCheckCredentialProbe
}

func (p *nativeCheckCredentialProbe) Reveal(context.Context, string) (string, error) {
	p.record()
	return "", errNativeCheckCredentialProbe
}

func (p *nativeCheckCredentialProbe) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// nativeCheckUtilityProbe records every host utility invocation and fails it.
type nativeCheckUtilityProbe struct {
	mu    sync.Mutex
	calls int
}

func (p *nativeCheckUtilityProbe) record() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
}

func (p *nativeCheckUtilityProbe) Get(string) (hostutility.AgentCapabilities, bool) {
	p.record()
	return hostutility.AgentCapabilities{}, false
}

func (p *nativeCheckUtilityProbe) Refresh(context.Context, string) (hostutility.AgentCapabilities, error) {
	p.record()
	return hostutility.AgentCapabilities{}, errNativeCheckUtilityProbe
}

func (p *nativeCheckUtilityProbe) ResolveModelConfig(
	context.Context,
	string,
	hostutility.ModelConfigResolutionRequest,
) (hostutility.ModelConfigResolution, error) {
	p.record()
	return hostutility.ModelConfigResolution{}, errNativeCheckUtilityProbe
}

func (p *nativeCheckUtilityProbe) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func TestNativeCheckStatusAndPreviewDoNotResolveCredentials(t *testing.T) {
	h := newNativeCheckHarness(t, "18.13.3", agents.NewOmpACP())
	h.runner.setOutput(ompCanaryAvailable, 0)
	credential := &nativeCheckCredentialProbe{}
	h.ctrl.SetSecretStore(credential)
	utility := &nativeCheckUtilityProbe{}
	h.ctrl.hostUtility = utility
	registryLookups := 0
	h.ctrl.SetRuntimeUpdateStatusResolver(func(context.Context, string) (string, error) {
		registryLookups++
		return "", errors.New("native check queried the registry")
	})

	status := h.status(t, ompAgentID)
	preview, err := h.ctrl.PreviewAgentUpdate(context.Background(), ompAgentID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if status.CheckSource != dto.AgentUpdateCheckSourceNative || status.CheckState != dto.AgentUpdateCheckStateUpdateAvailable ||
		status.LatestVersion != "18.22.0-canary.3" || status.UpdateChannel != "canary" || status.CheckReason != "" {
		t.Errorf("native status = %+v", status)
	}
	if preview.CheckSource != dto.AgentUpdateCheckSourceNative || preview.CheckState != dto.AgentUpdateCheckStateUpdateAvailable ||
		preview.LatestVersion != "18.22.0-canary.3" || preview.UpdateChannel != "canary" || preview.CheckReason != "" {
		t.Errorf("native preview = %+v", preview)
	}
	if h.runner.callCount() != 1 {
		t.Errorf("native runs = %d, want one shared check", h.runner.callCount())
	}
	if got := credential.callCount(); got != 0 {
		t.Errorf("credential resolutions = %d, want 0", got)
	}
	if got := utility.callCount(); got != 0 {
		t.Errorf("utility probes = %d, want 0", got)
	}
	if registryLookups != 0 {
		t.Errorf("registry lookups = %d, want 0", registryLookups)
	}
}

func TestNativeCheckStatusDoesNotProjectCredentialFileContents(t *testing.T) {
	h := newNativeCheckHarness(t, "18.13.3", agents.NewOmpACP())
	h.runner.setOutput(ompUpToDate, 0)
	const sentinel = "native-update-credential-sentinel"
	writeNativeCheckFile(t, filepath.Join(h.home, ".env"), "OPENAI_API_KEY="+sentinel)
	writeNativeCheckFile(t, filepath.Join(h.home, ".npmrc"), "//registry.example/:_authToken="+sentinel)
	writeNativeCheckFile(t, filepath.Join(h.cwd, ".env"), "COPILOT_GITHUB_TOKEN="+sentinel)

	status := h.status(t, ompAgentID)
	preview, err := h.ctrl.PreviewAgentUpdate(context.Background(), ompAgentID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if status.CheckSource != dto.AgentUpdateCheckSourceNative || status.CheckState != dto.AgentUpdateCheckStateUpToDate ||
		preview.CheckSource != dto.AgentUpdateCheckSourceNative || preview.CheckState != dto.AgentUpdateCheckStateUpToDate {
		t.Fatalf("native result: status = %+v, preview = %+v", status, preview)
	}
	projection, err := json.Marshal(struct {
		Status  dto.AgentUpdateStatusDTO   `json:"status"`
		Preview *dto.AgentUpdatePreviewDTO `json:"preview"`
	}{Status: status, Preview: preview})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(projection), sentinel) {
		t.Errorf("credential file contents reached a status projection: %s", projection)
	}
}

func TestTrustedNativeUpdateUsesNativeCheckEnvironment(t *testing.T) {
	envDump := filepath.Join(t.TempDir(), "updater.env")
	t.Setenv(nativeCheckHelperEnv, "dump")
	t.Setenv(nativeCheckEnvDumpEnv, envDump)
	sentinels := []string{
		"OPENAI_API_KEY", "COPILOT_GITHUB_TOKEN", "GITHUB_TOKEN", "KANDEV_API_KEY", "AGENTCTL_AUTH_TOKEN",
		"AZURE_OPENAI_API_KEY", "MISTRAL_API_KEY", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
		"GOOGLE_CLOUD_ACCESS_TOKEN",
	}
	for _, key := range sentinels {
		t.Setenv(key, "trusted-updater-sentinel-"+key)
	}
	t.Setenv("PI_BUILD_URL", "https://updates.example.invalid")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "release-project")
	updater := &hostRuntimeUpdater{executor: execDirectCommandExecutor{}}
	command := agents.NewCommand(os.Args[0], "update")
	if err := updater.RunTrustedNativeUpdate(context.Background(), command, func(string) {}); err != nil {
		t.Fatalf("RunTrustedNativeUpdate: %v", err)
	}
	env := readNativeCheckEnvironment(t, envDump)
	for _, key := range sentinels {
		if value, ok := env[key]; ok {
			t.Errorf("%s reached the trusted updater as %q", key, value)
		}
	}
	if env["PI_BUILD_URL"] != "https://updates.example.invalid" {
		t.Errorf("PI_BUILD_URL = %q, want the release selector", env["PI_BUILD_URL"])
	}
	if env["GOOGLE_CLOUD_PROJECT"] != "release-project" {
		t.Errorf("GOOGLE_CLOUD_PROJECT = %q, want non-credential project selectors preserved", env["GOOGLE_CLOUD_PROJECT"])
	}
}

func TestNativeUpdateCheckCredentialKeyFoldsOnWindows(t *testing.T) {
	for _, tc := range []struct {
		key     string
		windows bool
		want    bool
	}{
		{key: "KANDEV_API_KEY", want: true},
		{key: "kandev_api_key", want: false},
		{key: "kandev_api_key", windows: true, want: true},
		{key: "openai_api_key", windows: true, want: true},
		{key: "openai_api_key", want: false},
		{key: "PI_BUILD_URL", windows: true, want: false},
	} {
		if got := nativeUpdateCheckCredentialKey(tc.key, tc.windows); got != tc.want {
			t.Errorf("nativeUpdateCheckCredentialKey(%q, %v) = %v, want %v", tc.key, tc.windows, got, tc.want)
		}
	}
}
