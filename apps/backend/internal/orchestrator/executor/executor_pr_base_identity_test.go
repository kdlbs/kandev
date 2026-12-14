package executor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestGitHubComparisonRepositoryFromRepositoryAcceptsCanonicalProviderHost(t *testing.T) {
	repo := &models.Repository{
		Provider: "github", ProviderHost: "https://github.com",
		ProviderOwner: "test-owner", ProviderName: "test-repo",
	}

	got, ok := githubComparisonRepositoryFromRepository(repo)
	if !ok {
		t.Fatal("githubComparisonRepositoryFromRepository() rejected canonical GitHub provider host")
	}
	if got.Host != "github.com" || got.Path != "test-owner/test-repo" ||
		got.RemoteURL != "https://github.com/test-owner/test-repo.git" {
		t.Fatalf("normalized GitHub repository = %#v", got)
	}
}

func TestNormalizeGitHubComparisonRepositoryRejectsOtherHosts(t *testing.T) {
	for _, host := range []string{"https://github.com:8443", "https://github.com/api", "https://user@git.example.com", "http://git.example.com"} {
		t.Run(host, func(t *testing.T) {
			if _, ok := normalizeGitHubComparisonRepository(models.ComparisonTargetRepository{
				Host: host, Path: "test-owner/test-repo",
			}); ok {
				t.Fatalf("normalizeGitHubComparisonRepository accepted host %q", host)
			}
		})
	}
}

func TestResolveTaskRepoInfo_PRBaseUsesTargetRepository(t *testing.T) {
	target := forkPRComparisonTarget()
	metadata := map[string]interface{}{"pr_number": 42}
	if err := models.PutComparisonTarget(metadata, target); err != nil {
		t.Fatalf("PutComparisonTarget() error: %v", err)
	}
	retargeted := *target
	retargeted.TargetBranch = "stable"
	resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: retargeted, OID: "0123456789abcdef0123456789abcdef01234567"}}
	info := resolveForkPRTask(t, metadata, resolver)
	want := prBaseResolveCall{workspaceID: "workspace-1", owner: "upstream", repo: "widgets", number: 42}
	if len(resolver.calls) != 1 || resolver.calls[0] != want {
		t.Fatalf("resolver calls = %#v, want %#v", resolver.calls, want)
	}
	if info.BaseBranch != "stable" || info.QualifiedPRBase == nil || info.QualifiedPRBase.OID == "" {
		t.Fatalf("resolved PR base = %#v, branch = %q, want stable with observed OID", info.QualifiedPRBase, info.BaseBranch)
	}
}

// @covers AC-PLATFORM-RUNTIME-FAILURE-ATTRIBUTION-001.3
func TestPRBaseIdentityReturnsBoundedMismatchReasons(t *testing.T) {
	type identityCase struct {
		name           string
		target         models.ComparisonTarget
		number         int
		checkoutBranch string
		expected       *models.ComparisonTarget
		attached       models.ComparisonTargetRepository
		hasAttached    bool
		head           models.ComparisonTargetRepository
		hasHead        bool
		contribution   bool
		wantValid      bool
		wantMismatch   prBaseIdentityMismatchReason
	}
	base := *forkPRComparisonTarget()
	makeCase := func(name string, configure func(*identityCase)) identityCase {
		result := identityCase{
			name: name, target: base, number: base.Number, checkoutBranch: base.HeadBranch,
			attached: base.TargetRepository, hasAttached: true,
			head: base.HeadRepository, hasHead: true,
		}
		if configure != nil {
			configure(&result)
		}
		return result
	}

	tests := []identityCase{
		makeCase("PR number", func(c *identityCase) {
			c.target.Number++
			c.wantMismatch = prBaseMismatchPRNumber
		}),
		makeCase("provider", func(c *identityCase) {
			c.target.Provider = "gitlab"
			c.wantMismatch = prBaseMismatchProvider
		}),
		makeCase("kind", func(c *identityCase) {
			c.target.Kind = "issue"
			c.wantMismatch = prBaseMismatchKind
		}),
		makeCase("head branch", func(c *identityCase) {
			c.checkoutBranch = "other"
			c.wantMismatch = prBaseMismatchHeadBranch
		}),
		makeCase("repository identity missing", func(c *identityCase) {
			c.hasAttached = false
			c.wantMismatch = prBaseMismatchRepositoryIdentity
		}),
		makeCase("head repository", func(c *identityCase) {
			c.target.TargetRepository.Path = "other/widgets"
			c.head.Path = "another/widgets"
			c.wantMismatch = prBaseMismatchHeadRepository
		}),
		makeCase("target repository", func(c *identityCase) {
			c.contribution = true
			c.target.TargetRepository.Path = "other/widgets"
			c.wantMismatch = prBaseMismatchTargetRepository
		}),
		makeCase("checkout branch required", func(c *identityCase) {
			c.checkoutBranch = ""
			c.wantMismatch = prBaseMismatchCheckoutBranch
		}),
		makeCase("comparison target", func(c *identityCase) {
			expected := base
			c.expected = &expected
			c.target.TargetRepository.Path = "other/widgets"
			c.wantMismatch = prBaseMismatchComparisonTarget
		}),
		makeCase("valid unbound fork", func(c *identityCase) { c.wantValid = true }),
		makeCase("valid contribution fork", func(c *identityCase) {
			c.contribution = true
			c.wantValid = true
		}),
		makeCase("valid expected binding", func(c *identityCase) {
			expected := base
			c.expected = &expected
			c.wantValid = true
		}),
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			valid, reason := validPRBaseIdentity(models.PRBase{Target: test.target}, test.number, test.checkoutBranch,
				test.expected, test.attached, test.hasAttached, test.head, test.hasHead, test.contribution)
			if valid != test.wantValid {
				t.Fatalf("validPRBaseIdentity() valid = %v, want %v", valid, test.wantValid)
			}
			if reason != test.wantMismatch {
				t.Fatalf("validPRBaseIdentity() reason = %q, want %q", reason, test.wantMismatch)
			}
		})
	}
}

// @covers AC-PLATFORM-RUNTIME-FAILURE-ATTRIBUTION-001.3
func TestResolvePRBaseForLaunchLogsInvalidResolvedBaseWithoutProviderData(t *testing.T) {
	const rawProvider = "provider-value-must-not-be-logged"
	tests := []struct {
		name           string
		withBinding    bool
		wantInvalidErr bool
	}{
		{name: "unbound target", wantInvalidErr: true},
		{name: "bound target", withBinding: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := targetAttachedPRRepository(t)
			base := forkPRComparisonTarget()
			invalid := *base
			invalid.Provider = rawProvider

			core, observed := observer.New(zapcore.DebugLevel)
			observedLogger, err := logger.NewFromZap(zap.New(core))
			if err != nil {
				t.Fatalf("NewFromZap: %v", err)
			}
			exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
			exec.logger = observedLogger
			exec.SetPRBaseResolver(&recordingPRBaseResolver{result: &models.PRBase{Target: invalid}})

			info := &repoInfo{PRNumber: 42, CheckoutBranch: "feature"}
			if test.withBinding {
				info.ComparisonTarget = base
			}
			tr := &models.TaskRepository{ID: "task-repo-safe-log", TaskID: "task-safe-log", BaseBranch: "main"}
			resolveErr := exec.resolvePRBaseForLaunch(context.Background(), tr, repository, info)
			switch {
			case test.wantInvalidErr:
				var resolutionErr *PRBaseResolutionError
				if !errors.As(resolveErr, &resolutionErr) || !resolutionErr.InvalidAssociation() {
					t.Fatalf("resolvePRBaseForLaunch() error = %v, want invalid-association error", resolveErr)
				}
			case resolveErr != nil:
				t.Fatalf("resolvePRBaseForLaunch() error = %v, want safe fallback", resolveErr)
			case info.BaseBranch != base.TargetBranch:
				t.Fatalf("fallback base branch = %q, want bound branch %q", info.BaseBranch, base.TargetBranch)
			}

			entries := observed.FilterMessage("live pull request base identity mismatch").All()
			if len(entries) != 1 {
				t.Fatalf("identity mismatch logs = %d, want one", len(entries))
			}
			fields := entries[0].ContextMap()
			if fields["task_repository_id"] != tr.ID || fmt.Sprint(fields["pr_number"]) != "42" ||
				fields["mismatch_reason"] != "invalid_resolved_pr_base" {
				t.Fatalf("identity mismatch fields = %#v, want safe identity and fixed invalid-base reason", fields)
			}
			for _, entry := range observed.All() {
				if strings.Contains(fmt.Sprint(entry.ContextMap()), rawProvider) {
					t.Fatalf("identity mismatch log exposed raw provider data: %#v", entry)
				}
			}
		})
	}
}

func TestResolveTaskRepoInfo_PRBaseRejectsDifferentHeadForSameNumber(t *testing.T) {
	target := forkPRComparisonTarget()
	metadata := map[string]interface{}{"pr_number": 42}
	if err := models.PutComparisonTarget(metadata, target); err != nil {
		t.Fatalf("PutComparisonTarget() error: %v", err)
	}
	unrelated := *target
	unrelated.TargetBranch = "main"
	unrelated.HeadRepository = models.ComparisonTargetRepository{
		Host: "github.com", Path: "other-fork/widgets", RemoteURL: "https://github.com/other-fork/widgets.git",
	}
	resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: unrelated}}
	info := resolveForkPRTask(t, metadata, resolver)
	if info.BaseBranch != target.TargetBranch || info.QualifiedPRBase == nil ||
		info.QualifiedPRBase.Target.TargetBranch != target.TargetBranch {
		t.Fatalf("mismatched PR result replaced stored target: %#v, branch=%q", info.QualifiedPRBase, info.BaseBranch)
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.11
// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.15
func TestResolveTaskRepoInfo_TargetAttachedForkPRWithoutContribution(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-1"] = &models.Repository{
		ID: "repo-1", WorkspaceID: "workspace-1", SourceType: sourceTypeLocal,
		LocalPath: t.TempDir(), Provider: "github", ProviderOwner: "upstream",
		ProviderName: "widgets", DefaultBranch: "main",
	}
	target := forkPRComparisonTarget()
	target.TargetBranch = "main"
	resolver := &recordingPRBaseResolver{result: &models.PRBase{
		Target: *target, OID: "0123456789abcdef0123456789abcdef01234567",
	}}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetPRBaseResolver(resolver)

	info, err := exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
		ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1",
		BaseBranch: "main", CheckoutBranch: "feature",
		Metadata: map[string]interface{}{"pr_number": 42},
	})
	if err != nil {
		t.Fatalf("resolveTaskRepoInfo() error: %v", err)
	}
	if info.PRBase == nil || info.PRBase.Target.HeadRepository.Path != "fork-owner/widgets" ||
		info.BaseBranch != "main" {
		t.Fatalf("resolved target-attached fork PR = %#v, want transient fork identity and target base", info)
	}
	if info.QualifiedPRBase != nil || info.ComparisonTarget != nil {
		t.Fatalf("ordinary target-attached PR added qualified metadata: base=%#v target=%#v",
			info.QualifiedPRBase, info.ComparisonTarget)
	}
}

func TestResolveTaskRepoInfo_TargetAttachedForkPRRejectsInvalidProviderIdentity(t *testing.T) {
	tests := []struct {
		name           string
		checkoutBranch string
		mutate         func(*models.ComparisonTarget)
	}{
		{name: "unrelated target", checkoutBranch: "feature", mutate: func(target *models.ComparisonTarget) {
			target.TargetRepository = models.ComparisonTargetRepository{
				Host: "github.com", Path: "other/widgets", RemoteURL: "https://github.com/other/widgets.git",
			}
		}},
		{name: "wrong PR number", checkoutBranch: "feature", mutate: func(target *models.ComparisonTarget) {
			target.Number = 43
		}},
		{name: "wrong head branch", checkoutBranch: "feature", mutate: func(target *models.ComparisonTarget) {
			target.HeadBranch = "other"
		}},
		{name: "missing head repository", checkoutBranch: "feature", mutate: func(target *models.ComparisonTarget) {
			target.HeadRepository = models.ComparisonTargetRepository{}
		}},
		{name: "empty checkout branch", checkoutBranch: "", mutate: func(*models.ComparisonTarget) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMockRepository()
			repo.repositories["repo-1"] = &models.Repository{
				ID: "repo-1", WorkspaceID: "workspace-1", SourceType: sourceTypeLocal,
				LocalPath: t.TempDir(), Provider: "github", ProviderOwner: "upstream",
				ProviderName: "widgets", DefaultBranch: "main",
			}
			target := forkPRComparisonTarget()
			target.TargetBranch = "main"
			tt.mutate(target)
			resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: *target}}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			exec.SetPRBaseResolver(resolver)
			_, err := exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
				ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1",
				BaseBranch: "main", CheckoutBranch: tt.checkoutBranch,
				Metadata: map[string]interface{}{"pr_number": 42},
			})
			if err == nil {
				t.Fatal("resolveTaskRepoInfo() accepted an invalid target-attached PR identity")
			}
		})
	}
}

func TestResolveTaskRepoInfo_TargetAttachedForkPRDoesNotOverrideExplicitBindings(t *testing.T) {
	t.Run("comparison target", func(t *testing.T) {
		repo := newMockRepository()
		repo.repositories["repo-1"] = targetAttachedPRRepository(t)
		expected := forkPRComparisonTarget()
		metadata := map[string]interface{}{"pr_number": 42}
		if err := models.PutComparisonTarget(metadata, expected); err != nil {
			t.Fatalf("PutComparisonTarget() error: %v", err)
		}
		resolved := *expected
		resolved.TargetBranch = "live-main"
		resolved.HeadRepository = models.ComparisonTargetRepository{
			Host: "github.com", Path: "other-fork/widgets", RemoteURL: "https://github.com/other-fork/widgets.git",
		}
		resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: resolved}}
		exec := newTestExecutor(t, &mockAgentManager{}, repo)
		exec.SetPRBaseResolver(resolver)
		info, err := exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
			ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1",
			BaseBranch: "main", CheckoutBranch: "feature", Metadata: metadata,
		})
		if err != nil {
			t.Fatalf("resolveTaskRepoInfo() error: %v", err)
		}
		if info.BaseBranch != expected.TargetBranch || info.PRBase == nil ||
			!info.PRBase.Target.Equal(*expected) {
			t.Fatalf("mismatched provider data replaced comparison binding: %#v", info)
		}
	})

	t.Run("contribution source", func(t *testing.T) {
		repo := newMockRepository()
		repo.repositories["repo-1"] = targetAttachedPRRepository(t)
		metadata := map[string]interface{}{"pr_number": 42}
		binding := &models.RemoteContribution{
			Version: models.RemoteContributionVersion, Provider: models.RemoteContributionProviderGitHub,
			Kind: models.RemoteContributionKindPullRequest, CanonicalURL: "https://github.com/upstream/widgets/pull/42",
			Number: 42, State: models.RemoteContributionStateOpen, BaseBranch: "main", HeadBranch: "feature",
			HeadSHA: "0123456789abcdef0123456789abcdef01234567",
			SourceRepository: models.RemoteContributionRepository{
				Host: "github.com", Path: "fork-owner/widgets", RemoteURL: "https://github.com/fork-owner/widgets.git",
			},
		}
		if err := models.PutRemoteContribution(metadata, binding); err != nil {
			t.Fatalf("PutRemoteContribution() error: %v", err)
		}
		target := forkPRComparisonTarget()
		target.TargetBranch = "main"
		target.HeadRepository = models.ComparisonTargetRepository{
			Host: "github.com", Path: "other-fork/widgets", RemoteURL: "https://github.com/other-fork/widgets.git",
		}
		resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: *target}}
		exec := newTestExecutor(t, &mockAgentManager{}, repo)
		exec.SetPRBaseResolver(resolver)
		if _, err := exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
			ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1",
			BaseBranch: "main", CheckoutBranch: "feature", Metadata: metadata,
		}); err == nil {
			t.Fatal("resolveTaskRepoInfo() accepted a provider head outside the contribution source binding")
		}
	})
}

func TestResolveTaskRepoInfo_TargetAttachedForkPRPreservesCancellation(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-1"] = targetAttachedPRRepository(t)
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetPRBaseResolver(&recordingPRBaseResolver{err: context.Canceled})
	info, err := exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
		ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1",
		BaseBranch: "main", CheckoutBranch: "feature", Metadata: map[string]interface{}{"pr_number": 42},
	})
	if info != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("resolveTaskRepoInfo() = (%#v, %v), want cancellation", info, err)
	}
}

func TestResolveAllRepoInfoRejectsLaunchWhenOnePRBindingIsInvalid(t *testing.T) {
	repo := newMockRepository()
	for id, owner := range map[string]string{"repo-1": "upstream", "repo-2": "other"} {
		repo.repositories[id] = &models.Repository{
			ID: id, WorkspaceID: "workspace-1", SourceType: sourceTypeLocal,
			LocalPath: t.TempDir(), Provider: "github", ProviderOwner: owner,
			ProviderName: "widgets", DefaultBranch: "main",
		}
	}
	for i, id := range []string{"repo-1", "repo-2"} {
		repo.taskRepositories[id] = &models.TaskRepository{
			ID: "task-repo-" + id, TaskID: "task-1", RepositoryID: id,
			Position: i, BaseBranch: "main", CheckoutBranch: "feature",
			Metadata: map[string]interface{}{"pr_number": 42},
		}
	}
	target := forkPRComparisonTarget()
	target.TargetBranch = "main"
	resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: *target}}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	core, observed := observer.New(zapcore.DebugLevel)
	observedLogger, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	exec.logger = observedLogger
	exec.SetPRBaseResolver(resolver)
	infos, err := exec.resolveAllRepoInfo(context.Background(), "task-1")
	if err == nil || infos != nil {
		t.Fatalf("resolveAllRepoInfo() = (%#v, %v), want whole launch rejected", infos, err)
	}
	if len(resolver.calls) != 2 {
		t.Fatalf("resolver calls = %d, want both repository bindings checked", len(resolver.calls))
	}
	entries := observed.FilterMessage("live pull request base identity mismatch").All()
	if len(entries) != 1 {
		t.Fatalf("identity mismatch logs = %d, want one", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["task_repository_id"] != "task-repo-repo-2" || fmt.Sprint(fields["pr_number"]) != "42" ||
		fields["mismatch_reason"] != "head_repository_mismatch" {
		t.Fatalf("identity mismatch fields = %#v, want task repository, PR number and fixed head mismatch reason", fields)
	}
	if strings.Contains(fmt.Sprint(fields), "https://github.com") || strings.Contains(fmt.Sprint(fields), "upstream/widgets") {
		t.Fatalf("identity mismatch log exposed repository identity: %#v", fields)
	}
}

func targetAttachedPRRepository(t *testing.T) *models.Repository {
	t.Helper()
	return &models.Repository{
		ID: "repo-1", WorkspaceID: "workspace-1", SourceType: sourceTypeLocal,
		LocalPath: t.TempDir(), Provider: "github", ProviderOwner: "upstream",
		ProviderName: "widgets", DefaultBranch: "main",
	}
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.15
func TestResolveTaskRepoInfo_LegacyForkPRQualifiesLiveLinkedBaseForMaterialization(t *testing.T) {
	target := forkPRComparisonTarget()
	target.TargetBranch = "stable"
	resolver := &recordingPRBaseResolver{result: &models.PRBase{
		Target: *target, OID: "0123456789abcdef0123456789abcdef01234567",
	}}
	info, err := resolveForkPRTaskWithError(t, map[string]interface{}{"pr_number": 42}, resolver)
	if err != nil {
		t.Fatalf("resolveTaskRepoInfo() error: %v", err)
	}
	if info.QualifiedPRBase == nil || info.ComparisonTarget == nil ||
		info.QualifiedPRBase.Target.TargetRepository.Path != "upstream/widgets" {
		t.Fatalf("resolved legacy fork PR base = %#v, comparison target = %#v", info.QualifiedPRBase, info.ComparisonTarget)
	}
	specs := buildRepoSpecs([]*repoInfo{info})
	if len(specs) != 1 || specs[0].QualifiedPRBase == nil ||
		specs[0].QualifiedPRBase.OID != resolver.result.OID || specs[0].ComparisonTarget == nil {
		t.Fatalf("materialization specs = %#v, want qualified upstream base from legacy PR metadata", specs)
	}
}

func TestResolveTaskRepoInfo_LegacyPRRejectsSameNumberAndBranchFromOtherHeadRepository(t *testing.T) {
	unrelated := forkPRComparisonTarget()
	unrelated.TargetBranch = "unrelated-base"
	unrelated.HeadRepository = models.ComparisonTargetRepository{
		Host: "github.com", Path: "other-fork/widgets", RemoteURL: "https://github.com/other-fork/widgets.git",
	}
	resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: *unrelated}}
	info, err := resolveForkPRTaskWithError(t, map[string]interface{}{"pr_number": 42}, resolver)
	if err == nil {
		t.Fatalf("resolveTaskRepoInfo() accepted unrelated PR base %q: %#v", unrelated.TargetBranch, info)
	}
}

func TestResolveTaskRepoInfo_PreservesManualBaseOverrideForLegacyPR(t *testing.T) {
	target := forkPRComparisonTarget()
	resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: *target}}
	info, err := resolveForkPRTaskWithError(t, map[string]interface{}{
		"pr_number": 42, "manual_base_branch_override": true,
	}, resolver)
	if err != nil {
		t.Fatalf("resolveTaskRepoInfo() error: %v", err)
	}
	if info.BaseBranch != "main" || info.QualifiedPRBase != nil || len(resolver.calls) != 0 {
		t.Fatalf("manual base override was replaced: base=%q qualified=%#v resolver calls=%#v",
			info.BaseBranch, info.QualifiedPRBase, resolver.calls)
	}
}

func TestResolveTaskRepoInfo_ContributionValidatesPRHeadAgainstSourceRepository(t *testing.T) {
	repo := newMockRepository()
	repo.repositories["repo-1"] = &models.Repository{
		ID: "repo-1", WorkspaceID: "workspace-1", SourceType: sourceTypeLocal, LocalPath: t.TempDir(),
		Provider: "github", ProviderOwner: "upstream", ProviderName: "widgets", DefaultBranch: "main",
	}
	metadata := map[string]interface{}{"pr_number": 42}
	binding := &models.RemoteContribution{
		Version: models.RemoteContributionVersion, Provider: models.RemoteContributionProviderGitHub,
		Kind: models.RemoteContributionKindPullRequest, CanonicalURL: "https://github.com/upstream/widgets/pull/42",
		Number: 42, State: models.RemoteContributionStateOpen, BaseBranch: "main", HeadBranch: "feature",
		HeadSHA: "0123456789abcdef0123456789abcdef01234567", CollaborationAllowed: true,
		SourceRepository: models.RemoteContributionRepository{
			Host: "github.com", Path: "fork-owner/widgets", ProviderID: "R_verified", RemoteURL: "https://github.com/fork-owner/widgets.git",
		},
	}
	if err := models.PutRemoteContribution(metadata, binding); err != nil {
		t.Fatalf("PutRemoteContribution() error: %v", err)
	}
	target := forkPRComparisonTarget()
	target.TargetBranch = "release"
	target.HeadRepository.ProviderID = "42"
	resolver := &recordingPRBaseResolver{result: &models.PRBase{Target: *target, HeadRepositoryNodeID: "R_verified"}}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetPRBaseResolver(resolver)
	info, err := exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
		ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1", BaseBranch: "main",
		CheckoutBranch: "feature", Metadata: metadata,
	})
	if err != nil {
		t.Fatalf("resolveTaskRepoInfo() error: %v", err)
	}
	if info.BaseBranch != "release" || info.QualifiedPRBase != nil {
		t.Fatalf("valid contribution base = %q, qualified=%#v; want attached base repo branch and ordinary same-repo handling",
			info.BaseBranch, info.QualifiedPRBase)
	}
}

type knownCrossRepositoryPRBaseError struct{}

func (knownCrossRepositoryPRBaseError) Error() string { return "upstream PR base unavailable" }

func (knownCrossRepositoryPRBaseError) KnownCrossRepository() bool { return true }

func TestResolveTaskRepoInfo_KnownCrossRepositoryFailureCannotUseStoredBranch(t *testing.T) {
	resolver := &recordingPRBaseResolver{err: knownCrossRepositoryPRBaseError{}}
	info, err := resolveForkPRTaskWithError(t, map[string]interface{}{"pr_number": 42}, resolver)
	if err == nil {
		t.Fatalf("resolveTaskRepoInfo() returned branch-only base %q after known cross-repository resolution failed: %#v",
			info.BaseBranch, info)
	}
}

func forkPRComparisonTarget() *models.ComparisonTarget {
	return &models.ComparisonTarget{
		Version: models.ComparisonTargetVersion, Provider: models.ComparisonTargetProviderGitHub,
		Kind: models.ComparisonTargetKindPullRequest, Number: 42,
		HeadBranch: "feature", TargetBranch: "release",
		HeadRepository: models.ComparisonTargetRepository{
			Host: "github.com", Path: "fork-owner/widgets", RemoteURL: "https://github.com/fork-owner/widgets.git",
		},
		TargetRepository: models.ComparisonTargetRepository{
			Host: "github.com", Path: "upstream/widgets", RemoteURL: "https://github.com/upstream/widgets.git",
		},
	}
}

func resolveForkPRTask(t *testing.T, metadata map[string]interface{}, resolver *recordingPRBaseResolver) *repoInfo {
	t.Helper()
	info, err := resolveForkPRTaskWithError(t, metadata, resolver)
	if err != nil {
		t.Fatalf("resolveTaskRepoInfo() error: %v", err)
	}
	return info
}

func resolveForkPRTaskWithError(t *testing.T, metadata map[string]interface{}, resolver *recordingPRBaseResolver) (*repoInfo, error) {
	t.Helper()
	repo := newMockRepository()
	repo.repositories["repo-1"] = &models.Repository{
		ID:            "repo-1",
		WorkspaceID:   "workspace-1",
		SourceType:    sourceTypeLocal,
		LocalPath:     t.TempDir(),
		Provider:      "github",
		ProviderOwner: "fork-owner",
		ProviderName:  "widgets",
		DefaultBranch: "main",
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetPRBaseResolver(resolver)

	return exec.resolveTaskRepoInfo(context.Background(), &models.TaskRepository{
		ID:             "task-repo-1",
		TaskID:         "task-1",
		RepositoryID:   "repo-1",
		BaseBranch:     "main",
		CheckoutBranch: "feature",
		Metadata:       metadata,
	})
}
