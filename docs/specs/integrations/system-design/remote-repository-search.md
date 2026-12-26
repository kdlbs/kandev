---
status: draft
system: integrations
requirements:
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002
---

# Remote Repository Search System Design

## Purpose and boundaries

Integrations owns how repository pickers find GitHub and GitLab repositories
beyond the recent list. The shared entry point is `useRemoteRepositories`, so
every picker built on it gets the same behavior. Ranking stays in the task
system's `rankRepositoryPickerChoices`. Plugin providers keep their own search
through `listRepositories({ query })`.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001` | [GitLab search](#gitlab-search); [GitHub search](#github-search); [Picker source](#picker-source) |
| `REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002` | [Picker source](#picker-source); [Result states](#result-states); [Failure and recovery](#failure-and-recovery) |

## Components and responsibilities

### GitLab search

`PATClient.SearchProjects` backs `GET /api/v1/gitlab/projects/search`. For a
non-empty query it requests one page:

```text
/projects?membership=true&simple=true&per_page=<limit>
  &search=<query>&search_namespaces=true&order_by=similarity
```

- `search_namespaces` makes GitLab match the full route, so `group/project`
  works. Without it GitLab matches only the project's own path and name.
- `similarity` puts the closest names first. GitLab allows it only together with
  a search of the user's own memberships, which this request always is.
- The limit is clamped to 1 through 100. The HTTP handler asks for 100.

GitLab matches text shorter than three characters exactly rather than as a
substring. An empty query keeps its current request.

### GitHub search

GitHub has no endpoint that searches exactly the repositories an identity can
access. `/search/repositories` tokenizes names, cannot express collaborator
access, and has a quota of 30 requests per minute. `GET /user/repos` and
`GET /installation/repositories` are complete but cannot filter. Kandev
therefore reads the complete inventory once and filters it in memory.

- `Client.ListAccessibleReposPage(ctx, page)` returns one page of 100. Personal
  tokens and the `gh` CLI read `/user/repos` with `sort=full_name`, so a push
  during the read cannot move a repository between pages. Installation tokens
  read `/installation/repositories`.
- `Service.accessibleRepoInventory` reads pages in batches of four concurrent
  requests, joins them in page order and removes duplicates by full name. It
  stops after a batch that contains an empty page. A short page does not end the
  read, because GitHub can omit items from a page.
- One 60-second deadline covers the read. It is detached from the caller's
  request, like the recent list. Any page error fails the whole read.
- The inventory is cached for five minutes in `accessibleReposCache` under the
  credential's cache scope. The key excludes the query, so further typing uses
  memory. `doOrFetchWithTTL` lets concurrent searches share one read, and the
  existing cache clear on credential changes also covers it.

With a query, `listWorkspaceAccessibleRepos` takes the personal and automation
inventories, applies the existing visibility intersection and scope filter,
matches the query against the full name, and only then truncates to the limit.
Matches are ordered exact name or path, then prefix, then other substrings, each
group by most recent push. With no query it keeps the single-page recent list
and its 60-second cache.

`Client.ListAccessibleRepos` loses its `query` parameter. It filtered only the
capped page, which is what made the parameter look like a search.

### Picker source

`useRemoteRepositories` keeps `useBuiltInRepositorySource` for the recent list
and adds `useBuiltInRepositorySearch` beside it:

- It takes the existing 250 ms debounced query. It does nothing when the trimmed
  query is empty or `matchesURL` accepts it.
- It calls `searchProjects` for GitLab, and `fetchAccessibleRepos` or
  `fetchGitHubScopeEditorRepos` with `q` for GitHub, following the picker's
  provider restriction and `githubRepositorySource`.
- Each effect run owns an `AbortController` and drops results after cleanup. The
  backend GitHub inventory read continues for the next search.
- A refresh version change repeats an active search. GitHub then receives
  `refresh=true`, which invalidates the inventory key before the read.

The hook merges search results ahead of recent-list entries and removes
duplicates by `remoteRepositorySelectionIdentity`. The recent list stays loaded,
so clearing the input needs no request.

`RemoteRepository` gains an optional `displayName`, set from the GitLab project
name. The hook's text filter, `remoteRelevance` and the repository-rule catalog
accept it as a match. In picker ranking it belongs to the lowest tier, with URL
and host matches, so path matches stay first.

### Result states

The hook reports `loading` while the live query differs from the debounced query
or a search is in flight. `sourceErrors` holds at most one error per provider;
a search error takes precedence over a recent-list error.

`UnifiedChoiceList`, `RemoteChoiceList` and `PickerList` follow the same rules:

| State | Rendering |
| --- | --- |
| Loading, no matches | Loading row |
| Loading, some matches | Matches, then loading row |
| Failed | Error, then any matches |
| Settled, no match, no error | "No repositories found." |

In **All sources** the per-provider errors stay above the list, and the list
receives whether one is present so that it can omit the empty message. The error
offers the existing **Retry** action; `RemoteRepositoryPickerPanel` keeps its
refresh control for this. No new copy or layout is needed, and desktop popovers
and phone sheets share these components.

## Data and contracts

- `GET /api/v1/github/repos` and
  `GET /api/v1/github/workspace-settings/repositories`: `q` now searches every
  eligible repository. Parameters and response shape are unchanged.
- `GET /api/v1/gitlab/projects/search`: returns up to 100 instead of 50 projects,
  closest match first. The shape is unchanged.

## Control flow

```text
type -> filter loaded repositories at once, show loading
  -> 250 ms pause -> search each eligible provider
     GitLab: one provider request
     GitHub: cached inventory, or a paged read on a miss
  -> merge -> rank -> render matches, empty message or error
```

## Failure and recovery

A provider failure affects only that provider's search. Kandev never presents a
partial GitHub inventory as complete: rate limiting, a failed page or the
deadline returns an error, and errors are not cached. Four concurrent requests
keep the read within GitHub's secondary limits. A 2,000-repository account needs
about 24 core requests per cached read, or twice that when personal and
automation identities differ.

GitLab releases before `order_by=similarity` existed (14.0 and earlier) reject
the request, which appears as a search error. The recent list still works.

## Persistence

None. Inventories are held in memory and are lost on restart.

## Security

Searches use the same personal and automation identities, scope checks and host
checks as the recent list. Filtering happens before truncation and before the
response, so names outside the caller's eligibility are never returned. Cache
entries stay separated by credential scope.

## Observability

Provider calls use the existing request, rate-limit and error reporting.
Repository names and search text are not added to logs or metric labels.

## Related contracts

- [GitHub repository picker](github-repository-picker.md)
- [GitHub rate-limit coordination](github-rate-limit-coordination.md)
- [Repository picker ranking](../../tasks/system-design/repository-picker-ranking.md)
