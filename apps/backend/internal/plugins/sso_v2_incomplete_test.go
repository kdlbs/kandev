package plugins

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"

	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

func testSSOV2Incomplete(t *testing.T) {
	t.Run("valid boundaries", testSSOV2ValidBoundaries)
	t.Run("finish response matrix", testSSOV2FinishResponseMatrix)
	t.Run("start response matrix", testSSOV2StartResponseMatrix)
	t.Run("binding and pre-dispatch rejections", testSSOV2BindingRejections)
}

func testSSOV2ValidBoundaries(t *testing.T) {
	cases := []struct {
		name      string
		groups    []string
		want      []string
		display   string
		wantError bool
	}{
		{name: "complete empty", groups: []string{}, want: []string{}},
		{name: "exact duplicate deduplication preserves case and whitespace",
			groups: []string{"team", "team", "Team", " team ", "team"}, want: []string{"team", "Team", " team "}},
		{name: "256 unique IDs", groups: uniqueGroupIDs(256), want: uniqueGroupIDs(256)},
		{name: "256 byte UTF-8 group ID", groups: []string{strings.Repeat("é", 128)}, want: []string{strings.Repeat("é", 128)}},
		{name: "128 KiB encoded response", groups: []string{"team"}, want: []string{"team"}, display: largeDisplayNameForResponse(t, 128<<10)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &ssoV2TestPlugin{}
			plugin.finishFn = func(req *pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
				resp := ssoV2ValidFinishResponse(req)
				resp.Success.Groups.Values = tc.groups
				resp.Success.DisplayName = tc.display
				return resp
			}
			h := newSSOV2Harness(t, plugin)
			identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
			require.NoError(t, err)
			require.Equal(t, ssoV2Issuer, identity.Issuer)
			require.Equal(t, "00u7", identity.Subject)
			require.Equal(t, "a@example.org", identity.Email)
			require.True(t, identity.EmailVerified)
			require.Equal(t, tc.want, identity.Groups)
			require.Equal(t, tc.display, identity.DisplayName)
		})
	}
}

func uniqueGroupIDs(count int) []string {
	values := make([]string, count)
	for index := range values {
		values[index] = fmt.Sprintf("group-%03d", index)
	}
	return values
}

func largeDisplayNameForResponse(t *testing.T, target int) string {
	t.Helper()
	response := &pluginv1.FinishAuthV2Response{Result: &pluginv1.FinishAuthV2Response_Success{
		Success: &pluginv1.FinishAuthV2Success{
			Version: 2, Attempt: "a9", Issuer: ssoV2Issuer, Subject: "00u7",
			Email: "a@example.org", EmailVerified: true, DisplayName: "x",
			Groups: &pluginv1.AuthV2GroupSet{
				Status: pluginv1.AuthV2GroupSetStatus_AUTH_V2_GROUP_SET_STATUS_COMPLETE,
				Values: []string{"team"},
			},
		},
	}}
	length := target - proto.Size(response) + 1
	for range 6 {
		response.GetSuccess().DisplayName = strings.Repeat("a", length)
		delta := target - proto.Size(response)
		if delta == 0 {
			return response.GetSuccess().DisplayName
		}
		length += delta
	}
	t.Fatalf("could not size response to %d bytes", target)
	return ""
}

func testSSOV2FinishResponseMatrix(t *testing.T) {
	modifyCases := []struct {
		name   string
		modify func(*pluginsdk.AuthV2FinishResponse)
	}{
		{name: "missing result", modify: func(r *pluginsdk.AuthV2FinishResponse) {
			r.Success, r.Error = nil, nil
		}},
		{name: "error invalid_token", modify: errorFinish("invalid_token")},
		{name: "error unavailable", modify: errorFinish("unavailable")},
		{name: "error unknown", modify: errorFinish("mystery")},
		{name: "error deadline", modify: errorFinish("deadline")},
		{name: "error cancelled", modify: errorFinish("cancelled")},
		{name: "version wrong", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Version = 1 })},
		{name: "attempt empty", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Attempt = "" })},
		{name: "attempt mismatched", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Attempt = "other" })},
		{name: "issuer mismatched", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Issuer = ssoV2Issuer + "/" })},
		{name: "issuer empty", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Issuer = "" })},
		{name: "subject empty", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Subject = "" })},
		{name: "subject whitespace", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Subject = " \t " })},
		{name: "email unverified", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.EmailVerified = false })},
		{name: "email empty", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Email = "" })},
		{name: "email malformed", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Email = "not-an-email" })},
		{name: "email display name", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Email = "A <a@example.org>" })},
		{name: "email whitespace", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Email = " a@example.org " })},
		{name: "email missing local", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Email = "@example.org" })},
		{name: "email missing domain", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Email = "a@" })},
		{name: "groups absent", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Groups = nil })},
		{name: "groups unspecified", modify: groupStatus(pluginsdk.AuthV2GroupSetStatusUnspecified)},
		{name: "groups partial", modify: groupStatus(pluginsdk.AuthV2GroupSetStatusPartial)},
		{name: "groups overage", modify: groupStatus(pluginsdk.AuthV2GroupSetStatusOverage)},
		{name: "groups pagination", modify: groupStatus(pluginsdk.AuthV2GroupSetStatusPagination)},
		{name: "groups unknown status", modify: groupStatus(pluginsdk.AuthV2GroupSetStatus(99))},
		{name: "group empty id", modify: groupValues([]string{""})},
		{name: "group whitespace id", modify: groupValues([]string{"   "})},
		{name: "group NUL id", modify: groupValues([]string{"bad\x00id"})},
		{name: "group invalid UTF-8 id", modify: groupValues([]string{string([]byte{0xff, 0xfe})})},
		{name: "257 unique raw groups", modify: groupValues(uniqueGroupIDs(257))},
		{name: "257 raw entries before deduplication", modify: groupValues(append(uniqueGroupIDs(256), "group-000"))},
		{name: "257 byte UTF-8 group ID", modify: groupValues([]string{strings.Repeat("é", 128) + "a"})},
		{name: "response one byte over 128 KiB", modify: successFinish(func(s *pluginsdk.AuthV2FinishSuccess) {
			s.DisplayName = largeDisplayNameForResponse(t, 128<<10+1)
		})},
	}
	for _, tc := range modifyCases {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &ssoV2TestPlugin{}
			plugin.finishFn = func(req *pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
				resp := ssoV2ValidFinishResponse(req)
				tc.modify(resp)
				return resp
			}
			h := newSSOV2Harness(t, plugin)
			identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
			require.Error(t, err)
			require.Equal(t, SSOV2Identity{}, identity)
			require.NotContains(t, err.Error(), "a@example.org")
			require.NotContains(t, err.Error(), "group-000")
			start, finish, webhook := plugin.counts()
			require.Zero(t, start)
			require.Equal(t, 1, finish)
			require.Zero(t, webhook)
		})
	}
	t.Run("nil response", func(t *testing.T) {
		plugin := &ssoV2TestPlugin{finishFn: func(*pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse { return nil }}
		h := newSSOV2Harness(t, plugin)
		identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
		require.Error(t, err)
		require.Equal(t, SSOV2Identity{}, identity)
	})
	for _, code := range []codes.Code{codes.DeadlineExceeded, codes.Canceled, codes.Unavailable, codes.Internal, codes.PermissionDenied} {
		t.Run("transport "+code.String(), func(t *testing.T) {
			plugin := &ssoV2TestPlugin{finishErr: status.Error(code, "private transport detail")}
			h := newSSOV2Harness(t, plugin)
			identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
			require.Error(t, err)
			require.Equal(t, SSOV2Identity{}, identity)
			require.NotContains(t, err.Error(), "private transport detail")
		})
	}
	t.Run("canceled host context", func(t *testing.T) {
		plugin := &ssoV2TestPlugin{}
		h := newSSOV2Harness(t, plugin)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		identity, err := h.svc.FinishSSOV2(ctx, h.attempt, "q4")
		require.Error(t, err)
		require.Equal(t, SSOV2Identity{}, identity)
	})
}

func errorFinish(code string) func(*pluginsdk.AuthV2FinishResponse) {
	return func(r *pluginsdk.AuthV2FinishResponse) {
		r.Success = nil
		r.Error = &pluginsdk.AuthV2Error{Error: code}
	}
}

func successFinish(change func(*pluginsdk.AuthV2FinishSuccess)) func(*pluginsdk.AuthV2FinishResponse) {
	return func(r *pluginsdk.AuthV2FinishResponse) { change(r.Success) }
}

func groupStatus(status pluginsdk.AuthV2GroupSetStatus) func(*pluginsdk.AuthV2FinishResponse) {
	return successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Groups.Status = status })
}

func groupValues(values []string) func(*pluginsdk.AuthV2FinishResponse) {
	return successFinish(func(s *pluginsdk.AuthV2FinishSuccess) { s.Groups.Values = values })
}

func testSSOV2StartResponseMatrix(t *testing.T) {
	valid := func(req *pluginsdk.AuthV2StartRequest) string {
		return ssoV2ValidStartResponse(req).Success.AuthorizationURL
	}
	modifyCases := []struct {
		name   string
		modify func(string) *pluginsdk.AuthV2StartResponse
	}{
		{name: "missing result", modify: func(string) *pluginsdk.AuthV2StartResponse {
			return &pluginsdk.AuthV2StartResponse{}
		}},
		{name: "error invalid_token", modify: startError("invalid_token")},
		{name: "error unavailable", modify: startError("unavailable")},
		{name: "error unknown", modify: startError("mystery")},
		{name: "error expired", modify: startError("expired")},
		{name: "attempt mismatched", modify: func(raw string) *pluginsdk.AuthV2StartResponse {
			return &pluginsdk.AuthV2StartResponse{Success: &pluginsdk.AuthV2StartSuccess{Attempt: "other", AuthorizationURL: raw}}
		}},
		{name: "attempt empty", modify: func(raw string) *pluginsdk.AuthV2StartResponse {
			return &pluginsdk.AuthV2StartResponse{Success: &pluginsdk.AuthV2StartSuccess{AuthorizationURL: raw}}
		}},
	}
	for _, mutation := range []struct {
		name   string
		mutate func(*url.URL)
	}{
		{"wrong endpoint path", func(u *url.URL) { u.Path = "/different" }},
		{"wrong endpoint host", func(u *url.URL) { u.Host = "other.example" }},
		{"wrong endpoint port", func(u *url.URL) { u.Host += ":444" }},
		{"http endpoint", func(u *url.URL) { u.Scheme = "http" }},
		{"changed fixed query", func(u *url.URL) { q := u.Query(); q.Set("scope", "openid"); u.RawQuery = q.Encode() }},
		{"extra fixed query value", func(u *url.URL) { q := u.Query(); q.Add("scope", "openid"); u.RawQuery = q.Encode() }},
		{"missing state", func(u *url.URL) { q := u.Query(); q.Del("state"); u.RawQuery = q.Encode() }},
		{"wrong state", func(u *url.URL) { q := u.Query(); q.Set("state", "wrong"); u.RawQuery = q.Encode() }},
		{"duplicate state", func(u *url.URL) { q := u.Query(); q.Add("state", q.Get("state")); u.RawQuery = q.Encode() }},
		{"wrong nonce", func(u *url.URL) { q := u.Query(); q.Set("nonce", "wrong"); u.RawQuery = q.Encode() }},
		{"duplicate nonce", func(u *url.URL) { q := u.Query(); q.Add("nonce", q.Get("nonce")); u.RawQuery = q.Encode() }},
		{"wrong client", func(u *url.URL) { q := u.Query(); q.Set("client_id", "other"); u.RawQuery = q.Encode() }},
		{"duplicate client", func(u *url.URL) { q := u.Query(); q.Add("client_id", q.Get("client_id")); u.RawQuery = q.Encode() }},
		{"wrong redirect", func(u *url.URL) {
			q := u.Query()
			q.Set("redirect_uri", "https://evil.example/cb")
			u.RawQuery = q.Encode()
		}},
		{"duplicate redirect", func(u *url.URL) {
			q := u.Query()
			q.Add("redirect_uri", q.Get("redirect_uri"))
			u.RawQuery = q.Encode()
		}},
		{"response type token", func(u *url.URL) { q := u.Query(); q.Set("response_type", "token"); u.RawQuery = q.Encode() }},
		{"duplicate response type", func(u *url.URL) { q := u.Query(); q.Add("response_type", "code"); u.RawQuery = q.Encode() }},
		{"plain PKCE method", func(u *url.URL) { q := u.Query(); q.Set("code_challenge_method", "plain"); u.RawQuery = q.Encode() }},
		{"missing PKCE challenge", func(u *url.URL) { q := u.Query(); q.Del("code_challenge"); u.RawQuery = q.Encode() }},
		{"short PKCE challenge", func(u *url.URL) { q := u.Query(); q.Set("code_challenge", "c3"); u.RawQuery = q.Encode() }},
		{"padded PKCE challenge", func(u *url.URL) {
			q := u.Query()
			q.Set("code_challenge", ssoV2Challenge()+"=")
			u.RawQuery = q.Encode()
		}},
		{"duplicate PKCE challenge", func(u *url.URL) {
			q := u.Query()
			q.Add("code_challenge", q.Get("code_challenge"))
			u.RawQuery = q.Encode()
		}},
		{"form post response mode", func(u *url.URL) { q := u.Query(); q.Set("response_mode", "form_post"); u.RawQuery = q.Encode() }},
		{"duplicate response mode", func(u *url.URL) {
			q := u.Query()
			q.Add("response_mode", "query")
			q.Add("response_mode", "query")
			u.RawQuery = q.Encode()
		}},
		{"extra unknown parameter", func(u *url.URL) { q := u.Query(); q.Set("unexpected", "1"); u.RawQuery = q.Encode() }},
		{"fragment", func(u *url.URL) { u.Fragment = "fragment" }},
		{"empty fragment marker", func(u *url.URL) { u.RawQuery += "#" }},
	} {
		name, mutate := mutation.name, mutation.mutate
		modifyCases = append(modifyCases, struct {
			name   string
			modify func(string) *pluginsdk.AuthV2StartResponse
		}{
			name: name,
			modify: func(raw string) *pluginsdk.AuthV2StartResponse {
				parsed, err := url.Parse(raw)
				if err != nil {
					t.Fatal(err)
				}
				mutate(parsed)
				return &pluginsdk.AuthV2StartResponse{Success: &pluginsdk.AuthV2StartSuccess{Attempt: ssoV2AttemptID, AuthorizationURL: parsed.String()}}
			},
		})
	}
	modifyCases = append(modifyCases, struct {
		name   string
		modify func(string) *pluginsdk.AuthV2StartResponse
	}{name: "response_mode query accepted", modify: func(raw string) *pluginsdk.AuthV2StartResponse {
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		query := parsed.Query()
		query.Set("response_mode", "query")
		parsed.RawQuery = query.Encode()
		return &pluginsdk.AuthV2StartResponse{Success: &pluginsdk.AuthV2StartSuccess{Attempt: ssoV2AttemptID, AuthorizationURL: parsed.String()}}
	}})
	for _, tc := range modifyCases {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &ssoV2TestPlugin{}
			plugin.startFn = func(req *pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse {
				return tc.modify(valid(req))
			}
			h := newSSOV2Harness(t, plugin)
			location, err := h.svc.StartSSOV2(t.Context(), h.attempt)
			if tc.name == "response_mode query accepted" {
				require.NoError(t, err)
				require.NotEmpty(t, location)
				return
			}
			require.Error(t, err)
			require.Empty(t, location)
			start, finish, webhook := plugin.counts()
			require.Equal(t, 1, start)
			require.Zero(t, finish)
			require.Zero(t, webhook)
		})
	}
}

func startError(code string) func(string) *pluginsdk.AuthV2StartResponse {
	return func(string) *pluginsdk.AuthV2StartResponse {
		return &pluginsdk.AuthV2StartResponse{Error: &pluginsdk.AuthV2Error{Error: code}}
	}
}

func testSSOV2BindingRejections(t *testing.T) {
	t.Run("missing plugin", func(t *testing.T) {
		plugin := &ssoV2TestPlugin{}
		h := newSSOV2Harness(t, plugin)
		h.binding.PluginID = "missing"
		h.attempt.Binding = h.binding
		_, err := h.svc.StartSSOV2(t.Context(), h.attempt)
		require.ErrorIs(t, err, ErrSSOV2BindingRejected)
		_, err = h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
		require.ErrorIs(t, err, ErrSSOV2BindingRejected)
		start, finish, _ := plugin.counts()
		require.Zero(t, start)
		require.Zero(t, finish)
	})
	recordCases := []struct {
		name   string
		modify func(*store.Record)
	}{
		{"disabled", func(r *store.Record) { r.Status = StatusDisabled }},
		{"error status", func(r *store.Record) { r.Status = StatusError }},
		{"auth capability absent", func(r *store.Record) { r.Capabilities.Auth = false }},
		{"legacy contract", func(r *store.Record) { r.AuthContract = 0 }},
		{"unsupported contract", func(r *store.Record) { r.AuthContract = 1 }},
		{"remote runtime", func(r *store.Record) { r.Runtime.Type = "remote" }},
	}
	for _, tc := range recordCases {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &ssoV2TestPlugin{}
			h := newSSOV2Harness(t, plugin)
			changed := *h.record
			changed.Manifest = h.record.Clone()
			tc.modify(&changed)
			h.svc.registry.Add(&changed)
			_, err := h.svc.StartSSOV2(t.Context(), h.attempt)
			require.ErrorIs(t, err, ErrSSOV2BindingRejected)
			_, err = h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
			require.ErrorIs(t, err, ErrSSOV2BindingRejected)
			start, finish, _ := plugin.counts()
			require.Zero(t, start)
			require.Zero(t, finish)
		})
	}
	runtimeCases := []struct {
		name   string
		modify func(*ssoV2Harness)
	}{
		{"identity unavailable", func(h *ssoV2Harness) { h.rt.setLoaded(h.rt.loaded, false) }},
		{"loaded generation changed", func(h *ssoV2Harness) {
			identity := h.rt.loaded
			identity.Generation++
			h.rt.setLoaded(identity, true)
		}},
		{"loaded digest changed", func(h *ssoV2Harness) {
			identity := h.rt.loaded
			identity.PackageDigest = "sha256:" + strings.Repeat("b", 64)
			h.rt.setLoaded(identity, true)
		}},
		{"loaded plugin id changed", func(h *ssoV2Harness) {
			identity := h.rt.loaded
			identity.PluginID = "other"
			h.rt.setLoaded(identity, true)
		}},
		{"disk bytes changed", func(h *ssoV2Harness) {
			require.NoError(t, os.WriteFile(filepath.Join(h.install, "server", "plugin"), []byte("changed-before-dispatch"), 0o755))
		}},
		{"runtime missing", func(h *ssoV2Harness) { h.svc.SetRuntime(nil) }},
	}
	for _, tc := range runtimeCases {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &ssoV2TestPlugin{}
			h := newSSOV2Harness(t, plugin)
			tc.modify(h)
			_, err := h.svc.StartSSOV2(t.Context(), h.attempt)
			require.Error(t, err)
			_, err = h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
			require.Error(t, err)
			start, finish, _ := plugin.counts()
			require.Zero(t, start)
			require.Zero(t, finish)
		})
	}
	bindingCases := []struct {
		name   string
		modify func(*SSOV2Attempt)
	}{
		{"empty plugin id", func(a *SSOV2Attempt) { a.Binding.PluginID = "" }},
		{"missing package digest", func(a *SSOV2Attempt) { a.Binding.PackageDigest = "" }},
		{"malformed package digest", func(a *SSOV2Attempt) { a.Binding.PackageDigest = "md5:abc" }},
		{"zero runtime generation", func(a *SSOV2Attempt) { a.Binding.RuntimeGeneration = 0 }},
		{"empty binding", func(a *SSOV2Attempt) { a.Binding.Binding = "" }},
		{"zero revision", func(a *SSOV2Attempt) { a.Binding.Revision = 0 }},
		{"http issuer", func(a *SSOV2Attempt) { a.Binding.Issuer = "http://id.example/oauth2/default" }},
		{"issuer query", func(a *SSOV2Attempt) { a.Binding.Issuer = ssoV2Issuer + "?x=1" }},
		{"issuer fragment", func(a *SSOV2Attempt) { a.Binding.Issuer = ssoV2Issuer + "#x" }},
		{"issuer userinfo", func(a *SSOV2Attempt) { a.Binding.Issuer = "https://user@id.example/oauth2/default" }},
		{"http endpoint", func(a *SSOV2Attempt) { a.Binding.Endpoint = strings.Replace(a.Binding.Endpoint, "https:", "http:", 1) }},
		{"endpoint fragment", func(a *SSOV2Attempt) { a.Binding.Endpoint += "#x" }},
		{"duplicate fixed query", func(a *SSOV2Attempt) { a.Binding.Endpoint += "&client_id=web7" }},
		{"empty client id", func(a *SSOV2Attempt) { a.Binding.ClientID = "" }},
		{"http redirect", func(a *SSOV2Attempt) { a.Binding.RedirectURI = "http://team.example/cb" }},
		{"redirect fragment", func(a *SSOV2Attempt) { a.Binding.RedirectURI += "#x" }},
		{"empty group claim", func(a *SSOV2Attempt) { a.Binding.GroupClaim = "" }},
		{"group claim whitespace", func(a *SSOV2Attempt) { a.Binding.GroupClaim = "bad claim" }},
		{"empty attempt", func(a *SSOV2Attempt) { a.ID = "" }},
		{"empty state", func(a *SSOV2Attempt) { a.State = "" }},
		{"empty nonce", func(a *SSOV2Attempt) { a.Nonce = "" }},
	}
	for _, tc := range bindingCases {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &ssoV2TestPlugin{}
			h := newSSOV2Harness(t, plugin)
			tc.modify(&h.attempt)
			_, err := h.svc.StartSSOV2(t.Context(), h.attempt)
			require.Error(t, err)
			_, err = h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
			require.Error(t, err)
			start, finish, _ := plugin.counts()
			require.Zero(t, start)
			require.Zero(t, finish)
		})
	}
	t.Run("empty finish code", func(t *testing.T) {
		plugin := &ssoV2TestPlugin{}
		h := newSSOV2Harness(t, plugin)
		_, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "")
		require.Error(t, err)
		start, finish, _ := plugin.counts()
		require.Zero(t, start)
		require.Zero(t, finish)
	})
}
