package backendapp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/agent/handlers"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settings "github.com/kandev/kandev/internal/agent/settings/models"
	utility "github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/review"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

type writerExclusionSession struct {
	mu    sync.Mutex
	calls []string
}

func (s *writerExclusionSession) record(call string) (*utility.PromptResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
	return &utility.PromptResponse{Success: true, Response: `{"summary":"reviewed","findings":[]}`}, nil
}

func (s *writerExclusionSession) ExecuteInferencePrompt(_ context.Context, _, agent, model, _ string) (*utility.PromptResponse, error) {
	return s.record("agent:" + agent + "/" + model)
}

func (s *writerExclusionSession) ExecuteInferenceProfilePrompt(_ context.Context, _, id, _ string) (*utility.PromptResponse, error) {
	return s.record("profile:" + id)
}

func (s *writerExclusionSession) ExecuteInferenceProfileModelPrompt(_ context.Context, _, id, model, _ string) (*utility.PromptResponse, error) {
	return s.record("profile:" + id + "/" + model)
}

type writerExclusionOrigin struct{ origin *review.OriginIdentity }

func (o writerExclusionOrigin) ReviewOrigin(context.Context, string) (*review.OriginIdentity, error) {
	return o.origin, nil
}

type writerExclusionDefaults struct{ agent, model string }

func (d writerExclusionDefaults) DefaultUtilitySettings(context.Context) (string, string, error) {
	return d.agent, d.model, nil
}

func runWriterExclusionReview(t *testing.T, enabled bool, origin *review.OriginIdentity, profileID string,
	defaults review.DefaultsLookup, prepare func(context.Context, settingsRepoForTest),
) (*writerExclusionSession, error) {
	t.Helper()
	resolver, _, profiles, tasks := nativeReviewRoute(t, false)
	seedNativeReviewOwner(t, tasks)
	if prepare != nil {
		prepare(context.Background(), profiles)
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	lookup := reviewProfileLookup{profiles: profiles, execution: resolver}
	session := &writerExclusionSession{}
	runner := review.NewRunner(review.RunnerDeps{
		Store:     taskservice.NewReviewService(tasks, nil, log),
		Resolver:  review.NewResolver(lookup, nil, defaults),
		Inference: reviewInference{session: session, profiles: resolver, originProfiles: lookup},
		Changes:   reviewRouteChanges{}, Prompts: reviewRoutePrompts{}, Logger: log,
		Origins:               writerExclusionOrigin{origin: origin},
		ExcludeWorkflowWriter: enabled,
	})
	runner.Start(context.Background())
	t.Cleanup(runner.Stop)
	_, err = runner.Run(context.Background(), review.RunRequest{TaskID: "task", SessionID: "session",
		AgentProfileID: profileID, Trigger: taskmodels.ReviewTriggerWorkflowStep})
	return session, err
}

type settingsRepoForTest interface {
	CreateAgentProfile(context.Context, *settings.AgentProfile) error
}

func TestWorkflowReviewExcludesWriterDynamicCandidate(t *testing.T) {
	writer := &review.OriginIdentity{ProfileID: "writer", ExecutionProfileID: "concrete-profile", AgentID: "claude-acp", Model: "opus"}
	session, err := runWriterExclusionReview(t, true, writer, "profile-dynamic", nil, nil)
	require.NoError(t, err)
	require.NotEmpty(t, session.calls)
	for _, call := range session.calls {
		require.Equal(t, "profile:candidate-b/second", call)
	}
}

func TestWorkflowReviewWithoutExclusionKeepsFirstCandidate(t *testing.T) {
	writer := &review.OriginIdentity{ProfileID: "writer", ExecutionProfileID: "concrete-profile", AgentID: "claude-acp", Model: "opus"}
	session, err := runWriterExclusionReview(t, false, writer, "profile-dynamic", nil, nil)
	require.NoError(t, err)
	require.NotEmpty(t, session.calls)
	require.Equal(t, "profile:concrete-profile", session.calls[0])
}

func TestWorkflowReviewWithOnlyWriterCandidatesStartsNoRun(t *testing.T) {
	// Agent/model excludes concrete-profile; the profile ID excludes candidate-b.
	writer := &review.OriginIdentity{ProfileID: "candidate-b", AgentID: "claude-acp", Model: "opus"}
	session, err := runWriterExclusionReview(t, true, writer, "profile-dynamic", nil, nil)
	require.ErrorIs(t, err, review.ErrAgentUnavailable)
	require.Empty(t, session.calls)
}

func TestWorkflowReviewRunsCheckedInheritedModel(t *testing.T) {
	writer := &review.OriginIdentity{ProfileID: "writer", AgentID: "claude-acp", Model: "opus"}
	plain := func(ctx context.Context, profiles settingsRepoForTest) {
		require.NoError(t, profiles.CreateAgentProfile(ctx, &settings.AgentProfile{ID: "plain", AgentID: "claude-row", Name: "Plain", Enabled: true}))
	}
	session, err := runWriterExclusionReview(t, true, writer, "plain", writerExclusionDefaults{agent: "claude-acp", model: "sonnet"}, plain)
	require.NoError(t, err)
	require.NotEmpty(t, session.calls)
	for _, call := range session.calls {
		require.Equal(t, "profile:plain/sonnet", call)
	}
}

type currentWorkspaceInspector struct{ info *lifecycle.WorkspaceInfo }

func (i currentWorkspaceInspector) InspectSessionWorkspaceInfo(context.Context, string, string) (*lifecycle.WorkspaceInfo, error) {
	return i.info, nil
}

func TestLocalReviewReadsCurrentWorkspace(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	git("init")
	git("config", "user.name", "Review Test")
	git("config", "user.email", "review@example.test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("old\n"), 0600))
	git("add", ".")
	git("commit", "-m", "base")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("new\n"), 0600))

	stale := filepath.Join(t.TempDir(), "moved-away")
	session := &taskmodels.TaskSession{ID: "s", TaskID: "task", ExecutorID: "exec", TaskEnvironmentID: "env",
		Worktrees: []*taskmodels.TaskEnvironmentRepo{{RepositoryID: "primary", WorktreePath: stale}}}
	repo := localReviewSessionRepo{session: session, executorType: taskmodels.ExecutorTypeWorktree}
	current := &lifecycle.WorkspaceInfo{TaskID: "task", SessionID: "s", ExecutorType: string(taskmodels.ExecutorTypeWorktree),
		WorkspacePath: dir, WorkspaceRepositories: []lifecycle.WorkspaceRepositorySpec{{RepositoryID: "primary", WorktreePath: dir}}}

	reader := reviewSessionReader{repo: repo, workspaces: currentWorkspaceInspector{info: current}}
	files, err := review.CollectChanges(context.Background(), handlers.NewReviewChangeSource(unavailableReviewExecution{}, reader), "s", "")
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "main.go", files[0].Path)

	other := *current
	other.SessionID = "another"
	_, err = reviewSessionReader{repo: repo, workspaces: currentWorkspaceInspector{info: &other}}.LocalReviewFiles(context.Background(), "s", false)
	require.Error(t, err)

	remote := *current
	remote.ExecutorType = string(taskmodels.ExecutorTypeSSH)
	_, err = reviewSessionReader{repo: repo, workspaces: currentWorkspaceInspector{info: &remote}}.LocalReviewFiles(context.Background(), "s", false)
	require.Error(t, err)
}
