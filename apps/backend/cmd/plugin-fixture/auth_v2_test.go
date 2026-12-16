package main

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kdlbs/kandev/pluginsdk"
)

const fixtureAuthV2Issuer = "https://id.example/oauth2/default"

func fixtureAuthV2StartRequest(state string) *pluginsdk.AuthV2StartRequest {
	return &pluginsdk.AuthV2StartRequest{
		Version: 2, Binding: "b7", Revision: 4, Attempt: "a9:" + state,
		Issuer: fixtureAuthV2Issuer, ClientID: "web7",
		RedirectURI: "https://team.example/api/v1/sso/b7/callback",
		State:       state, Nonce: "n2:" + state, GroupClaim: "groups",
	}
}

func fixtureAuthV2FinishRequest(start *pluginsdk.AuthV2StartRequest, code string) *pluginsdk.AuthV2FinishRequest {
	return &pluginsdk.AuthV2FinishRequest{
		Version: start.Version, Binding: start.Binding, Revision: start.Revision,
		Attempt: start.Attempt, State: start.State, Code: code,
	}
}

func startFixtureAuthV2(t *testing.T, p *fixturePlugin, req *pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse {
	t.Helper()
	resp, err := p.StartAuthV2(context.Background(), req)
	if err != nil {
		t.Fatalf("StartAuthV2() error = %v", err)
	}
	return resp
}

func TestFixtureAuthV2StartReturnsPinnedAuthorizationURL(t *testing.T) {
	p := &fixturePlugin{}
	req := fixtureAuthV2StartRequest("r1")
	resp := startFixtureAuthV2(t, p, req)
	if resp.Success == nil || resp.Error != nil {
		t.Fatalf("StartAuthV2() = %+v, want success", resp)
	}
	if resp.Success.Attempt != req.Attempt {
		t.Fatalf("success attempt = %q, want %q", resp.Success.Attempt, req.Attempt)
	}
	location, err := url.Parse(resp.Success.AuthorizationURL)
	if err != nil {
		t.Fatalf("parse authorization URL: %v", err)
	}
	if got := location.Scheme + "://" + location.Host + location.Path; got != fixtureAuthV2Issuer+"/v1/authorize" {
		t.Fatalf("authorization endpoint = %q", got)
	}
	if location.Fragment != "" {
		t.Fatal("authorization URL must not contain a fragment")
	}
	query := location.Query()
	want := map[string]string{
		"client_id": req.ClientID, "response_type": "code", "scope": "openid email groups",
		"redirect_uri": req.RedirectURI, "state": req.State, "nonce": req.Nonce,
		"code_challenge_method": "S256",
	}
	for key, value := range want {
		if got := query.Get(key); got != value || len(query[key]) != 1 {
			t.Fatalf("query %s = %v, want [%q]", key, query[key], value)
		}
	}
	if len(query["code_challenge"]) != 1 || len(query.Get("code_challenge")) < 43 {
		t.Fatalf("code_challenge = %v, want one S256 challenge", query["code_challenge"])
	}
}

func TestFixtureAuthV2RejectsIncompleteStart(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(*pluginsdk.AuthV2StartRequest)
	}{
		{"version", func(r *pluginsdk.AuthV2StartRequest) { r.Version = 1 }},
		{"binding", func(r *pluginsdk.AuthV2StartRequest) { r.Binding = "" }},
		{"revision", func(r *pluginsdk.AuthV2StartRequest) { r.Revision = 0 }},
		{"attempt", func(r *pluginsdk.AuthV2StartRequest) { r.Attempt = "" }},
		{"issuer", func(r *pluginsdk.AuthV2StartRequest) { r.Issuer = "http://id.example" }},
		{"client", func(r *pluginsdk.AuthV2StartRequest) { r.ClientID = "" }},
		{"redirect", func(r *pluginsdk.AuthV2StartRequest) { r.RedirectURI = "http://team.example/callback" }},
		{"state", func(r *pluginsdk.AuthV2StartRequest) { r.State = "" }},
		{"nonce", func(r *pluginsdk.AuthV2StartRequest) { r.Nonce = "" }},
		{"group claim", func(r *pluginsdk.AuthV2StartRequest) { r.GroupClaim = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := fixtureAuthV2StartRequest("r1")
			tc.modify(req)
			resp := startFixtureAuthV2(t, &fixturePlugin{}, req)
			if resp.Success != nil || resp.Error == nil || resp.Error.Error == "" {
				t.Fatalf("StartAuthV2() = %+v, want typed error only", resp)
			}
		})
	}
}

func TestFixtureAuthV2FinishReturnsFactsOnce(t *testing.T) {
	t.Setenv("KANDEV_FIXTURE_AUTH_SUBJECT", "00u7")
	t.Setenv("KANDEV_FIXTURE_AUTH_EMAIL", "a@example.org")
	t.Setenv("KANDEV_FIXTURE_AUTH_DISPLAY_NAME", "A")
	t.Setenv("KANDEV_FIXTURE_AUTH_GROUPS", "team,Platform-Admin, Team ")
	p := &fixturePlugin{}
	req := fixtureAuthV2StartRequest("r1")
	if resp := startFixtureAuthV2(t, p, req); resp.Success == nil {
		t.Fatalf("start failed: %+v", resp)
	}
	resp, err := p.FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(req, "q4"))
	if err != nil {
		t.Fatalf("FinishAuthV2() error = %v", err)
	}
	if resp.Success == nil || resp.Error != nil {
		t.Fatalf("FinishAuthV2() = %+v, want success", resp)
	}
	success := resp.Success
	if success.Version != 2 || success.Attempt != req.Attempt || success.Issuer != req.Issuer ||
		success.Subject != "00u7" || success.Email != "a@example.org" || !success.EmailVerified || success.DisplayName != "A" {
		t.Fatalf("facts = %+v", success)
	}
	if success.Groups == nil || success.Groups.Status != pluginsdk.AuthV2GroupSetStatusComplete ||
		len(success.Groups.Values) != 3 || success.Groups.Values[1] != "Platform-Admin" || success.Groups.Values[2] != " Team " {
		t.Fatalf("groups = %+v", success.Groups)
	}
	replay, err := p.FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(req, "q4"))
	if err != nil {
		t.Fatalf("replay call error = %v", err)
	}
	if replay.Success != nil || replay.Error == nil {
		t.Fatalf("replay = %+v, want typed error", replay)
	}
	reuse := startFixtureAuthV2(t, p, req)
	if reuse.Success != nil || reuse.Error == nil {
		t.Fatalf("reusing consumed state on start = %+v, want typed error", reuse)
	}
}

func TestFixtureAuthV2SupportsCompleteEmptyGroups(t *testing.T) {
	t.Setenv("KANDEV_FIXTURE_AUTH_GROUPS", "")
	p := &fixturePlugin{}
	req := fixtureAuthV2StartRequest("empty")
	startFixtureAuthV2(t, p, req)
	resp, err := p.FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(req, "q4"))
	if err != nil || resp.Success == nil || resp.Success.Groups == nil {
		t.Fatalf("FinishAuthV2() = %+v, %v; want present complete groups", resp, err)
	}
	if resp.Success.Groups.Status != pluginsdk.AuthV2GroupSetStatusComplete || len(resp.Success.Groups.Values) != 0 {
		t.Fatalf("groups = %+v, want complete empty", resp.Success.Groups)
	}
}

func TestFixtureAuthV2RejectsReplayExpirySwapRevisionAndWrongPhase(t *testing.T) {
	p := &fixturePlugin{}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	p.authV2.now = func() time.Time { return now }
	p.authV2.ttl = 5 * time.Minute

	req := fixtureAuthV2StartRequest("expiry")
	startFixtureAuthV2(t, p, req)
	now = now.Add(5 * time.Minute)
	expired, err := p.FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(req, "q4"))
	if err != nil || expired.Success != nil || expired.Error == nil {
		t.Fatalf("expired finish = %+v, %v; want typed error", expired, err)
	}

	first := fixtureAuthV2StartRequest("first")
	second := fixtureAuthV2StartRequest("second")
	startFixtureAuthV2(t, p, first)
	startFixtureAuthV2(t, p, second)
	swapped := fixtureAuthV2FinishRequest(first, "q4")
	swapped.State = second.State
	rejected, err := p.FinishAuthV2(context.Background(), swapped)
	if err != nil || rejected.Success != nil || rejected.Error == nil {
		t.Fatalf("swapped finish = %+v, %v; want typed error", rejected, err)
	}
	staleRevision := fixtureAuthV2FinishRequest(first, "q4")
	staleRevision.Revision++
	rejected, err = p.FinishAuthV2(context.Background(), staleRevision)
	if err != nil || rejected.Success != nil || rejected.Error == nil {
		t.Fatalf("stale revision finish = %+v, %v; want typed error", rejected, err)
	}
	wrongPhase, err := p.FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(first, "q4"))
	if err != nil || wrongPhase.Success == nil {
		t.Fatalf("original finish after rejected variants = %+v, %v", wrongPhase, err)
	}
	restarted := &fixturePlugin{}
	restartReq := fixtureAuthV2StartRequest("restart")
	startFixtureAuthV2(t, restarted, restartReq)
	afterRestart, err := (&fixturePlugin{}).FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(restartReq, "q4"))
	if err != nil || afterRestart.Success != nil || afterRestart.Error == nil {
		t.Fatalf("finish after restart = %+v, %v; want typed error", afterRestart, err)
	}
	unknown, err := p.FinishAuthV2(context.Background(), &pluginsdk.AuthV2FinishRequest{Version: 2, Binding: "b7", Revision: 4, Attempt: "missing", State: "missing", Code: "q4"})
	if err != nil || unknown.Success != nil || unknown.Error == nil {
		t.Fatalf("finish without start = %+v, %v; want typed error", unknown, err)
	}
}

func TestFixtureAuthV2DeniedCodeReturnsTypedError(t *testing.T) {
	p := &fixturePlugin{}
	req := fixtureAuthV2StartRequest("denied")
	startFixtureAuthV2(t, p, req)
	resp, err := p.FinishAuthV2(context.Background(), fixtureAuthV2FinishRequest(req, "denied"))
	if err != nil || resp.Success != nil || resp.Error == nil {
		t.Fatalf("denied finish = %+v, %v; want typed error", resp, err)
	}
	if !strings.Contains(resp.Error.Error, "token") && resp.Error.Error != "unavailable" && resp.Error.Error != "expired" && resp.Error.Error != "invalid_request" {
		t.Fatalf("denied error = %q, want sanitized code", resp.Error.Error)
	}
}

func TestFixtureDefaultManifestStaysLegacyAndTestManifestDeclaresV2(t *testing.T) {
	def, err := manifest.Parse(fixtureManifestYAML)
	if err != nil {
		t.Fatal(err)
	}
	if def.Capabilities.Auth || def.AuthContract != 0 {
		t.Fatalf("default fixture manifest must stay unchanged, got auth=%v contract=%d", def.Capabilities.Auth, def.AuthContract)
	}
	testOnly := []byte(`
id: kandev-plugin-e2e-auth-v2
api_version: 2
version: 1.0.0
display_name: Fixture Auth V2
capabilities:
  auth: true
auth_contract: 2
runtime:
  type: binary
  executables:
    linux-amd64: server/plugin
`)
	v2, err := manifest.Parse(testOnly)
	if err != nil {
		t.Fatal(err)
	}
	if err := v2.Validate(); err != nil {
		t.Fatalf("test-only manifest Validate() = %v", err)
	}
	if v2.AuthContract != manifest.AuthContractV2 || !v2.Capabilities.Auth {
		t.Fatalf("test-only manifest = %+v", v2)
	}
}
