package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

type loadedFixtureProcess struct {
	fakeSpawnedProcess
	identity LoadedIdentity
	remote   *pluginsdk.RemotePlugin
}

func (p *loadedFixtureProcess) LoadedIdentity() LoadedIdentity  { return p.identity }
func (p *loadedFixtureProcess) Remote() *pluginsdk.RemotePlugin { return p.remote }

func TestManagerLoadedIdentityAdvancesAcrossRestart(t *testing.T) {
	m := NewManager(t.TempDir(), nil, testLogger(t))
	t.Cleanup(m.StopAll)
	var spawns atomic.Int32
	digest := "sha256:" + strings.Repeat("a", 64)
	remote := &pluginsdk.RemotePlugin{}
	spawn := func() (spawnedProcess, error) {
		generation := uint64(spawns.Add(1))
		return &loadedFixtureProcess{identity: LoadedIdentity{
			PluginID: "loaded-plugin", Generation: generation, PackageDigest: digest,
		}, remote: remote}, nil
	}
	require.NoError(t, m.startProcess("loaded-plugin", spawn))
	first, ok := m.LoadedIdentity("loaded-plugin")
	require.True(t, ok)
	require.Equal(t, uint64(1), first.Generation)
	require.Equal(t, digest, first.PackageDigest)

	m.mu.Lock()
	process := m.processes["loaded-plugin"]
	m.mu.Unlock()
	process.maxRestartAttempts = 1
	process.restartBackoff = []time.Duration{0}
	require.False(t, process.handleFailureAndRestart(errors.New("probe failure")))
	restarted, ok := m.LoadedIdentity("loaded-plugin")
	require.True(t, ok)
	require.Equal(t, uint64(2), restarted.Generation)
	require.Equal(t, first.PackageDigest, restarted.PackageDigest)

	m.Stop("loaded-plugin")
	_, ok = m.LoadedIdentity("loaded-plugin")
	require.False(t, ok)
	_, ok = m.LoadedIdentity("missing-plugin")
	require.False(t, ok)
}

func TestManagerRemoteWithIdentityUsesOneCurrentProcess(t *testing.T) {
	manager := NewManager(t.TempDir(), nil, testLogger(t))
	t.Cleanup(manager.StopAll)
	remote := &pluginsdk.RemotePlugin{}
	digest := "sha256:" + strings.Repeat("b", 64)
	require.NoError(t, manager.startProcess("loaded-plugin", func() (spawnedProcess, error) {
		return &loadedFixtureProcess{
			identity: LoadedIdentity{PluginID: "loaded-plugin", Generation: 1, PackageDigest: digest},
			remote:   remote,
		}, nil
	}))

	gotRemote, identity, ok := manager.RemoteWithIdentity("loaded-plugin")
	require.True(t, ok)
	require.Same(t, remote, gotRemote)
	require.Equal(t, LoadedIdentity{PluginID: "loaded-plugin", Generation: 1, PackageDigest: digest}, identity)

	manager.mu.Lock()
	process := manager.processes["loaded-plugin"]
	manager.mu.Unlock()
	process.mu.Lock()
	current := process.current.(*loadedFixtureProcess)
	process.mu.Unlock()
	current.mu.Lock()
	current.exited = true
	current.mu.Unlock()
	gotRemote, identity, ok = manager.RemoteWithIdentity("loaded-plugin")
	require.False(t, ok)
	require.Nil(t, gotRemote)
	require.Empty(t, identity)
}

func TestVerifySpawnedPackageDigestRequiresUnchangedPostSpawnBytes(t *testing.T) {
	installPath := t.TempDir()
	packageFile := filepath.Join(installPath, "server", "plugin")
	require.NoError(t, os.MkdirAll(filepath.Dir(packageFile), 0o755))
	require.NoError(t, os.WriteFile(packageFile, []byte("approved bytes"), 0o755))
	approved, err := pkgtar.DigestTree(installPath)
	require.NoError(t, err)
	require.NoError(t, verifySpawnedPackageDigest("auth-v2", installPath, approved))

	require.NoError(t, os.WriteFile(packageFile, []byte("replacement bytes"), 0o755))
	require.Error(t, verifySpawnedPackageDigest("auth-v2", installPath, approved))
}

func TestManagerHashesOnlyExplicitAuthV2Packages(t *testing.T) {
	for _, tc := range []struct {
		name       string
		auth       bool
		contract   int
		wantStart  bool
		wantLoaded bool
	}{
		{name: "legacy auth package", auth: true, wantStart: true},
		{name: "explicit auth v2 package", auth: true, contract: manifest.AuthContractV2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := buildFixtureRecord(t, "identity-"+strings.ReplaceAll(tc.name, " ", "-"))
			record.Capabilities.Auth = tc.auth
			record.AuthContract = tc.contract
			addUnrelatedPackageSymlink(t, record.InstallPath)

			manager := NewManager(t.TempDir(), nil, testLogger(t))
			t.Cleanup(manager.StopAll)
			err := manager.Start(context.Background(), record, func(string) pluginsdk.Host { return newFakeHost() })
			if tc.wantStart {
				require.NoError(t, err)
				require.True(t, manager.Running(record.ID))
			} else {
				require.Error(t, err, "v2 startup must fail closed when loaded bytes cannot be digested")
				require.False(t, manager.Running(record.ID))
			}
			_, loaded := manager.LoadedIdentity(record.ID)
			require.Equal(t, tc.wantLoaded, loaded)
		})
	}
}

func addUnrelatedPackageSymlink(t *testing.T, installPath string) {
	t.Helper()
	target := filepath.Join(installPath, "unrelated-target")
	link := filepath.Join(installPath, "unrelated-link")
	require.NoError(t, os.WriteFile(target, []byte("package metadata"), 0o600))
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation is unavailable: %v", err)
	}
}
