package backendapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	"github.com/kandev/kandev/internal/secrets"
)

const sso06PluginID = "kandev-plugin-oidc"

type sso06FixtureFactory func(*testing.T, string) *sso06Fixture

type sso06PluginLiveSource struct {
	service       *plugins.Service
	packageDigest string
}

func (s sso06PluginLiveSource) SSOConfigDigest(pluginID string) (string, error) {
	return s.service.SSOConfigDigest(pluginID)
}

func (s sso06PluginLiveSource) SSOV2PackageDigest(string) (string, error) {
	return s.packageDigest, nil
}

func (s sso06PluginLiveSource) SSOConfigSecretRef(pluginID, field string) (string, error) {
	return s.service.SSOConfigSecretRef(pluginID, field)
}

type sso06PluginVault struct{ store secrets.SecretStore }

func (v sso06PluginVault) Reveal(ctx context.Context, ref string) (string, error) {
	return v.store.Reveal(ctx, ref)
}

func (v sso06PluginVault) Set(ctx context.Context, id, name, value string) error {
	_, err := v.store.Get(ctx, id)
	if errors.Is(err, secrets.ErrNotFound) {
		return v.store.Create(ctx, &secrets.SecretWithValue{
			Secret: secrets.Secret{ID: id, Name: name, Scope: secrets.ScopeGlobal}, Value: value,
		})
	}
	if err != nil {
		return err
	}
	return v.store.Update(ctx, id, &secrets.UpdateSecretRequest{Name: &name, Value: &value})
}

func (v sso06PluginVault) Delete(ctx context.Context, id string) error {
	return v.store.Delete(ctx, id)
}

func (v sso06PluginVault) ListIDs(ctx context.Context) ([]string, error) {
	items, err := v.store.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids, nil
}

type sso06Fixture struct {
	refresh       *refreshFixture
	pluginService *plugins.Service
	vault         sso06PluginVault
	secretStore   *sso06RevisionStore
	secretRef     string
}

type sso06RevisionStore struct {
	secrets.ValueRevisionReader
	store secrets.SecretStore
}

func (s *sso06RevisionStore) set(ctx context.Context, id, value string) error {
	name := id
	return (sso06PluginVault{store: s.store}).Set(ctx, id, name, value)
}

func (s *sso06RevisionStore) delete(ctx context.Context, id string) error {
	return s.store.Delete(ctx, id)
}

func newSSO06Fixture(t *testing.T, engine string) *sso06Fixture {
	return newSSO06FixtureWithArchive(t, engine, nil)
}

func newSSO06FixtureWithArchive(t *testing.T, engine string, archive []byte) *sso06Fixture {
	t.Helper()
	f := newRefreshFixture(t, engine, true)
	key, err := secrets.NewMasterKeyProvider(t.TempDir())
	if err != nil {
		t.Fatalf("secret master key: %v", err)
	}
	secretStore, closeSecrets, err := secrets.Provide(f.db, f.db, key)
	if err != nil {
		t.Fatalf("secret store: %v", err)
	}
	t.Cleanup(func() {
		if err := closeSecrets(); err != nil {
			t.Errorf("close secret store: %v", err)
		}
	})

	configStore := pluginstore.NewFSStore(t.TempDir())
	pluginService := plugins.NewService(configStore, plugins.NewRegistry(), nil, newTestLogger())
	pluginService.SetKandevVersion(plugins.DevKandevVersion)
	if err := pluginService.SetPluginsDir(t.TempDir()); err != nil {
		t.Fatalf("plugin directory: %v", err)
	}
	vault := sso06PluginVault{store: secretStore}
	pluginService.SetSecrets(vault)
	t.Cleanup(func() { _ = pluginService.Close() })
	var installed *pluginstore.Record
	if len(archive) == 0 {
		installed, err = pluginService.Install(f.ctx, sso06Package(t))
	} else {
		err = installVerifiedArchiveBuffer(bytes.NewReader(archive), sso06PinnedArchiveBytes, sso06PinnedArchiveSHA256,
			func(reader io.Reader) error {
				var installErr error
				installed, installErr = pluginService.Install(f.ctx, reader)
				return installErr
			})
	}
	if err != nil {
		t.Fatalf("install fixture plugin: %v", err)
	}
	config := map[string]any{"client_secret": "synthetic-client-secret"}
	if len(archive) > 0 {
		config = sso06ActualPackageConfig("synthetic-client-secret")
	}
	if err := pluginService.UpdateConfig(f.ctx, sso06PluginID, config); err != nil {
		t.Fatalf("persist plugin client secret: %v", err)
	}
	packageDigest, err := pkgtar.DigestTree(installed.InstallPath)
	if err != nil {
		t.Fatalf("installed package digest: %v", err)
	}
	secretRef, err := pluginService.SSOConfigSecretRef(sso06PluginID, "client_secret")
	if err != nil {
		t.Fatalf("read configured plugin secret ref: %v", err)
	}
	if err := vault.Set(f.ctx, "unrelated-slot", "unrelated", "synthetic-unrelated-secret"); err != nil {
		t.Fatalf("persist unrelated populated slot: %v", err)
	}
	revisions := &sso06RevisionStore{ValueRevisionReader: secretStore, store: secretStore}
	values, err := revisions.ValueRevisions(f.ctx, []string{secretRef})
	if err != nil || values[secretRef] == "" || values[secretRef] == secrets.MissingValueRevision {
		t.Fatalf("configured secret revision = %q err=%v", values[secretRef], err)
	}
	digest, err := pluginService.SSOConfigDigest(sso06PluginID)
	if err != nil {
		t.Fatalf("plugin config digest: %v", err)
	}
	source := sso06PluginLiveSource{
		service: pluginService, packageDigest: packageDigest,
	}
	f.liveDigest, f.liveSlot, f.livePackageDigest = digest, values[secretRef], packageDigest
	f.auth.SetSSOBindingLiveConfig(buildSSOBindingLiveConfig(source, revisions))
	return &sso06Fixture{
		refresh: f, pluginService: pluginService, vault: vault, secretStore: revisions, secretRef: secretRef,
	}
}

func sso06Package(t *testing.T) *bytes.Buffer {
	t.Helper()
	manifest := fmt.Sprintf(`
id: %s
api_version: 1
version: 0.1.0
display_name: OIDC managed slot fixture
config_schema:
  type: object
  required: [client_secret]
  properties:
    client_secret:
      type: string
      secret: true
runtime:
  type: binary
  executables:
    %s: server/plugin
`, sso06PluginID, runtime.GOOS+"-"+runtime.GOARCH)
	var archive bytes.Buffer
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(manifest),
		"server/plugin": []byte("#!/bin/sh\nexit 0\n"),
	}); err != nil {
		t.Fatalf("build fixture plugin: %v", err)
	}
	return &archive
}

func sso06ActualPackageConfig(clientSecret string) map[string]any {
	return map[string]any{
		"issuer": "https://idp.example.invalid", "client_id": "sso06-fixture-client",
		"client_secret": clientSecret, "extra_scopes": "", "group_source": "id_token",
		"group_coverage_confirmed": true,
	}
}

func (f *sso06Fixture) seedBinding(rules []store.SSORoleRule) {
	f.refresh.seedBinding(rules)
	f.refresh.exec(`UPDATE auth_sso_bindings SET plugin_id = ?, client_secret_ref = ?, package_digest = ? WHERE id = ?`,
		sso06PluginID, f.secretRef, f.refresh.livePackageDigest, f.refresh.binding.ID)
	f.refresh.binding = f.refresh.reloadBinding()
	f.refresh.units.SetBindingApprovalChecker(func(ctx context.Context, approval orgunit.ManagedBindingApproval) bool {
		return f.refresh.auth.SSOBindingLiveApproved(ctx, approval.BindingID, approval.PluginID,
			approval.ClientSecretRef, approval.PackageDigest, approval.ConfigSHA256, approval.ApprovedDigest,
			approval.SlotRevision, approval.BindingRevision)
	})
}

func (f *sso06Fixture) prepareManagedAccess() *refreshFixture {
	return f.prepareManagedAccessWithRules([]store.SSORoleRule{
		{ID: "rule-team", Group: "team", Role: "maintainer", UnitID: f.refresh.shared.ID},
	}, "team")
}

func (f *sso06Fixture) prepareManagedAccessWithRules(rules []store.SSORoleRule, groups ...string) *refreshFixture {
	refresh := f.refresh
	refresh.createUser("owner", refresh.orgA.ID, "admin", "active")
	refresh.createWorkspace("ws-shared", "owner", refresh.orgA.ID, refresh.shared.ID)
	refresh.createWorkspace("ws-child", "owner", refresh.orgA.ID, refresh.child.ID)
	refresh.createWorkspace("ws-manual", "owner", refresh.orgA.ID, refresh.sibling.ID)
	f.seedBinding(rules)
	refresh.adapter.assertion.Groups = groups
	revision := f.suspendBinding()
	if _, err := refresh.auth.ReapproveSSOBinding(refresh.ctx, refresh.adminIdentity,
		"adminpass123", refresh.binding.ID, revision); err != nil {
		refresh.t.Fatalf("locally reapprove configured plugin slot: %v", err)
	}
	refresh.reloadBinding()
	return refresh
}

func (f *sso06Fixture) signInIdentity(code string) (authn.Identity, string) {
	f.refresh.t.Helper()
	result := f.refresh.mustSignIn("", code)
	identity, ok, err := f.refresh.auth.ResolveSessionToken(f.refresh.ctx, result.SessionToken, "127.0.0.1")
	if err != nil || !ok {
		f.refresh.t.Fatalf("resolve typed sign-in: ok=%v err=%v", ok, err)
	}
	return identity, result.SessionToken
}

func (f *sso06Fixture) setManualViewer(userID string) {
	f.refresh.t.Helper()
	if err := f.refresh.units.Store().SetMember(f.refresh.ctx, &orgunit.Member{
		UnitID: f.refresh.sibling.ID, UserID: userID, Role: "viewer", AddedBy: "manual-control",
	}); err != nil {
		f.refresh.t.Fatalf("seed independent manual viewer: %v", err)
	}
}

func assertManagedAccessRevoked(t *testing.T, f *refreshFixture, identity authn.Identity) {
	t.Helper()
	if role, err := f.units.InheritedRoleForWorkspace(f.ctx, identity.UserID, f.shared.ID, f.orgA.ID); err != nil || role != "" {
		t.Fatalf("shared inherited role after invalid approval = %q err=%v", role, err)
	}
	roles, err := f.units.InheritedRolesForWorkspaces(f.ctx, identity.UserID,
		[]string{"ws-shared", "ws-child"}, []string{f.shared.ID, f.child.ID}, []string{f.orgA.ID, f.orgA.ID})
	if err != nil || roles["ws-shared"] != "" || roles["ws-child"] != "" {
		t.Fatalf("bulk roles after invalid approval = %v err=%v", roles, err)
	}
	userRoles, err := f.units.Store().UserRoles(f.ctx, identity.UserID)
	if err != nil || userRoles[f.shared.ID] != "" || userRoles[f.child.ID] != "" {
		t.Fatalf("user roles after invalid approval = %v err=%v", userRoles, err)
	}
	members, err := f.units.Store().ListMembers(f.ctx, f.shared.ID)
	if err != nil {
		t.Fatalf("list members after invalid approval: %v", err)
	}
	for _, member := range members {
		if member.UserID == identity.UserID {
			t.Fatalf("stale effective member after invalid approval: %+v", member)
		}
	}
	access, err := f.units.Store().ListUnitMemberAccess(f.ctx, f.shared.ID)
	if err != nil {
		t.Fatalf("list source access after invalid approval: %v", err)
	}
	for _, row := range access {
		if row.UserID == identity.UserID && row.EffectiveRole != "" {
			t.Fatalf("stale effective source after invalid approval: %+v", row)
		}
	}
	readers, err := f.units.Store().AncestorMemberIDs(f.ctx, f.shared.Path)
	if err != nil || stringSetHas(readers, identity.UserID) {
		t.Fatalf("ancestor readers after invalid approval = %v err=%v", readers, err)
	}
	for _, workspaceID := range []string{"ws-shared", "ws-child"} {
		if f.workspaceReadable(identity, workspaceID) {
			t.Fatalf("workspace %s remained readable after invalid approval", workspaceID)
		}
	}
	visible, err := f.harness.taskSvc.ListWorkspaces(authn.WithIdentity(f.ctx, identity))
	if err != nil {
		t.Fatalf("list workspaces after invalid approval: %v", err)
	}
	for _, workspace := range visible {
		if workspace.ID == "ws-shared" || workspace.ID == "ws-child" {
			t.Fatalf("inaccessible workspace remained listed after invalid approval: %+v", workspace)
		}
	}
}

func assertManagedAccessGranted(t *testing.T, f *refreshFixture, identity authn.Identity) {
	t.Helper()
	if role, err := f.units.InheritedRoleForWorkspace(f.ctx, identity.UserID, f.shared.ID, f.orgA.ID); err != nil || role != "maintainer" {
		t.Fatalf("shared inherited role after admitted sign-in = %q err=%v", role, err)
	}
	roles, err := f.units.InheritedRolesForWorkspaces(f.ctx, identity.UserID,
		[]string{"ws-shared", "ws-child", "ws-manual"},
		[]string{f.shared.ID, f.child.ID, f.sibling.ID}, []string{f.orgA.ID, f.orgA.ID, f.orgA.ID})
	if err != nil || roles["ws-shared"] != "maintainer" || roles["ws-child"] != "maintainer" || roles["ws-manual"] != "" {
		t.Fatalf("bulk roles after admitted sign-in = %v err=%v", roles, err)
	}
	userRoles, err := f.units.Store().UserRoles(f.ctx, identity.UserID)
	if err != nil || userRoles[f.shared.ID] != "maintainer" {
		t.Fatalf("user roles after admitted sign-in = %v err=%v", userRoles, err)
	}
	members, err := f.units.Store().ListMembers(f.ctx, f.shared.ID)
	if err != nil {
		t.Fatalf("list members after admitted sign-in: %v", err)
	}
	foundMember := false
	for _, member := range members {
		if member.UserID == identity.UserID && member.Role == "maintainer" && member.Source == orgunit.MemberSourceManaged {
			foundMember = true
		}
	}
	if !foundMember {
		t.Fatalf("managed member after admitted sign-in not projected: %+v", members)
	}
	access, err := f.units.Store().ListUnitMemberAccess(f.ctx, f.shared.ID)
	if err != nil {
		t.Fatalf("list source access after admitted sign-in: %v", err)
	}
	foundAccess := false
	for _, row := range access {
		if row.UserID == identity.UserID && row.EffectiveRole == "maintainer" && len(row.Managed) == 1 {
			foundAccess = row.Managed[0].Status == "active"
		}
	}
	if !foundAccess {
		t.Fatalf("managed source access after admitted sign-in not projected: %+v", access)
	}
	readers, err := f.units.Store().AncestorMemberIDs(f.ctx, f.shared.Path)
	if err != nil || !stringSetHas(readers, identity.UserID) {
		t.Fatalf("ancestor readers after admitted sign-in = %v err=%v", readers, err)
	}
	for _, workspaceID := range []string{"ws-shared", "ws-child"} {
		if _, err := f.harness.taskSvc.GetWorkspace(authn.WithIdentity(f.ctx, identity), workspaceID); err != nil {
			t.Fatalf("get managed workspace %s after admitted sign-in: %v", workspaceID, err)
		}
		decision, err := f.harness.taskSvc.WorkspaceDecisionByID(authn.WithIdentity(f.ctx, identity), workspaceID)
		if err != nil || string(decision.Role) != "maintainer" {
			t.Fatalf("workspace %s decision after admitted sign-in = %+v err=%v", workspaceID, decision, err)
		}
	}
	visible, err := f.harness.taskSvc.ListWorkspaces(authn.WithIdentity(f.ctx, identity))
	if err != nil {
		t.Fatalf("list workspaces after admitted sign-in: %v", err)
	}
	seen := make(map[string]bool, len(visible))
	for _, workspace := range visible {
		seen[workspace.ID] = true
	}
	if !seen["ws-shared"] || !seen["ws-child"] || seen["ws-manual"] {
		t.Fatalf("workspace IDs after admitted sign-in = %v", seen)
	}
}

func (f *sso06Fixture) suspendBinding() int64 {
	f.refresh.t.Helper()
	ctx := authn.WithIdentity(f.refresh.ctx, f.refresh.adminIdentity)
	fences, err := f.refresh.auth.SuspendSSOBindingsForPluginWrite(ctx, sso06PluginID, "managed-slot-06-write")
	if err != nil || len(fences) != 1 {
		f.refresh.t.Fatalf("suspend binding fences=%+v err=%v", fences, err)
	}
	if err := f.refresh.auth.CompleteSSOBindingPluginWrite(ctx, fences); err != nil {
		f.refresh.t.Fatalf("complete binding suspension: %v", err)
	}
	return f.refresh.reloadBinding().Revision
}

func (f *sso06Fixture) rotateSecret() {
	f.refresh.t.Helper()
	f.pluginService.SetSSOBindingWriteFence(
		f.refresh.auth.SuspendSSOBindingsForPluginWrite,
		f.refresh.auth.CompleteSSOBindingPluginWrite,
	)
	ctx := authn.WithIdentity(f.refresh.ctx, f.refresh.adminIdentity)
	config, err := f.pluginService.GetMaskedConfig(sso06PluginID)
	if err != nil {
		f.refresh.t.Fatalf("read masked plugin config before rotation: %v", err)
	}
	config["client_secret"] = "rotated-client-secret"
	if err := f.pluginService.UpdateConfig(ctx, sso06PluginID, config); err != nil {
		f.refresh.t.Fatalf("rotate configured client secret: %v", err)
	}
}

func (f *sso06Fixture) installLiveReader(reader secrets.ValueRevisionReader) {
	source := sso06PluginLiveSource{
		service: f.pluginService, packageDigest: f.refresh.livePackageDigest,
	}
	f.refresh.auth.SetSSOBindingLiveConfig(buildSSOBindingLiveConfig(source, reader))
	f.refresh.units.SetBindingApprovalChecker(func(ctx context.Context, approval orgunit.ManagedBindingApproval) bool {
		return f.refresh.auth.SSOBindingLiveApproved(ctx, approval.BindingID, approval.PluginID,
			approval.ClientSecretRef, approval.PackageDigest, approval.ConfigSHA256, approval.ApprovedDigest,
			approval.SlotRevision, approval.BindingRevision)
	})
}

func (f *sso06Fixture) switchToLegacyMode() {
	f.refresh.t.Helper()
	f.refresh.exec(`UPDATE auth_sso_mode SET mode = 'legacy' WHERE id = 1`)
	f.refresh.auth = f.refresh.restartAuthService()
	f.installLiveReader(f.secretStore)
}
