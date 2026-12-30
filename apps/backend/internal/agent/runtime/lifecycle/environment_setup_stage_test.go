package lifecycle

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
)

func environmentSetupTestRequest(strict bool) *LaunchRequest {
	return &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", ExecutorType: string(models.ExecutorTypeMockRemote),
		Env: map[string]string{"CHECK_ENV": "present"},
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-a", RepoName: "kandev", BaseBranch: "main"},
			{RepositoryID: "repo-b", RepoName: "docs-site", BaseBranch: "main"},
			{RepositoryID: "repo-c", RepoName: "no-script", BaseBranch: "main"},
		},
		EnvironmentSetup: &EnvironmentSetupLaunch{
			RevisionID: "rev-1", ExecutorProfileID: "profile-1", Kind: "candidate", RunChecks: strict,
			SharedScript: "echo shared",
			Repositories: []EnvironmentSetupRepositoryLaunch{
				{RepositoryID: "repo-a", BaseBranch: "main", Script: "echo repo-a", CheckCommand: "echo check-a"},
				{RepositoryID: "repo-b", BaseBranch: "main", Script: "", CheckCommand: "echo check-b-only"},
			},
		},
	}
}

func TestEnvironmentSetupStageJobsOrderAndWorkingDirectories(t *testing.T) {
	root := "/workspace/task"
	jobs := environmentSetupStageJobs(environmentSetupTestRequest(true), root)
	if len(jobs) != 4 {
		t.Fatalf("jobs = %d (%+v), want 4", len(jobs), jobs)
	}
	wantKinds := []string{
		EnvironmentSetupStepKindShared,
		EnvironmentSetupStepKindRepository,
		EnvironmentSetupStepKindRepositoryCheck,
		EnvironmentSetupStepKindRepositoryCheck,
	}
	for i, kind := range wantKinds {
		if jobs[i].kind != kind {
			t.Fatalf("job[%d].kind = %q, want %q", i, jobs[i].kind, kind)
		}
	}
	if jobs[0].workDir != root {
		t.Fatalf("shared workDir = %q, want %q", jobs[0].workDir, root)
	}
	if jobs[1].repository != "repo-a" || !strings.Contains(jobs[1].script, "repo-a") {
		t.Fatalf("repo-a setup job = %+v", jobs[1])
	}
	if jobs[2].repository != "repo-a" || !strings.Contains(jobs[2].script, "check-a") {
		t.Fatalf("repo-a check job = %+v", jobs[2])
	}
	if jobs[3].repository != "repo-b" || !strings.Contains(filepath.Base(jobs[3].workDir), "docs-site") {
		t.Fatalf("repo-b check workDir = %q, want docs-site directory", jobs[3].workDir)
	}
}

func TestEnvironmentSetupStageStrictRepositoryFailureFailsCheck(t *testing.T) {
	client := &shellProcessClient{}
	t.Cleanup(func() { stopAll(client) })
	mgr := &Manager{logger: logger.Default()}
	recorder := newPrepareProgressRecorder(nil)
	req := &LaunchRequest{
		TaskID: "task-strict", SessionID: "session-strict", ExecutorType: string(models.ExecutorTypeMockRemote),
		Repositories: []RepoLaunchSpec{{RepositoryID: "repo-a", RepoName: "kandev", BaseBranch: "main"}},
		EnvironmentSetup: &EnvironmentSetupLaunch{
			Kind: "candidate", RunChecks: true, SharedScript: "true",
			Repositories: []EnvironmentSetupRepositoryLaunch{{RepositoryID: "repo-a", Script: "echo CHECK_OUTPUT_MARKER; exit 4"}},
		},
	}
	jobs := environmentSetupStageJobs(req, "/workspace")
	err := mgr.runEnvironmentSetupJobs(context.Background(), client, req, jobs, recorder)
	if err == nil {
		t.Fatal("strict repository failure must fail the clean check")
	}
	steps := recorder.Steps()
	if len(steps) < 2 || steps[1].EnvironmentSetupKind != EnvironmentSetupStepKindRepository {
		t.Fatalf("steps = %+v, want failed repository step", steps)
	}
	if steps[1].Status != PrepareStepFailed || steps[1].EnvironmentSetupRepositoryID != "repo-a" {
		t.Fatalf("repository step = %+v, want failed repo-a", steps[1])
	}
	if !strings.Contains(steps[1].Output, "CHECK_OUTPUT_MARKER") {
		t.Fatalf("failed step output = %q, want check output preserved", steps[1].Output)
	}
	if steps[1].StartedAt == nil || steps[1].EndedAt == nil {
		t.Fatalf("failed step timestamps = %+v, want started and ended", steps[1])
	}
}

func TestEnvironmentSetupStageOrdinaryRepositoryFailureWarnsAndContinues(t *testing.T) {
	client := &shellProcessClient{}
	t.Cleanup(func() { stopAll(client) })
	mgr := &Manager{logger: logger.Default()}
	recorder := newPrepareProgressRecorder(nil)
	req := &LaunchRequest{
		TaskID: "task-ordinary", SessionID: "session-ordinary", ExecutorType: string(models.ExecutorTypeMockRemote),
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-a", RepoName: "kandev", BaseBranch: "main"},
			{RepositoryID: "repo-b", RepoName: "docs", BaseBranch: "main"},
		},
		EnvironmentSetup: &EnvironmentSetupLaunch{
			Kind: "active", SharedScript: "true",
			Repositories: []EnvironmentSetupRepositoryLaunch{
				{RepositoryID: "repo-a", Script: "exit 3"},
				{RepositoryID: "repo-b", Script: "true"},
			},
		},
	}
	jobs := environmentSetupStageJobs(req, "/workspace")
	if err := mgr.runEnvironmentSetupJobs(context.Background(), client, req, jobs, recorder); err != nil {
		t.Fatalf("ordinary launch repository failure must not fail launch: %v", err)
	}
	steps := recorder.Steps()
	if len(steps) != 3 {
		t.Fatalf("steps = %d (%+v), want 3", len(steps), steps)
	}
	if steps[1].Status != PrepareStepCompleted || !strings.Contains(steps[1].Warning, "Repository setup failed") {
		t.Fatalf("failed repo step = %+v, want warning", steps[1])
	}
	if steps[2].Status != PrepareStepCompleted {
		t.Fatalf("second repo did not run after warning: %+v", steps[2])
	}
}

func TestEnvironmentSetupStageSkipsReuseAndEmptyCheckOnlyLaunchRunsChecks(t *testing.T) {
	req := environmentSetupTestRequest(true)
	instance := &ExecutorInstance{SessionID: "s", Client: &agentctl.Client{}}
	if !shouldRunEnvironmentSetupStage(req, instance) {
		t.Fatal("new remote launch with setup should run stage")
	}
	req.WorkspaceReuseRequired = true
	if shouldRunEnvironmentSetupStage(req, instance) {
		t.Fatal("workspace reuse must skip environment setup")
	}
	req.WorkspaceReuseRequired = false
	instance.ReusedWorkspace = true
	if shouldRunEnvironmentSetupStage(req, instance) {
		t.Fatal("reused workspace must skip environment setup")
	}
	checkOnly := &EnvironmentSetupLaunch{
		Kind: "candidate", RunChecks: true,
		Repositories: []EnvironmentSetupRepositoryLaunch{{RepositoryID: "repo-a", CheckCommand: "echo check"}},
	}
	if checkOnly.Empty() {
		t.Fatal("check-only plan must not be considered empty")
	}
}
