package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	hcplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	ssoV2Issuer      = "https://id.example/oauth2/default"
	ssoV2Endpoint    = ssoV2Issuer + "/v1/authorize?client_id=web7&response_type=code&scope=openid%20email%20groups"
	ssoV2RedirectURI = "https://team.example/api/v1/sso/b7/callback"
	ssoV2BindingID   = "b7"
	ssoV2ClientID    = "web7"
	ssoV2AttemptID   = "a9"
	ssoV2State       = "r1"
	ssoV2Nonce       = "n2"
	ssoV2GroupClaim  = "groups"
	ssoV2Revision    = uint64(4)
)

func ssoV2Challenge() string {
	sum := sha256.Sum256([]byte("fixture-verifier"))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func ssoV2AuthorizationURL(state, nonce, clientID, redirectURI, challenge, method string) string {
	return ssoV2Issuer + "/v1/authorize?" + url.Values{
		"client_id":             {clientID},
		"response_type":         {"code"},
		"scope":                 {"openid email groups"},
		"redirect_uri":          {redirectURI},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {challenge},
		"code_challenge_method": {method},
	}.Encode()
}

func ssoV2ValidStartResponse(req *pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse {
	return &pluginsdk.AuthV2StartResponse{Success: &pluginsdk.AuthV2StartSuccess{
		Attempt:          req.Attempt,
		AuthorizationURL: ssoV2AuthorizationURL(req.State, req.Nonce, req.ClientID, req.RedirectURI, ssoV2Challenge(), "S256"),
	}}
}

func ssoV2ValidFinishResponse(req *pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
	return &pluginsdk.AuthV2FinishResponse{Success: &pluginsdk.AuthV2FinishSuccess{
		Version: pluginsdk.AuthV2Version, Attempt: req.Attempt, Issuer: ssoV2Issuer,
		Subject: "00u7", Email: "a@example.org", EmailVerified: true, DisplayName: "A",
		Groups: &pluginsdk.AuthV2GroupSet{Status: pluginsdk.AuthV2GroupSetStatusComplete, Values: []string{"team", "platform-admin"}},
	}}
}

type ssoV2TestPlugin struct {
	mu           sync.Mutex
	startFn      func(*pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse
	finishFn     func(*pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse
	startErr     error
	finishErr    error
	startCalls   int
	finishCalls  int
	webhookCalls int
}

func (p *ssoV2TestPlugin) StartAuthV2(_ context.Context, req *pluginsdk.AuthV2StartRequest) (*pluginsdk.AuthV2StartResponse, error) {
	p.mu.Lock()
	p.startCalls++
	startFn, err := p.startFn, p.startErr
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if startFn != nil {
		return startFn(req), nil
	}
	return ssoV2ValidStartResponse(req), nil
}

func (p *ssoV2TestPlugin) FinishAuthV2(_ context.Context, req *pluginsdk.AuthV2FinishRequest) (*pluginsdk.AuthV2FinishResponse, error) {
	p.mu.Lock()
	p.finishCalls++
	finishFn, err := p.finishFn, p.finishErr
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if finishFn != nil {
		return finishFn(req), nil
	}
	return ssoV2ValidFinishResponse(req), nil
}

func (p *ssoV2TestPlugin) OnEvent(context.Context, *pluginsdk.Event) error { return nil }

func (p *ssoV2TestPlugin) HandleWebhook(context.Context, *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	p.mu.Lock()
	p.webhookCalls++
	p.mu.Unlock()
	return &pluginsdk.WebhookResponse{Status: 200, Body: []byte("ok")}, nil
}

func (p *ssoV2TestPlugin) setStartErr(err error) {
	p.mu.Lock()
	p.startErr = err
	p.mu.Unlock()
}

func (p *ssoV2TestPlugin) setFinishErr(err error) {
	p.mu.Lock()
	p.finishErr = err
	p.mu.Unlock()
}

func (p *ssoV2TestPlugin) counts() (start, finish, webhook int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.startCalls, p.finishCalls, p.webhookCalls
}

type ssoV2TestRuntime struct {
	*fakeRuntime

	mu        sync.Mutex
	remote    *pluginsdk.RemotePlugin
	loaded    pluginruntime.LoadedIdentity
	loadedOK  bool
	onGetHook func()
}

func (r *ssoV2TestRuntime) Get(string) (*pluginsdk.RemotePlugin, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.onGetHook != nil {
		r.onGetHook()
	}
	return r.remote, r.loadedOK
}

func (r *ssoV2TestRuntime) RemoteWithIdentity(string) (*pluginsdk.RemotePlugin, pluginruntime.LoadedIdentity, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.loadedOK || r.remote == nil {
		return nil, pluginruntime.LoadedIdentity{}, false
	}
	return r.remote, r.loaded, true
}

func (r *ssoV2TestRuntime) Running(string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loadedOK
}

func (r *ssoV2TestRuntime) LoadedIdentity(string) (pluginruntime.LoadedIdentity, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loaded, r.loadedOK
}

func (r *ssoV2TestRuntime) setRemote(remote *pluginsdk.RemotePlugin) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remote = remote
}

func (r *ssoV2TestRuntime) setLoaded(identity pluginruntime.LoadedIdentity, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loaded, r.loadedOK = identity, ok
}

type ssoV2Harness struct {
	svc     *Service
	rt      *ssoV2TestRuntime
	record  *store.Record
	install string
	binding SSOV2Binding
	attempt SSOV2Attempt
	plugin  pluginsdk.Plugin
}

func newSSOV2Harness(t *testing.T, impl pluginsdk.Plugin) *ssoV2Harness {
	t.Helper()
	gp := &pluginsdk.GRPCPlugin{Impl: impl}
	client, _ := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{pluginsdk.PluginMapKey: gp})
	// Close already asks the controller to stop the server.
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(pluginsdk.PluginMapKey)
	require.NoError(t, err)
	remote, ok := raw.(*pluginsdk.RemotePlugin)
	require.True(t, ok)
	return newSSOV2HarnessForRemote(t, remote, impl)
}

func newSSOV2HarnessForRemote(t *testing.T, remote *pluginsdk.RemotePlugin, impl pluginsdk.Plugin) *ssoV2Harness {
	t.Helper()
	svc, _, fake := newTestService(t)
	install := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(install, "server"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(install, "manifest.yaml"), []byte("id: "+ssoV2TestPluginID+"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(install, "server", "plugin"), []byte("fixture-bytes-v1"), 0o755))
	digest, err := pkgtar.DigestTree(install)
	require.NoError(t, err)
	record := &store.Record{
		Manifest: manifest.Manifest{
			ID: ssoV2TestPluginID, APIVersion: manifest.CurrentAPIVersion, Version: "1.0.0",
			Capabilities: manifest.Capabilities{Auth: true}, AuthContract: manifest.AuthContractV2,
			Runtime: manifest.Runtime{Type: "binary", Executables: map[string]string{"linux-amd64": "server/plugin"}},
		},
		Status: StatusActive, InstallPath: install,
	}
	svc.registry.Add(record)
	rt := &ssoV2TestRuntime{
		fakeRuntime: fake, remote: remote, loadedOK: true,
		loaded: pluginruntime.LoadedIdentity{PluginID: record.ID, Generation: 7, PackageDigest: digest},
	}
	svc.SetRuntime(rt)
	binding := SSOV2Binding{
		PluginID: record.ID, PackageDigest: digest, RuntimeGeneration: 7,
		Binding: ssoV2BindingID, Revision: ssoV2Revision, Issuer: ssoV2Issuer, Endpoint: ssoV2Endpoint,
		ClientID: ssoV2ClientID, RedirectURI: ssoV2RedirectURI, GroupClaim: ssoV2GroupClaim,
	}
	h := &ssoV2Harness{
		svc: svc, rt: rt, record: record, install: install, binding: binding, plugin: impl,
		attempt: SSOV2Attempt{Binding: binding, ID: ssoV2AttemptID, State: ssoV2State, Nonce: ssoV2Nonce},
	}
	svc.currentSSOV2Binding = func() (SSOV2Binding, bool) { return h.binding, true }
	return h
}

const ssoV2TestPluginID = "fixture-auth-v2"

func testSSOV2Claims(t *testing.T) {
	t.Run("approved fixture yields validated facts", testSSOV2ApprovedFixture)
	t.Run("current approval", testSSOV2Approval)
	t.Run("compatibility variants", testSSOV2CompatibilityVariants)
	t.Run("start rejects stale redirect after RPC", testSSOV2StartInflightReplacement)
	t.Run("in-flight replacement fails closed", testSSOV2InflightReplacement)
	t.Run("failed start and finish leave no fallback", testSSOV2NoFallback)
}

func testSSOV2ApprovedFixture(t *testing.T) {
	t.Setenv("KANDEV_FIXTURE_AUTH_SUBJECT", "00u7")
	t.Setenv("KANDEV_FIXTURE_AUTH_EMAIL", "a@example.org")
	t.Setenv("KANDEV_FIXTURE_AUTH_DISPLAY_NAME", "A")
	t.Setenv("KANDEV_FIXTURE_AUTH_GROUPS", "team,Platform-Admin,team, team ")
	svc, record, manager := newSSOV2FixtureService(t)
	loaded, ok := manager.LoadedIdentity(record.ID)
	require.True(t, ok)
	require.NotZero(t, loaded.Generation)
	require.NotEmpty(t, loaded.PackageDigest)

	binding := ssoV2FixtureBinding(record, loaded)
	attempt := SSOV2Attempt{Binding: binding, ID: ssoV2AttemptID, State: ssoV2State, Nonce: ssoV2Nonce}
	location, err := svc.StartSSOV2(t.Context(), attempt)
	require.NoError(t, err)
	require.NoError(t, ValidateSSOV2AuthorizationURL(location, binding.Endpoint, attempt.State, binding.RedirectURI, binding.ClientID, attempt.Nonce))
	require.Contains(t, location, ssoV2Issuer+"/v1/authorize?")

	changedEndpointAttempt := attempt
	changedEndpointAttempt.Binding.Endpoint = ssoV2Issuer + "/v2/authorize?client_id=web7&response_type=code&scope=openid%20email%20groups"
	changedEndpointIdentity, err := svc.FinishSSOV2(t.Context(), changedEndpointAttempt, "q4")
	require.ErrorIs(t, err, ErrSSOV2BindingRejected)
	require.Equal(t, SSOV2Identity{}, changedEndpointIdentity)

	identity, err := svc.FinishSSOV2(t.Context(), attempt, "q4")
	require.NoError(t, err)
	require.Equal(t, SSOV2Identity{
		Issuer: ssoV2Issuer, Subject: "00u7", Email: "a@example.org", EmailVerified: true, DisplayName: "A",
		Groups: []string{"team", "Platform-Admin", " team "},
	}, identity)

	replay, err := svc.FinishSSOV2(t.Context(), attempt, "q4")
	require.Error(t, err)
	require.Equal(t, SSOV2Identity{}, replay)
	_, err = svc.StartSSOV2(t.Context(), attempt)
	require.Error(t, err)

	restartAttempt := SSOV2Attempt{Binding: binding, ID: "a10", State: "restart-state", Nonce: "n3"}
	_, err = svc.StartSSOV2(t.Context(), restartAttempt)
	require.NoError(t, err)
	require.NoError(t, svc.Disable(record.ID))
	require.NoError(t, svc.Enable(record.ID))
	restarted, ok := manager.LoadedIdentity(record.ID)
	require.True(t, ok)
	require.Greater(t, restarted.Generation, loaded.Generation)
	newBinding := ssoV2FixtureBinding(record, restarted)
	svc.currentSSOV2Binding = func() (SSOV2Binding, bool) { return newBinding, true }
	_, err = svc.FinishSSOV2(t.Context(), restartAttempt, "q4")
	require.ErrorIs(t, err, ErrSSOV2BindingRejected)
	staleIdentity, err := svc.FinishSSOV2(t.Context(), attempt, "q4")
	require.Error(t, err)
	require.Equal(t, SSOV2Identity{}, staleIdentity)

	newAttempt := restartAttempt
	newAttempt.Binding = newBinding
	afterRestart, err := svc.FinishSSOV2(t.Context(), newAttempt, "q4")
	require.Error(t, err)
	require.Equal(t, SSOV2Identity{}, afterRestart)
}

func newSSOV2FixtureService(t *testing.T) (*Service, *store.Record, *pluginruntime.Manager) {
	t.Helper()
	binary := buildSSOV2FixtureBinary(t)
	dir := t.TempDir()
	fsStore := store.NewFSStore(dir)
	reg := NewRegistry()
	svc := NewService(fsStore, reg, nil, testLogger(t))
	require.NoError(t, svc.SetPluginsDir(dir))
	manager := pluginruntime.NewManager(dir, svc.handleStatusChange, testLogger(t))
	svc.SetRuntime(manager)
	t.Cleanup(func() { _ = svc.Close() })

	platformKey := goruntime.GOOS + "-" + goruntime.GOARCH
	manifestYAML := "id: " + ssoV2TestPluginID + "\napi_version: 2\nversion: 1.0.0\ndisplay_name: Fixture Auth V2\n" +
		"capabilities:\n  auth: true\nauth_contract: 2\nruntime:\n  type: binary\n  executables:\n    " +
		platformKey + ": server/plugin\n"
	var archive bytes.Buffer
	require.NoError(t, pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(manifestYAML),
		"server/plugin": binary,
	}))
	record, err := svc.Install(t.Context(), &archive)
	require.NoError(t, err)
	require.Equal(t, StatusActive, record.Status)
	loaded, ok := manager.LoadedIdentity(record.ID)
	require.True(t, ok)
	approvedBinding := ssoV2FixtureBinding(record, loaded)
	svc.currentSSOV2Binding = func() (SSOV2Binding, bool) { return approvedBinding, true }
	return svc, record, manager
}

func ssoV2FixtureBinding(record *store.Record, loaded pluginruntime.LoadedIdentity) SSOV2Binding {
	return SSOV2Binding{
		PluginID: record.ID, PackageDigest: loaded.PackageDigest, RuntimeGeneration: loaded.Generation,
		Binding: ssoV2BindingID, Revision: ssoV2Revision, Issuer: ssoV2Issuer, Endpoint: ssoV2Endpoint,
		ClientID: ssoV2ClientID, RedirectURI: ssoV2RedirectURI, GroupClaim: ssoV2GroupClaim,
	}
}

func buildSSOV2FixtureBinary(t *testing.T) []byte {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "plugin-fixture")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", binary, ".")
	build.Dir = filepath.Join("..", "..", "cmd", "plugin-fixture")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))
	data, err := os.ReadFile(binary)
	require.NoError(t, err)
	return data
}

func testSSOV2CompatibilityVariants(t *testing.T) {
	t.Run("v2 fixture never emits legacy login directive", func(t *testing.T) {
		svc, record, manager := newSSOV2FixtureService(t)
		require.Empty(t, svc.SSOProviders())
		remote, ok := manager.Get(record.ID)
		require.True(t, ok)
		for _, key := range []string{"initiate", "callback", "sso-start", "sso-callback"} {
			resp, err := remote.HandleWebhook(t.Context(), &pluginsdk.WebhookRequest{WebhookKey: key, Method: "GET"})
			require.NoError(t, err)
			require.NotNil(t, resp)
			for name := range resp.Headers {
				require.NotEqual(t, "x-kandev-auth-login", strings.ToLower(name))
			}
		}
	})

	t.Run("absent declaration retains v1 discovery and rejects v2", func(t *testing.T) {
		svc, _, _ := newTestService(t)
		record := &store.Record{
			Manifest: manifest.Manifest{
				ID: "legacy-v1-auth", APIVersion: manifest.LegacyAPIVersion, Version: "1.0.0",
				Capabilities:  manifest.Capabilities{Auth: true},
				Webhooks:      []manifest.Webhook{{Key: "initiate"}},
				AuthProviders: []manifest.AuthProvider{{ID: "legacy", DisplayName: "Legacy", Initiate: "initiate"}},
			},
			Status: StatusActive,
		}
		svc.registry.Add(record)
		require.Len(t, svc.SSOProviders(), 1)
		binding := SSOV2Binding{
			PluginID: record.ID, PackageDigest: "sha256:" + strings.Repeat("a", 64), RuntimeGeneration: 1,
			Binding: ssoV2BindingID, Revision: ssoV2Revision, Issuer: ssoV2Issuer, Endpoint: ssoV2Endpoint,
			ClientID: ssoV2ClientID, RedirectURI: ssoV2RedirectURI, GroupClaim: ssoV2GroupClaim,
		}
		attempt := SSOV2Attempt{Binding: binding, ID: ssoV2AttemptID, State: ssoV2State, Nonce: ssoV2Nonce}
		_, err := svc.StartSSOV2(t.Context(), attempt)
		require.ErrorIs(t, err, ErrSSOV2BindingRejected)
		_, err = svc.FinishSSOV2(t.Context(), attempt, "q4")
		require.ErrorIs(t, err, ErrSSOV2BindingRejected)
	})

	t.Run("declaration without methods fails both phases", func(t *testing.T) {
		legacy := &legacyOnlyPlugin{}
		h := newSSOV2Harness(t, legacy)
		_, err := h.svc.StartSSOV2(t.Context(), h.attempt)
		require.ErrorIs(t, err, ErrSSOV2Unavailable)
		id, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
		require.ErrorIs(t, err, ErrSSOV2Unavailable)
		require.Equal(t, SSOV2Identity{}, id)
	})

	t.Run("unimplemented at either phase terminates v2", func(t *testing.T) {
		plugin := &ssoV2TestPlugin{}
		h := newSSOV2Harness(t, plugin)
		plugin.setStartErr(authV2Unimplemented("missing start"))
		_, err := h.svc.StartSSOV2(t.Context(), h.attempt)
		require.ErrorIs(t, err, ErrSSOV2Unavailable)
		plugin.setStartErr(nil)
		plugin.setFinishErr(authV2Unimplemented("missing finish"))
		id, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
		require.ErrorIs(t, err, ErrSSOV2Unavailable)
		require.Equal(t, SSOV2Identity{}, id)
		_, _, webhookCalls := plugin.counts()
		require.Zero(t, webhookCalls)
	})

	t.Run("v2 records skip legacy discovery", func(t *testing.T) {
		record := ssoRecordWithAccess("v2-discovery", StatusActive, true, []string{"initiate"},
			webhookAccess{"initiate": manifest.WebhookAccessPublic},
			[]manifest.AuthProvider{{ID: "v2", DisplayName: "V2", Initiate: "initiate"}})
		record.AuthContract = manifest.AuthContractV2
		reg := NewRegistry()
		reg.Add(record)
		svc := &Service{registry: reg}
		require.Empty(t, svc.SSOProviders())
	})
}

type legacyOnlyPlugin struct{}

func (*legacyOnlyPlugin) OnEvent(context.Context, *pluginsdk.Event) error { return nil }

func (*legacyOnlyPlugin) HandleWebhook(context.Context, *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	return &pluginsdk.WebhookResponse{Status: 200, Body: []byte("ok")}, nil
}

func authV2Unimplemented(message string) error {
	return status.Error(codes.Unimplemented, message)
}

func testSSOV2StartInflightReplacement(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	plugin := &ssoV2TestPlugin{}
	plugin.startFn = func(req *pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse {
		close(entered)
		<-release
		return ssoV2ValidStartResponse(req)
	}
	h := newSSOV2Harness(t, plugin)
	type result struct {
		location string
		err      error
	}
	completed := make(chan result, 1)
	go func() {
		location, err := h.svc.StartSSOV2(context.Background(), h.attempt)
		completed <- result{location: location, err: err}
	}()
	<-entered
	h.rt.setLoaded(pluginruntime.LoadedIdentity{
		PluginID: h.record.ID, Generation: h.binding.RuntimeGeneration + 1,
		PackageDigest: h.binding.PackageDigest,
	}, true)
	close(release)

	got := <-completed
	require.ErrorIs(t, got.err, ErrSSOV2BindingRejected)
	require.Empty(t, got.location)
	start, finish, webhook := plugin.counts()
	require.Equal(t, 1, start)
	require.Zero(t, finish)
	require.Zero(t, webhook)
}

func testSSOV2InflightReplacement(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*ssoV2Harness, *ssoV2TestPlugin)
	}{
		{
			name: "runtime generation replaced with unchanged bytes",
			mutate: func(h *ssoV2Harness, _ *ssoV2TestPlugin) {
				h.rt.setLoaded(pluginruntime.LoadedIdentity{
					PluginID: h.record.ID, Generation: 8, PackageDigest: h.binding.PackageDigest,
				}, true)
			},
		},
		{
			name: "loaded bytes replaced under same ID",
			mutate: func(h *ssoV2Harness, _ *ssoV2TestPlugin) {
				require.NoError(t, os.WriteFile(filepath.Join(h.install, "server", "plugin"), []byte("replacement-bytes"), 0o755))
			},
		},
		{
			name: "remote process replaced",
			mutate: func(h *ssoV2Harness, _ *ssoV2TestPlugin) {
				h.rt.setRemote(nil)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			plugin := &ssoV2TestPlugin{}
			plugin.finishFn = func(req *pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
				close(entered)
				<-release
				return ssoV2ValidFinishResponse(req)
			}
			h := newSSOV2Harness(t, plugin)
			result := make(chan struct {
				identity SSOV2Identity
				err      error
			}, 1)
			go func() {
				identity, err := h.svc.FinishSSOV2(context.Background(), h.attempt, "q4")
				result <- struct {
					identity SSOV2Identity
					err      error
				}{identity, err}
			}()
			<-entered
			tc.mutate(h, plugin)
			close(release)
			got := <-result
			require.Error(t, got.err)
			require.Equal(t, SSOV2Identity{}, got.identity)
			start, finish, webhook := plugin.counts()
			require.Zero(t, start)
			require.Equal(t, 1, finish)
			require.Zero(t, webhook)
		})
	}

	t.Run("missing groups after pause fail closed", func(t *testing.T) {
		plugin := &ssoV2TestPlugin{}
		plugin.finishFn = func(req *pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
			resp := ssoV2ValidFinishResponse(req)
			resp.Success.Groups = nil
			return resp
		}
		h := newSSOV2Harness(t, plugin)
		identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
		require.Error(t, err)
		require.Equal(t, SSOV2Identity{}, identity)
	})
}

func testSSOV2NoFallback(t *testing.T) {
	plugin := &ssoV2TestPlugin{}
	plugin.startFn = func(*pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse {
		return &pluginsdk.AuthV2StartResponse{Error: &pluginsdk.AuthV2Error{Error: "invalid_token"}}
	}
	plugin.finishFn = func(*pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
		return &pluginsdk.AuthV2FinishResponse{Error: &pluginsdk.AuthV2Error{Error: "invalid_token"}}
	}
	h := newSSOV2Harness(t, plugin)
	bridge := &countingAuthBridge{}
	h.svc.SetAuthLoginBridge(bridge)
	location, err := h.svc.StartSSOV2(t.Context(), h.attempt)
	require.Error(t, err)
	require.Empty(t, location)
	identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
	require.Error(t, err)
	require.Equal(t, SSOV2Identity{}, identity)
	start, finish, webhook := plugin.counts()
	require.Equal(t, 1, start)
	require.Equal(t, 1, finish)
	require.Zero(t, webhook)
	require.Zero(t, bridge.calls)
}

type countingAuthBridge struct{ calls int32 }

func (b *countingAuthBridge) LoginExternal(*gin.Context, string, string, string, string) error {
	b.calls++
	return nil
}

func (b *countingAuthBridge) SessionCookieName() string { return "kandev_session" }
