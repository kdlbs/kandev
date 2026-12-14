package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

// recordingArchiveWriter captures what the runtime hands the daemon, so the
// delivered archive can be read back entry by entry.
type recordingArchiveWriter struct {
	calls []archiveCall
	err   error
}

type archiveCall struct {
	containerID string
	dstPath     string
	archive     []byte
}

func (w *recordingArchiveWriter) CopyToContainer(_ context.Context, containerID, dstPath string, archive []byte) error {
	w.calls = append(w.calls, archiveCall{containerID: containerID, dstPath: dstPath, archive: archive})
	return w.err
}

func (w *recordingArchiveWriter) entries(t *testing.T) []tarEntry {
	t.Helper()
	require.Len(t, w.calls, 1, "expected exactly one archive delivery")
	return readTarEntries(t, w.calls[0].archive)
}

func newRemoteInputsForTest(t *testing.T, w *recordingArchiveWriter) *remoteContainerInputs {
	t.Helper()
	inputs := newRemoteContainerInputs(w, SSHRemotePlatform{GOOS: "linux", GOARCH: "amd64"},
		NewCommandBuilder(), newTestLogger())
	inputs.resolveAgentctl = func(SSHRemotePlatform) ([]byte, error) { return []byte("AGENTCTL-ELF"), nil }
	inputs.resolveMockAgentBinary = func() (string, error) { return "", nil }
	return inputs
}

// seedLocalCredential writes a credential file into a fake host home and
// returns an agent that declares it.
func seedLocalCredential(t *testing.T, body string) agents.Agent {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".credential-agent", "creds.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return newCredentialAgent(".credential-agent/creds.json")
}

// TestRemoteContainerMountsNothing is the requirement in one assertion: a
// remote container carries no mount at all, so nothing on the remote host has
// to exist for it to launch.
func TestRemoteContainerMountsNothing(t *testing.T) {
	cm := newCMTest(t)
	cm.kandevHomeDir = "/kandev-home"
	cm.resolveAgentctlBinary = func(context.Context, PrepareProgressCallback) (string, error) {
		t.Fatal("the remote provider resolved a backend-host agentctl path")
		return "", nil
	}
	cm.containerHostFiles = newRemoteContainerHostFiles(SSHRemotePlatform{GOOS: "linux", GOARCH: "arm64"})

	got, err := cm.buildContainerConfig(ContainerConfig{
		AgentConfig: agents.NewCodexACP(),
		InstanceID:  "0123456789abcdef",
		TaskID:      "task-1",
	})
	require.NoError(t, err)

	require.Empty(t, mountPairs(got.Mounts),
		"a remote container must mount nothing; every input is delivered through the daemon")
}

// TestRemoteInputsDeliverHelperAndCredentials covers the launch delivery: the
// helper the container executes and the credentials the agent logs in with,
// both in one archive extracted at the container root.
func TestRemoteInputsDeliverHelperAndCredentials(t *testing.T) {
	agent := seedLocalCredential(t, `{"token":"local"}`)
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)

	require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-1", ContainerConfig{
		AgentConfig: agent,
		InstanceID:  "0123456789abcdef",
	}))

	require.Equal(t, "cid-1", writer.calls[0].containerID)
	require.Equal(t, "/", writer.calls[0].dstPath, "the archive carries its own directories, so it extracts at /")

	entries := writer.entries(t)

	helper, ok := entryByName(entries, "usr/local/bin/agentctl")
	require.True(t, ok, "no helper in %v", entries)
	require.Equal(t, int64(0o755), helper.mode)
	require.Equal(t, "AGENTCTL-ELF", helper.body)

	wantCred := "root/.credential-agent/creds.json"
	cred, ok := entryByName(entries, wantCred)
	require.True(t, ok, "credential not delivered at %q; entries = %v", wantCred, entries)
	require.Equal(t, `{"token":"local"}`, cred.body)
	require.Equal(t, int64(credentialFileMode), cred.mode)
}

// TestRemoteInputsMatchCodexContainerLayout uses the shipped Codex definition
// to keep remote delivery byte-for-byte aligned with the local Docker session
// root. SessionDirTarget is the mount target, while credential and portable
// config paths remain relative to the container home.
func TestRemoteInputsMatchCodexContainerLayout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".codex"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".codex", "auth.json"), []byte(`{"token":"codex"}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(`model = "gpt"`), 0o600))

	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)
	require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-codex", ContainerConfig{
		AgentConfig:             agents.NewCodexACP(),
		ExecutorProfileResolved: true,
		ExecutorProfileConfig: map[string]string{
			MetadataKeyAgentConfigBundles: `["codex.config"]`,
		},
		InstanceID: "0123456789abcdef",
	}))

	entries := writer.entries(t)
	auth, ok := entryByName(entries, "root/.codex/auth.json")
	require.True(t, ok, "Codex auth missing from its container path; entries = %v", entries)
	require.Equal(t, `{"token":"codex"}`, auth.body)
	config, ok := entryByName(entries, "root/.codex/config.toml")
	require.True(t, ok, "Codex config missing from its container path; entries = %v", entries)
	require.Equal(t, `model = "gpt"`, config.body)
	_, nestedAuth := entryByName(entries, "root/.codex/.codex/auth.json")
	require.False(t, nestedAuth, "Codex auth was nested one directory below the mounted session path")
	_, nestedConfig := entryByName(entries, "root/.codex/.codex/config.toml")
	require.False(t, nestedConfig, "Codex config was nested one directory below the mounted session path")
}

// TestRemoteInputsDeliverPiConfig covers a fresh Pi container now that Pi
// declares the /root/.pi session target. Managed mode creates the session
// directory and seeds auth.json plus the selected pi.config bundle; executor
// mode leaves authentication to the image and copies only the bundle.
func TestRemoteInputsDeliverPiConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	piDir := filepath.Join(home, ".pi", "agent")
	require.NoError(t, os.MkdirAll(piDir, 0o755))
	files := map[string]string{
		"settings.json": `{"theme":"dark"}`,
		"models.json":   `{"providers":{"custom":{"apiKey":"env:CUSTOM_KEY"}}}`,
		"auth.json":     `{"anthropic":{"type":"oauth"}}`,
	}
	for name, body := range files {
		require.NoError(t, os.WriteFile(filepath.Join(piDir, name), []byte(body), 0o600))
	}

	for _, mode := range []struct {
		name string
		auth authmode.Mode
	}{
		{name: "managed", auth: authmode.Managed},
		{name: "executor", auth: authmode.Executor},
	} {
		t.Run(mode.name, func(t *testing.T) {
			writer := &recordingArchiveWriter{}
			inputs := newRemoteInputsForTest(t, writer)

			require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-pi", ContainerConfig{
				AgentConfig:             agents.NewPiACP(),
				AgentAuthMode:           mode.auth,
				ExecutorProfileResolved: true,
				ExecutorProfileConfig: map[string]string{
					MetadataKeyAgentConfigBundles: `["pi.config"]`,
				},
				InstanceID: "0123456789abcdef",
			}))

			entries := writer.entries(t)
			_, ok := entryByName(entries, "usr/local/bin/agentctl")
			require.True(t, ok, "helper missing from %v", entries)

			if mode.auth == authmode.Executor {
				require.Len(t, entries, 3,
					"executor mode must deliver only the helper and the two selected Pi files: %v", entries)
				_, ok = entryByName(entries, "root/.pi/")
				require.False(t, ok, "executor mode must not create a managed session directory")
				_, ok = entryByName(entries, "root/.pi/agent/auth.json")
				require.False(t, ok, "executor mode must leave authentication to the image")
			} else {
				require.Len(t, entries, 5,
					"managed mode must deliver the helper, session dir, auth.json, and both bundle files: %v", entries)
				_, ok = entryByName(entries, "root/.pi/")
				require.True(t, ok, "managed mode must create the session directory: %v", entries)
				auth, ok := entryByName(entries, "root/.pi/agent/auth.json")
				require.True(t, ok, "managed mode must seed auth.json into the session directory: %v", entries)
				require.Equal(t, files["auth.json"], auth.body)
				require.Equal(t, int64(credentialFileMode), auth.mode)
			}

			for _, name := range []string{"settings.json", "models.json"} {
				entry, ok := entryByName(entries, "root/.pi/agent/"+name)
				require.True(t, ok, "%s missing from the agent directory; entries = %v", name, entries)
				require.Equal(t, files[name], entry.body)
				require.Equal(t, int64(portableConfigFileMode), entry.mode)
			}
		})
	}

	t.Run("empty selection", func(t *testing.T) {
		writer := &recordingArchiveWriter{}
		inputs := newRemoteInputsForTest(t, writer)

		require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-pi", ContainerConfig{
			AgentConfig: agents.NewPiACP(),
			InstanceID:  "0123456789abcdef",
		}))

		entries := writer.entries(t)
		require.Len(t, entries, 3,
			"no bundle selected: the helper, session dir, and auth.json only: %v", entries)
		_, ok := entryByName(entries, "usr/local/bin/agentctl")
		require.True(t, ok)
		_, ok = entryByName(entries, "root/.pi/")
		require.True(t, ok)
		_, ok = entryByName(entries, "root/.pi/agent/auth.json")
		require.True(t, ok)
	})
}

// piWithoutSessionTarget keeps the empty-target bundle path covered now that
// Pi declares a container session target. No shipped agent has an empty target.
type piWithoutSessionTarget struct {
	*agents.PiACP
}

func (a piWithoutSessionTarget) Runtime() *agents.RuntimeConfig {
	runtime := a.PiACP.Runtime()
	runtime.SessionConfig.SessionDirTarget = ""
	return runtime
}

// TestRemoteInputsDeliverBundlesWithoutSessionTarget is the regression guard
// for the empty-target case: launch delivery must still copy the selected
// pi.config bundle under the default container home without creating a session
// directory or copying authentication files.
func TestRemoteInputsDeliverBundlesWithoutSessionTarget(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	piDir := filepath.Join(home, ".pi", "agent")
	require.NoError(t, os.MkdirAll(piDir, 0o755))
	files := map[string]string{
		"settings.json": `{"theme":"dark"}`,
		"models.json":   `{"providers":{"custom":{"apiKey":"env:CUSTOM_KEY"}}}`,
		"auth.json":     `{"anthropic":{"type":"oauth"}}`,
	}
	for name, body := range files {
		require.NoError(t, os.WriteFile(filepath.Join(piDir, name), []byte(body), 0o600))
	}
	agent := piWithoutSessionTarget{PiACP: agents.NewPiACP()}

	for _, mode := range []struct {
		name string
		auth authmode.Mode
	}{
		{name: "managed", auth: authmode.Managed},
		{name: "executor", auth: authmode.Executor},
	} {
		t.Run(mode.name, func(t *testing.T) {
			writer := &recordingArchiveWriter{}
			inputs := newRemoteInputsForTest(t, writer)

			require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-pi", ContainerConfig{
				AgentConfig:             agent,
				AgentAuthMode:           mode.auth,
				ExecutorProfileResolved: true,
				ExecutorProfileConfig: map[string]string{
					MetadataKeyAgentConfigBundles: `["pi.config"]`,
				},
				InstanceID: "0123456789abcdef",
			}))

			entries := writer.entries(t)
			_, ok := entryByName(entries, "usr/local/bin/agentctl")
			require.True(t, ok, "helper missing from %v", entries)
			require.Len(t, entries, 3,
				"archive must carry only the helper and the two selected Pi files: %v", entries)

			for _, name := range []string{"settings.json", "models.json"} {
				entry, ok := entryByName(entries, "root/.pi/agent/"+name)
				require.True(t, ok, "%s missing from the default container home; entries = %v", name, entries)
				require.Equal(t, files[name], entry.body)
				require.Equal(t, int64(portableConfigFileMode), entry.mode)
			}
			_, ok = entryByName(entries, "root/.pi/agent/auth.json")
			require.False(t, ok, "auth.json must not travel with the pi.config bundle")
			_, ok = entryByName(entries, "root/.pi/")
			require.False(t, ok, "an empty session target must not create a session directory")
		})
	}
}

// TestRemoteInputsRequireAuthorizedProfileBundles keeps caller-writable task
// metadata from selecting service-owned configuration. Only the saved,
// authorized executor profile selection is copied, through the same container
// config builder a launch uses.
func TestRemoteInputsRequireAuthorizedProfileBundles(t *testing.T) {
	for _, tc := range []struct {
		name       string
		resolved   bool
		profile    map[string]string
		metadata   string
		wantConfig bool
	}{
		{
			name:     "unresolved profile ignores task metadata",
			metadata: `["pi.config"]`,
		},
		{
			name:     "resolved empty selection ignores task metadata",
			resolved: true,
			profile:  map[string]string{},
			metadata: `["pi.config"]`,
		},
		{
			name:       "saved selection copies the bundle",
			resolved:   true,
			profile:    map[string]string{MetadataKeyAgentConfigBundles: `["pi.config"]`},
			metadata:   `[]`,
			wantConfig: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			writeFile(t, home, ".pi/agent/settings.json", []byte(`{"theme":"dark"}`))
			writeFile(t, home, ".pi/agent/models.json", []byte(`{"providers":{}}`))

			cfg, err := buildDockerContainerConfig(&ExecutorCreateRequest{
				AgentConfig:             agents.NewPiACP(),
				ExecutorProfileResolved: tc.resolved,
				ExecutorProfileConfig:   tc.profile,
				InstanceID:              "0123456789abcdef",
				Metadata: map[string]interface{}{
					MetadataKeyAgentConfigBundles: tc.metadata,
				},
			}, "remote_docker")
			require.NoError(t, err)

			writer := &recordingArchiveWriter{}
			inputs := newRemoteInputsForTest(t, writer)
			require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-pi", cfg))

			entries := writer.entries(t)
			_, hasSettings := entryByName(entries, "root/.pi/agent/settings.json")
			_, hasModels := entryByName(entries, "root/.pi/agent/models.json")
			require.Equal(t, tc.wantConfig, hasSettings,
				"settings.json presence = %v, want %v; entries = %v", hasSettings, tc.wantConfig, entries)
			require.Equal(t, tc.wantConfig, hasModels,
				"models.json presence = %v, want %v; entries = %v", hasModels, tc.wantConfig, entries)
		})
	}
}

// TestRemoteInputsScopeBundlesToTheLaunchedAgent covers a shared executor
// profile that stores selections for every agent row. Only the launched
// agent's bundle is copied, and a missing file in it still warns.
func TestRemoteInputsScopeBundlesToTheLaunchedAgent(t *testing.T) {
	for _, tc := range []struct {
		name        string
		bundles     string
		omitModels  bool
		wantPi      bool
		wantWarning bool
	}{
		{
			name:    "another agent's bundle is ignored",
			bundles: `["codex.config"]`,
		},
		{
			name:    "pi bundle is copied with another agent's selection",
			bundles: `["codex.config","pi.config"]`,
			wantPi:  true,
		},
		{
			name:        "missing pi file still warns",
			bundles:     `["codex.config","pi.config"]`,
			omitModels:  true,
			wantPi:      true,
			wantWarning: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			writeFile(t, home, ".pi/agent/settings.json", []byte(`{"theme":"dark"}`))
			if !tc.omitModels {
				writeFile(t, home, ".pi/agent/models.json", []byte(`{"providers":{}}`))
			}
			writeFile(t, home, ".codex/config.toml", []byte(`model = "gpt"`))

			var steps []PrepareStep
			writer := &recordingArchiveWriter{}
			inputs := newRemoteInputsForTest(t, writer)
			require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-pi", ContainerConfig{
				AgentConfig:             agents.NewPiACP(),
				ExecutorProfileResolved: true,
				ExecutorProfileConfig:   map[string]string{MetadataKeyAgentConfigBundles: tc.bundles},
				InstanceID:              "0123456789abcdef",
				OnProgress: func(step PrepareStep, _, _ int) {
					steps = append(steps, step)
				},
			}))

			entries := writer.entries(t)
			_, hasSettings := entryByName(entries, "root/.pi/agent/settings.json")
			require.Equal(t, tc.wantPi, hasSettings,
				"settings.json presence = %v, want %v; entries = %v", hasSettings, tc.wantPi, entries)
			_, hasCodex := entryByName(entries, "root/.codex/config.toml")
			require.False(t, hasCodex, "another agent's bundle must not be copied: %v", entries)
			if tc.wantWarning {
				require.Len(t, steps, 1, "missing file must still warn")
				require.Contains(t, steps[0].Warning, "source_missing")
				return
			}
			require.Empty(t, steps, "another agent's selection must not produce a warning")
		})
	}
}

// TestRemoteInputsNeverNameTheRemoteHome is the regression guard for the
// defect this capability fixes: nothing addressed at the remote user's home
// may appear in what the runtime delivers.
func TestRemoteInputsNeverNameTheRemoteHome(t *testing.T) {
	agent := seedLocalCredential(t, "x")
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)

	require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-1", ContainerConfig{
		AgentConfig: agent,
		InstanceID:  "0123456789abcdef",
	}))

	for _, entry := range writer.entries(t) {
		require.NotContains(t, entry.name, ".kandev/agent-sessions",
			"an entry still addresses the remote host's Kandev home")
		require.NotContains(t, entry.name, ".kandev/bin",
			"an entry still addresses the remote host's Kandev home")
	}
}

// TestRemoteInputsCreateTheSessionDirWithNoCredentials keeps an agent that
// declares a session directory but seeds nothing from starting without it.
func TestRemoteInputsCreateTheSessionDirWithNoCredentials(t *testing.T) {
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)

	agent := agents.NewCodexACP()
	require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-1", ContainerConfig{
		AgentConfig: agent,
		InstanceID:  "0123456789abcdef",
	}))

	target := strings.TrimPrefix(NewCommandBuilder().GetSessionDirTarget(agent), "/") + "/"
	_, ok := entryByName(writer.entries(t), target)
	require.True(t, ok, "session dir %q missing from %v", target, writer.entries(t))
}

// TestRemoteInputsFailWhenTheHelperCannotBeResolved keeps a launch from
// producing a container with no agentctl in it.
func TestRemoteInputsFailWhenTheHelperCannotBeResolved(t *testing.T) {
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)
	inputs.resolveAgentctl = func(SSHRemotePlatform) ([]byte, error) {
		return nil, errors.New("no linux/amd64 agentctl in the build tree")
	}

	err := inputs.DeliverLaunchInputs(context.Background(), "cid-1", ContainerConfig{
		AgentConfig: agents.NewCodexACP(),
		InstanceID:  "0123456789abcdef",
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "agentctl")
	require.Empty(t, writer.calls, "nothing is delivered when the helper is missing")
}

// TestRemoteInputsTolerateACredentialFailure matches the local Docker path:
// some agents authenticate from the environment or their setup script, so a
// missing credential file must not abort the launch.
func TestRemoteInputsTolerateACredentialFailure(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // the declared credential file does not exist
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)

	err := inputs.DeliverLaunchInputs(context.Background(), "cid-1", ContainerConfig{
		AgentConfig: newCredentialAgent(".credential-agent/creds.json"),
		InstanceID:  "0123456789abcdef",
	})

	require.NoError(t, err, "a credential failure is a warning, not a launch failure")
	_, ok := entryByName(writer.entries(t), "usr/local/bin/agentctl")
	require.True(t, ok, "the helper is still delivered")
}

// TestRemoteInputsRedeliverOnlyHelpersOnResume keeps a preserved container off
// a stale helper after a backend upgrade, without overwriting the session
// directory the container already holds.
func TestRemoteInputsRedeliverOnlyHelpersOnResume(t *testing.T) {
	agent := seedLocalCredential(t, `{"token":"local"}`)
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)

	require.NoError(t, inputs.DeliverHelpers(context.Background(), "cid-9"))

	entries := writer.entries(t)
	_, ok := entryByName(entries, "usr/local/bin/agentctl")
	require.True(t, ok, "the helper must be re-delivered on resume")

	target := strings.TrimPrefix(NewCommandBuilder().GetSessionDirTarget(agent), "/")
	for _, entry := range entries {
		require.False(t, strings.HasPrefix(entry.name, target),
			"resume re-seeded %q into a container that already holds it", entry.name)
	}
}

// TestRemoteInputsSelectTheProbedPlatform fixes the Docker executor's
// unconditional linux/amd64 choice, which is invisible against a local amd64
// daemon and fatal against an arm64 remote.
func TestRemoteInputsSelectTheProbedPlatform(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			writer := &recordingArchiveWriter{}
			inputs := newRemoteContainerInputs(writer, SSHRemotePlatform{GOOS: "linux", GOARCH: arch},
				NewCommandBuilder(), newTestLogger())
			var got SSHRemotePlatform
			inputs.resolveAgentctl = func(p SSHRemotePlatform) ([]byte, error) {
				got = p
				return []byte("ELF"), nil
			}
			inputs.resolveMockAgentBinary = func() (string, error) { return "", nil }

			require.NoError(t, inputs.DeliverHelpers(context.Background(), "cid-1"))
			require.Equal(t, arch, got.GOARCH)
		})
	}
}

// TestRemoteHostFilesRejectAnUnsupportedPlatformBeforeCreate keeps the failure
// ahead of container creation, so an unsupported remote names its own cause
// instead of leaving a container that cannot run its helper.
func TestRemoteHostFilesRejectAnUnsupportedPlatformBeforeCreate(t *testing.T) {
	provider := newRemoteContainerHostFiles(SSHRemotePlatform{GOOS: "plan9", GOARCH: "mips"})
	_, err := provider.AgentctlBinary()
	require.Error(t, err)
}

// TestRemoteInputsDeliverTheMockAgent covers the E2E path. The binary lives in
// the backend's build tree, so the remote daemon cannot mount it.
func TestRemoteInputsDeliverTheMockAgent(t *testing.T) {
	mockPath := filepath.Join(t.TempDir(), "mock-agent")
	require.NoError(t, os.WriteFile(mockPath, []byte("MOCK-ELF"), 0o755))

	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)
	inputs.resolveMockAgentBinary = func() (string, error) { return mockPath, nil }

	require.NoError(t, inputs.DeliverHelpers(context.Background(), "cid-1"))

	entry, ok := entryByName(writer.entries(t), "usr/local/bin/mock-agent")
	require.True(t, ok, "mock agent missing from %v", writer.entries(t))
	require.Equal(t, "MOCK-ELF", entry.body)
	require.Equal(t, int64(0o755), entry.mode)
}

// TestRemoteReconnectDelegateRedeliversTheHelper is the wiring that keeps a
// resumed container off a stale helper. Without it the delegate restarts the
// container with whatever agentctl it was created with.
func TestRemoteReconnectDelegateRedeliversTheHelper(t *testing.T) {
	exec := NewRemoteDockerExecutor(dialerTestLogger(t))
	writer := &recordingArchiveWriter{}
	session := &remoteDockerSession{inputs: newRemoteInputsForTest(t, writer)}

	delegate := exec.reconnectDelegate(session)
	require.NotNil(t, delegate.beforeContainerStart,
		"a resumed remote container restarts without its helper being refreshed")

	require.NoError(t, delegate.beforeContainerStart(context.Background(), "cid-7"))
	_, ok := entryByName(writer.entries(t), "usr/local/bin/agentctl")
	require.True(t, ok)
}

// TestLocalReconnectDelegateHasNoRedelivery keeps the local Docker path on the
// daemon calls it already made: its helper is a bind mount, already current.
func TestLocalReconnectDelegateHasNoRedelivery(t *testing.T) {
	require.Nil(t, (&DockerExecutor{logger: newTestLogger()}).beforeContainerStart)
}

func TestExecutorModeRemoteInputsDeliverBundlesWithoutAuth(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".codex"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model = 'test'\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".codex", "auth.json"), []byte(`{"token":"managed"}`), 0o600))
	agent := agents.NewCodexACP()
	writer := &recordingArchiveWriter{}
	inputs := newRemoteInputsForTest(t, writer)

	require.NoError(t, inputs.DeliverLaunchInputs(context.Background(), "cid-1", ContainerConfig{
		AgentConfig:             agent,
		AgentAuthMode:           authmode.Executor,
		ExecutorProfileResolved: true,
		ExecutorProfileConfig: map[string]string{
			"agent_config_bundles": `["codex.config"]`,
		},
		InstanceID: "0123456789abcdef",
		Metadata: map[string]interface{}{
			"remote_credentials": `["agent:codex-acp:files:0"]`,
		},
	}))

	entries := writer.entries(t)
	_, ok := entryByName(entries, "usr/local/bin/agentctl")
	require.True(t, ok, "helper must still be delivered")
	bundle, ok := entryByName(entries, "root/.codex/config.toml")
	require.True(t, ok, "selected non-auth bundle missing: %v", entries)
	require.Contains(t, bundle.body, "model")
	_, ok = entryByName(entries, "root/.codex/auth.json")
	require.False(t, ok, "executor mode must not deliver auth files")
}
