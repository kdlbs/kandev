package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func seedEnvironmentSetupProfile(t *testing.T, repo *Repository, profileID string, envVars []models.ProfileEnvVar) {
	t.Helper()
	executorID := "executor-" + profileID
	if err := repo.CreateExecutor(context.Background(), &models.Executor{
		ID: executorID, Name: executorID, Type: models.ExecutorTypeMockRemote,
		Status: models.ExecutorStatusActive,
	}); err != nil {
		t.Fatalf("CreateExecutor: %v", err)
	}
	if err := repo.CreateExecutorProfile(context.Background(), &models.ExecutorProfile{
		ID: profileID, ExecutorID: executorID, Name: "Remote dev", EnvVars: envVars,
	}); err != nil {
		t.Fatalf("CreateExecutorProfile: %v", err)
	}
}

func TestEnvironmentSetupRevisionStorageAndActivation(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "profile-1", []models.ProfileEnvVar{
		{Key: "KEEP", Value: "value"},
		{Key: "PROFILE_SLOT", WorkspaceSecretSlotID: "slot-1"},
	})
	first := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "profile-1", Source: "manual", Status: models.EnvironmentSetupRevisionProposed,
		SharedScript: "echo shared",
		Repositories: []models.EnvironmentSetupRepository{
			{RepositoryID: "repo-1", BaseBranch: "main", Script: "pnpm install", CheckCommand: "pnpm test"},
		},
		RequiredSecrets: []models.EnvironmentSetupRequiredSecret{{Key: "NPM_TOKEN", Purpose: "Install packages"}},
		Summary:         "Install dependencies",
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, first); err != nil {
		t.Fatalf("CreateEnvironmentSetupRevision: %v", err)
	}
	if first.ID == "" || first.Digest == "" {
		t.Fatalf("revision missing id or digest: %+v", first)
	}
	second := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "profile-1", Source: "manual", Status: models.EnvironmentSetupRevisionProposed,
		SharedScript: "echo conflicting",
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, second); !errors.Is(err, models.ErrEnvironmentSetupRevisionChanged) {
		t.Fatalf("second open revision error = %v, want revision changed", err)
	}

	checking, err := repo.SetEnvironmentSetupRevisionChecking(ctx, first.ID, "wrong-digest", "", nil)
	if !errors.Is(err, models.ErrEnvironmentSetupRevisionChanged) || checking != nil {
		t.Fatalf("wrong digest = %v, %v; want revision changed", checking, err)
	}
	bindings := []models.EnvironmentSetupSecretBinding{{Key: "NPM_TOKEN", SecretID: "secret-1"}}
	checking, err = repo.SetEnvironmentSetupRevisionChecking(ctx, first.ID, first.Digest, "user-1", bindings)
	if err != nil || checking.Status != models.EnvironmentSetupRevisionChecking {
		t.Fatalf("SetChecking = %+v, %v", checking, err)
	}
	if checking.ApprovedBy != "user-1" || checking.ApprovedAt == nil {
		t.Fatalf("approval audit = by %q at %v, want user-1 and timestamp", checking.ApprovedBy, checking.ApprovedAt)
	}
	expected := []models.ProfileEnvVar{
		{Key: "KEEP", Value: "value"},
		{Key: "PROFILE_SLOT", WorkspaceSecretSlotID: "slot-1"},
	}
	profile, active, err := repo.ActivateEnvironmentSetupRevision(ctx, "profile-1", first.ID, bindings, &expected)
	if err != nil {
		t.Fatalf("ActivateEnvironmentSetupRevision: %v", err)
	}
	if active.Status != models.EnvironmentSetupRevisionActive || profile.ID != "profile-1" {
		t.Fatalf("active = %+v, profile = %+v", active, profile)
	}
	gotProfile, err := repo.GetExecutorProfile(ctx, "profile-1")
	if err != nil {
		t.Fatalf("GetExecutorProfile: %v", err)
	}
	envByKey := map[string]models.ProfileEnvVar{}
	for _, entry := range gotProfile.EnvVars {
		envByKey[entry.Key] = entry
	}
	if envByKey["KEEP"].Value != "value" || envByKey["NPM_TOKEN"].SecretID != "secret-1" {
		t.Fatalf("merged env = %+v", gotProfile.EnvVars)
	}
	currentActive, err := repo.GetActiveEnvironmentSetupRevision(ctx, "profile-1")
	if err != nil || currentActive == nil || currentActive.ID != first.ID {
		t.Fatalf("active revision = %+v, %v", currentActive, err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, "profile-1", first.ID, bindings, nil); !errors.Is(err, models.ErrEnvironmentSetupRevisionChanged) {
		t.Fatalf("re-activating non-checking revision error = %v, want revision changed", err)
	}
}

func TestEnvironmentSetupActivationCredentialFenceAndSupersede(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "profile-2", []models.ProfileEnvVar{
		{Key: "SLOT", WorkspaceSecretSlotID: "slot-a"},
	})
	old := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "profile-2", Source: "manual", Status: models.EnvironmentSetupRevisionProposed,
		SharedScript: "echo old", RequiredSecrets: []models.EnvironmentSetupRequiredSecret{{Key: "OLD", Purpose: "old"}},
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, old); err != nil {
		t.Fatal(err)
	}
	oldBindings := []models.EnvironmentSetupSecretBinding{{Key: "OLD", SecretID: "secret-old"}}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, old.ID, old.Digest, "", oldBindings); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, "profile-2", old.ID, oldBindings, nil); err != nil {
		t.Fatalf("activate old: %v", err)
	}

	next := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "profile-2", Source: "agent", Status: models.EnvironmentSetupRevisionProposed,
		SharedScript: "echo next", RequiredSecrets: []models.EnvironmentSetupRequiredSecret{{Key: "NEW", Purpose: "new"}},
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, next); err != nil {
		t.Fatal(err)
	}
	// Simulate approval while the profile still had the expected slot, then a
	// concurrent profile edit changes that slot before activation.
	expected := []models.ProfileEnvVar{{Key: "SLOT", WorkspaceSecretSlotID: "slot-a"}}
	nextBindings := []models.EnvironmentSetupSecretBinding{{Key: "NEW", SecretID: "secret-new"}}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, next.ID, next.Digest, "", nextBindings); err != nil {
		t.Fatal(err)
	}
	profile, err := repo.GetExecutorProfile(ctx, "profile-2")
	if err != nil {
		t.Fatal(err)
	}
	profile.EnvVars = []models.ProfileEnvVar{{Key: "SLOT", WorkspaceSecretSlotID: "slot-b"}}
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, "profile-2", next.ID, nextBindings, &expected); !errors.Is(err, models.ErrProfileCredentialSourcesChanged) {
		t.Fatalf("fence error = %v, want credential sources changed", err)
	}
	active, err := repo.GetActiveEnvironmentSetupRevision(ctx, "profile-2")
	if err != nil || active == nil || active.ID != old.ID {
		t.Fatalf("active after fence = %+v, %v; want old revision", active, err)
	}

	// Restore the profile to the state the approval saw and activate next.
	profile.EnvVars = expected
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	_, activated, err := repo.ActivateEnvironmentSetupRevision(ctx, "profile-2", next.ID, nextBindings, &expected)
	if err != nil || activated.ID != next.ID || activated.Status != models.EnvironmentSetupRevisionActive {
		t.Fatalf("activate next = %+v, %v", activated, err)
	}
	superseded, err := repo.GetEnvironmentSetupRevision(ctx, old.ID)
	if err != nil || superseded.Status != models.EnvironmentSetupRevisionSuperseded {
		t.Fatalf("old revision = %+v, %v; want superseded", superseded, err)
	}
	history, err := repo.ListEnvironmentSetupRevisions(ctx, "profile-2")
	if err != nil || len(history) != 2 {
		t.Fatalf("history = %+v, %v; want 2 revisions", history, err)
	}

	if err := repo.RemoveActiveEnvironmentSetupRevision(ctx, "profile-2"); err != nil {
		t.Fatalf("RemoveActive: %v", err)
	}
	active, err = repo.GetActiveEnvironmentSetupRevision(ctx, "profile-2")
	if err != nil || active != nil {
		t.Fatalf("active after remove = %+v, %v", active, err)
	}
	removed, err := repo.GetEnvironmentSetupRevision(ctx, next.ID)
	if err != nil || removed.Status != models.EnvironmentSetupRevisionDiscarded {
		t.Fatalf("removed revision = %+v, %v", removed, err)
	}
}

func TestEnvironmentSetupRunCheckAndCascade(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "profile-3", nil)
	run := &models.EnvironmentSetupRun{
		ExecutorProfileID: "profile-3", WorkspaceID: "ws-1", TaskID: "task-1",
		SessionID: "session-1", AgentProfileIDs: []string{"agent-1"}, Status: models.EnvironmentSetupRunActive,
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, run); err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, &models.EnvironmentSetupRun{
		ExecutorProfileID: "profile-3", WorkspaceID: "ws-1", TaskID: "task-2",
	}); !errors.Is(err, models.ErrEnvironmentSetupRunActive) {
		t.Fatalf("second active run error = %v, want run active", err)
	}
	foundRun, err := repo.GetStartingOrActiveEnvironmentSetupRunForSession(ctx, "task-1", "session-1")
	if err != nil || foundRun == nil || foundRun.ID != run.ID {
		t.Fatalf("GetStartingOrActiveRunForSession = %+v, %v", foundRun, err)
	}
	assertActiveRuns := func(workspaceID string, want int) {
		t.Helper()
		active, err := repo.ListActiveEnvironmentSetupRuns(ctx, workspaceID)
		if err != nil || len(active) != want {
			t.Fatalf("ListActiveEnvironmentSetupRuns(%q) = %d runs, %v; want %d", workspaceID, len(active), err, want)
		}
	}
	assertActiveRuns(run.WorkspaceID, 1)
	assertActiveRuns("another-workspace", 0)
	if err := repo.UpdateEnvironmentSetupRunStatus(ctx, run.ID, models.EnvironmentSetupRunFinished); err != nil {
		t.Fatalf("UpdateEnvironmentSetupRunStatus: %v", err)
	}
	assertActiveRuns(run.WorkspaceID, 0)
	latestRun, err := repo.GetLatestEnvironmentSetupRun(ctx, "profile-3")
	if err != nil || latestRun == nil || latestRun.ID != run.ID || latestRun.Status != models.EnvironmentSetupRunFinished {
		t.Fatalf("GetLatestEnvironmentSetupRun = %+v, %v", latestRun, err)
	}
	check := &models.EnvironmentSetupCheck{
		ExecutorProfileID: "profile-3", Kind: models.EnvironmentSetupCheckCandidate,
		Status: models.EnvironmentSetupCheckRunning, TaskID: "task-check-1",
		Steps: []models.EnvironmentSetupCheckStep{{Name: "Shared", Kind: "shared", Status: models.EnvironmentSetupStepPassed}},
	}
	if err := repo.CreateEnvironmentSetupCheck(ctx, check); err != nil {
		t.Fatalf("CreateCheck: %v", err)
	}
	if err := repo.CreateEnvironmentSetupCheck(ctx, &models.EnvironmentSetupCheck{
		ExecutorProfileID: "profile-3", Kind: models.EnvironmentSetupCheckVerify,
		Status: models.EnvironmentSetupCheckRunning,
	}); !errors.Is(err, models.ErrEnvironmentSetupCheckRunning) {
		t.Fatalf("second running check error = %v, want check running", err)
	}
	if err := repo.SetEnvironmentSetupCheckCleanupError(ctx, check.ID, "provider timeout"); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.GetEnvironmentSetupCheck(ctx, check.ID)
	if err != nil || loaded.CleanupError != "provider timeout" || len(loaded.Steps) != 1 {
		t.Fatalf("check = %+v, %v", loaded, err)
	}
	result := &models.EnvironmentSetupAgentResult{
		ExecutorProfileID: "profile-3", AgentProfileID: "agent-1",
		Installed: models.EnvironmentSetupAgentPassed, SignedIn: models.EnvironmentSetupAgentPassed,
		Prompted: models.EnvironmentSetupAgentPassed, ConfigFingerprint: "fp-1",
	}
	if err := repo.UpsertEnvironmentSetupAgentResult(ctx, result); err != nil {
		t.Fatal(err)
	}
	result.Prompted = models.EnvironmentSetupAgentFailed
	result.Message = "empty answer"
	if err := repo.UpsertEnvironmentSetupAgentResult(ctx, result); err != nil {
		t.Fatal(err)
	}
	results, err := repo.ListEnvironmentSetupAgentResults(ctx, "profile-3")
	if err != nil || len(results) != 1 || results[0].Prompted != models.EnvironmentSetupAgentFailed {
		t.Fatalf("results = %+v, %v", results, err)
	}

	// Deleting the profile clears its setup records without touching history
	// of another profile.
	seedEnvironmentSetupProfile(t, repo, "profile-4", nil)
	if err := repo.CreateEnvironmentSetupCheck(ctx, &models.EnvironmentSetupCheck{
		ExecutorProfileID: "profile-4", Kind: models.EnvironmentSetupCheckVerify,
		Status: models.EnvironmentSetupCheckRunning,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteExecutorProfile(ctx, "profile-3"); err != nil {
		t.Fatalf("DeleteExecutorProfile: %v", err)
	}
	if _, err := repo.GetEnvironmentSetupRun(ctx, run.ID); !errors.Is(err, models.ErrEnvironmentSetupRunNotFound) {
		t.Fatalf("run after delete = %v", err)
	}
	if _, err := repo.GetEnvironmentSetupCheck(ctx, check.ID); !errors.Is(err, models.ErrEnvironmentSetupCheckNotFound) {
		t.Fatalf("check after delete = %v", err)
	}
	results, err = repo.ListEnvironmentSetupAgentResults(ctx, "profile-3")
	if err != nil || len(results) != 0 {
		t.Fatalf("results after delete = %+v, %v", results, err)
	}
}

func TestEnvironmentSetupStartingRunIsAvailableForItsLaunchSession(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "profile-starting", nil)
	run := &models.EnvironmentSetupRun{
		ExecutorProfileID: "profile-starting", WorkspaceID: "ws-1", TaskID: "task-starting",
		Status: models.EnvironmentSetupRunStarting,
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, run); err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	foundRun, err := repo.GetStartingOrActiveEnvironmentSetupRunForSession(ctx, run.TaskID, "session-starting")
	if err != nil || foundRun == nil || foundRun.ID != run.ID {
		t.Fatalf("GetStartingOrActiveRunForSession while starting = %+v, %v; want the starting run", foundRun, err)
	}
}

func TestEnvironmentSetupRunStartingFailureAndErrorPersistence(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "profile-run-state", nil)

	run := &models.EnvironmentSetupRun{
		ExecutorProfileID: "profile-run-state", WorkspaceID: "ws-1", TaskID: "setup-starting",
		Status: models.EnvironmentSetupRunStarting,
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, run); err != nil {
		t.Fatalf("CreateEnvironmentSetupRun: %v", err)
	}
	active, err := repo.GetActiveEnvironmentSetupRun(ctx, run.ExecutorProfileID)
	if err != nil || active == nil || active.Status != models.EnvironmentSetupRunStarting {
		t.Fatalf("starting run snapshot = %+v, %v", active, err)
	}
	starting, err := repo.ListStartingEnvironmentSetupRuns(ctx)
	if err != nil || len(starting) != 1 || starting[0].ID != run.ID {
		t.Fatalf("starting runs = %+v, %v", starting, err)
	}
	if err := repo.SetEnvironmentSetupRunSession(ctx, run.ID, "setup-session"); err != nil {
		t.Fatalf("SetEnvironmentSetupRunSession: %v", err)
	}
	active, err = repo.GetActiveEnvironmentSetupRun(ctx, run.ExecutorProfileID)
	if err != nil || active == nil || active.Status != models.EnvironmentSetupRunActive || active.SessionID != "setup-session" {
		t.Fatalf("active run after launch = %+v, %v", active, err)
	}
	if err := repo.UpdateEnvironmentSetupRunStatus(ctx, run.ID, models.EnvironmentSetupRunFinished); err != nil {
		t.Fatalf("finish run: %v", err)
	}
	if err := repo.SetEnvironmentSetupRunCleanupError(ctx, run.ID, "release timed out"); err != nil {
		t.Fatalf("SetEnvironmentSetupRunCleanupError: %v", err)
	}
	finished, err := repo.GetEnvironmentSetupRun(ctx, run.ID)
	if err != nil || finished.CleanupError != "release timed out" {
		t.Fatalf("finished run cleanup error = %+v, %v", finished, err)
	}

	failed := &models.EnvironmentSetupRun{
		ExecutorProfileID: run.ExecutorProfileID, WorkspaceID: run.WorkspaceID, TaskID: "setup-failed",
		Status: models.EnvironmentSetupRunStarting,
	}
	if err := repo.CreateEnvironmentSetupRun(ctx, failed); err != nil {
		t.Fatalf("Create failed run: %v", err)
	}
	if err := repo.SetEnvironmentSetupRunLaunchError(ctx, failed.ID, "launcher timed out"); err != nil {
		t.Fatalf("SetEnvironmentSetupRunLaunchError: %v", err)
	}
	stored, err := repo.GetEnvironmentSetupRun(ctx, failed.ID)
	if err != nil || stored.Status != models.EnvironmentSetupRunFailed || stored.LaunchError != "launcher timed out" {
		t.Fatalf("failed run = %+v, %v", stored, err)
	}
}

func TestEnvironmentSetupActivationEmptyExpectedEnvDetectsProfileChange(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEnvironmentSetupProfile(t, repo, "profile-empty", nil)
	revision := &models.EnvironmentSetupRevision{
		ExecutorProfileID: "profile-empty", Source: "manual", Status: models.EnvironmentSetupRevisionProposed,
		SharedScript: "echo empty",
	}
	if err := repo.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetEnvironmentSetupRevisionChecking(ctx, revision.ID, revision.Digest, "user-1", nil); err != nil {
		t.Fatal(err)
	}
	profile, err := repo.GetExecutorProfile(ctx, "profile-empty")
	if err != nil {
		t.Fatal(err)
	}
	profile.EnvVars = []models.ProfileEnvVar{{Key: "ADDED", WorkspaceSecretSlotID: "slot-new"}}
	if err := repo.UpdateExecutorProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	expected := []models.ProfileEnvVar{}
	if _, _, err := repo.ActivateEnvironmentSetupRevision(ctx, "profile-empty", revision.ID, nil, &expected); !errors.Is(err, models.ErrProfileCredentialSourcesChanged) {
		t.Fatalf("empty expected env activation error = %v, want credential sources changed", err)
	}
	active, err := repo.GetActiveEnvironmentSetupRevision(ctx, "profile-empty")
	if err != nil || active != nil {
		t.Fatalf("active after empty-env fence = %+v, %v; want nil active", active, err)
	}
}
