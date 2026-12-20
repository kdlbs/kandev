//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
)

const (
	remoteContinuityDisposableSuffix         = "_DISPOSABLE"
	remoteContinuityExecutorConfigSuffix     = "_EXECUTOR_CONFIG"
	remoteContinuityProfileConfigSuffix      = "_PROFILE_CONFIG"
	remoteContinuityProfileEnvSuffix         = "_PROFILE_ENV"
	remoteContinuityRemoveWorkerSuffix       = "_REMOVE_WORKER_COMMAND"
	remoteContinuityCleanupSuffix            = "_CLEANUP_COMMAND"
	remoteContinuityBackendBinaryEnv         = "KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY"
	remoteContinuityMockAgentBinaryEnv       = "KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY"
	remoteContinuityAgentctlBinaryEnv        = "KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY"
	remoteContinuityPluginPackageEnv         = "KANDEV_REMOTE_CONTINUITY_PLUGIN_PACKAGE"
	remoteContinuityBulkMessageCount         = 1000
	remoteContinuityDefaultSpritesBudget     = "15"
	remoteContinuityRequestTimeout           = 20 * time.Second
	remoteContinuityReadyTimeout             = 90 * time.Second
	remoteContinuityShutdownGraceTimeout     = 20 * time.Second
	remoteContinuitySpriteAgentWaitSeconds   = 210
	remoteContinuitySpriteOwnerMarkerTimeout = 2 * time.Minute
	remoteContinuitySpriteAgentPath          = "/usr/local/libexec/kandev-mock-agent"
	remoteContinuitySpriteAgentWrapperPath   = "/usr/local/bin/mock-agent"
	remoteContinuitySpriteAgentReadyPath     = "/tmp/kandev-continuity-mock-agent-ready"
	remoteContinuitySpriteAgentLogPath       = "/tmp/kandev-continuity-agent-output"
	remoteContinuitySpriteOwnerMarkerPath    = "/tmp/kandev-continuity-owner"
	remoteContinuitySpriteReleaseFirstPath   = "/tmp/kandev-continuity-release-1"
	remoteContinuitySpriteReleaseSecondPath  = "/tmp/kandev-continuity-release-2"
	remoteContinuityPluginFixtureID          = "kandev-plugin-e2e"
	remoteContinuityPluginFixtureKey         = "remote-sandbox"
	remoteContinuityPluginFixtureSecret      = "fixture-profile-secret-never-return-this"
	remoteContinuityPluginDefaultImage       = "fixture-agent:stable"
	remoteContinuityPluginDefaultRegion      = "eu-west-1"
	remoteContinuityPluginDefaultLabel       = "continuity-fixture"
	remoteContinuityDirtyTrackedName         = "continuity-dirty-tracked.txt"
	remoteContinuityDirtyUntrackedName       = "continuity-dirty-untracked.txt"
	remoteContinuityDirtyTrackedContent      = "tracked dirty content from continuity fixture\n"
	remoteContinuityDirtyUntrackedContent    = "untracked dirty content from continuity fixture\n"
)

const remoteContinuitySpritesDisposableOrgEnv = "KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG"

func validateRemoteContinuitySpritesCredential(token, disposableOrg string) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("prerequisite missing: set SPRITES_API_TOKEN to a fresh scoped fm2_ credential")
	}
	if !strings.HasPrefix(strings.TrimSpace(token), "fm2_") {
		return fmt.Errorf("prerequisite invalid: Sprite continuity requires a fresh scoped fm2_ credential")
	}
	if strings.TrimSpace(disposableOrg) != "1" {
		return fmt.Errorf("prerequisite missing: set %s=1 only for a disposable Sprite test organization", remoteContinuitySpritesDisposableOrgEnv)
	}
	return nil
}

func TestValidateRemoteContinuitySpritesCredential(t *testing.T) {
	for _, test := range []struct {
		name          string
		token         string
		disposableOrg string
		wantError     string
	}{
		{name: "missing token", disposableOrg: "1", wantError: "fresh scoped fm2_"},
		{name: "unscoped token", token: "personal-token", disposableOrg: "1", wantError: "fresh scoped fm2_"},
		{name: "missing disposable organization", token: "fm2_fixture", wantError: remoteContinuitySpritesDisposableOrgEnv},
		{name: "authorized fixture", token: "fm2_fixture", disposableOrg: "1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateRemoteContinuitySpritesCredential(test.token, test.disposableOrg)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("credential validation = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("credential validation = %v, want %q", err, test.wantError)
			}
		})
	}
}

type remoteContinuityProviderSpec struct {
	Name                        string
	EnvKey                      string
	ExecutorType                string
	Journaled                   bool
	PersistentFiles             bool
	PluginFixture               bool
	Sprites                     bool
	RequireSpritesListOnlyToken bool
	RequireSpritesV1Fixture     bool
	GoBuildProfile              bool
	GateSpriteAgentOutput       bool
}

type remoteContinuityHarnessConfig struct {
	Spec                 remoteContinuityProviderSpec
	Prefix               string
	Root                 string
	BackendBinary        string
	MockAgentBinary      string
	AgentctlLinuxBinary  string
	PluginPackage        string
	ExecutorConfig       map[string]string
	ProfileConfig        map[string]string
	ProfileEnv           []map[string]string
	SpritesSecretID      string
	SpriteOwnerMarker    string
	SpritesListOnlyToken string
	SpritesV1Token       string
	SpritesV1Fixture     remoteContinuityRetainedSpriteFixture
	RemoveWorkerCommand  string
	CleanupCommand       string
	SpritesToken         string
	SpritesToCleanup     []string
	SpritesOwnerMarkers  map[string]string
	DisposableMarkerUsed bool
}

type remoteContinuityController struct {
	Harness  *remoteContinuityHarnessConfig
	Root     string
	Home     string
	DBPath   string
	Port     int
	BaseURL  string
	WSURL    string
	LogPath  string
	cmd      *exec.Cmd
	exited   chan error
	logfile  *os.File
	stopping bool
}

type remoteContinuityEvent struct {
	ID      string `json:"id"`
	Author  string `json:"author_type"`
	Type    string `json:"type"`
	Content string `json:"content"`
}

type remoteContinuityFixtureResources struct {
	WorkspaceID       string
	WorkflowID        string
	StepID            string
	ExecutorID        string
	ProfileID         string
	TaskID            string
	SessionID         string
	AgentID           string
	SpriteName        string
	SpriteOwnerMarker string
}

func envKey(spec remoteContinuityProviderSpec, suffix string) string {
	return "KANDEV_REMOTE_CONTINUITY_" + spec.EnvKey + suffix
}

func requireRemoteContinuityHarness(
	t *testing.T,
	spec remoteContinuityProviderSpec,
) *remoteContinuityHarnessConfig {
	t.Helper()
	cfg := &remoteContinuityHarnessConfig{
		Spec:   spec,
		Prefix: uniqueRemoteContinuityPrefix(),
		Root:   t.TempDir(),
	}
	cfg.BackendBinary = requiredExistingFile(t, remoteContinuityBackendBinaryEnv, defaultRemoteContinuityBinary("kandev"))
	cfg.MockAgentBinary = requiredExistingFile(t, remoteContinuityMockAgentBinaryEnv, defaultRemoteContinuityBinary("mock-agent"))
	cfg.AgentctlLinuxBinary = requiredExistingFile(t, remoteContinuityAgentctlBinaryEnv, defaultRemoteContinuityBinary("agentctl-linux-amd64"))
	if spec.Sprites {
		requireSpritesRemoteContinuityConfig(t, cfg)
	} else if spec.PluginFixture {
		requirePluginFixtureConfig(t, cfg)
	} else {
		requireDisposableRemoteContinuityConfig(t, cfg)
	}
	return cfg
}

func requireSpritesRemoteContinuityConfig(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	live, err := parseRemoteContinuitySpritesLiveConfig(
		cfg.Spec,
		os.Getenv("SPRITES_API_TOKEN"),
		os.Getenv(remoteContinuitySpritesListOnlyTokenEnv),
		os.Getenv(remoteContinuitySpritesDisposableOrgEnv),
		os.Getenv(remoteContinuitySpritesV1FixtureNameEnv),
		os.Getenv(remoteContinuitySpritesV1MarkerEnv),
		os.Getenv(remoteContinuitySpritesV1ExecutionIDEnv),
		os.Getenv(remoteContinuitySpritesV1TaskIDEnv),
		os.Getenv(remoteContinuitySpritesV1SessionIDEnv),
	)
	if err != nil {
		t.Fatal(err)
	}
	cfg.SpritesToken = live.PrimaryToken
	cfg.SpritesListOnlyToken = live.ListOnlyToken
	cfg.SpritesV1Fixture = live.V1Fixture
	if cfg.Spec.RequireSpritesV1Fixture {
		cfg.SpritesV1Token = live.PrimaryToken
		if token, provided := os.LookupEnv(remoteContinuitySpritesV1TokenEnv); provided {
			token = strings.TrimSpace(token)
			if !strings.HasPrefix(token, "fm2_") || token == live.ListOnlyToken {
				t.Fatalf("invalid %s credential for the designated retained Sprite", remoteContinuitySpritesV1TokenEnv)
			}
			cfg.SpritesV1Token = token
		}
	}
	cfg.ExecutorConfig = parseRemoteContinuityJSONMap(t, envKey(cfg.Spec, remoteContinuityExecutorConfigSuffix), cfg.Prefix, map[string]string{})
	profileConfig := map[string]string{"offline_budget_minutes": remoteContinuityDefaultSpritesBudget}
	cfg.ProfileConfig = parseRemoteContinuityJSONMap(t, envKey(cfg.Spec, remoteContinuityProfileConfigSuffix), cfg.Prefix, profileConfig)
	if cfg.Spec.GoBuildProfile {
		cfg.ProfileEnv = []map[string]string{
			{"key": "GOMEMLIMIT", "value": "4GiB"},
			{"key": "GOMAXPROCS", "value": "2"},
			{"key": "GOGC", "value": "50"},
		}
	}
	cfg.RemoveWorkerCommand = strings.TrimSpace(os.Getenv(envKey(cfg.Spec, remoteContinuityRemoveWorkerSuffix)))
	cfg.CleanupCommand = strings.TrimSpace(os.Getenv(envKey(cfg.Spec, remoteContinuityCleanupSuffix)))
}

func requirePluginFixtureConfig(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	requireDisposableMarker(t, cfg)
	pkg := strings.TrimSpace(os.Getenv(remoteContinuityPluginPackageEnv))
	if pkg == "" {
		pkg = defaultRemoteContinuityRepoFile(".build", "kandev-plugin-e2e-1.0.0.tar.gz")
	}
	cfg.PluginPackage = requiredExistingFile(t, remoteContinuityPluginPackageEnv, pkg)
	cfg.ExecutorConfig = map[string]string{}
	defaultProfile := map[string]string{
		"region":          remoteContinuityPluginDefaultRegion,
		"credential":      remoteContinuityPluginFixtureSecret,
		"image":           remoteContinuityPluginDefaultImage,
		"workspace_label": remoteContinuityPluginDefaultLabel + "-" + cfg.Prefix,
	}
	cfg.ProfileConfig = parseRemoteContinuityJSONMap(t, envKey(cfg.Spec, remoteContinuityProfileConfigSuffix), cfg.Prefix, defaultProfile)
	cfg.RemoveWorkerCommand = requiredEnvValue(t, envKey(cfg.Spec, remoteContinuityRemoveWorkerSuffix), cfg.Prefix)
	cfg.CleanupCommand = requiredRemoteContinuityCleanupCommand(t, cfg)
}

func requireDisposableRemoteContinuityConfig(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	requireDisposableMarker(t, cfg)
	cfg.ExecutorConfig = requiredRemoteContinuityJSONMap(t, envKey(cfg.Spec, remoteContinuityExecutorConfigSuffix), cfg.Prefix)
	cfg.ProfileConfig = requiredRemoteContinuityJSONMap(t, envKey(cfg.Spec, remoteContinuityProfileConfigSuffix), cfg.Prefix)
	cfg.ProfileEnv = parseProfileEnvVarList(t, envKey(cfg.Spec, remoteContinuityProfileEnvSuffix), cfg.Prefix)
	cfg.RemoveWorkerCommand = requiredEnvValue(t, envKey(cfg.Spec, remoteContinuityRemoveWorkerSuffix), cfg.Prefix)
	cfg.CleanupCommand = requiredRemoteContinuityCleanupCommand(t, cfg)
	validateDisposableTargetConfig(t, cfg)
}

func requireDisposableMarker(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	key := envKey(cfg.Spec, remoteContinuityDisposableSuffix)
	if strings.TrimSpace(os.Getenv(key)) != "1" {
		t.Fatalf("prerequisite missing for %s: set %s=1 only for a designated disposable target", cfg.Spec.Name, key)
	}
	cfg.DisposableMarkerUsed = true
}

func requiredEnvValue(t *testing.T, key, prefix string) string {
	t.Helper()
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		t.Fatalf("prerequisite missing for disposable continuity target: set %s (use %s to scope fixture-owned resources)", key, prefix)
	}
	return strings.ReplaceAll(value, "{{prefix}}", prefix)
}

func requiredRemoteContinuityJSONMap(t *testing.T, key, prefix string) map[string]string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		t.Fatalf("prerequisite missing: set %s to a JSON object of strings for the disposable target", key)
	}
	return parseRemoteContinuityJSONMap(t, key, prefix, nil)
}

func parseRemoteContinuityJSONMap(t *testing.T, key, prefix string, fallback map[string]string) map[string]string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		if fallback == nil {
			t.Fatalf("prerequisite missing: set %s to a JSON object of strings", key)
		}
		return replacePrefixInMap(fallback, prefix)
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		t.Fatalf("prerequisite invalid: %s must be a JSON object of strings", key)
	}
	return replacePrefixInMap(values, prefix)
}

func parseProfileEnvVarList(t *testing.T, key, prefix string) []map[string]string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	var values []map[string]string
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		t.Fatalf("prerequisite invalid: %s must be a JSON array of {key,value} objects", key)
	}
	output := make([]map[string]string, 0, len(values))
	for _, entry := range values {
		copied := map[string]string{}
		for key, value := range entry {
			copied[key] = strings.ReplaceAll(value, "{{prefix}}", prefix)
		}
		output = append(output, copied)
	}
	return output
}

func validateDisposableTargetConfig(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	switch cfg.Spec.ExecutorType {
	case "ssh", "remote_docker":
		if strings.TrimSpace(cfg.ExecutorConfig["ssh_host"]) == "" {
			t.Fatalf("prerequisite invalid for %s: executor config must name a disposable ssh_host", cfg.Spec.Name)
		}
	case "k8s":
		validateDisposableKubernetesConfig(t, cfg)
	}
	if cfg.Spec.ExecutorType == "k8s" {
		validateKubernetesContinuityProfileMode(t, cfg)
	}
}

func validateKubernetesContinuityProfileMode(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	mode := cfg.ProfileConfig["workspace.mode"]
	if mode == "" {
		mode = cfg.ProfileConfig["workspace_mode"]
	}
	claimName := cfg.ProfileConfig["workspace.claim_name"]
	if claimName == "" {
		claimName = cfg.ProfileConfig["workspace_claim_name"]
	}
	switch cfg.Spec.Name {
	case "KubernetesManagedPVC":
		if mode != "managed_pvc" {
			t.Fatalf("prerequisite invalid for %s: profile config must use workspace.mode=managed_pvc", cfg.Spec.Name)
		}
	case "KubernetesExistingClaim":
		if mode != "existing_claim" || !strings.HasPrefix(claimName, "kandev-continuity-") {
			t.Fatalf("prerequisite invalid for %s: profile config must use workspace.mode=existing_claim and a dedicated kandev-continuity-* workspace.claim_name", cfg.Spec.Name)
		}
	case "KubernetesEphemeral":
		if mode != "empty_dir" {
			t.Fatalf("prerequisite invalid for %s: profile config must use workspace.mode=empty_dir", cfg.Spec.Name)
		}
	}
}

func validateDisposableKubernetesConfig(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	kubeconfig := strings.TrimSpace(cfg.ExecutorConfig["kubeconfig_path"])
	namespace := strings.TrimSpace(cfg.ExecutorConfig["namespace"])
	if kubeconfig == "" || namespace == "" {
		t.Fatalf("prerequisite invalid for %s: executor config must set kubeconfig_path and namespace", cfg.Spec.Name)
	}
	if namespace == "default" || namespace == "kube-system" || !strings.HasPrefix(namespace, "kandev-continuity-") {
		t.Fatalf("prerequisite invalid for %s: namespace %q must be a dedicated disposable kandev-continuity-* namespace", cfg.Spec.Name, namespace)
	}
	if _, err := os.Stat(kubeconfig); err != nil {
		t.Fatalf("prerequisite missing for %s: kubeconfig %s is unavailable: %v", cfg.Spec.Name, kubeconfig, err)
	}
}

func defaultRemoteContinuityBinary(name string) string {
	return defaultRemoteContinuityRepoFile("apps", "backend", "bin", name)
}

func defaultRemoteContinuityRepoFile(parts ...string) string {
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		for dir := cwd; ; dir = filepath.Dir(dir) {
			candidates = append(candidates, filepath.Join(append([]string{dir}, parts...)...))
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			absolute, _ := filepath.Abs(candidate)
			return absolute
		}
	}
	return filepath.Join(parts...)
}

func requiredExistingFile(t *testing.T, envName, fallback string) string {
	t.Helper()
	path := strings.TrimSpace(os.Getenv(envName))
	if path == "" {
		path = fallback
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		t.Fatalf("prerequisite missing: %s must point to an existing file (resolved %q)", envName, path)
	}
	absolute, err := filepath.Abs(path)
	require.NoError(t, err)
	return absolute
}

func uniqueRemoteContinuityPrefix() string {
	random := make([]byte, 3)
	_, _ = rand.Read(random)
	return fmt.Sprintf("kandev-continuity-%d-%s", time.Now().Unix(), hex.EncodeToString(random))
}

func replacePrefixInMap(values map[string]string, prefix string) map[string]string {
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = strings.ReplaceAll(value, "{{prefix}}", prefix)
	}
	return copied
}

func newRemoteContinuityController(
	t *testing.T,
	cfg *remoteContinuityHarnessConfig,
	root string,
) *remoteContinuityController {
	t.Helper()
	if root == "" {
		root = cfg.Root
	}
	controller := &remoteContinuityController{Harness: cfg, Root: root}
	controller.Home = filepath.Join(root, "home")
	controller.DBPath = filepath.Join(root, "kandev.db")
	controller.LogPath = filepath.Join(root, "controller.log")
	return controller
}

func (c *remoteContinuityController) start(t *testing.T) {
	t.Helper()
	require.NoError(t, os.MkdirAll(c.Home, 0o700))
	port, err := freeRemoteContinuityPort()
	require.NoError(t, err)
	c.Port = port
	c.BaseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	logfile, err := os.OpenFile(c.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	require.NoError(t, err)
	cmd := exec.Command(c.Harness.BackendBinary, "__backend")
	cmd.Dir = c.Root
	cmd.Env = c.buildEnvironment()
	cmd.Stdout, cmd.Stderr = logfile, logfile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = logfile.Close()
		require.NoError(t, err)
	}
	c.cmd, c.logfile, c.stopping = cmd, logfile, false
	c.exited = make(chan error, 1)
	go func() { c.exited <- cmd.Wait() }()
	t.Cleanup(func() { c.stop(t, syscall.SIGKILL) })
	c.waitReady(t)
	t.Logf("continuity controller started provider=%s pid=%d port=%d started_at=%s home=%s", c.Harness.Spec.Name, cmd.Process.Pid, port, time.Now().UTC().Format(time.RFC3339Nano), c.Home)
}

func (c *remoteContinuityController) buildEnvironment() []string {
	overrides := map[string]string{
		"HOME":                                c.Root,
		"KANDEV_HOME_DIR":                     c.Home,
		"KANDEV_DATABASE_PATH":                c.DBPath,
		"KANDEV_DATABASE_DRIVER":              "sqlite",
		"KANDEV_SERVER_HOST":                  "127.0.0.1",
		"KANDEV_SERVER_PORT":                  strconv.Itoa(c.Port),
		"KANDEV_E2E_MOCK":                     "true",
		"KANDEV_DOCKER_ENABLED":               "false",
		"KANDEV_WORKTREE_ENABLED":             "true",
		"KANDEV_WORKTREE_BASEPATH":            filepath.Join(c.Root, "worktrees"),
		"KANDEV_REPOCLONE_BASEPATH":           filepath.Join(c.Root, "repo-clones"),
		"KANDEV_AGENTCTL_LINUX_BINARY":        c.Harness.AgentctlLinuxBinary,
		"KANDEV_PLUGIN_DATA_DIR":              filepath.Join(c.Root, "plugin-data"),
		"KANDEV_PLUGIN_FIXTURE_TEST_LOOPBACK": "1",
		"KANDEV_LOG_LEVEL":                    "info",
		"KANDEV_LOGGING_FORMAT":               "text",
		"PATH":                                strings.Join([]string{filepath.Dir(c.Harness.BackendBinary), filepath.Dir(c.Harness.MockAgentBinary), os.Getenv("PATH")}, string(os.PathListSeparator)),
	}
	if c.Harness.SpritesToken != "" {
		overrides["SPRITES_API_TOKEN"] = c.Harness.SpritesToken
	}
	blockedPrefixes := []string{
		"KANDEV_HOME_DIR=", "KANDEV_DATABASE_", "KANDEV_SERVER_", "KANDEV_PORT=",
		"KANDEV_BACKEND_PORT=", "KANDEV_E2E_MOCK=", "KANDEV_DOCKER_ENABLED=",
		"KANDEV_WORKTREE_", "KANDEV_REPOCLONE_", "KANDEV_AGENTCTL_LINUX_BINARY=",
		"KANDEV_PLUGIN_DATA_DIR=", "KANDEV_PLUGIN_FIXTURE_TEST_LOOPBACK=", "KANDEV_LOG_LEVEL=",
		"SPRITES_API_TOKEN=",
		remoteContinuitySpritesListOnlyTokenEnv + "=", remoteContinuitySpritesV1TokenEnv + "=",
	}
	environment := make([]string, 0, len(os.Environ())+len(overrides)+2)
	for _, entry := range os.Environ() {
		blocked := false
		for _, prefix := range blockedPrefixes {
			if strings.HasPrefix(entry, prefix) {
				blocked = true
				break
			}
		}
		if !blocked && !strings.HasPrefix(entry, "HOME=") && !strings.HasPrefix(entry, "PATH=") {
			environment = append(environment, entry)
		}
	}
	for key, value := range overrides {
		environment = append(environment, key+"="+value)
	}
	return environment
}

func (c *remoteContinuityController) waitReady(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(remoteContinuityReadyTimeout)
	client := &http.Client{Timeout: time.Second}
	for time.Now().Before(deadline) {
		select {
		case err := <-c.exited:
			c.stopping = true
			t.Fatalf("continuity controller exited before ready: %v\n%s", err, c.logTail(80))
		default:
		}
		response, err := client.Get(c.BaseURL + "/ready")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	c.stop(t, syscall.SIGKILL)
	t.Fatalf("continuity controller readiness timeout\n%s", c.logTail(80))
}

func (c *remoteContinuityController) stop(t *testing.T, sig syscall.Signal) time.Time {
	t.Helper()
	if c.cmd == nil || c.stopping {
		return time.Now().UTC()
	}
	c.stopping = true
	started := time.Now().UTC()
	t.Logf("continuity controller shutdown provider=%s pid=%d signal=%s started_at=%s", c.Harness.Spec.Name, c.cmd.Process.Pid, sig, started.Format(time.RFC3339Nano))
	signalErr := c.cmd.Process.Signal(sig)
	var waitErr error
	var escalated bool
	if signalErr != nil {
		waitErr = <-c.exited
	} else {
		timeout := time.After(remoteContinuityShutdownGraceTimeout)
		if sig == syscall.SIGKILL {
			timeout = time.After(remoteContinuityRequestTimeout)
		}
		select {
		case waitErr = <-c.exited:
		case <-timeout:
			escalated = true
			_ = c.cmd.Process.Kill()
			waitErr = <-c.exited
		}
	}
	if c.logfile != nil {
		_ = c.logfile.Close()
	}
	exitedAt := time.Now().UTC()
	t.Logf("continuity controller exited provider=%s exit_at=%s process_state=%v", c.Harness.Spec.Name, exitedAt.Format(time.RFC3339Nano), c.cmd.ProcessState)
	if sig == syscall.SIGTERM {
		require.NoError(t, signalErr, "controller must still be running when shutdown begins")
		require.False(t, escalated, "graceful shutdown exceeded its deadline")
		require.NoError(t, waitErr, "graceful shutdown must exit successfully")
	}
	return exitedAt
}

func (c *remoteContinuityController) logTail(lines int) string {
	data, err := os.ReadFile(c.LogPath)
	if err != nil {
		return ""
	}
	all := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}

func freeRemoteContinuityPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	return port, listener.Close()
}

func (c *remoteContinuityController) requestJSON(
	t *testing.T,
	method, path string,
	body any,
	out any,
) []byte {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, c.BaseURL+path, reader)
	require.NoError(t, err)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := (&http.Client{Timeout: remoteContinuityRequestTimeout}).Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		t.Fatalf("continuity API %s %s returned %d: %s\n%s", method, path, response.StatusCode, data, c.logTail(40))
	}
	if out != nil {
		require.NoError(t, json.Unmarshal(data, out), "decode %s %s: %s", method, path, data)
	}
	return data
}

func (c *remoteContinuityController) requestWS(
	t *testing.T,
	action string,
	payload any,
	out any,
) {
	t.Helper()
	call, err := c.openWSRequest(t.Context(), action, payload)
	require.NoError(t, err)
	defer func() { _ = call.Close() }()
	response, err := call.ReadResponse(t.Context())
	require.NoError(t, err)
	if out != nil && len(response) > 0 {
		require.NoError(t, json.Unmarshal(response, out), "decode %s response: %s", action, response)
	}
}

func (c *remoteContinuityController) installPluginFixture(t *testing.T) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("package", filepath.Base(c.Harness.PluginPackage))
	require.NoError(t, err)
	archive, err := os.Open(c.Harness.PluginPackage)
	require.NoError(t, err)
	_, err = io.Copy(part, archive)
	_ = archive.Close()
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	request, err := http.NewRequest(http.MethodPost, c.BaseURL+"/api/plugins/install", &body)
	require.NoError(t, err)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	data, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		t.Fatalf("install plugin fixture returned %d: %s", response.StatusCode, data)
	}
}

func (c *remoteContinuityController) listExecutors(t *testing.T) []map[string]any {
	t.Helper()
	var response struct {
		Executors []map[string]any `json:"executors"`
	}
	c.requestJSON(t, http.MethodGet, "/api/v1/executors", nil, &response)
	return response.Executors
}

func (c *remoteContinuityController) mockAgentProfileID(t *testing.T) string {
	t.Helper()
	var response struct {
		Agents []struct {
			Name     string `json:"name"`
			Profiles []struct {
				ID      string `json:"id"`
				Enabled *bool  `json:"enabled"`
			} `json:"profiles"`
		} `json:"agents"`
	}
	c.requestJSON(t, http.MethodGet, "/api/v1/agents", nil, &response)
	for _, agent := range response.Agents {
		for _, profile := range agent.Profiles {
			if agent.Name == "mock-agent" && profile.ID != "" && (profile.Enabled == nil || *profile.Enabled) {
				return profile.ID
			}
		}
	}
	t.Fatalf("mock-agent profile missing from continuity controller\n%s", c.logTail(60))
	return ""
}

func (c *remoteContinuityController) workspaceAndWorkflow(t *testing.T) (string, string, string) {
	t.Helper()
	var workspace struct {
		ID string `json:"id"`
	}
	c.requestJSON(t, http.MethodPost, "/api/v1/workspaces", map[string]any{"name": "Continuity " + c.Harness.Prefix}, &workspace)
	var workflow struct {
		ID string `json:"id"`
	}
	c.requestJSON(t, http.MethodPost, "/api/v1/workflows", map[string]any{
		"workspace_id": workspace.ID, "name": "Continuity " + c.Harness.Prefix, "workflow_template_id": "simple",
	}, &workflow)
	var steps struct {
		Steps []struct {
			ID          string `json:"id"`
			Position    int    `json:"position"`
			IsStartStep bool   `json:"is_start_step"`
		} `json:"steps"`
	}
	c.requestJSON(t, http.MethodGet, "/api/v1/workflows/"+workflow.ID+"/workflow/steps", nil, &steps)
	require.NotEmpty(t, steps.Steps, "continuity workflow must expose a start step")
	stepID := steps.Steps[0].ID
	for _, step := range steps.Steps {
		if step.IsStartStep {
			stepID = step.ID
			break
		}
	}
	return workspace.ID, workflow.ID, stepID
}

func (c *remoteContinuityController) readEvents(t *testing.T, sessionID string) []remoteContinuityEvent {
	t.Helper()
	connection, err := db.OpenSQLiteReader(c.DBPath)
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	rows, err := connection.Query(`SELECT id, author_type, type, content FROM task_session_messages
		WHERE task_session_id = ? ORDER BY rowid`, sessionID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var events []remoteContinuityEvent
	for rows.Next() {
		var event remoteContinuityEvent
		if err := rows.Scan(&event.ID, &event.Author, &event.Type, &event.Content); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	return events
}

func (c *remoteContinuityController) queryInt(t *testing.T, query string, args ...any) int {
	t.Helper()
	connection, err := db.OpenSQLiteReader(c.DBPath)
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	var count int
	require.NoError(t, connection.QueryRow(query, args...).Scan(&count))
	return count
}

func (c *remoteContinuityController) queryString(t *testing.T, query string, args ...any) string {
	t.Helper()
	connection, err := db.OpenSQLiteReader(c.DBPath)
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	var value string
	require.NoError(t, connection.QueryRow(query, args...).Scan(&value))
	return value
}

func (c *remoteContinuityController) readSessionSummary(t *testing.T, sessionID string) map[string]any {
	t.Helper()
	var response struct {
		Session struct {
			Summary map[string]any `json:"recovery_summary"`
		} `json:"session"`
	}
	c.requestJSON(t, http.MethodGet, "/api/v1/task-sessions/"+sessionID, nil, &response)
	return response.Session.Summary
}

func (c *remoteContinuityController) fileContentHash(t *testing.T, sessionID, path string) string {
	t.Helper()
	var response struct {
		Content  string `json:"content"`
		IsBinary bool   `json:"is_binary"`
	}
	c.requestWS(t, "workspace.file.get", map[string]any{"session_id": sessionID, "path": path}, &response)
	data := []byte(response.Content)
	if response.IsBinary {
		decoded, err := base64.StdEncoding.DecodeString(response.Content)
		require.NoError(t, err)
		data = decoded
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (c *remoteContinuityController) writeDirtyFiles(t *testing.T, sessionID string) map[string]string {
	t.Helper()
	if !c.Harness.Spec.Sprites {
		c.prepareDirtyGitWorkspace(t, sessionID)
	}
	c.requireDirtyGitStatus(t, sessionID)
	return map[string]string{
		remoteContinuityDirtyTrackedName:   c.fileContentHash(t, sessionID, remoteContinuityDirtyTrackedName),
		remoteContinuityDirtyUntrackedName: c.fileContentHash(t, sessionID, remoteContinuityDirtyUntrackedName),
	}
}

func writeRemoteContinuityFile(
	t *testing.T,
	controller *remoteContinuityController,
	sessionID, path, content string,
) {
	t.Helper()
	var updateResponse map[string]any
	controller.requestWS(t, "workspace.file.update", map[string]any{
		"session_id": sessionID, "path": path,
		"diff":          "--- a/" + path + "\n+++ b/" + path + "\n@@ -1 +1 @@\n-continuity\n+" + strings.TrimSuffix(content, "\n") + "\n",
		"original_hash": "", "desired_content": content,
	}, &updateResponse)
}

func (c *remoteContinuityController) runShellCommand(t *testing.T, label, command string) {
	t.Helper()
	command = strings.ReplaceAll(command, "{{prefix}}", c.Harness.Prefix)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	output, err := cmd.CombinedOutput()
	if cmd.Process != nil && (ctx.Err() != nil || errors.Is(err, exec.ErrWaitDelay)) {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err = errors.Join(err, ctx.Err()); err != nil {
		t.Fatalf("continuity %s command failed: %v: %s", label, err, output)
	}
	t.Logf("continuity %s command completed: %s", label, strings.TrimSpace(string(output)))
}

func waitRemoteContinuityCondition(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("continuity condition timed out")
}
