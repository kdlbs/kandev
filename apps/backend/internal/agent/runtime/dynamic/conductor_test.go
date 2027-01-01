package dynamic

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

type conductorTestProfileLoader struct {
	profile Profile
}

func (l conductorTestProfileLoader) LoadDynamicProfile(context.Context, string) (Profile, error) {
	return l.profile, nil
}

type conductorTestDownstream struct {
	launches []DownstreamLaunch
	firstErr error
}

func (d *conductorTestDownstream) Launch(_ context.Context, launch DownstreamLaunch) (DownstreamExecution, error) {
	d.launches = append(d.launches, launch)
	if len(d.launches) == 1 {
		if d.firstErr != nil {
			return DownstreamExecution{}, d.firstErr
		}
		return DownstreamExecution{}, &routingerr.Error{
			Code:            routingerr.CodeProviderUnavailable,
			FallbackAllowed: true,
		}
	}
	return DownstreamExecution{ID: "execution-second"}, nil
}

func (*conductorTestDownstream) Resume(context.Context, DownstreamResume) (DownstreamExecution, error) {
	return DownstreamExecution{}, nil
}

func (*conductorTestDownstream) Stop(context.Context, DownstreamStop) error { return nil }

func TestConductorFallsBackAfterClassifiedLaunchFailure(t *testing.T) {
	profile := Profile{
		ID: "dynamic-profile",
		Candidates: []Candidate{
			{
				ID:         "candidate-first",
				Enabled:    true,
				BindingKey: "first",
				Rules:      map[string]Action{string(routingerr.CodeProviderUnavailable): ActionTryNext},
			},
			{ID: "candidate-second", Enabled: true, BindingKey: "second"},
		},
	}
	downstream := &conductorTestDownstream{}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{profile: profile}, downstream)

	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID:        "session-1",
		LogicalProfileID: profile.ID,
		Prompt:           "hello",
		PriorACPSession:  "acp-first",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if result.Decision.ExecutionProfileID != "candidate-second" || result.Decision.Generation != 2 {
		t.Fatalf("final decision = %#v", result.Decision)
	}
	if result.Execution.ID != "execution-second" {
		t.Fatalf("execution = %#v", result.Execution)
	}
	if len(downstream.launches) != 2 {
		t.Fatalf("launch count = %d, want 2", len(downstream.launches))
	}
	if got := downstream.launches[0].Decision.ExecutionProfileID; got != "candidate-first" {
		t.Fatalf("first decision profile = %q", got)
	}
	if got := downstream.launches[1].Decision.ExecutionProfileID; got != "candidate-second" {
		t.Fatalf("fallback decision profile = %q", got)
	}
	if downstream.launches[1].Decision.Generation != 2 {
		t.Fatalf("fallback generation = %d, want 2", downstream.launches[1].Decision.Generation)
	}
	if got := downstream.launches[0].PriorACPSession; got != "acp-first" {
		t.Fatalf("first prior ACP session = %q, want acp-first", got)
	}
	if got := downstream.launches[1].PriorACPSession; got != "" {
		t.Fatalf("fallback prior ACP session = %q, want empty", got)
	}
}

func TestConductorUsesKeywordActionForStartupFallback(t *testing.T) {
	failure := &routingerr.Error{
		Code: routingerr.CodeProviderUnavailable, Phase: routingerr.PhaseProcessStart,
		FallbackAllowed: true,
		Keyword:         &routingerr.KeywordDecision{Action: "try_next"},
	}
	for _, tc := range []struct {
		name      string
		candidate Candidate
		fallback  bool
	}{
		{
			name:      "keyword default",
			candidate: Candidate{ID: "candidate-first", Enabled: true, BindingKey: "first", KeywordContextEnabled: true},
			fallback:  true,
		},
		{
			name: "saved stop rule",
			candidate: Candidate{
				ID: "candidate-first", Enabled: true, BindingKey: "first", KeywordContextEnabled: true,
				Rules: map[string]Action{string(routingerr.CodeProviderUnavailable): ActionStop},
			},
		},
		{
			name:      "keyword context disabled",
			candidate: Candidate{ID: "candidate-first", Enabled: true, BindingKey: "first"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile := Profile{
				ID:         "dynamic-profile",
				Candidates: []Candidate{tc.candidate, {ID: "candidate-second", Enabled: true, BindingKey: "second"}},
			}
			downstream := &conductorTestDownstream{firstErr: failure}
			conductor := NewConductor(NewEngine(), conductorTestProfileLoader{profile: profile}, downstream)
			result, err := conductor.Launch(context.Background(), ConductorLaunch{
				SessionID: "session-keyword-start", LogicalProfileID: profile.ID, Prompt: "hello",
			})
			if tc.fallback {
				if err != nil || result.Decision.ExecutionProfileID != "candidate-second" || len(downstream.launches) != 2 {
					t.Fatalf("Launch = result %+v, err %v, launches %d; want fallback", result, err, len(downstream.launches))
				}
				return
			}
			if err == nil || len(downstream.launches) != 1 {
				t.Fatalf("Launch = result %+v, err %v, launches %d; want stop", result, err, len(downstream.launches))
			}
		})
	}
}

func TestConductorSanitizesPromptBeforeEveryDownstreamLaunch(t *testing.T) {
	profile := Profile{
		ID: "dynamic-profile",
		Candidates: []Candidate{
			{
				ID:         "candidate-first",
				Enabled:    true,
				BindingKey: "first",
				Rules:      map[string]Action{string(routingerr.CodeProviderUnavailable): ActionTryNext},
			},
			{ID: "candidate-second", Enabled: true, BindingKey: "second"},
		},
	}
	const secret = "sk-abcdEFGH12345678ijklMNOPqrstUVWX"
	downstream := &conductorTestDownstream{}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{profile: profile}, downstream)

	_, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID:        "session-prompt-secret",
		LogicalProfileID: profile.ID,
		Prompt:           "continue the work with API_KEY=" + secret,
		PriorACPSession:  "acp-first",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if len(downstream.launches) != 2 {
		t.Fatalf("launch count = %d, want 2", len(downstream.launches))
	}
	for i, launch := range downstream.launches {
		if strings.Contains(launch.Prompt, secret) {
			t.Fatalf("launch %d prompt retained the raw secret: %q", i, launch.Prompt)
		}
		if !strings.Contains(launch.Prompt, "continue the work") {
			t.Fatalf("launch %d prompt lost the user request: %q", i, launch.Prompt)
		}
	}
}

// TestConductorPreservesLongUserAuthoredPromptOnEveryDownstreamLaunch proves
// the primary launch prompt receives credential-only redaction, unbounded,
// on both the first attempt and every fallback: a path, a commit SHA, a PR
// URL and a task UUID all survive intact even past MaxRawExcerptBytes, while
// a credential is still redacted.
func TestConductorPreservesLongUserAuthoredPromptOnEveryDownstreamLaunch(t *testing.T) {
	profile := Profile{
		ID: "dynamic-profile",
		Candidates: []Candidate{
			{
				ID:         "candidate-first",
				Enabled:    true,
				BindingKey: "first",
				Rules:      map[string]Action{string(routingerr.CodeProviderUnavailable): ActionTryNext},
			},
			{ID: "candidate-second", Enabled: true, BindingKey: "second"},
		},
	}
	const secret = "sk-abcdEFGH12345678ijklMNOPqrstUVWX"
	const path = "/Users/alice/work/repo/main.go"
	const sha = "94e7b02458b6c1a2d3e4f5061728394a5b6c7d8"
	const url = "https://example.com/org/repo/pull/123?tab=files#discussion_r42"
	const uuid = "3f9a1c2e-4b5d-4e6f-8a9b-0c1d2e3f4a5b"
	filler := strings.Repeat("Then update the handler so it returns a typed error. ", 100)
	prompt := filler + "Fix bug in " + path + " at commit " + sha + "; see " + url +
		" and task " + uuid + ".\n API_KEY=" + secret

	if len(prompt) <= routingerr.MaxRawExcerptBytes {
		t.Fatalf("test prompt must exceed MaxRawExcerptBytes=%d, got %d", routingerr.MaxRawExcerptBytes, len(prompt))
	}

	downstream := &conductorTestDownstream{}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{profile: profile}, downstream)

	_, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID:        "session-long-prompt",
		LogicalProfileID: profile.ID,
		Prompt:           prompt,
		PriorACPSession:  "acp-first",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if len(downstream.launches) != 2 {
		t.Fatalf("launch count = %d, want 2", len(downstream.launches))
	}
	for i, launch := range downstream.launches {
		if !strings.HasPrefix(launch.Prompt, "Then update the handler") {
			t.Fatalf("launch %d prompt did not survive whole: %q", i, launch.Prompt)
		}
		for _, want := range []string{path, sha, url, uuid} {
			if !strings.Contains(launch.Prompt, want) {
				t.Fatalf("launch %d prompt lost %q: %q", i, want, launch.Prompt)
			}
		}
		if strings.Contains(launch.Prompt, secret) {
			t.Fatalf("launch %d prompt retained the raw secret: %q", i, launch.Prompt)
		}
		if !strings.Contains(launch.Prompt, "API_KEY: ***") {
			t.Fatalf("launch %d prompt was not redacted, just dropped: %q", i, launch.Prompt)
		}
	}
}

type recordingConductorTestDownstream struct {
	launches []DownstreamLaunch
}

func (d *recordingConductorTestDownstream) Launch(_ context.Context, launch DownstreamLaunch) (DownstreamExecution, error) {
	d.launches = append(d.launches, launch)
	return DownstreamExecution{ID: "execution-recorded"}, nil
}

func (*recordingConductorTestDownstream) Resume(context.Context, DownstreamResume) (DownstreamExecution, error) {
	return DownstreamExecution{}, nil
}

func (*recordingConductorTestDownstream) Stop(context.Context, DownstreamStop) error { return nil }

func TestConductorSanitizesAndPersistsPrebuiltContinuation(t *testing.T) {
	profile := Profile{
		ID:         "dynamic-profile",
		Candidates: []Candidate{{ID: "candidate-first", Enabled: true}},
	}
	engine := NewEngine()
	decision, err := engine.Select("session-prebuilt-secret", profile, 0, "")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	const secret = "sk-prebuiltABCD1234567890"
	prebuilt := &Continuation{
		TaskDescription:   "task token=" + secret,
		Conversation:      "Authorization: " + secret,
		ToolSummary:       "tool output token=" + secret,
		RepositorySummary: "origin token=" + secret,
		PlanSummary:       "plan token=" + secret,
		FailureReason:     "provider failed with token=" + secret,
	}
	downstream := &recordingConductorTestDownstream{}
	store := &conductorContinuationStore{}
	conductor := NewConductor(
		engine,
		conductorTestProfileLoader{profile: profile},
		downstream,
		WithContinuationPersistence(store),
	)

	_, err = conductor.LaunchSelected(context.Background(), ConductorSelectedLaunch{
		SessionID:            decision.SessionID,
		LogicalProfileID:     profile.ID,
		Decision:             decision,
		Prompt:               "resume the task",
		PrebuiltContinuation: prebuilt,
	})
	if err != nil {
		t.Fatalf("LaunchSelected: %v", err)
	}
	if len(downstream.launches) != 1 {
		t.Fatalf("launch count = %d, want 1", len(downstream.launches))
	}
	if strings.Contains(downstream.launches[0].Prompt, secret) {
		t.Fatalf("prebuilt prompt retained the raw secret: %q", downstream.launches[0].Prompt)
	}
	if len(store.saved) != 1 {
		t.Fatalf("saved continuation count = %d, want 1", len(store.saved))
	}
	saved := store.saved[0].Continuation
	if strings.Contains(saved.TaskDescription+saved.Conversation+saved.ToolSummary+
		saved.RepositorySummary+saved.PlanSummary+saved.FailureReason, secret) {
		t.Fatalf("persisted continuation retained the raw secret: %#v", saved)
	}
}

type restoringConductorTestDownstream struct {
	loaded  DownstreamExecution
	resumed DownstreamExecution
}

func (d *restoringConductorTestDownstream) Launch(context.Context, DownstreamLaunch) (DownstreamExecution, error) {
	return d.loaded, nil
}

func (d *restoringConductorTestDownstream) LoadExecution(context.Context, string) (DownstreamExecution, bool, error) {
	return d.loaded, true, nil
}

func (d *restoringConductorTestDownstream) Resume(_ context.Context, request DownstreamResume) (DownstreamExecution, error) {
	d.resumed = request.Execution
	return request.Execution, nil
}

func (*restoringConductorTestDownstream) Stop(context.Context, DownstreamStop) error { return nil }

func TestConductorRestoresActiveExecutionBeforeResume(t *testing.T) {
	downstream := &restoringConductorTestDownstream{loaded: DownstreamExecution{ID: "execution-restored"}}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{}, downstream)
	if err := conductor.Resume(context.Background(), ConductorResume{SessionID: "session-restored", Prompt: "continue"}); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if downstream.resumed.ID != "execution-restored" {
		t.Fatalf("resumed execution = %q, want execution-restored", downstream.resumed.ID)
	}
}

func TestConductorDoesNotFallbackForUnclassifiedLaunchFailure(t *testing.T) {
	profile := Profile{
		ID:         "dynamic-profile",
		Candidates: []Candidate{{ID: "candidate-first", Enabled: true}},
	}
	failure := errors.New("workspace failed")
	conductor := NewConductor(
		NewEngine(), conductorTestProfileLoader{profile: profile},
		failingConductorTestDownstream{err: failure},
	)

	_, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID:        "session-2",
		LogicalProfileID: profile.ID,
	})
	if !errors.Is(err, failure) {
		t.Fatalf("Launch error = %v", err)
	}
}

func TestConductorWalksEveryCandidateAndPersistsFailureContext(t *testing.T) {
	profile := Profile{
		ID: "dynamic-profile",
		Candidates: []Candidate{
			{ID: "candidate-first", Enabled: true, BindingKey: "first", Rules: map[string]Action{
				string(routingerr.CodeProviderUnavailable): ActionTryNext,
			}},
			{ID: "candidate-second", Enabled: true, BindingKey: "second", Rules: map[string]Action{
				string(routingerr.CodeProviderUnavailable): ActionTryNext,
			}},
			{ID: "candidate-third", Enabled: true, BindingKey: "third"},
		},
	}
	downstream := &multiFailureConductorTestDownstream{failures: 2}
	store := &conductorContinuationStore{}
	conductor := NewConductor(
		NewEngine(), conductorTestProfileLoader{profile: profile}, downstream,
		WithContinuationPersistence(store),
	)

	result, err := conductor.Launch(context.Background(), ConductorLaunch{
		SessionID: "session-three", LogicalProfileID: profile.ID,
		Prompt:       "continue the work",
		Continuation: ContinuationInput{TaskDescription: "ship the change"},
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if result.Decision.ExecutionProfileID != "candidate-third" || result.Decision.Generation != 3 {
		t.Fatalf("final decision = %#v", result.Decision)
	}
	if len(downstream.launches) != 3 {
		t.Fatalf("launch count = %d, want 3", len(downstream.launches))
	}
	if downstream.launches[1].Continuation.FailureReason == "" || downstream.launches[2].Continuation.FailureReason == "" {
		t.Fatalf("fallback continuation did not retain failure context: %#v", downstream.launches)
	}
	if len(store.saved) != 2 || store.saved[0].Generation != 2 || store.saved[1].Generation != 3 {
		t.Fatalf("persisted continuations = %#v, want generations 2 and 3", store.saved)
	}
}

func TestConductorDoesNotFallbackAfterPostStartLaunchFailure(t *testing.T) {
	profile := Profile{
		ID: "dynamic-profile",
		Candidates: []Candidate{
			{ID: "candidate-first", Enabled: true, Rules: map[string]Action{
				string(routingerr.CodeProviderUnavailable): ActionTryNext,
			}},
			{ID: "candidate-second", Enabled: true},
		},
	}
	failure := &routingerr.Error{Code: routingerr.CodeProviderUnavailable, Phase: routingerr.PhaseStreaming, FallbackAllowed: true}
	conductor := NewConductor(NewEngine(), conductorTestProfileLoader{profile: profile}, failingConductorTestDownstream{err: failure})
	_, err := conductor.Launch(context.Background(), ConductorLaunch{SessionID: "session-post-start", LogicalProfileID: profile.ID})
	if !errors.Is(err, failure) {
		t.Fatalf("Launch error = %v, want %v", err, failure)
	}
}

type multiFailureConductorTestDownstream struct {
	launches []DownstreamLaunch
	failures int
}

func (d *multiFailureConductorTestDownstream) Launch(_ context.Context, launch DownstreamLaunch) (DownstreamExecution, error) {
	d.launches = append(d.launches, launch)
	if len(d.launches) <= d.failures {
		return DownstreamExecution{}, &routingerr.Error{Code: routingerr.CodeProviderUnavailable, Phase: routingerr.PhaseProcessStart, FallbackAllowed: true}
	}
	return DownstreamExecution{ID: "execution-third"}, nil
}

func (*multiFailureConductorTestDownstream) Resume(context.Context, DownstreamResume) (DownstreamExecution, error) {
	return DownstreamExecution{}, nil
}
func (*multiFailureConductorTestDownstream) Stop(context.Context, DownstreamStop) error { return nil }

type conductorContinuationStore struct{ saved []ContinuationRecord }

func (s *conductorContinuationStore) SaveRouteContinuation(_ context.Context, record ContinuationRecord) error {
	s.saved = append(s.saved, record)
	return nil
}

type failingConductorTestDownstream struct{ err error }

func (d failingConductorTestDownstream) Launch(context.Context, DownstreamLaunch) (DownstreamExecution, error) {
	return DownstreamExecution{}, d.err
}

func (failingConductorTestDownstream) Resume(context.Context, DownstreamResume) (DownstreamExecution, error) {
	return DownstreamExecution{}, nil
}

func (failingConductorTestDownstream) Stop(context.Context, DownstreamStop) error { return nil }
