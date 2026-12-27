package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/github"
	mcphandlers "github.com/kandev/kandev/internal/mcp/handlers"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type fakeGitHubObservationLinks struct {
	*fakeGitHubChangeLinks
	blockErr error
}

func (f *fakeGitHubObservationLinks) RegisterExistingPRByURLForWorkspace(
	ctx context.Context, workspaceID, userID, taskID, repositoryID, prURL string,
) (*github.TaskPR, error) {
	row, _, err := f.RegisterObservationPRByURLForWorkspace(ctx, workspaceID, userID, taskID, repositoryID, prURL, nil)
	return row, err
}

func (f *fakeGitHubObservationLinks) RegisterObservationPRByURLForWorkspace(
	ctx context.Context, workspaceID, userID, taskID, repositoryID, prURL string,
	verify github.ObservationTargetVerifier,
) (*github.TaskPR, bool, error) {
	f.linkedWorkspaceID = workspaceID
	f.linkedUserID = userID
	f.linkedURL = prURL
	if verify != nil {
		identity, err := github.ParseGitHubPullRequestURLIdentity(prURL)
		if err != nil {
			return nil, false, err
		}
		if err := verify(ctx, workspaceID, taskID, repositoryID, identity); err != nil {
			return nil, false, err
		}
	}
	if f.blockErr != nil {
		return nil, false, f.blockErr
	}
	for _, pr := range f.prs {
		if pr.TaskID == taskID && pr.RepositoryID == repositoryID && pr.PRNumber == 42 {
			if pr.DetachedAt != nil {
				return pr, false, github.ErrTaskPRObservationSuppressed
			}
			return pr, false, nil
		}
	}
	row := &github.TaskPR{
		ID: "observation-1", WorkspaceID: workspaceID, TaskID: taskID, RepositoryID: repositoryID,
		Owner: "acme", Repo: "site", PRNumber: 42, PRURL: prURL, State: "open",
		Source: github.TaskPRSourceObservation,
	}
	f.prs = append(f.prs, row)
	return row, true, nil
}

func TestTaskChangeCoordinatorObservationURLRegistersOutsideTaskCheckout(t *testing.T) {
	taskSvc, repos := newTaskChangeCoordinatorHarness(t)
	seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-1", "https://github.com", "acme", "api")
	now := time.Now().UTC()
	require.NoError(t, repos.CreateRepository(context.Background(), &models.Repository{
		ID: "repo-outside", WorkspaceID: "ws-1", Name: "site", Provider: "github",
		ProviderHost: "https://github.com", ProviderOwner: "acme", ProviderName: "site",
		ProviderScope: "builtin:ws-1", ProviderRepoID: "200", CreatedAt: now, UpdatedAt: now,
	}))
	provider := &fakeGitHubObservationLinks{fakeGitHubChangeLinks: &fakeGitHubChangeLinks{}}
	coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})

	result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
		Operation: "link", TaskID: "task-1", AssociationMode: "observation",
		URL: "https://github.com/acme/site/pull/42",
	})
	require.NoError(t, err)
	require.Equal(t, mcphandlers.TaskChangeLinkOutcomeLinked, result.Outcome)
	require.True(t, result.StateKnown)
	require.Equal(t, []mcphandlers.TaskChangeLink{{Provider: "github", RepositoryID: "repo-outside", Number: 42}}, result.Links)
	require.Equal(t, "ws-1", provider.linkedWorkspaceID)
	require.Equal(t, "user-1", provider.linkedUserID)
	require.Equal(t, "https://github.com/acme/site/pull/42", provider.linkedURL)

	replayed, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
		Operation: "link", TaskID: "task-1", AssociationMode: "observation",
		URL: "https://github.com/acme/site/pull/42",
	})
	require.NoError(t, err)
	require.Equal(t, mcphandlers.TaskChangeLinkOutcomeAlreadyLinked, replayed.Outcome)
	require.Len(t, replayed.Links, 1)
}

func TestTaskChangeCoordinatorObservationSelectsAmongDuplicates(t *testing.T) {
	for _, tc := range []struct {
		name         string
		attachNewest bool
		want         string
	}{
		{name: "prefers the attached entry over an older one", attachNewest: true, want: "repo-newest"},
		{name: "uses the oldest entry when none is attached", want: "repo-oldest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			taskSvc, repos := newTaskChangeCoordinatorHarness(t)
			seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-other", "https://github.com", "acme", "api")
			for _, id := range []string{"repo-oldest", "repo-newest"} {
				require.NoError(t, repos.CreateRepository(context.Background(), &models.Repository{
					ID: id, WorkspaceID: "ws-1", Name: id, LocalPath: "/checkouts/" + id, Provider: "github",
					ProviderHost: "https://github.com", ProviderOwner: "acme", ProviderName: "site",
				}))
			}
			if tc.attachNewest {
				require.NoError(t, repos.CreateTaskRepository(context.Background(), &models.TaskRepository{
					TaskID: "task-1", RepositoryID: "repo-newest", Position: 1,
				}))
			}
			provider := &fakeGitHubObservationLinks{fakeGitHubChangeLinks: &fakeGitHubChangeLinks{}}
			coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
			ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})

			for _, outcome := range []string{
				mcphandlers.TaskChangeLinkOutcomeLinked, mcphandlers.TaskChangeLinkOutcomeAlreadyLinked,
			} {
				result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
					Operation: "link", TaskID: "task-1", AssociationMode: "observation",
					URL: "https://github.com/acme/site/pull/42",
				})
				require.NoError(t, err)
				require.Equal(t, outcome, result.Outcome)
				require.Equal(t, []mcphandlers.TaskChangeLink{{Provider: "github", RepositoryID: tc.want, Number: 42}}, result.Links)
			}
		})
	}
}

func TestTaskChangeCoordinatorObservationReusesExistingAssociation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		detached bool
		outcome  string
	}{
		{name: "active association is reused", outcome: mcphandlers.TaskChangeLinkOutcomeAlreadyLinked},
		{name: "detached association stays suppressed", detached: true, outcome: mcphandlers.TaskChangeLinkOutcomeSuppressed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			taskSvc, repos := newTaskChangeCoordinatorHarness(t)
			seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-other", "https://github.com", "acme", "api")
			for _, id := range []string{"repo-oldest", "repo-newest"} {
				require.NoError(t, repos.CreateRepository(context.Background(), &models.Repository{
					ID: id, WorkspaceID: "ws-1", Name: id, LocalPath: "/checkouts/" + id, Provider: "github",
					ProviderHost: "https://github.com", ProviderOwner: "acme", ProviderName: "site",
				}))
				require.NoError(t, repos.CreateTaskRepository(context.Background(), &models.TaskRepository{
					TaskID: "task-1", RepositoryID: id, Position: 1,
				}))
			}
			// The association sits on the later attached entry, so attachment
			// order alone would choose the other one.
			existing := &github.TaskPR{
				ID: "existing", TaskID: "task-1", RepositoryID: "repo-newest", PRNumber: 42,
				PRURL: "https://github.com/acme/site/pull/42", Source: github.TaskPRSourceObservation,
			}
			if tc.detached {
				now := time.Now().UTC()
				existing.DetachedAt = &now
			}
			provider := &fakeGitHubObservationLinks{fakeGitHubChangeLinks: &fakeGitHubChangeLinks{prs: []*github.TaskPR{existing}}}
			coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
			ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})

			result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
				Operation: "link", TaskID: "task-1", AssociationMode: "observation",
				URL: "https://github.com/acme/site/pull/42",
			})
			require.NoError(t, err)
			require.Equal(t, tc.outcome, result.Outcome)
			require.Len(t, provider.prs, 1, "registration must not create a second association")
			require.Equal(t, "repo-newest", provider.prs[0].RepositoryID)
		})
	}
}

func TestTaskChangeCoordinatorObservationFailurePreservesExistingLinks(t *testing.T) {
	taskSvc, repos := newTaskChangeCoordinatorHarness(t)
	seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-1", "https://github.com", "acme", "api")
	provider := &fakeGitHubObservationLinks{
		fakeGitHubChangeLinks: &fakeGitHubChangeLinks{
			prs: []*github.TaskPR{{ID: "existing", TaskID: "task-1", RepositoryID: "repo-1", PRNumber: 42}},
		},
	}
	coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})

	result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
		Operation: "link", TaskID: "task-1", AssociationMode: "observation",
		URL: "https://github.com/acme/unknown/pull/42",
	})
	require.NoError(t, err)
	require.Equal(t, mcphandlers.TaskChangeLinkOutcomeUnavailable, result.Outcome)
	require.True(t, result.StateKnown)
	require.Equal(t, []mcphandlers.TaskChangeLink{{Provider: "github", RepositoryID: "repo-1", Number: 42}}, result.Links)
}

func TestTaskChangeCoordinatorObservationURLFailsClosed(t *testing.T) {
	t.Run("unknown repository", func(t *testing.T) {
		taskSvc, repos := newTaskChangeCoordinatorHarness(t)
		seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-1", "https://github.com", "acme", "api")
		provider := &fakeGitHubObservationLinks{fakeGitHubChangeLinks: &fakeGitHubChangeLinks{}}
		coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
		ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})
		result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
			Operation: "link", TaskID: "task-1", AssociationMode: "observation",
			URL: "https://github.com/acme/unknown/pull/42",
		})
		require.NoError(t, err)
		require.Equal(t, mcphandlers.TaskChangeLinkOutcomeUnavailable, result.Outcome)
		require.Empty(t, provider.linkedURL)
	})

	t.Run("suppressed detached tombstone", func(t *testing.T) {
		taskSvc, repos := newTaskChangeCoordinatorHarness(t)
		seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-1", "https://github.com", "acme", "api")
		provider := &fakeGitHubObservationLinks{
			fakeGitHubChangeLinks: &fakeGitHubChangeLinks{},
			blockErr:              github.ErrTaskPRObservationSuppressed,
		}
		coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
		ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})
		result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
			Operation: "link", TaskID: "task-1", AssociationMode: "observation",
			URL: "https://github.com/acme/api/pull/42",
		})
		require.NoError(t, err)
		require.Equal(t, mcphandlers.TaskChangeLinkOutcomeSuppressed, result.Outcome)
		require.True(t, result.StateKnown)
	})

	t.Run("provider unavailable", func(t *testing.T) {
		taskSvc, repos := newTaskChangeCoordinatorHarness(t)
		seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-1", "https://github.com", "acme", "api")
		provider := &fakeGitHubObservationLinks{
			fakeGitHubChangeLinks: &fakeGitHubChangeLinks{},
			blockErr:              github.ErrTaskPRObservationUnavailable,
		}
		coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
		ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})
		result, err := coordinator.ManageTaskChangeRequest(ctx, mcphandlers.TaskChangeLinkRequest{
			Operation: "link", TaskID: "task-1", AssociationMode: "observation",
			URL: "https://github.com/acme/api/pull/42",
		})
		require.NoError(t, err)
		require.Equal(t, mcphandlers.TaskChangeLinkOutcomeUnavailable, result.Outcome)
		require.NotContains(t, result.OperationError, "https://")
	})

	t.Run("verifier recheck failure", func(t *testing.T) {
		taskSvc, repos := newTaskChangeCoordinatorHarness(t)
		seedTaskChangeCoordinatorTask(t, repos, "ws-1", "task-1", "repo-1", "https://github.com", "acme", "api")
		provider := &fakeGitHubObservationLinks{fakeGitHubChangeLinks: &fakeGitHubChangeLinks{}}
		coordinator := taskChangeLinkCoordinator{tasks: taskSvc, github: provider}
		identity, err := github.ParseGitHubPullRequestURLIdentity("https://github.com/acme/api/pull/42")
		require.NoError(t, err)
		err = coordinator.verifyObservationTarget(context.Background(), "ws-1", "task-1", "repo-missing", identity)
		require.True(t, errors.Is(err, github.ErrTaskPRObservationUnavailable))
	})
}
