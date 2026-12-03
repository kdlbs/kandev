package improvekandev

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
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
			h.managedGitHub = &fakeManagedGitHub{policy: github.TaskGitCredentialPolicy{Mode: github.TaskGitCredentialsModeManaged}, resultErr: tc.probeErr, result: github.ContributionForkResolution{Status: github.ContributionForkStatusReady, Repository: &github.GitHubRepository{ID: 200}, Destination: &models.ContributionDestination{SourceRepository: models.ContributionDestinationRepository{ProviderID: "100"}, TargetRepository: models.ContributionDestinationRepository{ProviderID: "200"}}}}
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
