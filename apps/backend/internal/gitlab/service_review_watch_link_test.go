package gitlab

import (
	"context"
	"errors"
	"testing"
	"time"
)

// @covers AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1, AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.2, AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.4
func TestLinkWatchedMR(t *testing.T) {
	const host = "https://gitlab.acme.test"
	const project = "group/subgroup/project"
	event := func(repositoryID, webURL string) *NewReviewMREvent {
		return &NewReviewMREvent{ReviewWatchID: "watch-1", WatchGeneration: 1, WorkspaceID: "ws-1", RepositoryID: repositoryID,
			MR: &MR{IID: 17, Title: "MR title", WebURL: webURL, ProjectPath: project,
				State: "opened", HeadBranch: "feature", BaseBranch: "main", CreatedAt: time.Now().UTC(),
				MergeStatus: "cannot_be_merged", DetailedMergeStatus: "not_approved", Reviewers: []MRReviewer{{Username: "alice"}}}}
	}
	valid := host + "/" + project + "/-/merge_requests/17"
	for _, tc := range []struct {
		name, repositoryID, identityHost, identityProject, webURL string
		extraRepository, resetWatch                               bool
		wantErr                                                   error
	}{
		{name: "selected repository", repositoryID: "repo-1", identityHost: host, identityProject: project, webURL: valid},
		{name: "single task repository", identityHost: host, identityProject: project, webURL: valid},
		{name: "other host", repositoryID: "repo-1", identityHost: "https://other.test", identityProject: project, webURL: valid, wantErr: ErrTaskMRRepositoryMismatch},
		{name: "same IID in another project", repositoryID: "repo-1", identityHost: host, identityProject: "group/other", webURL: valid, wantErr: ErrTaskMRRepositoryMismatch},
		{name: "no repository", webURL: valid, wantErr: ErrTaskMRRepositoryMismatch},
		{name: "ambiguous repository", identityHost: host, identityProject: project, extraRepository: true, webURL: valid, wantErr: ErrTaskMRRepositoryRequired},
		{name: "foreign merge request URL", repositoryID: "repo-1", identityHost: host, identityProject: project, webURL: "https://other.test/" + project + "/-/merge_requests/17", wantErr: ErrTaskMRNotFound},
		{name: "reservation lost to a reset", repositoryID: "repo-1", identityHost: host, identityProject: project, webURL: valid, resetWatch: true, wantErr: ErrWatchOwnershipLost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The mock has no merge requests, so a provider read would fail.
			svc, store, _ := newTaskMRLinkService(t, host)
			seeded := ""
			if tc.identityHost != "" {
				seeded = "repo-1"
			}
			seedTaskMRLinkFixture(t, store, "ws-1", "task-1", seeded)
			if seeded != "" {
				setTaskMRRepositoryIdentity(t, store, seeded, tc.identityHost, tc.identityProject)
			}
			if tc.extraRepository {
				if _, err := store.db.Exec(`INSERT INTO repositories (id, workspace_id) VALUES ('repo-2', 'ws-1');
					INSERT INTO task_repositories (id, task_id, repository_id) VALUES ('task-repo-2', 'task-1', 'repo-2')`); err != nil {
					t.Fatalf("seed second repository: %v", err)
				}
			}
			seedReviewWatchReservation(t, store, project, "task-1")
			if tc.resetWatch {
				if _, err := store.BeginReviewWatchReset(context.Background(), "watch-1"); err != nil {
					t.Fatalf("reset watch: %v", err)
				}
			}
			for range 2 {
				if err := svc.LinkWatchedMR(context.Background(), event(tc.repositoryID, tc.webURL), "task-1"); !errors.Is(err, tc.wantErr) {
					t.Fatalf("LinkWatchedMR error = %v, want %v", err, tc.wantErr)
				}
			}
			rows, err := store.ListTaskMRsByTask(context.Background(), "task-1")
			if err != nil {
				t.Fatalf("list task MRs: %v", err)
			}
			if tc.wantErr != nil {
				if len(rows) != 0 {
					t.Fatalf("rejected link stored %d rows", len(rows))
				}
				return
			}
			if len(rows) != 1 || rows[0].RepositoryID != "repo-1" || rows[0].ProjectPath != project || rows[0].MRIID != 17 {
				t.Fatalf("stored links = %+v, want one link to %s!17", rows, project)
			}
			if rows[0].MergeStatus != "cannot_be_merged" || rows[0].DetailedMergeStatus != "not_approved" || rows[0].ReviewerCount != 1 {
				t.Fatalf("stored status = %+v, want the merge status and reviewer count from the watch", rows[0])
			}
		})
	}
}

func seedReviewWatchReservation(t *testing.T, store *Store, project, taskID string) {
	t.Helper()
	ctx := context.Background()
	watch := &ReviewWatch{ID: "watch-1", WorkspaceID: "ws-1", Enabled: true}
	if err := store.CreateReviewWatch(ctx, watch); err != nil {
		t.Fatalf("seed review watch: %v", err)
	}
	if _, err := store.ReserveReviewMRTask(ctx, watch.ID, project, 17, "https://gitlab.acme.test/mr/17"); err != nil {
		t.Fatalf("reserve merge request: %v", err)
	}
	if err := store.AssignReviewMRTaskID(ctx, watch.ID, project, 17, taskID); err != nil {
		t.Fatalf("assign task: %v", err)
	}
}
