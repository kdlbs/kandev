package service

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9

func seedServiceTransferRepositories(t *testing.T, repo *sqliterepo.Repository, taskID string, registrations ...*models.Repository) {
	t.Helper()
	ctx := context.Background()
	for _, registration := range registrations {
		if err := repo.CreateRepository(ctx, registration); err != nil {
			t.Fatalf("CreateRepository %s: %v", registration.ID, err)
		}
		if registration.WorkspaceID != "transfer-ws-source" {
			continue
		}
		if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
			ID: "attachment-" + registration.ID, TaskID: taskID, RepositoryID: registration.ID, BaseBranch: "main",
		}); err != nil {
			t.Fatalf("CreateTaskRepository %s: %v", registration.ID, err)
		}
	}
}

func githubTransferRegistration(id, workspaceID string) *models.Repository {
	return &models.Repository{ID: id, WorkspaceID: workspaceID, Name: "acme/widgets", SourceType: "provider",
		Provider: "github", ProviderOwner: "acme", ProviderName: "widgets"}
}

func initServiceTransferGit(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.email=transfer@example.invalid", "-c", "user.name=Transfer", "commit", "-q", "--allow-empty", "-m", "initial"},
	} {
		if output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	return dir
}

func TestServiceTransferTaskReportsAmbiguousRepositoryMapping(t *testing.T) {
	svc, _, repo := createTestService(t)
	task := seedServiceTaskTransfer(t, repo, "owner-1")
	seedServiceTransferRepositories(t, repo, task.ID,
		githubTransferRegistration("source-github", "transfer-ws-source"),
		githubTransferRegistration("destination-github-a", "transfer-ws-destination"),
		githubTransferRegistration("destination-github-b", "transfer-ws-destination"))
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner-1", Role: authn.RoleMember})

	_, err := svc.TransferTask(ctx, serviceTaskTransferCommand(task))
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryMappingRequired {
		t.Fatalf("TransferTask error = %v, want repository_mapping_required", err)
	}
}

// Checkouts are named after their registration, so other names would relocate
// the checkouts of a task with several repositories.
func TestServiceTransferTaskReportsRenamedCheckouts(t *testing.T) {
	svc, _, repo := createTestService(t)
	task := seedServiceTaskTransfer(t, repo, "owner-1")
	named := func(id, workspaceID, providerName, name string) *models.Repository {
		registration := githubTransferRegistration(id, workspaceID)
		registration.ProviderName, registration.Name = providerName, name
		return registration
	}
	seedServiceTransferRepositories(t, repo, task.ID,
		named("source-a", "transfer-ws-source", "a", "service-a"), named("source-b", "transfer-ws-source", "b", "service-b"),
		named("destination-a", "transfer-ws-destination", "a", "service-a"), named("destination-b", "transfer-ws-destination", "b", "docs"))
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner-1", Role: authn.RoleMember})

	_, err := svc.TransferTask(ctx, serviceTaskTransferCommand(task))
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryMappingRequired {
		t.Fatalf("TransferTask error = %v, want repository_mapping_required", err)
	}
	if _, err := repo.DB().Exec(`UPDATE repositories SET name = 'service-b' WHERE id = 'destination-b'`); err != nil {
		t.Fatal(err)
	}
	command := serviceTaskTransferCommand(task)
	command.IdempotencyKey += "-renamed"
	if _, err := svc.TransferTask(ctx, command); err != nil {
		t.Fatalf("TransferTask after renaming: %v", err)
	}
}

func TestDropRelocatedCheckouts(t *testing.T) {
	both := []models.TaskTransferRepositoryAttachment{{ID: "1", RepositoryID: "service"}, {ID: "2", RepositoryID: "docs", Position: 1}}
	shared, other := t.TempDir(), t.TempDir()
	for name, tc := range map[string]struct {
		attachments []models.TaskTransferRepositoryAttachment
		folders     []string
		executor    models.ExecutorType
		// service and docs are the destination names, docsPath the destination
		// directory of docs.
		service, docs, docsPath string
		want                    []string
	}{
		"same names":                  {both, nil, models.ExecutorTypeWorktree, "service", "docs", other, []string{"docs", "service"}},
		"renamed next to another":     {both, nil, models.ExecutorTypeWorktree, "api", "docs", other, []string{"docs"}},
		"renamed next to a folder":    {both[:1], []string{"notes"}, models.ExecutorTypeWorktree, "api", "docs", other, []string{"docs"}},
		"renamed on its own":          {both[:1], nil, models.ExecutorTypeWorktree, "api", "docs", other, []string{"docs", "service"}},
		"name without a directory":    {both[:1], nil, models.ExecutorTypeWorktree, "工具", "docs", other, []string{"docs"}},
		"local link to its directory": {both, nil, models.ExecutorTypeLocal, "service", "docs", shared, []string{"docs", "service"}},
		"local link elsewhere":        {both, nil, models.ExecutorTypeLocal, "service", "docs", other, []string{"service"}},
	} {
		t.Run(name, func(t *testing.T) {
			snapshot := &models.TaskTransferRepositorySnapshot{
				Registrations: []models.TaskTransferRepositoryRegistration{{ID: "service", Name: "service", LocalPath: shared}, {ID: "docs", Name: "docs", LocalPath: shared}},
				Candidates:    []models.TaskTransferRepositoryRegistration{{ID: "service-dst", Name: tc.service, LocalPath: other}, {ID: "docs-dst", Name: tc.docs, LocalPath: tc.docsPath}},
				Attachments:   tc.attachments, FolderNames: tc.folders,
				Environments: []models.TaskTransferRepositoryEnvironment{{ID: "env", ExecutorType: string(tc.executor), WorkspacePath: shared}},
			}
			mapping := map[string]string{"service": "service-dst", "docs": "docs-dst"}
			dropRelocatedCheckouts(snapshot, mapping)
			if got := slices.Sorted(maps.Keys(mapping)); !slices.Equal(got, tc.want) {
				t.Fatalf("mapped = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPrepareTaskTransferRepositoryProofMapsEquivalentRegistrations(t *testing.T) {
	gitDir := initServiceTransferGit(t)
	otherGitDir := initServiceTransferGit(t)
	linkedGitDir := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(gitDir, linkedGitDir); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	scoped := func(id, workspaceID, repoID string) *models.Repository {
		registration := githubTransferRegistration(id, workspaceID)
		registration.ProviderScope, registration.ProviderRepoID = "github.com", repoID
		return registration
	}
	bare := func(id, workspaceID, repoID string) *models.Repository {
		registration := githubTransferRegistration(id, workspaceID)
		registration.ProviderRepoID = repoID
		return registration
	}
	local := func(id, workspaceID, path string) *models.Repository {
		return &models.Repository{ID: id, WorkspaceID: workspaceID, Name: "app", SourceType: "local", LocalPath: path}
	}
	sourceCache, destinationCache := filepath.Join(t.TempDir(), "cache-source"), filepath.Join(t.TempDir(), "cache-destination")
	cached := func(registration *models.Repository, path string) *models.Repository {
		registration.LocalPath = path
		return registration
	}
	cases := []struct {
		name         string
		destinations []*models.Repository
		source       *models.Repository
		want         string
	}{
		{"provider identity", []*models.Repository{githubTransferRegistration("dst", "transfer-ws-destination")},
			githubTransferRegistration("src", "transfer-ws-source"), "dst"},
		{"provider host spelled out", []*models.Repository{func() *models.Repository {
			registration := githubTransferRegistration("dst", "transfer-ws-destination")
			registration.ProviderHost = "https://GitHub.com/"
			return registration
		}()}, githubTransferRegistration("src", "transfer-ws-source"), "dst"},
		{"authoritative id mismatch is never a URL match", []*models.Repository{scoped("dst", "transfer-ws-destination", "2")},
			scoped("src", "transfer-ws-source", "1"), ""},
		{"bare provider id mismatch is never a URL match", []*models.Repository{bare("dst", "transfer-ws-destination", "2")},
			bare("src", "transfer-ws-source", "1"), ""},
		{"one-sided provider id falls back to host and name", []*models.Repository{bare("dst", "transfer-ws-destination", "2")},
			githubTransferRegistration("src", "transfer-ws-source"), "dst"},
		{"duplicate destination registrations are ambiguous", []*models.Repository{
			githubTransferRegistration("dst-a", "transfer-ws-destination"),
			githubTransferRegistration("dst-b", "transfer-ws-destination"),
		}, githubTransferRegistration("src", "transfer-ws-source"), ""},
		{"local registration with the same Git backing", []*models.Repository{local("dst", "transfer-ws-destination", linkedGitDir)},
			local("src", "transfer-ws-source", gitDir), "dst"},
		{"local registration with different Git backing", []*models.Repository{local("dst", "transfer-ws-destination", otherGitDir)},
			local("src", "transfer-ws-source", gitDir), ""},
		{"provider registration is not a local backing", []*models.Repository{githubTransferRegistration("dst", "transfer-ws-destination")},
			func() *models.Repository {
				registration := local("src", "transfer-ws-source", gitDir)
				registration.Provider, registration.ProviderOwner, registration.ProviderName = "github", "acme", "widgets"
				return registration
			}(), ""},
		{"provider cache path on the source only", []*models.Repository{githubTransferRegistration("dst", "transfer-ws-destination")},
			cached(githubTransferRegistration("src", "transfer-ws-source"), sourceCache), "dst"},
		{"provider cache path on the destination only",
			[]*models.Repository{cached(githubTransferRegistration("dst", "transfer-ws-destination"), destinationCache)},
			githubTransferRegistration("src", "transfer-ws-source"), "dst"},
		{"provider cache paths on both sides",
			[]*models.Repository{cached(githubTransferRegistration("dst", "transfer-ws-destination"), destinationCache)},
			cached(githubTransferRegistration("src", "transfer-ws-source"), sourceCache), "dst"},
		{"scoped identity is not proved against an unscoped registration",
			[]*models.Repository{scoped("dst", "transfer-ws-destination", "42")},
			githubTransferRegistration("src", "transfer-ws-source"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, repo := createTestService(t)
			task := seedServiceTaskTransfer(t, repo, "owner-1")
			seedServiceTransferRepositories(t, repo, task.ID, append([]*models.Repository{tc.source}, tc.destinations...)...)

			proof, err := svc.prepareTaskTransferRepositoryProof(context.Background(), serviceTaskTransferCommand(task))
			if err != nil {
				t.Fatalf("prepareTaskTransferRepositoryProof: %v", err)
			}
			if proof == nil {
				t.Fatal("repository-backed task has no proof")
			}
			if got := proof.Mapping[tc.source.ID]; got != tc.want {
				t.Fatalf("mapping[%s] = %q, want %q", tc.source.ID, got, tc.want)
			}
		})
	}
}

type selectionWriterFunc func(taskID string)

func (f selectionWriterFunc) Replace(_ context.Context, _ mcpconfig.SelectionScope, _, taskID string, _ []string) error {
	f(taskID)
	return nil
}

// Repositories are stored after the task. Moving it in between would leave some
// of them behind.
func TestCreateTaskHoldsItsWorkspaceUntilRepositoriesAreStored(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedServiceTransferRepositories(t, repo, seedServiceTaskTransfer(t, repo, "owner-1").ID, githubTransferRegistration("source-github", "transfer-ws-source"))
	reserved := func(taskID string) (count int) {
		if err := repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations WHERE task_id = ?`, taskID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	during := -1
	svc.SetMCPSelectionWriter(selectionWriterFunc(func(taskID string) { during = reserved(taskID) }))
	created, err := svc.CreateTask(context.Background(), &CreateTaskRequest{
		WorkspaceID: "transfer-ws-source", WorkflowID: "transfer-wf-source", WorkflowStepID: "transfer-step-source",
		Title: "Task", MCPServerIDs: []string{"server"},
		Repositories: []TaskRepositoryInput{{RepositoryID: "source-github", BaseBranch: "main"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if after := reserved(created.Task.ID); during != 1 || after != 0 {
		t.Fatalf("reservations while creating = %d and afterwards = %d, want 1 and 0", during, after)
	}
}

// Creation refuses partial downloads without managed Git credentials, so a move
// must not produce such a task either.
func TestServiceTransferTaskChecksCheckoutOptionsInDestination(t *testing.T) {
	for name, tc := range map[string]struct {
		options *models.RepositoryCheckoutOptions
		managed bool
		moves   bool
	}{
		"on demand with managed credentials":    {&models.RepositoryCheckoutOptions{Version: 1, DownloadMode: models.DownloadOnDemand}, true, true},
		"on demand without managed credentials": {&models.RepositoryCheckoutOptions{Version: 1, DownloadMode: models.DownloadOnDemand}, false, false},
		"standard without managed credentials":  {nil, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, repo := createTestService(t)
			task := seedServiceTaskTransfer(t, repo, "owner-1")
			seedServiceTransferRepositories(t, repo, task.ID,
				githubTransferRegistration("source-github", "transfer-ws-source"),
				githubTransferRegistration("destination-github", "transfer-ws-destination"))
			metadata := map[string]interface{}{}
			if err := models.PutRepositoryCheckoutOptions(metadata, tc.options); err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := repo.DB().Exec(`UPDATE task_repositories SET metadata = ?`, string(encoded)); err != nil {
				t.Fatal(err)
			}
			mode := "executor"
			if tc.managed {
				mode = "managed"
			}
			if _, err := repo.DB().Exec(`CREATE TABLE IF NOT EXISTS github_workspace_settings (
				workspace_id TEXT PRIMARY KEY, task_git_credentials_mode TEXT NOT NULL DEFAULT 'managed');
				INSERT INTO github_workspace_settings (workspace_id, task_git_credentials_mode)
				VALUES ('transfer-ws-destination', ?), ('transfer-ws-source', 'managed')`, mode); err != nil {
				t.Fatal(err)
			}
			ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "owner-1", Role: authn.RoleMember})
			_, err = svc.TransferTask(ctx, serviceTaskTransferCommand(task))
			if tc.moves && err != nil {
				t.Fatalf("TransferTask = %v, want success", err)
			}
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); !tc.moves && reason != repoerrors.TaskTransferRepositoryMappingRequired {
				t.Fatalf("TransferTask = %v, want repository_mapping_required", err)
			}
		})
	}
}
