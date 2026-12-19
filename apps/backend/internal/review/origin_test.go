package review

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

type fakeOrigins struct {
	origin *OriginIdentity
	err    error
	calls  int
}

func (f *fakeOrigins) ReviewOrigin(context.Context, string) (*OriginIdentity, error) {
	f.calls++
	return f.origin, f.err
}

// writerProfiles answers the step profile and the writer's concrete profile.
type writerProfiles struct {
	step   ReviewerProfile
	writer ReviewerProfile
}

func (p *writerProfiles) ReviewerProfile(context.Context, string) (ReviewerProfile, bool, error) {
	return p.step, true, nil
}

func (p *writerProfiles) ReviewerOriginProfile(context.Context, string) (ReviewerProfile, bool, error) {
	return p.writer, p.writer.AgentID != "", nil
}

type exclusionCase struct {
	profiles ProfileLookup
	utility  UtilityAgentLookup
	defaults DefaultsLookup
	origins  *fakeOrigins
	enabled  bool
}

func newExclusionRunner(t *testing.T, c exclusionCase) (*Runner, *fakeStore, *fakeInference) {
	t.Helper()
	store := newFakeStore()
	inference := &fakeInference{responses: []string{okResponse("a.go", 2)}}
	runner := NewRunner(RunnerDeps{
		Store:                 store,
		Resolver:              NewResolver(c.profiles, c.utility, c.defaults),
		Changes:               &fakeChangeSource{uncommitted: map[string]any{"a.go": fileEntry("a.go", "@@ -1 +1,2 @@\n x\n+y\n", "", "")}},
		Inference:             inference,
		Prompts:               &fakePrompts{},
		Sessions:              &fakeSessions{sessionID: "sess-1"},
		Logger:                testLogger(t),
		Origins:               c.origins,
		ExcludeWorkflowWriter: c.enabled,
	})
	runner.Start(context.Background())
	t.Cleanup(runner.Stop)
	return runner, store, inference
}

func stepRequest() RunRequest {
	return RunRequest{TaskID: "task-1", AgentProfileID: "step-profile", Trigger: models.ReviewTriggerWorkflowStep}
}

func writerOrigin() *fakeOrigins {
	return &fakeOrigins{origin: &OriginIdentity{ProfileID: "writer-profile", AgentID: "claude-acp", Model: "opus"}}
}

func TestWriterExclusion_DisabledKeepsWritersOwnModel(t *testing.T) {
	origins := writerOrigin()
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "opus"}},
		utility:  &fakeUtility{found: true, enabled: true, agentID: "codex-acp", model: "gpt"},
		origins:  origins,
	})
	if _, err := runner.Run(context.Background(), stepRequest()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.AgentID != "claude-acp" || inference.identity.Model != "opus" {
		t.Fatalf("disabled exclusion must keep the step profile, got %+v", inference.identity)
	}
	if origins.calls != 0 {
		t.Fatalf("disabled exclusion must not read the writer, got %d reads", origins.calls)
	}
}

func TestWriterExclusion_SkipsWriterAndKeepsPrecedence(t *testing.T) {
	runner, store, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "opus"}},
		utility:  &fakeUtility{found: true, enabled: true, agentID: "codex-acp", model: "gpt"},
		defaults: &fakeDefaults{agentID: "claude-acp", model: "opus"},
		origins:  writerOrigin(),
		enabled:  true,
	})
	run, err := runner.Run(context.Background(), stepRequest())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.AgentID != "codex-acp" || inference.identity.Model != "gpt" || inference.identity.Source != SourceUtilityAgent {
		t.Fatalf("expected the next distinct level (code-review agent), got %+v", inference.identity)
	}
	if store.statusOf(run.ID) != models.ReviewRunCompleted {
		t.Fatalf("expected completed run, got %s", store.statusOf(run.ID))
	}
}

func TestWriterExclusion_ExcludesWritersProfileEvenWithAnotherModel(t *testing.T) {
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "sonnet"}},
		utility:  &fakeUtility{found: true, enabled: true, agentID: "codex-acp", model: "gpt"},
		origins:  writerOrigin(),
		enabled:  true,
	})
	req := stepRequest()
	req.AgentProfileID = "writer-profile"
	if _, err := runner.Run(context.Background(), req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.AgentID != "codex-acp" {
		t.Fatalf("the writer's own profile must be skipped, got %+v", inference.identity)
	}
}

func TestWriterExclusion_NoDistinctReviewerStartsNoRun(t *testing.T) {
	runner, store, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "opus"}},
		utility:  &fakeUtility{found: true, enabled: false},
		defaults: &fakeDefaults{agentID: "claude-acp", model: "opus"},
		origins:  writerOrigin(),
		enabled:  true,
	})
	_, err := runner.Launch(context.Background(), stepRequest())
	if !errors.Is(err, ErrAgentUnavailable) || !errors.Is(err, ErrNoDistinctReviewer) {
		t.Fatalf("expected ErrAgentUnavailable with ErrNoDistinctReviewer, got %v", err)
	}
	if store.runCount() != 0 || inference.promptCount() != 0 {
		t.Fatalf("no run and no prompt expected, got runs=%d prompts=%d", store.runCount(), inference.promptCount())
	}
}

func TestWriterExclusion_UnreadableWriterFailsClosed(t *testing.T) {
	for name, origins := range map[string]*fakeOrigins{
		"no agent writer": {},
		"lookup error":    {err: errors.New("db down")},
		"no model":        {origin: &OriginIdentity{ProfileID: "writer-profile"}},
	} {
		t.Run(name, func(t *testing.T) {
			runner, store, _ := newExclusionRunner(t, exclusionCase{
				profiles: &writerProfiles{step: ReviewerProfile{AgentID: "codex-acp", Model: "gpt"}},
				origins:  origins,
				enabled:  true,
			})
			_, err := runner.Launch(context.Background(), stepRequest())
			if !errors.Is(err, ErrAgentUnavailable) || !errors.Is(err, ErrOriginUnreadable) {
				t.Fatalf("expected ErrAgentUnavailable with ErrOriginUnreadable, got %v", err)
			}
			if store.runCount() != 0 {
				t.Fatalf("no run expected, got %d", store.runCount())
			}
		})
	}
}

func TestWriterExclusion_ReadsWriterModelFromConcreteProfile(t *testing.T) {
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{
			step:   ReviewerProfile{AgentID: "claude-acp", Model: "opus"},
			writer: ReviewerProfile{AgentID: "claude-acp", Model: "opus"},
		},
		utility: &fakeUtility{found: true, enabled: true, agentID: "codex-acp", model: "gpt"},
		origins: &fakeOrigins{origin: &OriginIdentity{ProfileID: "writer-profile"}},
		enabled: true,
	})
	if _, err := runner.Run(context.Background(), stepRequest()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.AgentID != "codex-acp" {
		t.Fatalf("writer read from its profile must be excluded, got %+v", inference.identity)
	}
}

func TestWriterExclusion_ManualReviewUnchanged(t *testing.T) {
	origins := writerOrigin()
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "opus"}},
		origins:  origins,
		enabled:  true,
	})
	req := stepRequest()
	req.Trigger = models.ReviewTriggerManual
	if _, err := runner.Run(context.Background(), req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.Model != "opus" || origins.calls != 0 {
		t.Fatalf("manual review must not apply exclusion, identity=%+v reads=%d", inference.identity, origins.calls)
	}
}

func TestWriterExclusion_InheritedDefaultIsCheckedAndKept(t *testing.T) {
	// The step profile has no model; it inherits the same-agent default, which
	// differs from the writer's model, so it stays and keeps that model.
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp",
			Route: &ReviewerRoute{ExecutionProfileID: "concrete", AgentID: "claude-acp"}}},
		defaults: &fakeDefaults{agentID: "claude-acp", model: "sonnet"},
		origins:  writerOrigin(),
		enabled:  true,
	})
	if _, err := runner.Run(context.Background(), stepRequest()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.Model != "sonnet" || inference.identity.Route == nil || inference.identity.Route.Model != "sonnet" {
		t.Fatalf("expected the checked default model on identity and route, got %+v route=%+v", inference.identity, inference.identity.Route)
	}
}

func TestReviewerCandidateAllowed(t *testing.T) {
	ex := &originExclusion{profileID: "writer", executionProfileID: "writer-exec", agentID: "claude-acp", model: "opus",
		defaults: &fakeDefaults{agentID: "codex-acp", model: "gpt"}}
	ctx := withOriginExclusion(context.Background(), ex)
	cases := []struct {
		name                  string
		profile, agent, model string
		want                  bool
	}{
		{"writer profile", "writer", "codex-acp", "gpt", false},
		{"writer execution profile", "writer-exec", "codex-acp", "gpt", false},
		{"same agent and model", "other", "claude-acp", "opus", false},
		{"same agent other model", "other", "claude-acp", "sonnet", true},
		{"inherited default from another agent", "other", "claude-acp", "", false},
		{"inherited same-agent default", "other", "codex-acp", "", true},
		{"no agent", "other", "", "gpt", false},
	}
	for _, c := range cases {
		if got := ReviewerCandidateAllowed(ctx, c.profile, c.agent, c.model); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if !ReviewerCandidateAllowed(context.Background(), "writer", "claude-acp", "opus") {
		t.Fatal("without exclusion every candidate is allowed")
	}
}

func TestOriginFromSession(t *testing.T) {
	if OriginFromSession(&models.TaskSession{}) != nil {
		t.Fatal("a session without an agent profile has no writer")
	}
	got := OriginFromSession(&models.TaskSession{ID: "s", AgentProfileID: "logical", ExecutionProfileID: "concrete",
		AgentProfileSnapshot: map[string]interface{}{"id": "concrete", "agent_name": "claude-acp", "model": "opus"}})
	if got.ProfileID != "logical" || got.ExecutionProfileID != "concrete" || got.AgentID != "claude-acp" || got.Model != "opus" {
		t.Fatalf("unexpected origin %+v", got)
	}
	stale := OriginFromSession(&models.TaskSession{AgentProfileID: "logical", ExecutionProfileID: "concrete",
		AgentProfileSnapshot: map[string]interface{}{"id": "other", "agent_name": "claude-acp", "model": "opus"}})
	if stale.AgentID != "" || stale.Model != "" {
		t.Fatalf("a snapshot of another profile must not supply the writer model, got %+v", stale)
	}
}
