package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
)

type fixtureAuth struct {
	mu      sync.Mutex
	pending map[string]fixtureAuthAttempt
}

type fixtureAuthAttempt struct {
	binding, issuer, endpoint, redirect string
	expires                             time.Time
}

func (a *fixtureAuth) handle(req *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	h := req.Headers
	state := h["X-Kandev-Login-State"]
	attempt := fixtureAuthAttempt{
		binding: h["X-Kandev-Login-Binding"], issuer: h["X-Kandev-Login-Issuer"],
		endpoint: h["X-Kandev-Login-Authorization-Endpoint"], redirect: h["X-Kandev-Login-Redirect-Uri"],
	}
	if h["X-Kandev-Login-Version"] != "2" || state == "" || attempt.binding == "" || attempt.issuer == "" || attempt.endpoint == "" || attempt.redirect == "" {
		return &pluginsdk.WebhookResponse{Status: http.StatusBadRequest}, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if req.WebhookKey == "sso-start" {
		return a.start(state, attempt)
	}
	return a.complete(req.Query, state, attempt)
}

func (a *fixtureAuth) start(state string, attempt fixtureAuthAttempt) (*pluginsdk.WebhookResponse, error) {
	now := time.Now()
	if a.pending == nil {
		a.pending = make(map[string]fixtureAuthAttempt)
	}
	for key, existing := range a.pending {
		if !now.Before(existing.expires) {
			delete(a.pending, key)
		}
	}
	if len(a.pending) >= 4096 {
		return fixtureAuthFailure(http.StatusServiceUnavailable, "unavailable"), nil
	}
	target, err := url.Parse(attempt.endpoint)
	if err != nil {
		return nil, err
	}
	params := target.Query()
	params.Set("state", state)
	params.Set("redirect_uri", attempt.redirect)
	params.Set("response_type", "code")
	target.RawQuery = params.Encode()
	attempt.expires = now.Add(10 * time.Minute)
	a.pending[state] = attempt
	return &pluginsdk.WebhookResponse{Status: http.StatusFound, Headers: map[string]string{"Location": target.String()}}, nil
}

func (a *fixtureAuth) complete(rawQuery, state string, presented fixtureAuthAttempt) (*pluginsdk.WebhookResponse, error) {
	code := fixtureCallbackCode(rawQuery, state)
	if code == "" {
		return &pluginsdk.WebhookResponse{Status: http.StatusBadRequest}, nil
	}
	saved, ok := a.pending[state]
	if !ok || !time.Now().Before(saved.expires) || saved.binding != presented.binding || saved.issuer != presented.issuer ||
		saved.endpoint != presented.endpoint || saved.redirect != presented.redirect {
		return fixtureAuthFailure(http.StatusConflict, "expired"), nil
	}
	delete(a.pending, state)
	subject, email := os.Getenv("KANDEV_FIXTURE_SSO_SUBJECT"), os.Getenv("KANDEV_FIXTURE_SSO_EMAIL")
	if subject == "" {
		subject = "production-wiring-fixture-user"
	}
	if email == "" {
		email = "production-wiring-fixture@example.test"
	}
	var groups []string
	if code == "fixture-code" {
		groups = []string{"bootstrap-admin"}
	}
	assertion, err := json.Marshal(map[string]any{
		"version": 2, "auth_provider": "oidc", "issuer": saved.issuer, "binding": saved.binding,
		"subject": subject, "email": email, "email_verified": true,
		"groups": groups,
	})
	if err != nil {
		return nil, err
	}
	return &pluginsdk.WebhookResponse{Status: http.StatusOK, Headers: map[string]string{"X-Kandev-Auth-Login": string(assertion)}}, nil
}

func fixtureCallbackCode(rawQuery, state string) string {
	query, err := url.ParseQuery(rawQuery)
	if err != nil || len(query["state"]) != 1 || query.Get("state") != state {
		return ""
	}
	switch code := query.Get("code"); code {
	case "fixture-code", "fixture-denied":
		return code
	default:
		return ""
	}
}

func fixtureAuthFailure(status int32, code string) *pluginsdk.WebhookResponse {
	return &pluginsdk.WebhookResponse{Status: status, Headers: map[string]string{"X-Kandev-Login-Result": code}}
}
