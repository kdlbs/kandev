package github

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
)

// Repo-list defaults for the list-accessible-repos endpoint.
//
// The default of 50 mirrors the autocomplete pickers in the web UI; the cap
// of 100 matches GitHub's per_page maximum and the frontend picker's own cap.
const (
	defaultAccessibleReposLimit = 50
	maxAccessibleReposLimit     = 100
)

// accessibleReposFetchTimeout bounds the single GET /user/repos fetch of the
// recent list. It matches the gh CLI's default 30s timeout. The fetch runs
// under a detached context so this deadline, not a caller's request
// cancellation, is what stops the work.
const accessibleReposFetchTimeout = 30 * time.Second

// Text search reads the complete accessible inventory. The inventory is read
// accessibleRepoInventoryBatch pages at a time, stops after a batch that
// contains an empty page, is bounded by accessibleRepoInventoryTimeout, and is
// cached for accessibleRepoInventoryTTL under one key that excludes the query.
const (
	accessibleRepoInventoryBatch   = 4
	accessibleRepoInventoryTimeout = 60 * time.Second
	accessibleRepoInventoryTTL     = 5 * time.Minute
	accessibleRepoInventoryKey     = "inventory"
)

// clampAccessibleReposLimit normalises caller-supplied limit values: <=0 falls
// back to the default, anything above the cap is clamped down. Mirrors the
// existing clampRepoSearchLimit shape so callers see consistent behaviour
// between this endpoint and the autocomplete /repos/search endpoint.
func clampAccessibleReposLimit(limit int) int {
	if limit <= 0 {
		return defaultAccessibleReposLimit
	}
	if limit > maxAccessibleReposLimit {
		return maxAccessibleReposLimit
	}
	return limit
}

// ListAccessibleRepos returns the repos the authenticated user can access,
// filtered by query and bounded by limit. An empty query returns the recent
// list: the most recently pushed repositories of a single page. A non-empty
// query searches the complete accessible inventory; the match, relevance order
// and truncation are described on listWorkspaceAccessibleRepos.
//
// Returns ErrNoClient (untouched) when GitHub is not configured / not
// authenticated; the HTTP handler maps that to 503 with the
// `github_not_configured` code. Any other error is returned to the caller and
// NOT cached, so the next call retries.
func (s *Service) ListAccessibleRepos(ctx context.Context, query string, limit int) ([]GitHubRepo, error) {
	if s.client == nil {
		return nil, ErrNoClient
	}
	repos, err := s.accessibleReposCandidates(ctx, s.client, "legacy", query, false)
	if err != nil {
		return nil, err
	}
	return rankAccessibleRepoMatches(repos, query, limit), nil
}

// ListAccessibleReposForWorkspace returns the personal identity's repositories
// intersected with both the workspace boundary and automation visibility.
// refresh skips cached GitHub lists and replaces them with the fresh result.
func (s *Service) ListAccessibleReposForWorkspace(
	ctx context.Context, workspaceID, userID, query string, limit int, refresh bool,
) ([]GitHubRepo, error) {
	return s.listWorkspaceAccessibleRepos(ctx, workspaceID, userID, query, limit, refresh, true)
}

// ListScopeEditorReposForWorkspace returns repositories visible to both the
// personal and automation identities without applying the saved workspace
// scope. Only scope editing should use this discovery list; workspace
// consumers must use ListAccessibleReposForWorkspace.
func (s *Service) ListScopeEditorReposForWorkspace(
	ctx context.Context, workspaceID, userID, query string, limit int, refresh bool,
) ([]GitHubRepo, error) {
	return s.listWorkspaceAccessibleRepos(ctx, workspaceID, userID, query, limit, refresh, false)
}

// listWorkspaceAccessibleRepos keeps only repositories that pass the saved
// scope (when enforced) and automation visibility, then ranks and truncates.
// Truncation happens last so that a match is never dropped because newer
// repositories outside the scope or visibility fill the limit.
func (s *Service) listWorkspaceAccessibleRepos(
	ctx context.Context, workspaceID, userID, query string, limit int, refresh, enforceScope bool,
) ([]GitHubRepo, error) {
	personal, err := s.resolvePersonalReadClient(ctx, workspaceID, userID, "", "")
	if err != nil {
		return nil, err
	}
	var settings *WorkspaceSettings
	if enforceScope {
		settings, err = s.GetWorkspaceSettings(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
	}
	repos, err := s.accessibleReposCandidates(ctx, personal.Client, personal.CacheScope, query, refresh)
	if err != nil {
		return nil, err
	}
	automationRepos, err := s.listAutomationAccessibleRepos(ctx, workspaceID, query, refresh)
	if err != nil {
		return nil, err
	}
	automationVisible := repositorySet(automationRepos)
	filtered := make([]GitHubRepo, 0, len(repos))
	for _, repo := range repos {
		if (!enforceScope || repositoryInWorkspaceScope(settings, repo.Owner, repo.Name)) &&
			repositorySetContains(automationVisible, repo.Owner, repo.Name) {
			repo.GitHubHost = personal.host().String()
			repo.HTMLURL = personal.host().WebURL() + "/" + repo.Owner + "/" + repo.Name
			filtered = append(filtered, repo)
		}
	}
	if err := s.requireCurrentHost(ctx, workspaceID, personal); err != nil {
		return nil, err
	}
	return rankAccessibleRepoMatches(filtered, query, limit), nil
}

// listAutomationAccessibleRepos returns the automation identity's candidates
// for query, before any workspace filter.
func (s *Service) listAutomationAccessibleRepos(
	ctx context.Context,
	workspaceID, query string,
	refresh bool,
) ([]GitHubRepo, error) {
	resolved, err := s.resolveAutomationClient(ctx, workspaceID, "", "")
	if err != nil {
		return nil, err
	}
	return s.accessibleReposCandidates(ctx, resolved.Client, resolved.CacheScope, query, refresh)
}

// accessibleReposCandidates returns every repository the client may show for
// query, before any workspace filter and before truncation. An empty query
// yields the recent list; a non-empty query yields the matching repositories of
// the complete inventory, unordered and untruncated.
func (s *Service) accessibleReposCandidates(
	ctx context.Context, client Client, cacheScope, query string, refresh bool,
) ([]GitHubRepo, error) {
	if strings.TrimSpace(query) == "" {
		return s.listRecentAccessibleRepos(ctx, client, cacheScope, maxAccessibleReposLimit, refresh)
	}
	inventory, err := s.accessibleRepoInventory(ctx, client, cacheScope, refresh)
	if err != nil {
		return nil, err
	}
	return filterReposByQuery(inventory, strings.TrimSpace(query)), nil
}

func repositorySet(repos []GitHubRepo) map[string]struct{} {
	set := make(map[string]struct{}, len(repos))
	for _, repo := range repos {
		set[strings.ToLower(strings.TrimSpace(repo.Owner)+"/"+strings.TrimSpace(repo.Name))] = struct{}{}
	}
	return set
}

func repositorySetContains(set map[string]struct{}, owner, repo string) bool {
	_, ok := set[strings.ToLower(strings.TrimSpace(owner)+"/"+strings.TrimSpace(repo))]
	return ok
}

// listRecentAccessibleRepos returns the single-page recent list, cached per
// (scope, limit). Its cache entry is shared, so callers must not modify it.
func (s *Service) listRecentAccessibleRepos(
	ctx context.Context, client Client, cacheScope string, limit int, refresh bool,
) ([]GitHubRepo, error) {
	limit = clampAccessibleReposLimit(limit)
	key := scopedCacheKey(cacheScope, accessibleReposCacheKey("", limit))
	if !refresh {
		if v, ok := s.accessibleReposCache.get(key); ok {
			return v.([]GitHubRepo), nil
		}
	}
	// Snapshot the cache generation BEFORE the fetch. If a clear() runs while
	// this fetch is in flight (token swap via ConfigureToken/ClearToken, or the
	// e2e mock toggle), the generation bumps and the post-fetch write is
	// dropped — otherwise a fetch that started under the previous user/token
	// could write that user's stale repos back into the just-cleared cache.
	gen := s.accessibleReposCache.generation()
	// Detach from the caller's request context so a client-side abort can't
	// cancel (and SIGKILL) the shared fetch; bound it with our own timeout.
	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), accessibleReposFetchTimeout)
	defer cancel()
	repos, err := client.ListAccessibleRepos(fetchCtx, limit)
	if err != nil {
		return nil, err
	}
	sortReposByPushedAt(repos)
	if len(repos) > limit {
		repos = repos[:limit]
	}
	s.accessibleReposCache.setIfCurrentGeneration(key, repos, gen)
	return repos, nil
}

// accessibleRepoInventory returns the complete accessible inventory for
// cacheScope, reading it once per accessibleRepoInventoryTTL. Concurrent
// callers share one read through the cache's singleflight. refresh invalidates
// the entry first. Errors are not cached.
func (s *Service) accessibleRepoInventory(
	ctx context.Context, client Client, cacheScope string, refresh bool,
) ([]GitHubRepo, error) {
	key := scopedCacheKey(cacheScope, accessibleRepoInventoryKey)
	if refresh {
		s.accessibleReposCache.invalidateKey(key)
	}
	v, err := s.accessibleReposCache.doOrFetchWithTTL(key, func() (any, error) {
		return readAccessibleRepoInventory(ctx, client)
	}, func(any) time.Duration { return accessibleRepoInventoryTTL })
	if err != nil {
		return nil, err
	}
	return v.([]GitHubRepo), nil
}

// readAccessibleRepoInventory reads every page of the inventory under a
// detached deadline. It fails if any page fails, so a partial inventory is never
// returned as complete.
func readAccessibleRepoInventory(ctx context.Context, client Client) ([]GitHubRepo, error) {
	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), accessibleRepoInventoryTimeout)
	defer cancel()
	var all []GitHubRepo
	for first := 1; ; first += accessibleRepoInventoryBatch {
		pages, err := fetchAccessibleRepoPages(fetchCtx, client, first, accessibleRepoInventoryBatch)
		if err != nil {
			return nil, err
		}
		ended := false
		for _, page := range pages {
			all = append(all, page...)
			ended = ended || len(page) == 0
		}
		if ended {
			return dedupeReposByFullName(all), nil
		}
	}
}

// fetchAccessibleRepoPages reads count consecutive pages starting at first
// concurrently and returns them in page order.
func fetchAccessibleRepoPages(ctx context.Context, client Client, first, count int) ([][]GitHubRepo, error) {
	pages := make([][]GitHubRepo, count)
	g, gctx := errgroup.WithContext(ctx)
	for i := range count {
		g.Go(func() error {
			repos, err := client.ListAccessibleReposPage(gctx, first+i)
			if err != nil {
				return err
			}
			pages[i] = repos
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return pages, nil
}

// dedupeReposByFullName keeps the first occurrence of each full name, in order.
func dedupeReposByFullName(repos []GitHubRepo) []GitHubRepo {
	seen := make(map[string]struct{}, len(repos))
	unique := make([]GitHubRepo, 0, len(repos))
	for _, repo := range repos {
		if _, ok := seen[repo.FullName]; ok {
			continue
		}
		seen[repo.FullName] = struct{}{}
		unique = append(unique, repo)
	}
	return unique
}

// rankAccessibleRepoMatches orders matches for query and then truncates to the
// clamped limit. An empty query keeps the input order. The input is not
// modified in place, because it may be a shared cache entry; callers pass a
// slice they own or a slice that was already copied by filtering.
func rankAccessibleRepoMatches(repos []GitHubRepo, query string, limit int) []GitHubRepo {
	limit = clampAccessibleReposLimit(limit)
	if len(repos) == 0 {
		return []GitHubRepo{}
	}
	if needle := strings.ToLower(strings.TrimSpace(query)); needle != "" {
		repos = append([]GitHubRepo(nil), repos...)
		sortReposByRelevance(repos, needle)
	}
	if len(repos) > limit {
		repos = repos[:limit]
	}
	return repos
}

// sortReposByRelevance orders exact name or path matches first, then prefix
// matches, then other substring matches. Within each group the most recently
// pushed repository comes first.
func sortReposByRelevance(repos []GitHubRepo, needle string) {
	sort.SliceStable(repos, func(i, j int) bool {
		ti, tj := matchTier(repos[i], needle), matchTier(repos[j], needle)
		if ti != tj {
			return ti < tj
		}
		return repoIsNewer(repos[i], repos[j])
	})
}

// matchTier is 0 for an exact name or path match, 1 for a prefix match and 2
// for any other substring match. needle is lower case.
func matchTier(repo GitHubRepo, needle string) int {
	full := strings.ToLower(repo.FullName)
	name := strings.ToLower(repo.Name)
	switch {
	case full == needle || name == needle:
		return 0
	case strings.HasPrefix(full, needle) || strings.HasPrefix(name, needle):
		return 1
	default:
		return 2
	}
}

// accessibleReposCacheKey composes a cache key with length-prefixed string
// fields so a user-supplied query containing the separator can't collide with
// another key.
func accessibleReposCacheKey(query string, limit int) string {
	return fmt.Sprintf("%d:%s|%d", len(query), query, limit)
}

// ClearAccessibleReposCaches drops every cached entry from the accessible-repos
// cache. Used by the e2e mock controller so flipping the mock's "repos
// unavailable" toggle takes effect immediately instead of waiting for the TTL
// on a prior cached success to expire, and by ConfigureToken / ClearToken so an
// auth change invalidates the user-scoped cache synchronously.
//
// Nil-guards the cache because tests construct Service literals without going
// through NewService (so the cache stays nil).
func (s *Service) ClearAccessibleReposCaches() {
	if s.accessibleReposCache != nil {
		s.accessibleReposCache.clear()
	}
}

// sortReposByPushedAt sorts repos in place, most recently pushed first. See
// repoIsNewer for the tie and nil rules.
func sortReposByPushedAt(repos []GitHubRepo) {
	sort.SliceStable(repos, func(i, j int) bool {
		return repoIsNewer(repos[i], repos[j])
	})
}

// repoIsNewer reports whether a sorts before b in recency order: a later
// pushed_at first, a nil PushedAt last, and full_name as the tie breaker.
func repoIsNewer(a, b GitHubRepo) bool {
	switch {
	case a.PushedAt == nil && b.PushedAt == nil:
		return a.FullName < b.FullName
	case a.PushedAt == nil:
		return false
	case b.PushedAt == nil:
		return true
	}
	if !a.PushedAt.Equal(*b.PushedAt) {
		return a.PushedAt.After(*b.PushedAt)
	}
	return a.FullName < b.FullName
}

// pageOfRepos returns the 1-based page of maxAccessibleReposLimit repositories
// from repos in slice order, and an empty slice past the end, like the paged
// GitHub endpoints.
func pageOfRepos(repos []GitHubRepo, page int) []GitHubRepo {
	start := (page - 1) * maxAccessibleReposLimit
	if page < 1 || start >= len(repos) {
		return []GitHubRepo{}
	}
	end := min(start+maxAccessibleReposLimit, len(repos))
	return append([]GitHubRepo(nil), repos[start:end]...)
}
