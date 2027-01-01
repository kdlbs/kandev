package environmentsetup

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type stalePrepareApprovalStore struct {
	*stubStore
	checkingCalls    int
	createCheckCalls int
}

func (s *stalePrepareApprovalStore) GetRunningEnvironmentSetupCheck(context.Context, string) (*taskmodels.EnvironmentSetupCheck, error) {
	return nil, nil
}

func (s *stalePrepareApprovalStore) SetEnvironmentSetupRevisionChecking(
	_ context.Context,
	revisionID, _, _ string,
	_ []taskmodels.EnvironmentSetupSecretBinding,
) (*taskmodels.EnvironmentSetupRevision, error) {
	s.checkingCalls++
	if s.revision == nil || s.revision.ID != revisionID {
		return nil, taskmodels.ErrEnvironmentSetupRevisionNotFound
	}
	s.revision.Status = taskmodels.EnvironmentSetupRevisionFailed
	return nil, taskmodels.ErrEnvironmentSetupPrepareScriptChanged
}

func (s *stalePrepareApprovalStore) CreateEnvironmentSetupCheck(context.Context, *taskmodels.EnvironmentSetupCheck) error {
	s.createCheckCalls++
	return nil
}

type stalePrepareApprovalTasks struct {
	*stubTasks
	session *taskmodels.TaskSession
}

func (t *stalePrepareApprovalTasks) GetTaskSession(_ context.Context, id string) (*taskmodels.TaskSession, error) {
	if t.session != nil && t.session.ID == id {
		return t.session, nil
	}
	return nil, taskmodels.ErrTaskSessionNotFound
}

func TestApproveRevisionRejectsStalePrepareBeforeCheckAndNotifiesSourceSession(t *testing.T) {
	proposed, base := "echo proposed", "echo old"
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "revision-1", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionProposed,
		Digest: "digest-1", SourceTaskID: "task-1", SourceSessionID: "session-1",
		PrepareScript: &proposed, BasePrepareScript: &base,
	}
	store := &stalePrepareApprovalStore{stubStore: &stubStore{revision: revision}}
	tasks := &stalePrepareApprovalTasks{
		stubTasks: &stubTasks{
			profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "executor-1", PrepareScript: "echo current"},
			executor: &taskmodels.Executor{ID: "executor-1", Type: taskmodels.ExecutorTypeMockRemote},
			task:     &taskmodels.Task{ID: "task-1"},
		},
		session: &taskmodels.TaskSession{ID: "session-1", TaskID: "task-1"},
	}
	prompts := &recordingPromptSender{}
	svc := newSetupTestService(store, tasks, Dependencies{PromptSender: prompts})
	_, err := svc.ApproveRevision(context.Background(), "profile-1", revision.ID, revision.Digest, nil)
	if !errors.Is(err, taskmodels.ErrEnvironmentSetupPrepareScriptChanged) {
		t.Fatalf("ApproveRevision error = %v, want prepare script changed", err)
	}
	if store.checkingCalls != 1 || store.createCheckCalls != 0 {
		t.Fatalf("check calls = checking %d, create %d; want checking once and no candidate check", store.checkingCalls, store.createCheckCalls)
	}
	if revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		t.Fatalf("stale revision status = %q, want failed", revision.Status)
	}
	if len(prompts.messages) != 1 || !strings.Contains(prompts.messages[0], "Read the current prepare script and propose again") {
		t.Fatalf("source session messages = %q, want current script instructions", prompts.messages)
	}
}

func TestSubmitProposalRoutesOrdinaryTaskToTaskProposal(t *testing.T) {
	svc, store, taskID, sessionID := ordinaryTaskSetupReadFixture()
	prepare := "echo repaired prepare"
	view, err := svc.SubmitProposal(context.Background(), taskID, sessionID, ProposalInput{
		Summary:       "Prepare script repair",
		PrepareScript: &prepare,
	})
	if err != nil {
		t.Fatalf("SubmitProposal() error = %v", err)
	}
	if len(store.created) != 1 || view == nil || view.SourceTaskID != taskID || view.PrepareScript == nil || *view.PrepareScript != prepare {
		t.Fatalf("ordinary task proposal = view %+v, stored %+v", view, store.created)
	}
}

func TestSetupRunPrepareOnlyProposalRetriesAfterActiveRevisionChanges(t *testing.T) {
	prepare := "echo proposed prepare"
	task := &taskmodels.Task{
		ID: "setup-task", WorkspaceID: "workspace-1", Origin: taskmodels.TaskOriginEnvironmentSetup, IsEphemeral: true,
		Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}},
	}
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: task.WorkspaceID,
		TaskID: task.ID, SessionID: "setup-session", Status: taskmodels.EnvironmentSetupRunActive,
	}
	base := &proposalTestStore{stubStore: &stubStore{}, activeRun: run}
	activeA := &taskmodels.EnvironmentSetupRevision{
		ID: "active-A", Status: taskmodels.EnvironmentSetupRevisionActive,
		Repositories: []taskmodels.EnvironmentSetupRepository{{RepositoryID: "repo-outside", BaseBranch: "main", Script: "echo A"}},
	}
	activeB := &taskmodels.EnvironmentSetupRevision{
		ID: "active-B", Status: taskmodels.EnvironmentSetupRevisionActive,
		Repositories:   []taskmodels.EnvironmentSetupRepository{{RepositoryID: "repo-outside", BaseBranch: "main", Script: "echo B"}},
		SecretBindings: []taskmodels.EnvironmentSetupSecretBinding{{Key: "B_TOKEN", SecretID: "secret-B"}},
	}
	store := &activeRevisionRaceStore{
		proposalTestStore: base, active: activeA,
		firstRead: make(chan struct{}), resumeFirstRead: make(chan struct{}),
	}
	tasks := &proposalTestTasks{stubTasks: &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "executor-1"},
		executor: &taskmodels.Executor{ID: "executor-1", Type: taskmodels.ExecutorTypeSprites},
		task:     task,
	}}
	svc := newSetupTestService(store, tasks, Dependencies{})
	result := make(chan error, 1)
	go func() {
		_, err := svc.SubmitProposal(context.Background(), task.ID, run.SessionID, ProposalInput{PrepareScript: &prepare})
		result <- err
	}()
	<-store.firstRead
	store.active = activeB
	close(store.resumeFirstRead)
	if err := <-result; err != nil {
		t.Fatalf("SubmitProposal: %v", err)
	}
	if store.readCount != 2 || store.createCount != 2 || len(base.created) != 1 {
		t.Fatalf("read/create/stored counts = %d/%d/%d, want 2/2/1", store.readCount, store.createCount, len(base.created))
	}
	proposal := base.created[0]
	if proposal.PrepareScript == nil || *proposal.PrepareScript != prepare || len(proposal.Repositories) != 1 ||
		proposal.Repositories[0].Script != "echo B" || len(proposal.SecretBindings) != 1 || proposal.SecretBindings[0].SecretID != "secret-B" {
		t.Fatalf("setup-run proposal did not preserve active B: %+v", proposal)
	}
}

type proposalSecretStore struct {
	secrets.SecretStore
	value string
}

func (s *proposalSecretStore) Get(context.Context, string) (*secrets.Secret, error) {
	return &secrets.Secret{ID: "profile-secret", Scope: secrets.ScopeGlobal}, nil
}

func (s *proposalSecretStore) Reveal(context.Context, string) (string, error) {
	return s.value, nil
}

func TestTaskPrepareScriptProposalPinsBaseAndRejectsLiteralSecret(t *testing.T) {
	svc, store, taskID, sessionID := ordinaryTaskSetupReadFixture()
	secret := &proposalSecretStore{value: "literal-profile-secret"}
	svc.secrets = secret
	tasks := svc.tasks.(*ordinaryTaskProposalTasks)
	tasks.profile.PrepareScript = "echo old prepare"
	tasks.profile.EnvVars = []taskmodels.ProfileEnvVar{{Key: "TOKEN", SecretID: "profile-secret"}}
	prepare := "echo new prepare"
	view, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{
		Summary: "Update setup", SharedScript: "echo shared",
		Repositories:  []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo changed", CheckCommand: "go test ./..."}},
		PrepareScript: &prepare,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.created) != 1 || store.created[0].PrepareScript == nil || *store.created[0].PrepareScript != prepare ||
		store.created[0].BasePrepareScript == nil || *store.created[0].BasePrepareScript != "echo old prepare" {
		t.Fatalf("stored prepare script proposal = %+v", store.created)
	}
	if view == nil || view.Digest != store.created[0].Digest {
		t.Fatalf("proposal view digest = %+v, stored = %q", view, store.created[0].Digest)
	}
	if view.SourceTaskID != taskID || view.PrepareScript == nil || *view.PrepareScript != prepare {
		t.Fatalf("proposal task/script view = %+v", view)
	}

	secretScript := "echo literal-profile-secret"
	_, err = svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{
		SharedScript:  "echo shared",
		Repositories:  []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo changed", CheckCommand: "go test ./..."}},
		PrepareScript: &secretScript,
	})
	if err == nil || !strings.Contains(err.Error(), "TOKEN") || strings.Contains(err.Error(), secret.value) {
		t.Fatalf("literal secret proposal error = %v", err)
	}
}

func TestTaskProposalViewMarksChangedPrepareBase(t *testing.T) {
	svc, store, taskID, sessionID := ordinaryTaskSetupReadFixture()
	proposed := "echo proposed prepare"
	if _, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{PrepareScript: &proposed}); err != nil {
		t.Fatal(err)
	}
	tasks := svc.tasks.(*ordinaryTaskProposalTasks)
	tasks.profile.PrepareScript = "echo changed after proposal"

	view, err := svc.revisionView(context.Background(), store.created[0], tasks.profile)
	if err != nil {
		t.Fatal(err)
	}
	if !view.PrepareScriptChanged {
		t.Fatal("proposal view did not mark the prepare script base as changed")
	}
}

func TestTaskPrepareScriptOnlyProposalKeepsSavedEnvironmentSetup(t *testing.T) {
	svc, store, taskID, sessionID := ordinaryTaskSetupReadFixture()
	prepare := "echo replacement prepare"
	if _, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{PrepareScript: &prepare}); err != nil {
		t.Fatal(err)
	}
	if len(store.created) != 1 {
		t.Fatalf("created revisions = %d, want 1", len(store.created))
	}
	revision := store.created[0]
	if revision.SharedScript != "echo shared" || len(revision.Repositories) != 2 ||
		revision.Repositories[1].Script != "keep other" || len(revision.RequiredSecrets) != 1 {
		t.Fatalf("prepare-only proposal dropped saved setup: %+v", revision)
	}
	if revision.PrepareScript == nil || *revision.PrepareScript != prepare {
		t.Fatalf("prepare script = %v", revision.PrepareScript)
	}
}

func TestTaskPrepareScriptReadWithholdsLiteralSecret(t *testing.T) {
	svc, _, taskID, sessionID := ordinaryTaskSetupReadFixture()
	svc.secrets = &proposalSecretStore{value: "literal-profile-secret"}
	tasks := svc.tasks.(*ordinaryTaskProposalTasks)
	tasks.profile.EnvVars = []taskmodels.ProfileEnvVar{{Key: "TOKEN", SecretID: "profile-secret"}}
	tasks.profile.PrepareScript = "echo literal-profile-secret"

	view, err := svc.GetTaskEnvironmentSetup(context.Background(), taskID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(view.PrepareScript, "literal-profile-secret") || view.PrepareScript != "" || !view.PrepareScriptWithheld {
		t.Fatalf("prepare script withholding = %q, %v; want no script and withheld", view.PrepareScript, view.PrepareScriptWithheld)
	}
}

func TestTaskPrepareScriptReadWithholdsCredentialSanitizedText(t *testing.T) {
	svc, _, taskID, sessionID := ordinaryTaskSetupReadFixture()
	tasks := svc.tasks.(*ordinaryTaskProposalTasks)
	tasks.profile.PrepareScript = "export API_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz123456"

	view, err := svc.GetTaskEnvironmentSetup(context.Background(), taskID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if view.PrepareScript != "" || !view.PrepareScriptWithheld {
		t.Fatalf("prepare script withholding = %q, %v; want no script and withheld", view.PrepareScript, view.PrepareScriptWithheld)
	}
}

func TestPrepareScriptReplacementRefusesCredentialSanitizedBase(t *testing.T) {
	svc, _, taskID, sessionID := ordinaryTaskSetupReadFixture()
	tasks := svc.tasks.(*ordinaryTaskProposalTasks)
	tasks.profile.PrepareScript = "export API_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz123456"
	proposed := "echo replacement"
	_, err := svc.SubmitTaskProposal(context.Background(), taskID, sessionID, ProposalInput{PrepareScript: &proposed})
	if err == nil || !strings.Contains(err.Error(), "prepare script") || strings.Contains(err.Error(), "ghp_") {
		t.Fatalf("replacement of withheld base error = %v", err)
	}
}

func TestEnvironmentSetupPrepareScriptChangesRevisionDigest(t *testing.T) {
	base := "old prepare"
	proposed := "new prepare"
	first := &taskmodels.EnvironmentSetupRevision{SharedScript: "echo shared", PrepareScript: &proposed, BasePrepareScript: &base}
	first.RefreshDigest()
	changed := "other prepare"
	second := &taskmodels.EnvironmentSetupRevision{SharedScript: "echo shared", PrepareScript: &changed, BasePrepareScript: &base}
	second.RefreshDigest()
	if first.Digest == second.Digest {
		t.Fatal("prepare script text is not part of the revision digest")
	}
	second.PrepareScript = &proposed
	second.BasePrepareScript = &changed
	second.RefreshDigest()
	if first.Digest == second.Digest {
		t.Fatal("prepare script base text is not part of the revision digest")
	}
}
