package backendapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	filepath "path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
)

const fixtureFinishBarrierEnv = "KANDEV_FIXTURE_AUTH_FINISH_BARRIER_URL"

func TestPluginSSOV2AdapterWiresNonceAndRejectsApprovalRevokedDuringRPC(t *testing.T) {
	binary := buildBackendappSSOFixtureBinary(t)
	t.Run("real fixture finishes with the host nonce", func(t *testing.T) {
		t.Setenv(fixtureFinishBarrierEnv, "")
		_, adapter, binding, snapshot, _ := newBackendappSSOAdapterHarness(t, binary)
		startPluginSSOAttempt(t, adapter, binding, snapshot, "attempt-success", "state-success", "nonce-success")
		assertion, err := adapter.Finish(t.Context(), snapshot, "attempt-success", "state-success", "nonce-success", "code-success")
		if err != nil {
			t.Fatalf("finish through real plugin adapter: %v", err)
		}
		if assertion.Issuer != binding.Issuer || assertion.Subject == "" || !assertion.EmailVerified {
			t.Fatalf("real plugin assertion = %+v, want verified fixture identity", assertion)
		}
	})

	t.Run("approval revision revoked while real RPC is blocked", func(t *testing.T) {
		entered := make(chan struct{})
		release := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			w.WriteHeader(http.StatusNoContent)
		}))
		t.Cleanup(server.Close)
		t.Setenv(fixtureFinishBarrierEnv, server.URL)
		_, adapter, binding, snapshot, approval := newBackendappSSOAdapterHarness(t, binary)
		startPluginSSOAttempt(t, adapter, binding, snapshot, "attempt-revoked", "state-revoked", "nonce-revoked")

		type finishResult struct {
			assertion auth.SSOV2Assertion
			err       error
		}
		finished := make(chan finishResult, 1)
		go func() {
			assertion, err := adapter.Finish(t.Context(), snapshot, "attempt-revoked", "state-revoked", "nonce-revoked", "code-revoked")
			finished <- finishResult{assertion: assertion, err: err}
		}()
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			close(release)
			t.Fatal("real plugin FinishAuthV2 did not reach the in-flight RPC barrier")
		}
		approval.advanceRevision()
		close(release)
		select {
		case result := <-finished:
			if !errors.Is(result.err, plugins.ErrSSOV2BindingRejected) || !reflect.DeepEqual(result.assertion, auth.SSOV2Assertion{}) {
				t.Fatalf("revoked in-flight finish = %+v, %v; want binding rejection and no assertion", result.assertion, result.err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("real plugin FinishAuthV2 did not return after barrier release")
		}
	})
}

type backendappSSOApproval struct {
	mu      sync.RWMutex
	binding plugins.SSOV2Binding
}

func (a *backendappSSOApproval) current(_ context.Context, binding plugins.SSOV2Binding) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return binding == a.binding
}

func (a *backendappSSOApproval) advanceRevision() {
	a.mu.Lock()
	a.binding.Revision++
	a.mu.Unlock()
}

func buildBackendappSSOFixtureBinary(t *testing.T) []byte {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "plugin-fixture")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-p=1", "-o", binary, ".")
	command.Dir = filepath.Join("..", "..", "cmd", "plugin-fixture")
	env := os.Environ()
	env = append(env, "CGO_ENABLED=0")
	command.Env = env
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build real plugin fixture: %v\n%s", err, output)
	}
	contents, err := os.ReadFile(binary)
	if err != nil {
		t.Fatalf("read plugin fixture binary: %v", err)
	}
	return contents
}

func newBackendappSSOAdapterHarness(
	t *testing.T, binary []byte,
) (*plugins.Service, pluginSSOV2Adapter, authstore.SSOProviderBinding, auth.SSOV2BindingSnapshot, *backendappSSOApproval) {
	t.Helper()
	pluginDir := t.TempDir()
	log := newTestLogger()
	service := plugins.NewService(pluginstore.NewFSStore(pluginDir), plugins.NewRegistry(), nil, log)
	if err := service.SetPluginsDir(pluginDir); err != nil {
		t.Fatalf("set plugins directory: %v", err)
	}
	manager := pluginruntime.NewManager(pluginDir, nil, log, pluginruntime.WithPingInterval(time.Hour))
	service.SetRuntime(manager)
	t.Cleanup(func() {
		_ = service.Close()
		manager.StopAll()
	})
	platformKey := goruntime.GOOS + "-" + goruntime.GOARCH
	manifestYAML := "id: fixture-auth-v2\napi_version: 2\nversion: 1.0.0\n" +
		"display_name: Fixture Auth V2\ncapabilities:\n  auth: true\nauth_contract: 2\nruntime:\n" +
		"  type: binary\n  executables:\n    " + platformKey + ": server/plugin\n"
	var archive bytes.Buffer
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(manifestYAML), "server/plugin": binary,
	}); err != nil {
		t.Fatalf("write fixture package: %v", err)
	}
	installed, err := service.Install(t.Context(), &archive)
	if err != nil {
		t.Fatalf("install fixture plugin: %v", err)
	}
	loaded, ok := manager.LoadedIdentity(installed.ID)
	if !ok {
		t.Fatal("fixture plugin process did not report a loaded identity")
	}
	issuer := "https://id.example/oauth2/default"
	binding := authstore.SSOProviderBinding{
		ID: "binding-v2", PluginID: installed.ID, PackageDigest: loaded.PackageDigest,
		ConfigSHA256: "config-digest", ApprovedDigest: loaded.PackageDigest, Revision: 1,
		Issuer: issuer, AuthorizationEndpoint: issuer + "/v1/authorize?client_id=web7&response_type=code&scope=openid%20email%20groups",
		CanonicalOrigin: "https://team.example", ClientID: "web7", GroupClaim: "groups",
	}
	adapter := pluginSSOV2Adapter{plugins: service}
	redirectURI := binding.CanonicalOrigin + "/api/v1/sso/" + url.PathEscape(binding.ID) + "/callback"
	snapshot, err := adapter.Resolve(t.Context(), binding, redirectURI)
	if err != nil {
		t.Fatalf("resolve through real plugin adapter: %v", err)
	}
	approval := &backendappSSOApproval{binding: pluginBindingFromAuth(snapshot)}
	service.SetSSOV2BindingCheck(approval.current)
	return service, adapter, binding, snapshot, approval
}

func startPluginSSOAttempt(
	t *testing.T, adapter pluginSSOV2Adapter, binding authstore.SSOProviderBinding,
	snapshot auth.SSOV2BindingSnapshot, attemptID, state, nonce string,
) {
	t.Helper()
	location, err := adapter.Start(t.Context(), snapshot, attemptID, state, nonce)
	if err != nil {
		t.Fatalf("start through real plugin adapter: %v", err)
	}
	endpoint, _, _ := strings.Cut(binding.AuthorizationEndpoint, "?")
	if !strings.HasPrefix(location, endpoint) {
		t.Fatalf("fixture authorization URL = %q, want pinned endpoint prefix", location)
	}
}
