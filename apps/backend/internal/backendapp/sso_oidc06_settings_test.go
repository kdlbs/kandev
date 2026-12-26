package backendapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kdlbs/kandev/pluginsdk"
)

type sso06ConfigVault struct {
	mu     sync.Mutex
	values map[string]string
}

func newSSO06ConfigVault() *sso06ConfigVault {
	return &sso06ConfigVault{values: map[string]string{}}
}

func (v *sso06ConfigVault) Reveal(_ context.Context, id string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	value, ok := v.values[id]
	if !ok {
		return "", fmt.Errorf("%w: %s", secrets.ErrNotFound, id)
	}
	return value, nil
}

func (v *sso06ConfigVault) Set(_ context.Context, id, _, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.values[id] = value
	return nil
}

func (v *sso06ConfigVault) Delete(_ context.Context, id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.values[id]; !ok {
		return fmt.Errorf("%w: %s", secrets.ErrNotFound, id)
	}
	delete(v.values, id)
	return nil
}

func (v *sso06ConfigVault) ListIDs(_ context.Context) ([]string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	ids := make([]string, 0, len(v.values))
	for id := range v.values {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

type sso06PackageSettingsHost struct {
	service *plugins.Service
	store   *pluginstore.FSStore
	vault   *sso06ConfigVault
}

type sso06RestartFailureRuntime struct {
	running bool
	starts  int
}

func (r *sso06RestartFailureRuntime) Start(context.Context, *pluginstore.Record, func(string) pluginsdk.Host) error {
	r.starts++
	r.running = false
	return errors.New("injected OIDC restart failure")
}

func (r *sso06RestartFailureRuntime) Stop(string) { r.running = false }

func (*sso06RestartFailureRuntime) Get(string) (*pluginsdk.RemotePlugin, bool) { return nil, false }

func (*sso06RestartFailureRuntime) Ping(string) error { return nil }

func (r *sso06RestartFailureRuntime) Running(string) bool { return r.running }

func (*sso06RestartFailureRuntime) RestartCount(string) int { return 0 }

func (*sso06RestartFailureRuntime) StopAll() {}

func newSSO06PackageSettingsHost(t *testing.T, archive []byte) *sso06PackageSettingsHost {
	t.Helper()
	dir := t.TempDir()
	store := pluginstore.NewFSStore(dir)
	service := plugins.NewService(store, plugins.NewRegistry(), nil, newTestLogger())
	service.SetKandevVersion(plugins.DevKandevVersion)
	if err := service.SetPluginsDir(dir); err != nil {
		t.Fatalf("set plugin directory: %v", err)
	}
	vault := newSSO06ConfigVault()
	service.SetSecrets(vault)
	var installed *pluginstore.Record
	err := installVerifiedArchiveBuffer(bytes.NewReader(archive), sso06PinnedArchiveBytes, sso06PinnedArchiveSHA256,
		func(reader io.Reader) error {
			var installErr error
			installed, installErr = service.Install(t.Context(), reader)
			return installErr
		})
	if err != nil {
		t.Fatalf("install verified OIDC package: %v", err)
	}
	if installed.ID != sso06PluginID || installed.Version != "0.1.0" || installed.AuthContract != 2 {
		t.Fatalf("installed package identity = %+v", installed)
	}
	t.Cleanup(func() { _ = service.Close() })
	return &sso06PackageSettingsHost{service: service, store: store, vault: vault}
}

func testSSOOIDC06Settings(t *testing.T, archive []byte) {
	actualFixture := func(t *testing.T, engine string) *sso06Fixture {
		return newSSO06FixtureWithArchive(t, engine, archive)
	}

	t.Run("matching-slot", func(t *testing.T) {
		testSSOManagedSlotMatchingWithFixture(t, "sqlite", actualFixture)
	})
	t.Run("missing-slot", func(t *testing.T) {
		testSSOManagedSlotInvalidApprovalWithFixture(t, "sqlite", "missing-value", actualFixture)
	})
	t.Run("wrong-slot", func(t *testing.T) {
		testSSOManagedSlotInvalidApprovalWithFixture(t, "sqlite", "wrong-existing-slot", actualFixture)
	})
	t.Run("prefixed-id", func(t *testing.T) {
		testSSOManagedSlotInvalidApprovalWithFixture(t, "sqlite", "prefixed-ref", actualFixture)
	})
	for _, testCase := range []struct {
		name  string
		field string
		value any
	}{
		{name: "issuer", field: "issuer", value: "https://new-idp.example.invalid"},
		{name: "client-id", field: "client_id", value: "sso06-rotated-client"},
		{name: "client-secret", field: "client_secret", value: "sso06-rotated-secret"},
		{name: "extra-scopes", field: "extra_scopes", value: "groups"},
		{name: "group-source", field: "group_source", value: "userinfo"},
		{name: "confirmation", field: "group_coverage_confirmed", value: true},
		{name: "false-confirmation", field: "group_coverage_confirmed", value: false},
	} {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			testSSOOIDC06PackageConfigField(t, archive, testCase.field, testCase.value)
		})
	}
	t.Run("managed-descendant", func(t *testing.T) {
		testSSOManagedSlotDescendantWithFixture(t, "sqlite", actualFixture)
	})
	t.Run("manual-preserved", func(t *testing.T) {
		testSSOManagedSlotRotationWithFixture(t, "sqlite", true, actualFixture)
	})
	t.Run("reapproval-only", func(t *testing.T) {
		testSSOManagedSlotReapprovalOnlyWithFixture(t, "sqlite", actualFixture)
	})
	t.Run("fresh-sign-in", func(t *testing.T) {
		testSSOManagedSlotFreshSignInWithFixture(t, "sqlite", actualFixture)
	})
	t.Run("same-slot-rotation", func(t *testing.T) {
		testSSOManagedSlotRotationWithFixture(t, "sqlite", false, actualFixture)
	})
	t.Run("stale-start", func(t *testing.T) { testSSOOIDC06StaleStart(t, archive) })
	t.Run("stale-finish", func(t *testing.T) { testSSOOIDC06StaleFinish(t, archive) })
	t.Run("stale-callback", func(t *testing.T) { testSSOOIDC06StaleCallback(t, archive) })
	t.Run("blocked-start", func(t *testing.T) { testSSOOIDC06BlockedStart(t, archive) })
	t.Run("slot-revision-only", func(t *testing.T) {
		testSSOManagedSlotRevisionOnlyWithFixture(t, "sqlite", actualFixture)
	})
	for _, policyCase := range []string{"admission-set", "admin-set", "unit-set"} {
		policyCase := policyCase
		t.Run(policyCase, func(t *testing.T) { testSSOOIDC06PolicySet(t, archive, policyCase) })
	}
	t.Run("stale-revision", func(t *testing.T) { testSSOOIDC06PolicyStaleRevision(t, archive) })
	t.Run("stale-proof", func(t *testing.T) { testSSOOIDC06PolicyStaleProof(t, archive) })
	t.Run("reapproval", func(t *testing.T) { testSSOOIDC06PolicyReapproval(t, archive) })
	t.Run("same-set", func(t *testing.T) { testSSOOIDC06PolicySameSet(t, archive) })
	t.Run("no-op", func(t *testing.T) { testSSOOIDC06PolicyNoOp(t, archive) })
	t.Run("failed-write-restart", func(t *testing.T) { testSSOOIDC06ConfigRestartFailure(t, archive) })
	t.Run("invalid-enum", func(t *testing.T) { testSSOOIDC06PackageConfigRejected(t, archive, "enum") })
	t.Run("required-fields", func(t *testing.T) { testSSOOIDC06PackageConfigRejected(t, archive, "required") })
	t.Run("browser-schema", func(t *testing.T) { testSSOOIDC06BrowserSchemaMatchesPackage(t, archive) })
	t.Run("retry", func(t *testing.T) { testSSOOIDC06ConfigRetry(t, archive) })
}

func testSSOOIDC06BrowserSchemaMatchesPackage(t *testing.T, archive []byte) {
	t.Helper()
	manifest, err := pkgtar.Inspect(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("inspect verified OIDC package manifest: %v", err)
	}
	schemaPath := filepath.Join("..", "..", "..", "..", "apps", "web", "e2e", "fixtures", "oidc-config-schema.json")
	schemaBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read browser OIDC config schema %q: %v", schemaPath, err)
	}
	var browserSchema map[string]any
	if err := json.Unmarshal(schemaBytes, &browserSchema); err != nil {
		t.Fatalf("decode browser OIDC config schema: %v", err)
	}
	if !reflect.DeepEqual(manifest.ConfigSchema, browserSchema) {
		packageSchema, _ := json.Marshal(manifest.ConfigSchema)
		webSchema, _ := json.Marshal(browserSchema)
		t.Fatalf("browser OIDC config schema differs from installed package: package=%s browser=%s", packageSchema, webSchema)
	}
}

func testSSOOIDC06PackageConfigField(t *testing.T, archive []byte, field string, value any) {
	t.Helper()
	host := newSSO06PackageSettingsHost(t, archive)
	initial := sso06ActualPackageConfig("sso06-initial-secret")
	if err := host.service.UpdateConfig(t.Context(), sso06PluginID, initial); err != nil {
		t.Fatalf("save initial packaged config: %v", err)
	}
	beforeRecord, err := host.service.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read initial package record: %v", err)
	}
	beforeDigest, err := host.service.SSOConfigDigest(sso06PluginID)
	if err != nil {
		t.Fatalf("read initial config digest: %v", err)
	}
	updated := sso06ActualPackageConfig("sso06-initial-secret")
	updated[field] = value
	if err := host.service.UpdateConfig(t.Context(), sso06PluginID, updated); err != nil {
		t.Fatalf("save packaged %s setting: %v", field, err)
	}
	afterDigest, err := host.service.SSOConfigDigest(sso06PluginID)
	if err != nil || afterDigest == beforeDigest {
		t.Fatalf("config digest after %s save = %q before=%q err=%v", field, afterDigest, beforeDigest, err)
	}
	afterRecord, err := host.service.Get(sso06PluginID)
	if err != nil || afterRecord.AgentToolPolicyVersion == beforeRecord.AgentToolPolicyVersion {
		t.Fatalf("policy version after %s save = %q before=%q err=%v", field,
			afterRecord.AgentToolPolicyVersion, beforeRecord.AgentToolPolicyVersion, err)
	}
	stored, err := host.store.GetConfig(sso06PluginID)
	if err != nil {
		t.Fatalf("read stored package config: %v", err)
	}
	secretRef, err := host.service.SSOConfigSecretRef(sso06PluginID, "client_secret")
	if err != nil || secretRef != "plugin:"+sso06PluginID+":config:client_secret" ||
		stored["client_secret"] != "vault:"+secretRef {
		t.Fatalf("persisted secret slot = %q ref=%q err=%v", stored["client_secret"], secretRef, err)
	}
	masked, err := host.service.GetMaskedConfig(sso06PluginID)
	if err != nil || masked["client_secret"] != "********" {
		t.Fatalf("masked config secret = %v err=%v", masked["client_secret"], err)
	}
	if field != "client_secret" && stored[field] != value {
		t.Fatalf("stored %s = %v, want %v", field, stored[field], value)
	}
	if field == "client_secret" {
		revealed, revealErr := host.vault.Reveal(t.Context(), secretRef)
		if revealErr != nil || revealed != value {
			t.Fatalf("stored client secret = %q err=%v", revealed, revealErr)
		}
	}
}

func testSSOOIDC06PackageConfigRejected(t *testing.T, archive []byte, invalid string) {
	t.Helper()
	host := newSSO06PackageSettingsHost(t, archive)
	config := sso06ActualPackageConfig("sso06-invalid-secret")
	switch invalid {
	case "enum":
		config["group_source"] = "claims-endpoint"
	case "required":
		delete(config, "client_id")
	default:
		t.Fatalf("unknown config rejection case %q", invalid)
	}
	if err := host.service.UpdateConfig(t.Context(), sso06PluginID, config); !errors.Is(err, plugins.ErrConfigInvalid) {
		t.Fatalf("invalid packaged config error = %v, want ErrConfigInvalid", err)
	}
	stored, err := host.store.GetConfig(sso06PluginID)
	if err != nil || len(stored) != 0 {
		t.Fatalf("invalid packaged config persisted: %v err=%v", stored, err)
	}
	ids, err := host.vault.ListIDs(t.Context())
	if err != nil || len(ids) != 0 {
		t.Fatalf("invalid packaged config changed secret vault: %v err=%v", ids, err)
	}
	packageDigest, err := pkgtar.DigestTree(mustSSO06InstalledPath(t, host.service))
	if err != nil || packageDigest != sso06PinnedPackageTreeDigest {
		t.Fatalf("installed package digest after rejected save = %q err=%v", packageDigest, err)
	}
}

func testSSOOIDC06ConfigRestartFailure(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, token := sso.signInIdentity("oidc-config-restart-existing")
	sso.setManualViewer(identity.UserID)
	if role := f.workspaceRole(identity, "ws-shared"); role != "maintainer" {
		t.Fatalf("managed role before config write = %q, want maintainer", role)
	}
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual role before config write = %q, want viewer", role)
	}
	before, err := sso.pluginService.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read initial package record: %v", err)
	}
	runtime := &sso06RestartFailureRuntime{running: true}
	sso.pluginService.SetRuntime(runtime)
	sso.pluginService.SetSSOBindingWriteFence(
		f.auth.SuspendSSOBindingsForPluginWrite, f.auth.CompleteSSOBindingPluginWrite,
	)
	updated, err := sso.pluginService.GetMaskedConfig(sso06PluginID)
	if err != nil {
		t.Fatalf("read packaged config before failed restart: %v", err)
	}
	updated["client_secret"] = "sso06-after-restart-failure"
	ctx := authn.WithIdentity(f.ctx, f.adminIdentity)
	err = sso.pluginService.UpdateConfig(ctx, sso06PluginID, updated)
	if err == nil || !strings.Contains(err.Error(), "injected OIDC restart failure") {
		t.Fatalf("config update with failed restart = %v", err)
	}
	if runtime.starts != 1 || runtime.running {
		t.Fatalf("failed restart runtime state starts=%d running=%v", runtime.starts, runtime.running)
	}
	after, err := sso.pluginService.Get(sso06PluginID)
	if err != nil || after.Status != plugins.StatusError || after.AgentToolPolicyVersion == before.AgentToolPolicyVersion {
		t.Fatalf("record after restart failure = %+v before-policy=%q err=%v", after, before.AgentToolPolicyVersion, err)
	}
	stored, err := sso.pluginService.Get(sso06PluginID)
	if err != nil || stored.Status != plugins.StatusError {
		t.Fatalf("plugin status after restart failure = %+v err=%v", stored, err)
	}
	config, err := sso.pluginService.GetMaskedConfig(sso06PluginID)
	if err != nil || config["issuer"] != "https://idp.example.invalid" {
		t.Fatalf("config after restart failure = %v err=%v", config, err)
	}
	ref, err := sso.pluginService.SSOConfigSecretRef(sso06PluginID, "client_secret")
	if err != nil {
		t.Fatalf("secret reference after restart failure: %v", err)
	}
	revealed, err := sso.vault.Reveal(f.ctx, ref)
	if err != nil || revealed != "sso06-after-restart-failure" {
		t.Fatalf("secret after restart failure = %q err=%v", revealed, err)
	}
	reopenedStore, err := authstore.New(f.db, f.db)
	if err != nil {
		t.Fatalf("reopen persistent auth store after failed write: %v", err)
	}
	f.authStore = reopenedStore
	f.auth = f.restartAuthService()
	binding := f.reloadBinding()
	control, err := f.auth.SSOControlBindingByID(f.ctx, f.adminIdentity, binding.ID)
	if err != nil || !control.Suspended || !control.PendingWrite || control.CoverageApproved {
		t.Fatalf("binding after store/service restart = %+v err=%v, want durably suspended pending unapproved write",
			control, err)
	}
	assertManagedAccessRevoked(t, f, identity)
	if role := f.workspaceRole(identity, "ws-manual"); role != "viewer" {
		t.Fatalf("manual role after failed config write/restart = %q, want viewer", role)
	}
	if _, err := f.auth.StartSSOV2(f.ctx, binding.ID, "", authn.Identity{}); err == nil {
		t.Fatal("SSO Start succeeded after failed config write and service restart")
	}
	resolved, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1")
	if err != nil || !ok || resolved.UserID != identity.UserID {
		t.Fatalf("existing host session after failed config write/restart = %+v valid=%v err=%v", resolved, ok, err)
	}
	user, localToken, err := f.auth.Login(f.ctx, "admin@example.com", "adminpass123", "local-recovery", "127.0.0.1")
	if err != nil || user == nil || localToken == "" {
		t.Fatalf("local admin sign-in while provider binding is suspended = user=%+v tokenPresent=%v err=%v",
			user, localToken != "", err)
	}
	localIdentity, localValid, err := f.auth.ResolveSessionToken(f.ctx, localToken, "127.0.0.1")
	if err != nil || !localValid || localIdentity.UserID != f.adminIdentity.UserID {
		t.Fatalf("local admin session = %+v valid=%v err=%v", localIdentity, localValid, err)
	}
}

func testSSOOIDC06PolicySet(t *testing.T, archive []byte, change string) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("oidc-settings-" + change)
	before := f.reloadBinding()
	update := auth.SSOPolicyUpdate{
		AdmissionDomains: before.AdmissionDomains, AdmissionGroups: before.AdmissionGroups,
		Enabled: before.Enabled, RoleRules: append([]authstore.SSORoleRule(nil), before.RoleRules...),
	}
	switch change {
	case "admission-set":
		update.AdmissionGroups = []string{"release-team"}
	case "admin-set":
		update.RoleRules = append(update.RoleRules, authstore.SSORoleRule{
			ID: "rule-release-admin", Group: "release-admin", Role: "admin",
		})
	case "unit-set":
		update.RoleRules = append(update.RoleRules, authstore.SSORoleRule{
			ID: "rule-release-unit", Group: "release-team", Role: "maintainer", UnitID: f.child.ID,
		})
	default:
		t.Fatalf("unknown policy-set change %q", change)
	}
	expectedGroups, expectedDigest, err := independentSSO06PolicyCoverage(update.AdmissionGroups, update.RoleRules)
	if err != nil {
		t.Fatalf("compute independent %s policy fingerprint: %v", change, err)
	}
	wantGroups := map[string][]string{
		"admission-set": {"release-team", "team"},
		"admin-set":     {"release-admin", "team"},
		"unit-set":      {"release-team", "team"},
	}[change]
	if !reflect.DeepEqual(expectedGroups, wantGroups) {
		t.Fatalf("independent policy union for %s = %v, want %v", change, expectedGroups, wantGroups)
	}
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update)
	if err != nil {
		t.Fatalf("save %s: %v", change, err)
	}
	if !updated.Suspended || updated.CoverageApproved || updated.Revision <= before.Revision {
		t.Fatalf("%s update = %+v, want suspended unapproved next revision", change, updated)
	}
	if role := f.workspaceRole(identity, "ws-shared"); role != "" {
		t.Fatalf("managed role after %s change = %q, want revoked", change, role)
	}
	if !reflect.DeepEqual(updated.RequiredGroups, expectedGroups) || updated.RequiredGroupsSHA256 != expectedDigest {
		t.Fatalf("required-group fingerprint after %s = groups %v digest %q, want %v digest %q",
			change, updated.RequiredGroups, updated.RequiredGroupsSHA256, expectedGroups, expectedDigest)
	}
}

func independentSSO06PolicyCoverage(
	admissionGroups []string, rules []authstore.SSORoleRule,
) ([]string, string, error) {
	unique := make(map[string]struct{}, len(admissionGroups)+len(rules))
	for _, group := range admissionGroups {
		if group != "" {
			unique[group] = struct{}{}
		}
	}
	for _, rule := range rules {
		if rule.Group != "" {
			unique[rule.Group] = struct{}{}
		}
	}
	groups := make([]string, 0, len(unique))
	for group := range unique {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	encoded, err := json.Marshal(groups)
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(encoded)
	return groups, fmt.Sprintf("%x", digest[:]), nil
}

func testSSOOIDC06PolicyStaleRevision(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	before := f.reloadBinding()
	update := auth.SSOPolicyUpdate{
		AdmissionDomains: before.AdmissionDomains, AdmissionGroups: []string{"release-team"},
		Enabled: before.Enabled, RoleRules: before.RoleRules,
	}
	if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update); err != nil {
		t.Fatalf("save current policy: %v", err)
	}
	if _, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update); !errors.Is(err, auth.ErrSSOControlConflict) {
		t.Fatalf("stale policy revision = %v, want conflict", err)
	}
	current := f.reloadBinding()
	if current.Revision <= before.Revision || !current.Suspended {
		t.Fatalf("stale policy update changed current revision: before=%+v current=%+v", before, current)
	}
}

func testSSOOIDC06PolicyStaleProof(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	before := f.reloadBinding()
	update := auth.SSOPolicyUpdate{
		AdmissionDomains: before.AdmissionDomains, AdmissionGroups: []string{"release-team"},
		Enabled: before.Enabled, RoleRules: before.RoleRules,
	}
	suspended, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update)
	if err != nil {
		t.Fatalf("save policy before reapproval: %v", err)
	}
	coverage := authstore.SSOCoverageSHA256(suspended.AdmissionGroups, suspended.RoleRules)
	if _, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "wrong-password", before.ID,
		suspended.Revision, auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true}); !errors.Is(err, auth.ErrSSODenied) {
		t.Fatalf("reapproval with stale local proof = %v, want denied", err)
	}
	if current := f.reloadBinding(); !current.Suspended {
		t.Fatalf("denied reapproval changed binding: %+v", current)
	}
}

func testSSOOIDC06PolicyReapproval(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("oidc-before-policy-reapproval")
	before := f.reloadBinding()
	update := auth.SSOPolicyUpdate{
		AdmissionDomains: before.AdmissionDomains, AdmissionGroups: []string{"release-team"},
		Enabled: before.Enabled, RoleRules: before.RoleRules,
	}
	suspended, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update)
	if err != nil {
		t.Fatalf("save policy before reapproval: %v", err)
	}
	coverage := authstore.SSOCoverageSHA256(suspended.AdmissionGroups, suspended.RoleRules)
	approved, err := f.auth.ReapproveSSOBindingConfirmed(f.ctx, f.adminIdentity, "adminpass123", before.ID,
		suspended.Revision, auth.SSOCoverageConfirmation{CoverageSHA256: coverage, CoverageConfirmed: true})
	if err != nil || approved.Suspended || !approved.CoverageApproved {
		t.Fatalf("approve current coverage = %+v err=%v", approved, err)
	}
	if role := f.workspaceRole(identity, "ws-shared"); role != "" {
		t.Fatalf("existing login regained managed role after reapproval: %q", role)
	}
}

func testSSOOIDC06PolicySameSet(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	oldIdentity, _ := sso.signInIdentity("oidc-same-set-before")
	before := f.reloadBinding()
	if len(before.RoleRules) != 1 {
		t.Fatalf("seeded role rules = %+v, want one", before.RoleRules)
	}
	oldCoverage := authstore.SSOCoverageSHA256(before.AdmissionGroups, before.RoleRules)
	update := auth.SSOPolicyUpdate{
		AdmissionDomains: before.AdmissionDomains, AdmissionGroups: before.AdmissionGroups,
		Enabled: before.Enabled, RoleRules: []authstore.SSORoleRule{{
			ID: before.RoleRules[0].ID, Group: before.RoleRules[0].Group, Role: "viewer", UnitID: before.RoleRules[0].UnitID,
		}},
	}
	updated, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update)
	if err != nil || updated.Suspended || !updated.CoverageApproved {
		t.Fatalf("same-set policy edit = %+v err=%v", updated, err)
	}
	if got := authstore.SSOCoverageSHA256(updated.AdmissionGroups, updated.RoleRules); got != oldCoverage {
		t.Fatalf("same-set coverage changed from %q to %q", oldCoverage, got)
	}
	if role := f.workspaceRole(oldIdentity, "ws-shared"); role != "" {
		t.Fatalf("old login retained role after same-set policy edit: %q", role)
	}
	freshIdentity, _ := sso.signInIdentity("oidc-same-set-after")
	if role := f.workspaceRole(freshIdentity, "ws-shared"); role != "viewer" {
		t.Fatalf("fresh login role after same-set edit = %q, want viewer", role)
	}
}

func testSSOOIDC06PolicyNoOp(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	before := f.reloadBinding()
	update := auth.SSOPolicyUpdate{
		AdmissionDomains: before.AdmissionDomains, AdmissionGroups: before.AdmissionGroups,
		Enabled: before.Enabled, RoleRules: before.RoleRules,
	}
	unchanged, err := f.auth.UpdateSSOPolicy(f.ctx, f.adminIdentity, "adminpass123", before.ID, before.Revision, update)
	if err != nil || unchanged.Revision != before.Revision || unchanged.Suspended != before.Suspended {
		t.Fatalf("no-op policy update = %+v before=%+v err=%v", unchanged, before, err)
	}
}

func testSSOOIDC06StaleStart(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("oidc-stale-start-existing")
	entered, release := make(chan struct{}, 1), make(chan struct{})
	f.adapter.startEntered, f.adapter.startRelease = entered, release
	var releaseOnce sync.Once
	releaseStart := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseStart)
	startResult := make(chan error, 1)
	go func() {
		_, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
		startResult <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("StartSSOV2 did not reach the adapter")
	}
	updatePluginConfigInFlight(t, sso, f)
	releaseStart()
	if err := <-startResult; err == nil {
		t.Fatal("StartSSOV2 returned a usable result after the config write suspended its binding")
	}
	if !f.reloadBinding().Suspended {
		t.Fatal("binding was not suspended after same-slot config replacement")
	}
	assertManagedAccessRevoked(t, f, identity)
}

func updatePluginConfigInFlight(t *testing.T, sso *sso06Fixture, f *refreshFixture) {
	t.Helper()
	sso.pluginService.SetSSOBindingWriteFence(
		f.auth.SuspendSSOBindingsForPluginWrite,
		f.auth.CompleteSSOBindingPluginWrite,
	)
	ctx := authn.WithIdentity(f.ctx, f.adminIdentity)
	config, err := sso.pluginService.GetMaskedConfig(sso06PluginID)
	if err != nil {
		t.Fatalf("read masked config: %v", err)
	}
	config["client_secret"] = "oidc-stale-start-rotated-secret"
	writeResult := make(chan error, 1)
	go func() { writeResult <- sso.pluginService.UpdateConfig(ctx, sso06PluginID, config) }()
	select {
	case err := <-writeResult:
		if err != nil {
			t.Fatalf("rotate client secret while Start is in flight: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("config write did not finish while Start was held in the adapter")
	}
}

func testSSOOIDC06StaleFinish(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, token := sso.signInIdentity("oidc-stale-finish-existing")
	started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start before slot rotation: %v", err)
	}
	state := f.adapter.state
	entered, release := make(chan struct{}, 1), make(chan struct{})
	f.adapter.finishEntered, f.adapter.finishRelease = entered, release
	var releaseOnce sync.Once
	releaseFinish := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFinish)
	finishResult := make(chan error, 1)
	go func() {
		_, finishErr := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "oidc-held-finish",
			started.BrowserSecret, "test", "127.0.0.1", authn.Identity{})
		finishResult <- finishErr
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("FinishSSOV2 did not reach the adapter")
	}
	sso.rotateSecret()
	releaseFinish()
	if err := <-finishResult; err == nil {
		t.Fatal("FinishSSOV2 committed across the plugin config write")
	}
	if !f.reloadBinding().Suspended {
		t.Fatal("binding was not suspended by the config write")
	}
	assertManagedAccessRevoked(t, f, identity)
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("existing host session after held finish: ok=%v err=%v", ok, err)
	}
}

func testSSOOIDC06StaleCallback(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, token := sso.signInIdentity("oidc-stale-callback-existing")
	linksBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ?`, f.binding.ID)
	successAuditsBefore := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE binding_id = ? AND kind = 'signin' AND outcome = 'success'`, f.binding.ID)
	started, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{})
	if err != nil {
		t.Fatalf("start before slot rotation: %v", err)
	}
	state := f.adapter.state
	sso.rotateSecret()
	if _, err := f.auth.FinishSSOV2(f.ctx, f.binding.ID, state, "oidc-stale-callback",
		started.BrowserSecret, "test", "127.0.0.1", authn.Identity{}); err == nil {
		t.Fatal("callback started before slot rotation succeeded after rotation")
	}
	if _, ok, err := f.auth.ResolveSessionToken(f.ctx, token, "127.0.0.1"); err != nil || !ok {
		t.Fatalf("existing host session after rotation: ok=%v err=%v", ok, err)
	}
	assertManagedAccessRevoked(t, f, identity)
	if linksAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_links WHERE binding_id = ?`, f.binding.ID); linksAfter != linksBefore {
		t.Fatalf("stale callback changed account links: %d -> %d", linksBefore, linksAfter)
	}
	if successAuditsAfter := f.countRows(`SELECT COUNT(*) FROM auth_sso_audit_events WHERE binding_id = ? AND kind = 'signin' AND outcome = 'success'`, f.binding.ID); successAuditsAfter != successAuditsBefore {
		t.Fatalf("stale callback wrote a successful sign-in audit: %d -> %d", successAuditsBefore, successAuditsAfter)
	}
}

func testSSOOIDC06ConfigRetry(t *testing.T, archive []byte) {
	t.Helper()
	host := newSSO06PackageSettingsHost(t, archive)
	invalid := sso06ActualPackageConfig("sso06-retry-secret")
	invalid["group_source"] = "forged"
	if err := host.service.UpdateConfig(t.Context(), sso06PluginID, invalid); !errors.Is(err, plugins.ErrConfigInvalid) {
		t.Fatalf("invalid settings save = %v, want ErrConfigInvalid", err)
	}
	stored, err := host.store.GetConfig(sso06PluginID)
	if err != nil || len(stored) != 0 {
		t.Fatalf("failed settings save persisted config: %v err=%v", stored, err)
	}
	ids, err := host.vault.ListIDs(t.Context())
	if err != nil || len(ids) != 0 {
		t.Fatalf("failed settings save changed the secret vault: %v err=%v", ids, err)
	}
	corrected := sso06ActualPackageConfig("sso06-retry-secret")
	if err := host.service.UpdateConfig(t.Context(), sso06PluginID, corrected); err != nil {
		t.Fatalf("correct settings after rejected save: %v", err)
	}
	stored, err = host.store.GetConfig(sso06PluginID)
	if err != nil || stored["group_source"] != "id_token" || stored["issuer"] != corrected["issuer"] {
		t.Fatalf("corrected settings readback = %v err=%v", stored, err)
	}
	ref, err := host.service.SSOConfigSecretRef(sso06PluginID, "client_secret")
	if err != nil {
		t.Fatalf("read corrected secret reference: %v", err)
	}
	revealed, err := host.vault.Reveal(t.Context(), ref)
	if err != nil || revealed != "sso06-retry-secret" {
		t.Fatalf("corrected client secret = %q err=%v", revealed, err)
	}
}

func testSSOOIDC06BlockedStart(t *testing.T, archive []byte) {
	t.Helper()
	sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
	f := sso.prepareManagedAccess()
	identity, _ := sso.signInIdentity("oidc-blocked-start-existing")
	sso.rotateSecret()
	started := len(f.adapter.states)
	if _, err := f.auth.StartSSOV2(f.ctx, f.binding.ID, "", authn.Identity{}); err == nil {
		t.Fatal("new StartSSOV2 reached a suspended binding")
	}
	if len(f.adapter.states) != started {
		t.Fatalf("blocked Start reached adapter: starts=%d->%d", started, len(f.adapter.states))
	}
	assertManagedAccessRevoked(t, f, identity)
}

func mustSSO06InstalledPath(t *testing.T, service *plugins.Service) string {
	t.Helper()
	record, err := service.Get(sso06PluginID)
	if err != nil {
		t.Fatalf("read installed OIDC package: %v", err)
	}
	return record.InstallPath
}
