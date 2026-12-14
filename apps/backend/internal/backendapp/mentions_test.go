package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/mentions"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	apiv1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type fakeMentionScopeResolver struct {
	workspaces map[string]*models.Workspace
	err        error
}

func (r *fakeMentionScopeResolver) GetWorkspace(_ context.Context, id string) (*models.Workspace, error) {
	if r.err != nil {
		return nil, r.err
	}
	workspace, ok := r.workspaces[id]
	if !ok {
		return nil, repository.ErrWorkspaceNotFound
	}
	return workspace, nil
}

func (r *fakeMentionScopeResolver) ResolveWorkspace(_ context.Context, sessionID, _ string) (string, error) {
	if sessionID == "session-1" {
		return "workspace-1", nil
	}
	return "", errors.New("unknown conversation")
}

type fakeComposedMentionProvider struct {
	descriptor mentions.ProviderDescriptor
	candidates []mentions.Candidate
	err        error
	calls      int
	workspace  string
	waitCancel bool
	canceled   bool
	started    chan struct{}
	cancelSeen chan struct{}
}

func (p *fakeComposedMentionProvider) Descriptor() mentions.ProviderDescriptor {
	return p.descriptor
}

func (p *fakeComposedMentionProvider) Search(
	ctx context.Context,
	request mentions.SearchRequest,
) ([]mentions.Candidate, error) {
	p.calls++
	p.workspace = request.WorkspaceID
	if p.started != nil {
		close(p.started)
	}
	if p.waitCancel {
		<-ctx.Done()
		p.canceled = errors.Is(ctx.Err(), context.Canceled)
		if p.cancelSeen != nil {
			close(p.cancelSeen)
		}
		return nil, ctx.Err()
	}
	return p.candidates, p.err
}

func (p *fakeComposedMentionProvider) AuthorizeReference(
	context.Context,
	mentions.ReferenceAuthorizationRequest,
) error {
	return nil
}

func TestMentionHTTPCompositionValidatesWorkspaceBeforeMixedProviderFanout(t *testing.T) {
	gin.SetMode(gin.TestMode)
	success := &fakeComposedMentionProvider{
		descriptor: mentions.ProviderDescriptor{
			Source: "plugin:test:issues", Provider: "plugin:test:tracker", Kind: "issue",
			DisplayName: "Test tracker", KindLabel: "Issue", Order: 90,
		},
		candidates: []mentions.Candidate{
			{ID: "1", Key: "T-1", Title: "First", URL: "https://tracker.example/items/1", Scope: "workspace-1"},
			{ID: "2", Key: "T-2", Title: "Second", URL: "https://tracker.example/items/2", Scope: "workspace-1"},
			{ID: "3", Key: "T-3", Title: "Third", URL: "https://tracker.example/items/3", Scope: "workspace-1"},
		},
	}
	failure := &fakeComposedMentionProvider{
		descriptor: mentions.ProviderDescriptor{
			Source: "plugin:test:pulls", Provider: "plugin:test:tracker", Kind: "pull_request",
			DisplayName: "Test tracker", KindLabel: "Pull request", Order: 91,
		},
		err: mentions.NewProviderError(mentions.StatusUnauthorized, errors.New("secret upstream detail")),
	}
	timeout := &fakeComposedMentionProvider{
		descriptor: mentions.ProviderDescriptor{
			Source: "plugin:test:alerts", Provider: "plugin:test:alerts", Kind: "issue",
			DisplayName: "Test alerts", KindLabel: "Issue", Order: 92,
		},
		err: context.DeadlineExceeded,
	}
	resolver := &fakeMentionScopeResolver{workspaces: map[string]*models.Workspace{
		"workspace-1": {ID: "workspace-1", Name: "One"},
	}}
	components, err := newMentionComponents(testLogger(t), resolver, resolver, failure, timeout, success)
	if err != nil {
		t.Fatalf("compose mentions: %v", err)
	}
	router := gin.New()
	registerMentionRoutes(router, components)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/workspace-1/mentions/search?q=auth&limit=2",
		nil,
	))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var body apiv1.MentionSearchResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Groups) != 3 || len(body.Groups[0].Results) != 2 ||
		body.Groups[1].Status != mentions.StatusUnauthorized ||
		body.Groups[2].Status != mentions.StatusTimeout {
		t.Fatalf("groups = %#v", body.Groups)
	}
	if success.workspace != "workspace-1" || failure.workspace != "workspace-1" {
		t.Fatalf("provider workspaces = %q, %q", success.workspace, failure.workspace)
	}

	missing := httptest.NewRecorder()
	router.ServeHTTP(missing, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/workspace-2/mentions/search?q=auth",
		nil,
	))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing workspace status = %d, body = %s", missing.Code, missing.Body.String())
	}
	if success.calls != 1 || failure.calls != 1 || timeout.calls != 1 {
		t.Fatalf(
			"providers called after missing workspace: success=%d failure=%d timeout=%d",
			success.calls, failure.calls, timeout.calls,
		)
	}

	resolver.err = errors.New("database unavailable")
	infrastructureFailure := httptest.NewRecorder()
	router.ServeHTTP(infrastructureFailure, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/workspace-1/mentions/search?q=auth",
		nil,
	))
	if infrastructureFailure.Code != http.StatusInternalServerError {
		t.Fatalf(
			"workspace failure status = %d, body = %s",
			infrastructureFailure.Code,
			infrastructureFailure.Body.String(),
		)
	}
	if success.calls != 1 || failure.calls != 1 || timeout.calls != 1 {
		t.Fatal("providers called after workspace infrastructure failure")
	}
}

func TestMentionHTTPCompositionPropagatesRequestCancellation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	provider := &fakeComposedMentionProvider{
		descriptor: mentions.ProviderDescriptor{
			Source: "plugin:test:cancel", Provider: "plugin:test:cancel", Kind: "issue",
			DisplayName: "Cancellation test", KindLabel: "Issue", Order: 90,
		},
		waitCancel: true,
		started:    make(chan struct{}),
		cancelSeen: make(chan struct{}),
	}
	resolver := &fakeMentionScopeResolver{workspaces: map[string]*models.Workspace{
		"workspace-1": {ID: "workspace-1", Name: "One"},
	}}
	components, err := newMentionComponents(testLogger(t), resolver, resolver, provider)
	if err != nil {
		t.Fatalf("compose mentions: %v", err)
	}
	router := gin.New()
	registerMentionRoutes(router, components)

	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/workspace-1/mentions/search?q=cancel",
		nil,
	).WithContext(ctx)
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		router.ServeHTTP(response, request)
		close(done)
	}()
	select {
	case <-provider.started:
	case <-time.After(time.Second):
		t.Fatal("provider did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("request did not stop after cancellation")
	}
	select {
	case <-provider.cancelSeen:
	case <-time.After(time.Second):
		t.Fatal("provider did not observe request cancellation")
	}

	if response.Code != 499 {
		t.Fatalf("status = %d, want 499; body = %s", response.Code, response.Body.String())
	}
	if !provider.canceled {
		t.Fatal("provider did not observe request cancellation")
	}
}

func TestMentionHTTPCompositionLogsWorkspaceFailureOnceWithSafeFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, observed := observer.New(zap.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("create observer logger: %v", err)
	}
	resolver := &fakeMentionScopeResolver{err: errors.New("secret database address")}
	components, err := newMentionComponents(log, resolver, resolver)
	if err != nil {
		t.Fatalf("compose mentions: %v", err)
	}
	router := gin.New()
	registerMentionRoutes(router, components)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/workspace-1/mentions/search?q=secret-query",
		nil,
	))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	entries := observed.All()
	if len(entries) != 1 || entries[0].Level != zap.ErrorLevel {
		t.Fatalf("workspace failure diagnostics = %#v", entries)
	}
	fields := entries[0].ContextMap()
	if fields["workspace_id"] != "workspace-1" ||
		fields["failure_stage"] != mentions.FailureStageWorkspaceValidation ||
		fields["failure_class"] != mentions.FailureClassWorkspaceLookup {
		t.Fatalf("workspace failure fields = %#v", fields)
	}
	if strings.Contains(fmt.Sprint(fields), "secret-query") ||
		strings.Contains(fmt.Sprint(fields), "secret database address") {
		t.Fatalf("workspace failure diagnostics leaked sensitive detail: %#v", fields)
	}
}

func TestBuiltinMentionProvidersRemainDescriptorDrivenWhenIntegrationsAreNil(t *testing.T) {
	providers := builtinMentionProviders(&Services{}, nil)
	want := []struct {
		source string
		order  int
	}{
		{"jira_issues", 20},
		{"linear_issues", 30},
		{"github_issues", 40},
		{"github_pull_requests", 41},
		{"gitlab_issues", 50},
		{"gitlab_merge_requests", 51},
		{"sentry_issues", 70},
	}
	if len(providers) != len(want) {
		t.Fatalf("provider count = %d, want %d", len(providers), len(want))
	}
	for index, expected := range want {
		descriptor := providers[index].Descriptor()
		if descriptor.Source != expected.source || descriptor.Order != expected.order {
			t.Fatalf("provider %d descriptor = %#v, want source=%q order=%d", index, descriptor, expected.source, expected.order)
		}
	}
}

func TestBuiltinMentionProvidersIncludePluginSourceRegistrar(t *testing.T) {
	providers := builtinMentionProviders(&Services{Plugins: &plugins.Service{}}, nil)
	if len(providers) != 8 {
		t.Fatalf("provider count = %d, want builtins plus plugin source registrar", len(providers))
	}
	if _, ok := providers[len(providers)-1].(mentions.SourceRegistrar); !ok {
		t.Fatalf("last provider = %T, want plugin source registrar", providers[len(providers)-1])
	}
}
