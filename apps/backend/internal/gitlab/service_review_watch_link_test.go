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
	mr := func(webURL string) *MR {
		return &MR{IID: 17, Title: "MR title", WebURL: webURL, ProjectPath: project,
			State: "opened", HeadBranch: "feature", BaseBranch: "main", CreatedAt: time.Now().UTC()}
	}
	valid := host + "/" + project + "/-/merge_requests/17"
	for _, tc := range []struct {
		name, repositoryID, identityHost, identityProject, webURL string
		extraRepository                                           bool
		wantErr                                                   error
	}{
		{name: "selected repository", repositoryID: "repo-1", identityHost: host, identityProject: project, webURL: valid},
		{name: "single task repository", identityHost: host, identityProject: project, webURL: valid},
		{name: "other host", repositoryID: "repo-1", identityHost: "https://other.test", identityProject: project, webURL: valid, wantErr: ErrTaskMRRepositoryMismatch},
		{name: "same IID in another project", repositoryID: "repo-1", identityHost: host, identityProject: "group/other", webURL: valid, wantErr: ErrTaskMRRepositoryMismatch},
		{name: "no repository", webURL: valid, wantErr: ErrTaskMRRepositoryMismatch},
		{name: "ambiguous repository", identityHost: host, identityProject: project, extraRepository: true, webURL: valid, wantErr: ErrTaskMRRepositoryRequired},
		{name: "foreign merge request URL", repositoryID: "repo-1", identityHost: host, identityProject: project, webURL: "https://other.test/" + project + "/-/merge_requests/17", wantErr: ErrTaskMRNotFound},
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
			for range 2 {
				if err := svc.LinkWatchedMR(context.Background(), "ws-1", "task-1", tc.repositoryID, mr(tc.webURL)); !errors.Is(err, tc.wantErr) {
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
		})
	}
}
