package backendapp

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/gitcredentials"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type runningSessionRepositoryStore struct {
	repositories map[string]*taskmodels.Repository
}

func (s runningSessionRepositoryStore) GetTask(context.Context, string) (*taskmodels.Task, error) {
	return &taskmodels.Task{ID: "task-1", WorkspaceID: "workspace-1"}, nil
}

func (s runningSessionRepositoryStore) GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error) {
	return &taskmodels.TaskSession{ID: "session-1", TaskID: "task-1", State: taskmodels.TaskSessionStateRunning}, nil
}

func (s runningSessionRepositoryStore) GetRepository(_ context.Context, id string) (*taskmodels.Repository, error) {
	return s.repositories[id], nil
}

func (s runningSessionRepositoryStore) ListTaskRepositories(context.Context, string) ([]*taskmodels.TaskRepository, error) {
	links := make([]*taskmodels.TaskRepository, 0, len(s.repositories))
	for id := range s.repositories {
		links = append(links, &taskmodels.TaskRepository{TaskID: "task-1", RepositoryID: id})
	}
	return links, nil
}

type runningSessionCredentialResolver struct{}

func (runningSessionCredentialResolver) Supports(provider string) bool { return provider == "forgejo" }

func (runningSessionCredentialResolver) Binding(context.Context, gitcredentials.Scope) (string, error) {
	return "generation-1", nil
}

func (runningSessionCredentialResolver) Resolve(context.Context, gitcredentials.Scope) (gitcredentials.Credential, error) {
	return gitcredentials.Credential{Username: "oauth2", Password: "token"}, nil
}

func TestRunningSessionHTTPLeaseFailsClosedAfterPluginPolicyDisable(t *testing.T) {
	svc, broker := newRunningSessionHTTPFixture(t)
	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", true); err != nil {
		t.Fatalf("enable policy: %v", err)
	}
	httpScope := gitcredentials.Scope{
		ProviderID: "forgejo", WorkspaceID: "workspace-1", TaskID: "task-1", SessionID: "session-1",
		RepositoryID: "repository-1", Scheme: "http", Host: "forge.internal:3000", Path: "/team/widgets.git",
	}
	httpLease, httpCapability, err := broker.IssueWithReissueCapability(t.Context(), httpScope)
	if err != nil {
		t.Fatalf("issue HTTP lease: %v", err)
	}
	httpsLease, err := broker.Issue(t.Context(), gitcredentials.Scope{
		ProviderID: "forgejo", WorkspaceID: "workspace-1", TaskID: "task-1", SessionID: "session-1",
		RepositoryID: "repository-2", Host: "forge.internal:3000", Path: "/team/widgets.git",
	})
	if err != nil {
		t.Fatalf("issue HTTPS lease: %v", err)
	}
	httpRedemption := gitcredentials.Redemption{
		Lease: httpLease.Token, TaskID: "task-1", SessionID: "session-1", RepositoryID: "repository-1",
		Scheme: "http", Host: "forge.internal:3000", Path: "/team/widgets.git",
	}
	httpsRedemption := gitcredentials.Redemption{
		Lease: httpsLease.Token, TaskID: "task-1", SessionID: "session-1", RepositoryID: "repository-2",
		Host: "forge.internal:3000", Path: "/team/widgets.git",
	}
	if _, err := broker.Redeem(t.Context(), httpRedemption); err != nil {
		t.Fatalf("redeem HTTP lease while enabled: %v", err)
	}
	if _, err := broker.Redeem(t.Context(), httpsRedemption); err != nil {
		t.Fatalf("redeem HTTPS lease while enabled: %v", err)
	}

	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", false); err != nil {
		t.Fatalf("disable policy: %v", err)
	}
	if _, err := broker.Redeem(t.Context(), httpRedemption); err == nil {
		t.Fatal("HTTP lease redeemed after policy disable")
	}
	if _, err := broker.Reissue(t.Context(), gitcredentials.ReissueRequest{
		Capability: httpCapability.Token, TaskID: "task-1", SessionID: "session-1",
		RepositoryID: "repository-1", Scheme: "http", Host: "forge.internal:3000", Path: "/team/widgets.git",
	}); err == nil {
		t.Fatal("HTTP reissue succeeded after policy disable")
	}
	if _, err := broker.Redeem(t.Context(), httpsRedemption); err != nil {
		t.Fatalf("HTTPS lease stopped redeeming after HTTP disable: %v", err)
	}
}

func newRunningSessionHTTPFixture(t *testing.T) (*plugins.Service, *gitcredentials.Broker) {
	t.Helper()
	dir := t.TempDir()
	fsStore := store.NewFSStore(dir)
	registry := plugins.NewRegistry()
	svc := plugins.NewService(fsStore, registry, nil, logger.Default())
	record := &store.Record{
		Manifest: manifest.Manifest{ID: "kandev-plugin-forgejo", RepositoryProviders: []string{"forgejo"}},
		Status:   plugins.StatusActive,
	}
	if err := fsStore.Save(record); err != nil {
		t.Fatalf("save plugin record: %v", err)
	}
	registry.Add(record)

	repositories := runningSessionRepositoryStore{repositories: map[string]*taskmodels.Repository{
		"repository-1": {
			ID: "repository-1", WorkspaceID: "workspace-1", Provider: "forgejo",
			ProviderHost: "http://forge.internal:3000",
			RemoteURL:    "http://forge.internal:3000/team/widgets.git",
		},
		"repository-2": {
			ID: "repository-2", WorkspaceID: "workspace-1", Provider: "forgejo",
			ProviderHost: "https://forge.internal:3000",
			RemoteURL:    "https://forge.internal:3000/team/widgets.git",
		},
	}}
	authorizer := &githubBrokerScopeAuthorizer{
		repo:                     repositories,
		pluginInsecureHTTPPolicy: svc.AllowsInsecureHTTPForProvider,
	}
	broker := gitcredentials.NewBroker(runningSessionCredentialResolver{}, authorizer)
	signer, err := gitcredentials.NewReissueCapabilitySigner("stable-test-key")
	if err != nil {
		t.Fatalf("NewReissueCapabilitySigner() error = %v", err)
	}
	broker.SetReissueCapabilitySigner(signer)
	svc.SetGitCredentialLeaseSchemeRevoker(broker.RevokeProviderScheme)
	return svc, broker
}
