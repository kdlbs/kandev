package improvekandev

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/github"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

func TestReadyForkRepositoryIdentityReconciliation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		storedID string
		probeErr error
		wantID   string
		wantErr  bool
	}{
		{name: "legacy fork repaired", storedID: "200", wantID: "100"},
		{name: "canonical reused", storedID: "100", wantID: "100"},
		{name: "unrelated rejected", storedID: "300", wantID: "300", wantErr: true},
		{name: "failed probe cannot authorize repair", storedID: "200", probeErr: errors.New("probe failed"), wantID: "200", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			_, store, _ := openImproveBootstrapStore(t, filepath.Join(t.TempDir(), "test.db"))
			if err := store.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "workspace"}); err != nil {
				t.Fatal(err)
			}
			checkout := t.TempDir()
			if err := os.Mkdir(filepath.Join(checkout, ".git"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := store.CreateRepository(ctx, &models.Repository{ID: "repo", WorkspaceID: "ws", Name: "kandev", LocalPath: checkout, Provider: "github", ProviderHost: "https://github.com", ProviderOwner: "kdlbs", ProviderName: "kandev", ProviderRepoID: tc.storedID}); err != nil {
				t.Fatal(err)
			}
			log := logger.Default()
			events := bus.NewMemoryEventBus(log)
			t.Cleanup(events.Close)
			h := newTestHandler(nil)
			h.taskSvc = service.NewService(service.Repos{Workspaces: store, RepoEntities: store}, events, log, service.RepositoryDiscoveryConfig{})
			h.managedGitHub = &fakeManagedGitHub{
				policy:    github.TaskGitCredentialPolicy{Mode: github.TaskGitCredentialsModeManaged},
				resultErr: tc.probeErr,
				result: github.ContributionForkResolution{
					Status: github.ContributionForkStatusReady, Repository: &github.GitHubRepository{ID: 200},
					Destination: &models.ContributionDestination{
						Version:  models.ContributionDestinationVersion,
						Provider: models.ContributionDestinationProviderGitHub,
						SourceRepository: models.ContributionDestinationRepository{
							Host: "github.com", Path: "kdlbs/kandev", ProviderID: "100",
							RemoteURL: "https://github.com/kdlbs/kandev.git",
						},
						TargetRepository: models.ContributionDestinationRepository{
							Host: "github.com", Path: "alice/kandev", ProviderID: "200",
							RemoteURL: "https://github.com/alice/kandev.git",
						},
					},
				},
			}
			access := h.resolveGitHubAccessForWorkspace(ctx, "ws")
			got, err := h.resolveOrCloneRepo(ctx, "ws", access)
			if (err != nil) != tc.wantErr {
				t.Fatalf("resolve error = %v, want error %v", err, tc.wantErr)
			}
			if err == nil && got.ID != "repo" {
				t.Fatalf("repository ID = %q, want repo", got.ID)
			}
			stored, err := store.GetRepository(ctx, "repo")
			if err != nil {
				t.Fatal(err)
			}
			if stored.ProviderRepoID != tc.wantID {
				t.Fatalf("stored provider ID = %q, want %q", stored.ProviderRepoID, tc.wantID)
			}
		})
	}
}

func TestReadyForkRepositoryIdentityRechecksConcurrentRepositoryEdit(t *testing.T) {
	ctx := context.Background()
	_, store, _ := openImproveBootstrapStore(t, filepath.Join(t.TempDir(), "test.db"))
	if err := store.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "workspace"}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRepository(ctx, &models.Repository{
		ID: "repo", WorkspaceID: "ws", Name: "kandev", Provider: "github", ProviderHost: "https://github.com",
		ProviderOwner: "kdlbs", ProviderName: "kandev", ProviderRepoID: "200", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	log := logger.Default()
	events := bus.NewMemoryEventBus(log)
	t.Cleanup(events.Close)
	h := newTestHandler(nil)
	h.taskSvc = service.NewService(service.Repos{Workspaces: store, RepoEntities: store}, events, log, service.RepositoryDiscoveryConfig{})

	stale, err := h.taskSvc.GetRepository(ctx, "repo")
	if err != nil {
		t.Fatal(err)
	}
	branch := "feature/concurrent-edit"
	if _, err := h.taskSvc.UpdateRepository(ctx, "repo", &service.UpdateRepositoryRequest{DefaultBranch: &branch}); err != nil {
		t.Fatal(err)
	}
	if err := h.ensureKandevProviderRepoID(ctx, stale, githubAccess{providerRepoID: "100", legacyForkRepoID: "200"}); err != nil {
		t.Fatalf("reconcile identity after concurrent edit: %v", err)
	}

	stored, err := store.GetRepository(ctx, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if stored.ProviderRepoID != "100" || stored.DefaultBranch != branch {
		t.Fatalf("stored repository = (provider ID %q, branch %q), want (100, %q)", stored.ProviderRepoID, stored.DefaultBranch, branch)
	}
}

func TestEnterpriseReadyForkCannotRepairPublicRepositoryIdentity(t *testing.T) {
	ctx := context.Background()
	_, store, _ := openImproveBootstrapStore(t, filepath.Join(t.TempDir(), "test.db"))
	if err := store.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "workspace"}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRepository(ctx, &models.Repository{
		ID: "repo", WorkspaceID: "ws", Name: "kandev", Provider: "github", ProviderHost: "https://github.com",
		ProviderOwner: "kdlbs", ProviderName: "kandev", ProviderRepoID: "300",
	}); err != nil {
		t.Fatal(err)
	}
	log := logger.Default()
	events := bus.NewMemoryEventBus(log)
	t.Cleanup(events.Close)
	h := newTestHandler(nil)
	h.taskSvc = service.NewService(service.Repos{Workspaces: store, RepoEntities: store}, events, log, service.RepositoryDiscoveryConfig{})
	h.managedGitHub = &fakeManagedGitHub{
		policy: github.TaskGitCredentialPolicy{Mode: github.TaskGitCredentialsModeManaged},
		result: github.ContributionForkResolution{
			Status: github.ContributionForkStatusReady, Repository: &github.GitHubRepository{ID: 200},
			Destination: &models.ContributionDestination{
				Version: models.ContributionDestinationVersion, Provider: models.ContributionDestinationProviderGitHub,
				SourceRepository: models.ContributionDestinationRepository{
					Host: "git.company.example", Path: "kdlbs/kandev", ProviderID: "100",
					RemoteURL: "https://git.company.example/kdlbs/kandev.git",
				},
				TargetRepository: models.ContributionDestinationRepository{
					Host: "git.company.example", Path: "alice/kandev", ProviderID: "200",
					RemoteURL: "https://git.company.example/alice/kandev.git",
				},
			},
		},
	}

	access := h.resolveGitHubAccessForWorkspace(ctx, "ws")
	if access.forkStatus != ForkStatusBlockedManaged ||
		access.forkReasonCode != string(ForkReasonForkConflict) || access.providerRepoID != "" {
		t.Fatalf("enterprise fork access = %+v, want blocked with no provider ID", access)
	}
	row, err := store.GetRepository(ctx, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.ensureKandevProviderRepoID(ctx, row, access); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetRepository(ctx, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if stored.ProviderRepoID != "300" {
		t.Fatalf("enterprise fork changed public repository ID to %q", stored.ProviderRepoID)
	}
}
