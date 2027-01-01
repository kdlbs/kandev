package projects

import (
	"context"
	"errors"
	"slices"
	"testing"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
)

type policyStub struct {
	eligible bool
	reason   string
	calls    int
	check    func(*settingsmodels.AgentProfile) (bool, string)
}

func (p *policyStub) EnforcedEligibility(_ context.Context, _ *Project, profile *settingsmodels.AgentProfile) (bool, string) {
	p.calls++
	if !p.eligible {
		return false, p.reason
	}
	if p.check != nil {
		return p.check(profile)
	}
	return true, ""
}

func TestProjectPolicyLaunch(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	policy := &policyStub{eligible: true, check: func(profile *settingsmodels.AgentProfile) (bool, string) {
		if len(profile.CLIFlags) > 0 {
			return false, "enforced delegation rejects profile CLI flags"
		}
		return true, ""
	}}
	f.service.SetDelegationPolicy(policy)
	req := f.createRequest(DelegationModeEnforced)
	// Share the coordinator profile so the worker keeps the same profile
	// without inheriting the coordinator-only enforcement policy.
	req.EconomyProfileID = req.CoordinatorProfileID
	project, err := f.service.Create(ctx, req)
	if err != nil {
		t.Fatalf("Create enforced project: %v", err)
	}
	if project.DelegationMode != DelegationModeEnforced || !project.EnforcedEligible || project.IneligibleReason != nil {
		t.Fatalf("enforced project view = mode %q eligible %v reason %v",
			project.DelegationMode, project.EnforcedEligible, project.IneligibleReason)
	}
	task, err := f.tasks.GetTask(ctx, project.MainTaskID)
	if err != nil {
		t.Fatal(err)
	}
	profileID, executorID, executorProfileID, err := f.service.ResolveTaskLaunch(ctx, task, nil, "", "", "")
	if err != nil {
		t.Fatalf("ResolveTaskLaunch coordinator: %v", err)
	}
	if profileID != project.CoordinatorProfileID || executorID == "" || executorProfileID == "" {
		t.Fatalf("coordinator launch = %q/%q/%q", profileID, executorID, executorProfileID)
	}
	policyResult, err := f.service.DelegationPolicyForTask(ctx, project.WorkspaceID, project.ID, models.AgentProjectTierCoordinator)
	if err != nil {
		t.Fatalf("DelegationPolicyForTask: %v", err)
	}
	if policyResult == nil || !policyResult.Enforced {
		t.Fatalf("enforced delegation policy = %#v", policyResult)
	}
	if !slices.Equal(policyResult.AllowedTools, mcpprofile.ProjectCoordinatorToolNames()) {
		t.Fatalf("allowed tools = %v, want %v", policyResult.AllowedTools, mcpprofile.ProjectCoordinatorToolNames())
	}
	for _, required := range []string{
		"get_agent_project_kandev", "create_agent_project_worker_kandev",
		"message_agent_project_worker_kandev", "read_agent_project_notes_kandev",
		"write_agent_project_notes_kandev", "ask_user_question_kandev",
	} {
		if !slices.Contains(policyResult.AllowedTools, required) {
			t.Fatalf("enforced catalog missing %q: %v", required, policyResult.AllowedTools)
		}
	}
	if slices.Contains(policyResult.AllowedTools, "shell") || slices.Contains(policyResult.AllowedTools, "write") {
		t.Fatalf("enforced catalog unexpectedly grants native tools: %v", policyResult.AllowedTools)
	}

	// Workers on the same profile keep normal advisory execution and never
	// receive the coordinator enforcement policy.
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	workerTask, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	workerProfile, _, _, err := f.service.ResolveTaskLaunch(ctx, workerTask, nil, "", "", "")
	if err != nil {
		t.Fatalf("worker ResolveTaskLaunch: %v", err)
	}
	if workerProfile != project.EconomyProfileID {
		t.Fatalf("worker profile = %q, want %q", workerProfile, project.EconomyProfileID)
	}
	workerPolicy, err := f.service.DelegationPolicyForTask(ctx, project.WorkspaceID, project.ID, models.AgentProjectTierEconomy)
	if err != nil || workerPolicy != nil {
		t.Fatalf("worker delegation policy = %#v, %v; want nil, nil", workerPolicy, err)
	}
}

func TestProjectPolicyResume(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	policy := &policyStub{eligible: true, check: func(profile *settingsmodels.AgentProfile) (bool, string) {
		if len(profile.CLIFlags) > 0 {
			return false, "enforced delegation rejects profile CLI flags"
		}
		return true, ""
	}}
	f.service.SetDelegationPolicy(policy)
	req := f.createRequest(DelegationModeEnforced)
	req.EconomyProfileID = req.CoordinatorProfileID
	project, err := f.service.Create(ctx, req)
	if err != nil {
		t.Fatalf("Create enforced project: %v", err)
	}
	coordinator, err := f.tasks.GetTask(ctx, project.MainTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.DelegationPolicyForTask(ctx, project.WorkspaceID, project.ID, models.AgentProjectTierCoordinator); err != nil {
		t.Fatalf("initial enforced policy: %v", err)
	}

	// Changing the coordinator profile to inject --allow-all-tools must fail
	// closed before resolving any prompt or provider session.
	f.profiles.set(&settingsmodels.AgentProfile{
		ID: project.CoordinatorProfileID, AgentID: "copilot-acp", WorkspaceID: "workspace-1", Enabled: true,
		CLIFlags: []settingsmodels.CLIFlag{{Flag: "--allow-all-tools", Enabled: true}},
	})
	if _, err := f.service.DelegationPolicyForTask(ctx, project.WorkspaceID, project.ID, models.AgentProjectTierCoordinator); !errors.Is(err, ErrDelegationUnavailable) {
		t.Fatalf("policy after injected flag = %v, want ErrDelegationUnavailable", err)
	}
	if _, _, _, err := f.service.ResolveTaskLaunch(ctx, coordinator, nil, "", "", ""); !errors.Is(err, ErrDelegationUnavailable) {
		t.Fatalf("coordinator resume after injected flag = %v, want ErrDelegationUnavailable", err)
	}
	// Workers using the same profile retain their normal tools and launch.
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	workerTask, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.service.ResolveTaskLaunch(ctx, workerTask, nil, "", "", ""); err != nil {
		t.Fatalf("worker launch with shared profile: %v", err)
	}

	// A changed provider binary / unverified route also fails closed.
	f.profiles.set(&settingsmodels.AgentProfile{
		ID: project.CoordinatorProfileID, AgentID: "copilot-acp", WorkspaceID: "workspace-1", Enabled: true,
	})
	policy.eligible = false
	policy.reason = "coordinator binary version changed"
	if _, err := f.service.DelegationPolicyForTask(ctx, project.WorkspaceID, project.ID, models.AgentProjectTierCoordinator); !errors.Is(err, ErrDelegationUnavailable) {
		t.Fatalf("policy after binary change = %v, want ErrDelegationUnavailable", err)
	}
	if _, _, _, err := f.service.ResolveTaskLaunch(ctx, coordinator, nil, "", "", ""); !errors.Is(err, ErrDelegationUnavailable) {
		t.Fatalf("coordinator resume after binary change = %v, want ErrDelegationUnavailable", err)
	}
	// No downgrade to advisory is recorded.
	stored, err := f.service.store.GetWorkspaceScoped(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if normalizedDelegationMode(stored.DelegationMode) != DelegationModeEnforced {
		t.Fatalf("stored delegation mode = %q, want enforced", stored.DelegationMode)
	}
}

func TestProjectPolicySwitch(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	policy := &policyStub{eligible: true}
	f.service.SetDelegationPolicy(policy)
	project := f.createProject(t, DelegationModeAdvisory)
	mode := DelegationModeEnforced

	// Busy coordinator refuses mode change and keeps advisory.
	f.switcher.busy = true
	if _, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: project.Revision, DelegationMode: &mode,
	}); !errors.Is(err, ErrCoordinatorBusy) {
		t.Fatalf("busy mode switch = %v, want ErrCoordinatorBusy", err)
	}
	if len(f.switcher.prepared) != 0 {
		t.Fatalf("busy switch prepared process: %v", f.switcher.prepared)
	}
	stored, err := f.service.store.GetWorkspaceScoped(ctx, project.ID)
	if err != nil || normalizedDelegationMode(stored.DelegationMode) != DelegationModeAdvisory {
		t.Fatalf("mode after refused switch = %q, %v", stored.DelegationMode, err)
	}

	// A failed process preparation preserves the prior mode as well.
	f.switcher.busy = false
	f.switcher.prepErr = errors.New("stop failed")
	if _, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: project.Revision, DelegationMode: &mode,
	}); err == nil {
		t.Fatal("mode switch with failed preparation succeeded")
	}
	stored, _ = f.service.store.GetWorkspaceScoped(ctx, project.ID)
	if normalizedDelegationMode(stored.DelegationMode) != DelegationModeAdvisory {
		t.Fatalf("mode after failed prep = %q, want advisory", stored.DelegationMode)
	}

	// Idle coordinator succeeds after replacing the provider process.
	f.switcher.prepErr = nil
	updated, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: project.Revision, DelegationMode: &mode,
	})
	if err != nil {
		t.Fatalf("idle mode switch: %v", err)
	}
	if updated.DelegationMode != DelegationModeEnforced || updated.Revision != project.Revision+1 {
		t.Fatalf("updated project = mode %q revision %d", updated.DelegationMode, updated.Revision)
	}
	if len(f.switcher.prepared) != 1 || f.switcher.prepared[0] != project.MainTaskID {
		t.Fatalf("prepared coordinator = %v, want [%s]", f.switcher.prepared, project.MainTaskID)
	}

	// Switching back while busy is refused and when idle prepares a fresh process.
	advisory := DelegationModeAdvisory
	f.switcher.busy = true
	if _, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: updated.Revision, DelegationMode: &advisory,
	}); !errors.Is(err, ErrCoordinatorBusy) {
		t.Fatalf("busy switch back = %v, want ErrCoordinatorBusy", err)
	}
	f.switcher.busy = false
	switchedBack, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: updated.Revision, DelegationMode: &advisory,
	})
	if err != nil || switchedBack.DelegationMode != DelegationModeAdvisory {
		t.Fatalf("switch back = %#v, %v", switchedBack, err)
	}
	if len(f.switcher.prepared) != 2 {
		t.Fatalf("prepared process count = %d, want 2", len(f.switcher.prepared))
	}
}

func TestProjectPolicyUnsupported(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	policy := &policyStub{eligible: false, reason: "coordinator binary digest is not qualified"}
	f.service.SetDelegationPolicy(policy)

	req := f.createRequest(DelegationModeEnforced)
	req.EconomyProfileID = req.CoordinatorProfileID
	if _, err := f.service.Create(ctx, req); !errors.Is(err, ErrDelegationUnavailable) {
		t.Fatalf("enforced create on unsupported route = %v, want ErrDelegationUnavailable", err)
	}
	var count int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_projects`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("failed enforced create persisted %d project rows", count)
	}

	// An advisory project reports the visible eligibility reason and refuses an
	// edit to enforced while retaining advisory and its revision.
	project := f.createProject(t, DelegationModeAdvisory)
	if project.EnforcedEligible || project.IneligibleReason == nil || *project.IneligibleReason != policy.reason {
		t.Fatalf("unsupported project eligibility = %v/%v", project.EnforcedEligible, project.IneligibleReason)
	}
	mode := DelegationModeEnforced
	if _, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: project.Revision, DelegationMode: &mode,
	}); !errors.Is(err, ErrDelegationUnavailable) {
		t.Fatalf("unsupported mode edit = %v, want ErrDelegationUnavailable", err)
	}
	stored, err := f.service.store.Get(ctx, "workspace-1", project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if normalizedDelegationMode(stored.DelegationMode) != DelegationModeAdvisory || stored.Revision != project.Revision {
		t.Fatalf("refused edit mutated project: mode=%q revision=%d", stored.DelegationMode, stored.Revision)
	}

	// Worker launch with the same profile is not blocked by coordinator policy.
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	workerTask, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.service.ResolveTaskLaunch(ctx, workerTask, nil, "", "", ""); err != nil {
		t.Fatalf("worker launch on unsupported coordinator route: %v", err)
	}

	// Default wiring with no qualified policy fails closed too.
	f.service.SetDelegationPolicy(nil)
	project, err = f.service.Get(ctx, "workspace-1", project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if project.EnforcedEligible || project.IneligibleReason == nil || *project.IneligibleReason == "" {
		t.Fatalf("default policy did not fail closed: %#v", project)
	}
}
