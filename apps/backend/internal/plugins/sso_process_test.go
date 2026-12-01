package plugins

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	hcplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestSSOAdapterDispatchUsesIsolatedTLSProviderAndProcess(t *testing.T) {
	const (
		plugin   = "kandev-plugin-fixture-oidc"
		provider = "oidc"
		revision = "approved-fixture-revision"
		subject  = "fixture-account"
		email    = "sso-fixture@example.test"
	)
	remote := startSSOFixtureProcess(t, subject, email)
	service, _, fake := newTestService(t)
	service.SetRuntime(&ssoProcessRuntime{fakeRuntime: fake, remote: remote})
	record := ssoRecord(plugin, StatusActive, true, []string{"sso-start", "sso-callback"}, []manifest.AuthProvider{
		{ID: provider, DisplayName: "Fixture IdP", Initiate: "sso-start", Callback: "sso-callback"},
	})
	record.AgentToolPolicyVersion = revision
	service.registry.Add(record)
	idp := httptest.NewTLSServer(http.HandlerFunc(fixtureOIDCAuthorize))
	t.Cleanup(idp.Close)
	in := auth.SSOAdapterRequest{
		PluginID: plugin, ProviderID: provider, State: "fixture-state", Binding: "private-attempt",
		RedirectURI: "https://canonical.example.test/api/v1/auth/sso/callback/" + plugin + "/" + provider,
		Pins:        auth.SSOAdapterPins{Issuer: idp.URL, Endpoint: idp.URL + "/authorize", AdapterRevision: revision, Enabled: true},
	}
	start, err := service.DispatchSSOAdapter(t.Context(), in)
	require.NoError(t, err)
	require.NoError(t, auth.ValidateSSOAuthorizeURL(start.Location, in.Pins.Endpoint, in.State, in.RedirectURI))
	client := idp.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, start.Location, nil)
	require.NoError(t, err)
	redirect, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = redirect.Body.Close() }()
	location, err := redirect.Location()
	require.NoError(t, err)
	require.Equal(t, in.RedirectURI, location.Scheme+"://"+location.Host+location.Path)
	in.Callback, in.Query = true, location.RawQuery

	mismatch := in
	mismatch.Binding = "not-this-attempt"
	ignored, err := service.DispatchSSOAdapter(t.Context(), mismatch)
	require.NoError(t, err)
	require.Equal(t, auth.SSOExpired, ignored.Failure)
	mismatch = in
	mismatch.Pins.AdapterRevision = "replacement-revision"
	_, err = service.DispatchSSOAdapter(t.Context(), mismatch)
	require.ErrorIs(t, err, auth.SSOExpired)
	accepted, err := service.DispatchSSOAdapter(t.Context(), in)
	require.NoError(t, err)
	assertion, err := auth.DecodeSSOAssertion(accepted.Assertion, provider, in.Binding, in.Pins.Issuer)
	require.NoError(t, err)
	require.Equal(t, subject, assertion.Subject)
	require.Equal(t, email, assertion.Email)
	replay, err := service.DispatchSSOAdapter(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, auth.SSOExpired, replay.Failure)
}

func fixtureOIDCAuthorize(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	destination, err := url.Parse(params.Get("redirect_uri"))
	if err != nil || r.URL.Path != "/authorize" || params.Get("state") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	destination.RawQuery = url.Values{"state": {params.Get("state")}, "code": {"fixture-code"}}.Encode()
	http.Redirect(w, r, destination.String(), http.StatusSeeOther)
}

type ssoProcessRuntime struct {
	*fakeRuntime
	remote *pluginsdk.RemotePlugin
}

func (r *ssoProcessRuntime) Get(string) (*pluginsdk.RemotePlugin, bool) { return r.remote, true }

func startSSOFixtureProcess(t *testing.T, subject, email string) *pluginsdk.RemotePlugin {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "fixture-oidc")
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", binary, "./runtime/testdata/fixtureplugin")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))
	cmd := fixtureCommand(binary, t.TempDir())
	cmd.Env = append(cmd.Env, "KANDEV_FIXTURE_SSO_SUBJECT="+subject, "KANDEV_FIXTURE_SSO_EMAIL="+email)
	client := hcplugin.NewClient(&hcplugin.ClientConfig{
		HandshakeConfig:  pluginsdk.Handshake,
		Plugins:          map[string]hcplugin.Plugin{pluginsdk.PluginMapKey: &pluginsdk.GRPCPlugin{}},
		AllowedProtocols: []hcplugin.Protocol{hcplugin.ProtocolGRPC},
		AutoMTLS:         true,
		Cmd:              cmd,
		Logger:           hclog.NewNullLogger(),
	})
	t.Cleanup(client.Kill)
	rpc, err := client.Client()
	require.NoError(t, err)
	remote, err := rpc.Dispense(pluginsdk.PluginMapKey)
	require.NoError(t, err)
	return remote.(*pluginsdk.RemotePlugin)
}
