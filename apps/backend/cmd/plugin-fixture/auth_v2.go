package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	fixtureAuthV2TTL              = 5 * time.Minute
	fixtureAuthV2Capacity         = 4096
	fixtureAuthV2FinishBarrierEnv = "KANDEV_FIXTURE_AUTH_FINISH_BARRIER_URL"
)

type fixtureAuthV2State struct {
	mu       sync.Mutex
	pending  map[string]fixtureAuthV2Pending
	consumed map[string]time.Time
	now      func() time.Time
	ttl      time.Duration
}

type fixtureAuthV2Pending struct {
	request       pluginsdk.AuthV2StartRequest
	codeVerifier  string
	codeChallenge string
	expires       time.Time
}

var _ pluginsdk.AuthV2Handler = (*fixturePlugin)(nil)

func fixtureAuthConfiguredTTL() time.Duration {
	raw := os.Getenv("KANDEV_FIXTURE_AUTH_TTL_MS")
	if raw == "" {
		return fixtureAuthV2TTL
	}
	millis, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || millis <= 0 {
		return fixtureAuthV2TTL
	}
	ttl := time.Duration(millis) * time.Millisecond
	if ttl > fixtureAuthV2TTL {
		return fixtureAuthV2TTL
	}
	return ttl
}

func (p *fixturePlugin) StartAuthV2(_ context.Context, req *pluginsdk.AuthV2StartRequest) (*pluginsdk.AuthV2StartResponse, error) {
	if !validFixtureAuthV2Start(req) {
		return fixtureAuthV2StartError("invalid_request"), nil
	}
	verifier, err := fixtureAuthV2Verifier()
	if err != nil {
		return fixtureAuthV2StartError("unavailable"), nil
	}
	challengeBytes := sha256.Sum256([]byte(verifier))
	p.authV2.mu.Lock()
	defer p.authV2.mu.Unlock()
	now := p.authV2NowLocked()
	ttl := p.authV2TTLLocked()
	p.cleanupAuthV2Locked(now)
	if now.Before(p.authV2.consumed[req.State]) || p.authV2.pending[req.State].request.State != "" {
		return fixtureAuthV2StartError("expired"), nil
	}
	if len(p.authV2.pending)+len(p.authV2.consumed) >= fixtureAuthV2Capacity {
		return fixtureAuthV2StartError("unavailable"), nil
	}
	target, ok := fixtureAuthV2AuthorizeURL(req, base64.RawURLEncoding.EncodeToString(challengeBytes[:]))
	if !ok {
		return fixtureAuthV2StartError("invalid_request"), nil
	}
	if p.authV2.pending == nil {
		p.authV2.pending = make(map[string]fixtureAuthV2Pending)
	}
	copyReq := *req
	p.authV2.pending[req.State] = fixtureAuthV2Pending{
		request: copyReq, codeVerifier: verifier,
		codeChallenge: base64.RawURLEncoding.EncodeToString(challengeBytes[:]), expires: now.Add(ttl),
	}
	return &pluginsdk.AuthV2StartResponse{Success: &pluginsdk.AuthV2StartSuccess{
		Attempt: req.Attempt, AuthorizationURL: target,
	}}, nil
}

func (p *fixturePlugin) FinishAuthV2(ctx context.Context, req *pluginsdk.AuthV2FinishRequest) (*pluginsdk.AuthV2FinishResponse, error) {
	if err := waitFixtureAuthV2FinishBarrier(ctx); err != nil {
		return fixtureAuthV2Error("unavailable"), nil
	}
	if !validFixtureAuthV2Finish(req) {
		return fixtureAuthV2Error("invalid_request"), nil
	}
	p.authV2.mu.Lock()
	defer p.authV2.mu.Unlock()
	now := p.authV2NowLocked()
	p.cleanupAuthV2Locked(now)
	pending, ok := p.authV2.pending[req.State]
	if !ok || !now.Before(pending.expires) || pending.request.Binding != req.Binding ||
		pending.request.Revision != req.Revision || pending.request.Attempt != req.Attempt {
		return fixtureAuthV2Error("expired"), nil
	}
	delete(p.authV2.pending, req.State)
	if p.authV2.consumed == nil {
		p.authV2.consumed = make(map[string]time.Time)
	}
	p.authV2.consumed[req.State] = pending.expires
	if req.Code == "denied" {
		return fixtureAuthV2Error("invalid_token"), nil
	}
	subject, email, displayName, groups := fixtureAuthV2Identity()
	return &pluginsdk.AuthV2FinishResponse{Success: &pluginsdk.AuthV2FinishSuccess{
		Version: pluginsdk.AuthV2Version, Attempt: req.Attempt, Issuer: pending.request.Issuer,
		Subject: subject, Email: email, EmailVerified: true, DisplayName: displayName,
		Groups: &pluginsdk.AuthV2GroupSet{Status: pluginsdk.AuthV2GroupSetStatusComplete, Values: groups},
	}}, nil
}

func validFixtureAuthV2Finish(req *pluginsdk.AuthV2FinishRequest) bool {
	return req != nil && req.Version == pluginsdk.AuthV2Version && req.Binding != "" && req.Revision != 0 &&
		req.Attempt != "" && req.State != "" && req.Code != ""
}

func waitFixtureAuthV2FinishBarrier(ctx context.Context) error {
	endpoint := strings.TrimSpace(os.Getenv(fixtureAuthV2FinishBarrierEnv))
	if endpoint == "" {
		return nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create fixture finish barrier request: %w", err)
	}
	client := &http.Client{Timeout: time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("wait on fixture finish barrier: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("fixture finish barrier returned %d", response.StatusCode)
	}
	return nil
}

func fixtureAuthV2Error(code string) *pluginsdk.AuthV2FinishResponse {
	return &pluginsdk.AuthV2FinishResponse{Error: &pluginsdk.AuthV2Error{Error: code}}
}

func fixtureAuthV2StartError(code string) *pluginsdk.AuthV2StartResponse {
	return &pluginsdk.AuthV2StartResponse{Error: &pluginsdk.AuthV2Error{Error: code}}
}

func (p *fixturePlugin) authV2NowLocked() time.Time {
	if p.authV2.now != nil {
		return p.authV2.now()
	}
	return time.Now()
}

func (p *fixturePlugin) authV2TTLLocked() time.Duration {
	if p.authV2.ttl > 0 {
		if p.authV2.ttl > fixtureAuthV2TTL {
			return fixtureAuthV2TTL
		}
		return p.authV2.ttl
	}
	return fixtureAuthV2TTL
}

func (p *fixturePlugin) cleanupAuthV2Locked(now time.Time) {
	for state, pending := range p.authV2.pending {
		if !now.Before(pending.expires) {
			delete(p.authV2.pending, state)
		}
	}
	for state, expires := range p.authV2.consumed {
		if !now.Before(expires) {
			delete(p.authV2.consumed, state)
		}
	}
}

func validFixtureAuthV2Start(req *pluginsdk.AuthV2StartRequest) bool {
	if req == nil || req.Version != pluginsdk.AuthV2Version || req.Revision == 0 ||
		req.Binding == "" || req.Attempt == "" || req.ClientID == "" || req.State == "" ||
		req.Nonce == "" || !validFixtureGroupClaim(req.GroupClaim) {
		return false
	}
	issuer, ok := validFixtureHTTPSURL(req.Issuer, false)
	if !ok || issuer.RawQuery != "" || issuer.Fragment != "" {
		return false
	}
	redirect, ok := validFixtureHTTPSURL(req.RedirectURI, false)
	return ok && redirect.Fragment == "" && redirect.RawQuery == ""
}

func validFixtureGroupClaim(claim string) bool {
	if claim == "" || !utf8.ValidString(claim) {
		return false
	}
	for _, r := range claim {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validFixtureHTTPSURL(raw string, allowQuery bool) (*url.URL, bool) {
	if raw == "" || strings.Contains(raw, "#") {
		return nil, false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
		parsed.Opaque != "" || (!allowQuery && parsed.RawQuery != "") {
		return nil, false
	}
	return parsed, true
}

func fixtureAuthV2AuthorizeURL(req *pluginsdk.AuthV2StartRequest, challenge string) (string, bool) {
	issuer, ok := validFixtureHTTPSURL(req.Issuer, false)
	if !ok {
		return "", false
	}
	target := *issuer
	target.Path = strings.TrimSuffix(issuer.Path, "/") + "/v1/authorize"
	query := url.Values{}
	query.Set("client_id", req.ClientID)
	query.Set("response_type", "code")
	query.Set("scope", "openid email "+req.GroupClaim)
	query.Set("redirect_uri", req.RedirectURI)
	query.Set("state", req.State)
	query.Set("nonce", req.Nonce)
	query.Set("code_challenge", challenge)
	query.Set("code_challenge_method", "S256")
	target.RawQuery = query.Encode()
	return target.String(), true
}

func fixtureAuthV2Verifier() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func fixtureAuthV2Identity() (subject, email, displayName string, groups []string) {
	subject = envOrDefault("KANDEV_FIXTURE_AUTH_SUBJECT", "fixture-subject")
	email = envOrDefault("KANDEV_FIXTURE_AUTH_EMAIL", "fixture@example.test")
	displayName = envOrDefault("KANDEV_FIXTURE_AUTH_DISPLAY_NAME", "Fixture User")
	if raw, ok := os.LookupEnv("KANDEV_FIXTURE_AUTH_GROUPS"); ok {
		if raw == "" {
			return subject, email, displayName, []string{}
		}
		return subject, email, displayName, strings.Split(raw, ",")
	}
	return subject, email, displayName, []string{"team", "platform-admin"}
}

func envOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
