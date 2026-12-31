package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/constants"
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

func TestEnvironmentSetupStageScriptsHonorErrexit(t *testing.T) {
	for _, test := range []struct {
		name   string
		shared bool
		strict bool
	}{
		{name: "shared-strict", shared: true, strict: true},
		{name: "shared-ordinary", shared: true},
		{name: "repository-strict", strict: true},
		{name: "repository-ordinary"},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertEnvironmentSetupErrexit(t, test.shared, test.strict)
		})
	}
}

func assertEnvironmentSetupErrexit(t *testing.T, shared, strict bool) {
	t.Helper()
	client := &shellProcessClient{}
	t.Cleanup(func() { stopAll(client) })
	root := t.TempDir()
	afterFailure := filepath.Join(root, "after-failure")
	followingScript := filepath.Join(root, "following-script")
	failureScript := "false; printf after-failure >" + shellQuote(afterFailure)
	setup := &EnvironmentSetupLaunch{Kind: "active"}
	req := &LaunchRequest{
		TaskID: "task-errexit", SessionID: "session-errexit", ExecutorType: string(models.ExecutorTypeMockRemote),
		Repositories: []RepoLaunchSpec{
			{RepositoryID: "repo-a", RepoName: "repo-a", BaseBranch: "main"},
			{RepositoryID: "repo-b", RepoName: "repo-b", BaseBranch: "main"},
		},
		EnvironmentSetup: setup,
	}
	if strict {
		setup.Kind = "candidate"
		setup.RunChecks = true
	}
	if shared {
		setup.SharedScript = failureScript
		setup.Repositories = []EnvironmentSetupRepositoryLaunch{{
			RepositoryID: "repo-a", Script: "printf next >" + shellQuote(followingScript),
		}}
	} else {
		setup.Repositories = []EnvironmentSetupRepositoryLaunch{
			{RepositoryID: "repo-a", Script: failureScript},
			{RepositoryID: "repo-b", Script: "printf next >" + shellQuote(followingScript)},
		}
	}
	recorder := newPrepareProgressRecorder(nil)
	mgr := &Manager{logger: logger.Default()}
	err := mgr.runEnvironmentSetupJobs(context.Background(), client, req,
		environmentSetupStageJobs(req, root), recorder)
	if strict && err == nil {
		t.Fatal("strict setup with a failed command unexpectedly passed")
	}
	if !strict && err != nil {
		t.Fatalf("ordinary setup warning failed launch: %v", err)
	}
	steps := recorder.Steps()
	if len(steps) == 0 {
		t.Fatalf("setup steps = %+v, want the failing step", steps)
	}
	if strings.Contains(steps[0].Output, "after-failure") {
		t.Fatalf("failing step output shows script continued: %q", steps[0].Output)
	}
	if _, statErr := os.Stat(afterFailure); !os.IsNotExist(statErr) {
		t.Fatalf("script continued after false: stat err = %v", statErr)
	}
	if strict {
		if steps[0].Status != PrepareStepFailed {
			t.Fatalf("strict failing step = %+v, want failed", steps[0])
		}
		if _, statErr := os.Stat(followingScript); !os.IsNotExist(statErr) {
			t.Fatalf("following script ran after strict failure: stat err = %v", statErr)
		}
		return
	}
	if steps[0].Status != PrepareStepCompleted || !strings.Contains(steps[0].Warning, "failed") {
		t.Fatalf("ordinary failing step = %+v, want warning", steps[0])
	}
	if _, statErr := os.Stat(followingScript); statErr != nil {
		t.Fatalf("following script did not run after warning: %v", statErr)
	}
}

func TestEnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget(t *testing.T) {
	for _, test := range []struct {
		name    string
		timeout time.Duration
		elapsed time.Duration
	}{
		{name: "configured limit is 15 seconds", timeout: 15 * time.Second},
		{name: "10 seconds remain after prior work", timeout: 30 * time.Second, elapsed: 20 * time.Second},
	} {
		t.Run(test.name, func(t *testing.T) {
			previousTimeout := constants.SetupScriptTimeout
			constants.SetupScriptTimeout = test.timeout
			t.Cleanup(func() { constants.SetupScriptTimeout = previousTimeout })
			client := &shellProcessClient{}
			t.Cleanup(func() { stopAll(client) })
			req := &LaunchRequest{
				TaskID: "task-short-budget", SessionID: "session-short-budget",
				ExecutorType:     string(models.ExecutorTypeMockRemote),
				EnvironmentSetup: &EnvironmentSetupLaunch{Kind: "verify", RunChecks: true, SharedScript: "printf ran"},
			}
			recorder := newPrepareProgressRecorder(nil)
			recorder.preparationStartedAt = time.Now().UTC().Add(-test.elapsed)
			mgr := &Manager{logger: logger.Default()}
			err := mgr.runEnvironmentSetupJobs(
				context.Background(), client, req, environmentSetupStageJobs(req, t.TempDir()), recorder,
			)
			if err != nil {
				t.Fatalf("quick script failed with available budget: %v", err)
			}
			steps := recorder.Steps()
			if len(steps) != 1 || steps[0].Status != PrepareStepCompleted || steps[0].Output != "ran" {
				t.Fatalf("steps = %+v, want successful quick script", steps)
			}
		})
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

func TestEnvironmentSetupStageOrdinarySharedFailureWarnsAndContinues(t *testing.T) {
	client := &shellProcessClient{}
	t.Cleanup(func() { stopAll(client) })
	mgr := &Manager{logger: logger.Default()}
	recorder := newPrepareProgressRecorder(nil)
	req := &LaunchRequest{
		TaskID: "task-ordinary-shared", SessionID: "session-ordinary-shared",
		ExecutorType: string(models.ExecutorTypeMockRemote),
		Repositories: []RepoLaunchSpec{{RepositoryID: "repo-a", RepoName: "kandev", BaseBranch: "main"}},
		EnvironmentSetup: &EnvironmentSetupLaunch{
			Kind: "active", SharedScript: "printf shared-failed; exit 8",
			Repositories: []EnvironmentSetupRepositoryLaunch{{RepositoryID: "repo-a", Script: "printf repo-ran"}},
		},
	}
	err := mgr.runEnvironmentSetupJobs(context.Background(), client, req, environmentSetupStageJobs(req, t.TempDir()), recorder)
	if err != nil {
		t.Fatalf("ordinary shared failure must warn and continue: %v", err)
	}
	steps := recorder.Steps()
	if len(steps) != 2 || steps[0].Status != PrepareStepCompleted || !strings.Contains(steps[0].Warning, "Shared setup failed") {
		t.Fatalf("shared step = %+v, want completed warning", steps)
	}
	if steps[0].WarningDetail != "shared-failed" {
		t.Fatalf("shared warning detail = %q", steps[0].WarningDetail)
	}
	if steps[1].Status != PrepareStepCompleted || steps[1].Warning != "" || !strings.Contains(steps[1].Output, "repo-ran") {
		t.Fatalf("repository step = %+v, want script run after warning", steps[1])
	}
}

func TestEnvironmentSetupFailureStatusUsesConfirmedTimeout(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result scriptRunResult
		want   string
	}{
		{name: "confirmed timeout", result: scriptRunResult{failed: true, timedOut: true}, want: "timed out"},
		{name: "exit 124", result: scriptRunResult{failed: true, exitCode: intPointer(124)}, want: "exit status 124"},
		{name: "unknown command result", result: scriptRunResult{failed: true}, want: "script failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scriptFailureStatus(tc.result); got != tc.want {
				t.Fatalf("script failure status = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEnvironmentSetupStageStopsLateWriterBeforeNextScript(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	previousTimeout := constants.SetupScriptTimeout
	constants.SetupScriptTimeout = 25 * time.Second
	t.Cleanup(func() { constants.SetupScriptTimeout = previousTimeout })
	client := &shellProcessClient{}
	t.Cleanup(func() { stopAll(client) })
	root := t.TempDir()
	logPath := filepath.Join(root, "late-writer.log")
	pidPath := filepath.Join(root, "late-writer.pid")
	requiredPath := filepath.Join(root, "required-started")
	shared := "(trap '' TERM; while :; do printf x >>" + shellQuote(logPath) + "; sleep 0.1; done) & " +
		"echo $! >" + shellQuote(pidPath) + "; exit 7"
	req := &LaunchRequest{
		TaskID: "task-late-writer", SessionID: "session-late-writer", ExecutorType: string(models.ExecutorTypeMockRemote),
		Repositories: []RepoLaunchSpec{{RepositoryID: "repo-a", RepoName: "repo-a", BaseBranch: "main"}},
		EnvironmentSetup: &EnvironmentSetupLaunch{
			Kind: "active", SharedScript: shared,
			Repositories: []EnvironmentSetupRepositoryLaunch{{RepositoryID: "repo-a", Script: "printf required >" + shellQuote(requiredPath)}},
		},
	}
	recorder := newPrepareProgressRecorder(nil)
	recorder.preparationStartedAt = time.Now().UTC()
	mgr := &Manager{logger: logger.Default()}
	if err := mgr.runEnvironmentSetupJobs(context.Background(), client, req,
		environmentSetupStageJobs(req, root), recorder); err != nil {
		t.Fatalf("runEnvironmentSetupJobs: %v", err)
	}
	if _, err := os.Stat(requiredPath); err != nil {
		t.Fatalf("required script did not start after confirmed stop: %v", err)
	}
	before, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	after, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if before.Size() != after.Size() {
		t.Fatalf("late writer changed checkout after recovery: size %d -> %d", before.Size(), after.Size())
	}
	pidBytes, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Kill() })
	if lateWriterAlive(pid) {
		t.Fatalf("late-writer process %d remains alive", pid)
	}
}

func lateWriterAlive(pid int) bool {
	if runtime.GOOS == "windows" {
		output, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH").Output()
		return err == nil && strings.Contains(string(output), strconv.Itoa(pid))
	}
	output, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	state := strings.TrimSpace(string(output))
	return err == nil && state != "" && !strings.HasPrefix(state, "Z")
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
