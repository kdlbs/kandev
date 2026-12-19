package review

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func manualMCPRequest(origin *OriginIdentity, required bool) RunRequest {
	return RunRequest{TaskID: "task-1", AgentProfileID: "step-profile", Trigger: models.ReviewTriggerManual,
		Origin: origin, OriginRequired: required}
}

func TestWriterExclusion_MCPManualReviewExcludesCallerWriter(t *testing.T) {
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "opus"}},
		utility:  &fakeUtility{found: true, enabled: true, agentID: "codex-acp", model: "gpt"},
		enabled:  true,
	})
	req := manualMCPRequest(&OriginIdentity{ProfileID: "writer-profile", AgentID: "claude-acp", Model: "opus"}, true)
	if _, err := runner.Run(context.Background(), req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.AgentID != "codex-acp" {
		t.Fatalf("the MCP caller's own model must be skipped, got %+v", inference.identity)
	}
}

func TestWriterExclusion_MCPManualReviewIgnoredWhileDisabled(t *testing.T) {
	runner, _, inference := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "claude-acp", Model: "opus"}},
		utility:  &fakeUtility{found: true, enabled: true, agentID: "codex-acp", model: "gpt"},
	})
	req := manualMCPRequest(&OriginIdentity{ProfileID: "writer-profile", AgentID: "claude-acp", Model: "opus"}, true)
	if _, err := runner.Run(context.Background(), req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if inference.identity.AgentID != "claude-acp" || inference.identity.Model != "opus" {
		t.Fatalf("disabled exclusion must keep the requested profile, got %+v", inference.identity)
	}
}

func TestWriterExclusion_MCPRequiredWriterMissingFailsClosed(t *testing.T) {
	runner, store, _ := newExclusionRunner(t, exclusionCase{
		profiles: &writerProfiles{step: ReviewerProfile{AgentID: "codex-acp", Model: "gpt"}},
		enabled:  true,
	})
	_, err := runner.Launch(context.Background(), manualMCPRequest(nil, true))
	if !errors.Is(err, ErrAgentUnavailable) || !errors.Is(err, ErrOriginUnreadable) {
		t.Fatalf("expected ErrAgentUnavailable with ErrOriginUnreadable, got %v", err)
	}
	if store.runCount() != 0 {
		t.Fatalf("no run expected, got %d", store.runCount())
	}
	// A person's changes carry no writer and are not required to.
	if _, err := runner.Run(context.Background(), manualMCPRequest(nil, false)); err != nil {
		t.Fatalf("Run without a writer: %v", err)
	}
}

type fakeReviewSources struct {
	saved    *Source
	explicit []Source
}

func (f *fakeReviewSources) SavedReviewSource(context.Context, string, string) (*Source, error) {
	return f.saved, nil
}

func (f *fakeReviewSources) ExplicitReviewSource(_ context.Context, _ string, source Source) (*Source, error) {
	f.explicit = append(f.explicit, source)
	return &source, nil
}

func newSourceRunner(t *testing.T, changes *fakeChangeSource, sources ReviewSourceLookup) *Runner {
	t.Helper()
	runner := NewRunner(RunnerDeps{
		Store:         newFakeStore(),
		Resolver:      NewResolver(&writerProfiles{step: ReviewerProfile{AgentID: "codex-acp", Model: "gpt"}}, nil, nil),
		Changes:       changes,
		Inference:     &fakeInference{responses: []string{okResponse("new.go", 1)}},
		Prompts:       &fakePrompts{},
		Sessions:      &fakeSessions{sessionID: "sess-1"},
		Logger:        testLogger(t),
		ReviewSources: sources,
	})
	runner.Start(context.Background())
	t.Cleanup(runner.Stop)
	return runner
}

func sourceRepoWithUntrackedFile(t *testing.T) string {
	t.Helper()
	dir := initSourceTestRepo(t, filepath.Join(t.TempDir(), "repo"))
	if err := os.WriteFile(filepath.Join(dir, "new.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCollectRequestChanges_SavedSourceIsAFallback(t *testing.T) {
	dir := sourceRepoWithUntrackedFile(t)
	sources := &fakeReviewSources{saved: &Source{WorktreePath: dir, BaseRef: "HEAD"}}
	runner := newSourceRunner(t, &fakeChangeSource{}, sources)
	files, err := runner.collectRequestChanges(context.Background(), RunRequest{TaskID: "task-1", SessionID: "sess-1"})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(files) != 1 || files[0].Path != "new.go" {
		t.Fatalf("expected the saved source's untracked file, got %+v", files)
	}

	withChanges := &fakeChangeSource{uncommitted: map[string]any{"a.go": fileEntry("a.go", "@@ -1 +1,2 @@\n x\n+y\n", "", "")}}
	runner = newSourceRunner(t, withChanges, sources)
	files, err = runner.collectRequestChanges(context.Background(), RunRequest{TaskID: "task-1", SessionID: "sess-1"})
	if err != nil || len(files) != 1 || files[0].Path != "a.go" {
		t.Fatalf("workspace changes must win over the saved source, files=%+v err=%v", files, err)
	}
}

func TestCollectRequestChanges_ExplicitSource(t *testing.T) {
	dir := sourceRepoWithUntrackedFile(t)
	req := RunRequest{TaskID: "task-1", SessionID: "sess-1", WorktreePath: dir, BaseRef: "HEAD"}

	disabled := newSourceRunner(t, &fakeChangeSource{}, nil)
	if _, err := disabled.collectRequestChanges(context.Background(), req); !errors.Is(err, ErrWorkspaceUnavailable) {
		t.Fatalf("explicit source without a lookup must be refused, got %v", err)
	}

	sources := &fakeReviewSources{}
	runner := newSourceRunner(t, &fakeChangeSource{}, sources)
	files, err := runner.collectRequestChanges(context.Background(), req)
	if err != nil || len(files) != 1 || files[0].Path != "new.go" {
		t.Fatalf("expected the explicit source's file, files=%+v err=%v", files, err)
	}
	if len(sources.explicit) != 1 || sources.explicit[0].WorktreePath != dir {
		t.Fatalf("the explicit source must be authorized through the lookup, got %+v", sources.explicit)
	}
}
