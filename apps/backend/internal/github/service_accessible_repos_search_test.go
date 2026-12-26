package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
)

// inventoryClient serves a complete accessible inventory through the paged
// endpoint and the recent-list endpoint. pageFn, when set, replaces the paged
// endpoint so tests can shape each page.
type inventoryClient struct {
	stubClient
	all       []GitHubRepo
	pageFn    func(page int) ([]GitHubRepo, error)
	pageCalls atomic.Int32
}

func (c *inventoryClient) ListAccessibleRepos(_ context.Context, limit int) ([]GitHubRepo, error) {
	list := append([]GitHubRepo(nil), c.all...)
	sortReposByPushedAt(list)
	if len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (c *inventoryClient) ListAccessibleReposPage(_ context.Context, page int) ([]GitHubRepo, error) {
	c.pageCalls.Add(1)
	if c.pageFn != nil {
		return c.pageFn(page)
	}
	return pageOfRepos(c.all, page), nil
}

// searchRepo builds a repository pushed `ageMinutes` before the fixed base time,
// so a larger index is older.
func searchRepo(fullName string, ageMinutes int) GitHubRepo {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pushed := base.Add(-time.Duration(ageMinutes) * time.Minute)
	owner, name := splitFullNameForTest(fullName)
	return GitHubRepo{FullName: fullName, Owner: owner, Name: name, PushedAt: &pushed}
}

func splitFullNameForTest(fullName string) (string, string) {
	for i := range fullName {
		if fullName[i] == '/' {
			return fullName[:i], fullName[i+1:]
		}
	}
	return "", fullName
}

func newInventoryTestService(client Client) *Service {
	return &Service{
		client:               client,
		authMethod:           AuthMethodPAT,
		logger:               logger.Default(),
		accessibleReposCache: newAccessibleReposCache(),
	}
}

// quietAndNoisyRepos returns 250 recent repositories and one quiet repository
// that sits on the third page of the inventory.
func quietAndNoisyRepos() []GitHubRepo {
	repos := make([]GitHubRepo, 0, 251)
	for i := range 250 {
		repos = append(repos, searchRepo(fmt.Sprintf("acme/service-%03d", i), i))
		if i == 230 {
			repos = append(repos, searchRepo("acme/quiet-archive", 100000))
		}
	}
	return repos
}

func TestSearchAccessibleRepos_FindsRepoBeyondFirstPage(t *testing.T) {
	client := &inventoryClient{all: quietAndNoisyRepos()}
	svc := newInventoryTestService(client)

	got, err := svc.ListAccessibleRepos(context.Background(), "ACME/Quiet-Archive", 50)
	if err != nil {
		t.Fatalf("ListAccessibleRepos: %v", err)
	}
	if len(got) != 1 || got[0].FullName != "acme/quiet-archive" {
		t.Fatalf("search = %v, want only acme/quiet-archive from beyond the recent page", fullNames(got))
	}
}

func TestSearchAccessibleRepos_ExactMatchSurvivesTruncation(t *testing.T) {
	repos := []GitHubRepo{searchRepo("acme/billing", 100000)}
	for i := range 150 {
		repos = append(repos, searchRepo(fmt.Sprintf("acme/billing-archive-%03d", i), i))
	}
	svc := newInventoryTestService(&inventoryClient{all: repos})

	got, err := svc.ListAccessibleRepos(context.Background(), "acme/billing", 50)
	if err != nil {
		t.Fatalf("ListAccessibleRepos: %v", err)
	}
	if len(got) == 0 || got[0].FullName != "acme/billing" {
		t.Fatalf("search = %v, want the exact name first despite 150 newer partial matches", fullNames(got))
	}
	if len(got) > 50 {
		t.Fatalf("search returned %d repositories, want at most the limit 50", len(got))
	}
}

func TestSearchAccessibleRepos_ShortPageDoesNotEndRead(t *testing.T) {
	client := &inventoryClient{pageFn: func(page int) ([]GitHubRepo, error) {
		switch page {
		case 1:
			return repoRange("acme/first", 100), nil
		case 2:
			return repoRange("acme/second", 40), nil
		case 3:
			return []GitHubRepo{searchRepo("acme/target", 1)}, nil
		default:
			return []GitHubRepo{}, nil
		}
	}}
	svc := newInventoryTestService(client)

	got, err := svc.ListAccessibleRepos(context.Background(), "acme/target", 50)
	if err != nil {
		t.Fatalf("ListAccessibleRepos: %v", err)
	}
	if len(got) != 1 || got[0].FullName != "acme/target" {
		t.Fatalf("search = %v, want acme/target after a short page", fullNames(got))
	}
}

func TestSearchAccessibleRepos_DeduplicatesByFullName(t *testing.T) {
	client := &inventoryClient{pageFn: func(page int) ([]GitHubRepo, error) {
		switch page {
		case 1:
			return []GitHubRepo{searchRepo("acme/a", 1), searchRepo("acme/b", 2)}, nil
		case 2:
			return []GitHubRepo{searchRepo("acme/b", 2), searchRepo("acme/c", 3)}, nil
		default:
			return []GitHubRepo{}, nil
		}
	}, all: []GitHubRepo{searchRepo("acme/a", 1), searchRepo("acme/b", 2), searchRepo("acme/b", 2), searchRepo("acme/c", 3)}}
	svc := newInventoryTestService(client)

	got, err := svc.ListAccessibleRepos(context.Background(), "acme/", 100)
	if err != nil {
		t.Fatalf("ListAccessibleRepos: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("search = %v, want three unique repositories", fullNames(got))
	}
}

func TestSearchAccessibleRepos_PageErrorFailsAndCachesNothing(t *testing.T) {
	var failNext atomic.Bool
	failNext.Store(true)
	client := &inventoryClient{pageFn: func(page int) ([]GitHubRepo, error) {
		if page == 2 && failNext.Load() {
			return nil, errors.New("github: 502 bad gateway")
		}
		if page == 1 {
			return []GitHubRepo{searchRepo("acme/target", 1)}, nil
		}
		return []GitHubRepo{}, nil
	}}
	svc := newInventoryTestService(client)

	if _, err := svc.ListAccessibleRepos(context.Background(), "acme/target", 50); err == nil {
		t.Fatal("first search: want the page error, got nil")
	}
	failNext.Store(false)
	got, err := svc.ListAccessibleRepos(context.Background(), "acme/target", 50)
	if err != nil {
		t.Fatalf("second search: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("second search = %v, want the match after the failure was not cached", fullNames(got))
	}
}

func TestSearchAccessibleRepos_ConcurrentSearchesShareOneRead(t *testing.T) {
	client := &inventoryClient{all: quietAndNoisyRepos()}
	svc := newInventoryTestService(client)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svc.ListAccessibleRepos(context.Background(), "acme/service-0", 50)
		}()
	}
	wg.Wait()
	if _, err := svc.ListAccessibleRepos(context.Background(), "quiet", 50); err != nil {
		t.Fatalf("follow-up search: %v", err)
	}
	// 250 repositories are pages 1 to 3; page 4 is the empty page that ends
	// the read. Concurrent and later searches reuse that single read.
	if got := client.pageCalls.Load(); got != 4 {
		t.Fatalf("paged calls = %d, want 4 for one shared inventory read", got)
	}
}

func TestSearchAccessibleRepos_RefreshRereadsInventory(t *testing.T) {
	client := &inventoryClient{all: quietAndNoisyRepos()}
	svc := newInventoryTestService(client)
	ctx := context.Background()

	if _, err := svc.accessibleReposCandidates(ctx, client, "scope", "quiet", false); err != nil {
		t.Fatalf("first read: %v", err)
	}
	first := client.pageCalls.Load()
	if _, err := svc.accessibleReposCandidates(ctx, client, "scope", "quiet", true); err != nil {
		t.Fatalf("refresh read: %v", err)
	}
	if got := client.pageCalls.Load() - first; got != 4 {
		t.Fatalf("refresh issued %d paged calls, want a fresh read of 4", got)
	}
}

func repoRange(prefix string, n int) []GitHubRepo {
	repos := make([]GitHubRepo, 0, n)
	for i := range n {
		repos = append(repos, searchRepo(fmt.Sprintf("%s-%03d", prefix, i), i+10))
	}
	return repos
}

func fullNames(repos []GitHubRepo) []string {
	names := make([]string, 0, len(repos))
	for _, r := range repos {
		names = append(names, r.FullName)
	}
	return names
}

// TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility checks that the
// picker search keeps the saved scope and automation visibility before it
// truncates. Above 100 newer matches are outside the saved scope or hidden from
// automation, so a truncate-first search would return none of the allowed match.
func TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility(t *testing.T) {
	personal := map[string]GitHubRepo{"acme/quiet-allowed": testGitHubRepo("acme", "quiet-allowed")}
	automation := map[string]GitHubRepo{"acme/quiet-allowed": testGitHubRepo("acme", "quiet-allowed")}
	for i := range 120 {
		hidden := testGitHubRepo("acme", fmt.Sprintf("quiet-hidden-%03d", i))
		personal[hidden.FullName] = hidden
	}
	for i := range 5 {
		outOfScope := testGitHubRepo("acme", fmt.Sprintf("quiet-scoped-%03d", i))
		personal[outOfScope.FullName] = outOfScope
		automation[outOfScope.FullName] = outOfScope
	}
	service := personalBoundaryTestServiceWithClients(t, automation, personal, nil, nil, false)
	ctx := context.Background()
	if err := service.store.UpsertWorkspaceSettings(ctx, &WorkspaceSettings{
		WorkspaceID:    "workspace-1",
		RepoScopeMode:  RepoScopeModeRepos,
		RepoScopeRepos: []RepoFilter{{Owner: "acme", Name: "quiet-allowed"}},
	}); err != nil {
		t.Fatalf("set restricted workspace scope: %v", err)
	}

	picker, err := service.ListAccessibleReposForWorkspace(ctx, "workspace-1", "user-1", "quiet", 50, false)
	if err != nil {
		t.Fatalf("ListAccessibleReposForWorkspace: %v", err)
	}
	if len(picker) != 1 || picker[0].FullName != "acme/quiet-allowed" {
		t.Fatalf("picker search = %v, want only the saved-scope repository", fullNames(picker))
	}

	editor, err := service.ListScopeEditorReposForWorkspace(ctx, "workspace-1", "user-1", "quiet", 100, false)
	if err != nil {
		t.Fatalf("ListScopeEditorReposForWorkspace: %v", err)
	}
	got := repositorySet(editor)
	if _, ok := got["acme/quiet-scoped-000"]; !ok {
		t.Errorf("scope-editor search = %v, want repositories outside the saved scope", fullNames(editor))
	}
	for name := range got {
		if strings.HasPrefix(name, "acme/quiet-hidden-") {
			t.Errorf("scope-editor search returned %q, which automation cannot see", name)
		}
	}
}

// blockingInventoryClient holds its first paged read until release is closed,
// so a test can clear the caches while that inventory read is in flight.
type blockingInventoryClient struct {
	inventoryClient
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (c *blockingInventoryClient) ListAccessibleReposPage(ctx context.Context, page int) ([]GitHubRepo, error) {
	c.once.Do(func() {
		close(c.started)
		<-c.release
	})
	return c.inventoryClient.ListAccessibleReposPage(ctx, page)
}

// TestSearchAccessibleRepos_ClearDuringReadDropsInventory covers a credential
// change while the inventory is read: the stale read must not be cached, so the
// next search reads the inventory again.
func TestSearchAccessibleRepos_ClearDuringReadDropsInventory(t *testing.T) {
	client := &blockingInventoryClient{
		inventoryClient: inventoryClient{all: quietAndNoisyRepos()},
		started:         make(chan struct{}),
		release:         make(chan struct{}),
	}
	svc := newInventoryTestService(client)

	done := make(chan error, 1)
	go func() {
		_, err := svc.ListAccessibleRepos(context.Background(), "quiet", 50)
		done <- err
	}()
	<-client.started
	svc.ClearAccessibleReposCaches()
	close(client.release)
	if err := <-done; err != nil {
		t.Fatalf("search during clear: %v", err)
	}

	before := client.pageCalls.Load()
	repos, err := svc.ListAccessibleRepos(context.Background(), "quiet", 50)
	if err != nil {
		t.Fatalf("search after clear: %v", err)
	}
	if client.pageCalls.Load() == before {
		t.Fatal("search after clear reused the inventory read that the clear should have dropped")
	}
	found := false
	for _, repo := range repos {
		found = found || repo.FullName == "acme/quiet-archive"
	}
	if !found {
		t.Fatalf("quiet repository missing after clear: %v", repos)
	}
}

func TestSearchAccessibleRepos_NoMatchesReturnsNonNilEmptySlice(t *testing.T) {
	svc := newInventoryTestService(&inventoryClient{all: quietAndNoisyRepos()})

	got, err := svc.ListAccessibleRepos(context.Background(), "no-such-repository-zzz", 50)
	if err != nil {
		t.Fatalf("ListAccessibleRepos: %v", err)
	}
	if got == nil {
		t.Fatal("search with no matches returned nil slice, want non-nil empty slice for JSON []")
	}
	if len(got) != 0 {
		t.Fatalf("search with no matches = %v, want empty slice", fullNames(got))
	}
}
