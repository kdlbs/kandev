package plugins

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/store"
)

func TestSSONativeStartupPinUsesOnlyAdmittedBytesAfterRecovery(t *testing.T) {
	cfg, staged := storedNativeFixture(t)
	cfg.Auth.NativePluginApprovals = []string{staged.PackageSHA256}
	base := filepath.Join(staged.InstallPath, "server", "plugin")
	original, err := os.ReadFile(base)
	require.NoError(t, err)
	svc := openNativeTrustService(t, cfg)
	record, err := svc.Get(staged.ID)
	require.NoError(t, err)
	require.Equal(t, StatusActive, record.Status)
	require.NotEqual(t, staged.InstallPath, record.InstallPath)
	require.Equal(t, staged.PackageSHA256, record.NativeRevision)
	sealed := filepath.Join(record.InstallPath, "server", "plugin")
	require.NoError(t, os.WriteFile(base, []byte("changed staging fixture"), 0o755))
	reopened, err := openNativeTrustService(t, cfg).Get(staged.ID)
	require.NoError(t, err)
	require.Equal(t, record.InstallPath, reopened.InstallPath)
	contents, err := os.ReadFile(sealed)
	require.NoError(t, err)
	require.Equal(t, original, contents)

	// A healthy old staging tree must not hide a missing admitted revision.
	require.NoError(t, os.WriteFile(base, original, 0o755))
	require.NoError(t, os.Remove(sealed))
	recovered, err := openNativeTrustService(t, cfg).Get(staged.ID)
	require.NoError(t, err)
	require.True(t, recovered.Quarantined)
	require.Empty(t, recovered.InstallPath)
}

func TestSSONativeOperatorApprovalChecksDisplayedRevision(t *testing.T) {
	cfg, staged := storedNativeFixture(t)
	svc := openNativeTrustService(t, cfg)
	runtime := newFakeRuntime()
	svc.SetRuntime(runtime)
	record, err := svc.Get(staged.ID)
	require.NoError(t, err)
	require.True(t, record.Quarantined)
	settings := "/api/plugins/" + record.ID + "/approve-native"
	orgAdmin := registerPluginRoutesWithIdentity(t, svc, authn.Identity{UserID: "tenant-admin", Role: authn.RoleAdmin})
	operator := registerPluginRoutesWithIdentity(t, svc, authn.Identity{UserID: "operator", Role: authn.RoleGuest, Instance: true})
	body := func(revision string) string {
		data, err := json.Marshal(map[string]string{"package_sha256": record.PackageSHA256, "installation_revision": revision})
		require.NoError(t, err)
		return string(data)
	}
	headers := map[string]string{"Content-Type": "application/json"}
	denied := doRequest(orgAdmin, http.MethodPost, settings, body(record.AgentToolPolicyVersion), headers)
	require.Equal(t, http.StatusForbidden, denied.Code)
	stale := doRequest(operator, http.MethodPost, settings, body("older-installed-revision"), headers)
	require.Equal(t, http.StatusConflict, stale.Code)
	require.Zero(t, runtime.startCallCount(record.ID))
	approved := doRequest(operator, http.MethodPost, settings, body(record.AgentToolPolicyVersion), headers)
	require.Equal(t, http.StatusOK, approved.Code, approved.Body.String())
	require.Equal(t, 1, runtime.startCallCount(record.ID))
	reloaded, err := openNativeTrustService(t, cfg).Get(staged.ID)
	require.NoError(t, err)
	require.Equal(t, StatusActive, reloaded.Status)
	require.False(t, reloaded.Quarantined)
}

func TestSSONativeUnapprovedReplacementDoesNotStopInstalledRevision(t *testing.T) {
	cfg, staged := storedNativeFixture(t)
	cfg.Auth.NativePluginApprovals = []string{staged.PackageSHA256}
	svc := openNativeTrustService(t, cfg)
	runtime := newFakeRuntime()
	svc.SetRuntime(runtime)
	svc.StartActivePlugins(t.Context())
	require.True(t, runtime.Running(staged.ID))

	_, err := svc.Install(t.Context(), testPackage(t, staged.ID, "1.1.0", true))
	require.ErrorIs(t, err, ErrNativeApprovalRequired)
	require.True(t, runtime.Running(staged.ID))
	require.Equal(t, 1, runtime.startCallCount(staged.ID))
	record, err := svc.Get(staged.ID)
	require.NoError(t, err)
	require.Equal(t, staged.Version, record.Version)
	require.Equal(t, staged.PackageSHA256, record.NativeRevision)
}

func storedNativeFixture(t *testing.T) (*config.Config, *store.Record) {
	t.Helper()
	cfg := &config.Config{HomeDir: t.TempDir(), Features: config.FeaturesConfig{Auth: true, MultiTenancy: true}}
	dir := filepath.Join(cfg.HomeDir, pluginsSubdir)
	result, err := pkgtar.Install(testPackage(t, "kandev-plugin-fixture", "1.0.0", false), dir)
	require.NoError(t, err)
	record := &store.Record{
		Manifest: *result.Manifest, Status: StatusActive, InstallPath: result.InstallPath,
		PackageSHA256: result.PackageSHA256, ChecksumsSHA256: result.ChecksumsSHA256,
	}
	require.NoError(t, store.NewFSStore(dir).Save(record))
	return cfg, record
}

func openNativeTrustService(t *testing.T, cfg *config.Config) *Service {
	t.Helper()
	svc, cleanup, err := Provide(cfg, newTestPool(t), newFakeSecretRevealer(), nil, testLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, cleanup()) })
	return svc
}
