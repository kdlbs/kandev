---
created: 2026-12-25
status: done
requirements:
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002
system_design:
  - ../../specs/integrations/system-design/remote-repository-search.md
legacy_specs: []
---

# Implementation Plan: Remote Repository Search

## Overview

Make repository pickers search GitHub and GitLab when the user types, instead of
filtering only the 100 most recently active repositories
([issue #6114](https://github.com/kdlbs/kandev/issues/6114)). The two backend
searches come first because the picker depends on their results. The shared
picker hook follows, and one browser journey then covers both providers.

### Confirmed root cause

- `loadBuiltInRepositories` in `remote-repository-sources.ts` loads one page of
  100 per provider and never passes the search text. `useRemoteRepositories`
  then filters that page in memory.
- GitLab: `searchProjects` and its endpoint exist but have no UI caller. The
  endpoint also omits `search_namespaces`, so `group/project` finds nothing, and
  caps results at 50 in creation order.
- GitHub: `ListAccessibleRepos` accepts a query, but filters only the same capped
  page. Passing `q` from the UI would not fix GitHub, contrary to the issue's
  suggestion.
- In **All sources**, `UnifiedChoiceList` prints "No repositories found." below a
  provider error, because it is not told about that error.

## Scope

### In scope

- Complete GitHub and GitLab search behind the existing endpoints.
- Search, progress, failure and stale-response handling in the shared hook and
  its three result lists.
- Mock support, desktop and phone browser coverage, and the public picker guide.

### Out of scope

- Plugin provider search, result pagination, description matching, and changes to
  access or scope rules.
- Publication is deferred to the assigned PR step.

## Technical approach

- **GitHub** (`apps/backend/internal/github`): replace the query parameter of
  `Client.ListAccessibleRepos` with a new `ListAccessibleReposPage`. The service
  reads pages four at a time into a cached inventory and filters after the scope
  and visibility checks. A sequential read is not enough: measured pages took 1.0
  to 1.9 seconds, so 2,000 repositories would take 20 to 38 seconds. GitHub's
  repository search cannot express accessible repositories and tokenizes names.
- **GitLab** (`apps/backend/internal/gitlab`): add `search_namespaces=true` and
  `order_by=similarity` to the existing request and raise the handler limit to
  100.
- **Web**: add `useBuiltInRepositorySearch` beside the recent-list source and
  merge both in `useRemoteRepositories`. Keeping the recent list separate makes
  clearing the input immediate and keeps matches usable when a search fails.

This adds no endpoint, dependency, setting or copy.

| Provider and transport | Identity | Search behavior | Evidence | Fallback |
| --- | --- | --- | --- | --- |
| GitHub, token | Personal or shared token | Paged `/user/repos` inventory | `pat_client_test.go` | Error; recent list stays |
| GitHub, App | Installation token | Paged `/installation/repositories` | `pat_client_test.go` | Error; recent list stays |
| GitHub, `gh` CLI | CLI account | Paged `/user/repos` through `gh api` | `gh_client_commands_test.go` | Error; recent list stays |
| GitLab, token | Workspace token | `/projects` search | `pat_client_search_actions_test.go` | Error on 14.0 and earlier; recent list stays |
| Plugin | Plugin-defined | Unchanged | Existing hook tests | Existing provider error |

## ASCII UI preview

`UI-01: Search beyond the recent list` opens from **New Task**, **Add
repository**, and `UI-02: Search failure` is its error state. Current behavior for a quiet project:

```text
[ billing-archive            ] [All sources v] [Sort] [Refresh]
No repositories found.
```

Proposed, desktop popover:

```text
Searching                          Found
[ billing-archive ] [All v] [R*]   [ billing-archive ] [All v] [R]
billing-archive-notes     Local    acme/billing-archive     GitLab
(o) Loading repositories...        billing-archive-notes     Local

UI-02: Search failure              Settled without a match
[ billing-archive ] [All v] [R]    [ zzz ]             [All v] [R]
Could not load ...       [Retry]   No repositories found.
billing-archive-notes     Local
```

Phone, existing full-height sheet:

```text
+--------------------------------+
| Add repository             [x] |
| [ billing-archive            ] |  fixed
| [All sources v] [Sort] [R]     |  fixed
|--------------------------------|
| acme/billing-archive   GitLab  |  scrolls, rows at least 44px
| billing-archive-notes   Local  |
| (o) Loading repositories...    |
+--------------------------------+
```

Required: the loading row follows any matches, the error precedes them, and the
empty message appears only after every search settled without an error. Control
order, spacing and wording are illustrative and stay as they are today. UI-01
covers AC 001.1 to 001.5, 002.1, 002.2 and 002.5. UI-02 covers AC 002.3.

## Tests

Full criterion IDs start with `AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-`.

| Criteria | Evidence |
| --- | --- |
| 001.1, 001.3, 001.5, 002.5 GitHub | `service_accessible_repos_test.go`: `TestSearchAccessibleRepos_*`; `service_routing_test.go`: `TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility` |
| 001.1, 001.3 GitLab | `pat_client_search_actions_test.go`: `TestPATClientSearchProjectsMatchesNamespacesByRelevance` |
| 001.2 | `task-create-dialog-repository-picker-ranking.test.ts` and `use-remote-repositories-search.test.tsx` |
| 001.4, 001.5, 002.1 to 002.5 | `use-remote-repositories-search.test.tsx` |
| 002.1, 002.3 rendering | `task-create-dialog-repository-picker.test.tsx`, `remote-repository-picker.test.tsx` |

The regression that must fail first is "finds a repository outside the recent
list" in `use-remote-repositories-search.test.tsx`. Its backend counterpart is
`TestSearchAccessibleRepos_FindsRepoBeyondFirstPage`.

## E2E tests

`tests/task/remote-repository-search.spec.ts` (`chromium`) and
`tests/task/mobile-remote-repository-search.spec.ts` (`mobile-chrome`) seed more
than 100 recent repositories and one quiet repository per provider. They cover
AC 001.1, 001.4, 002.1 and 002.3, and submit a task with the found repository.

## Work orders

- [x] [Task 01: Search every accessible GitHub repository](task-01-github-search.md)
- [x] [Task 02: Search GitLab projects by path and relevance](task-02-gitlab-search.md)
- [x] [Task 03: Search providers from the repository picker](task-03-picker-search.md)
- [x] [Task 04: Verify remote search on desktop and phone](task-04-search-journey.md)

## Verification results

Each task records its own Results and one attempt per scenario. Attempt 1 is kept
unchanged. Attempt 2 is the review-fix pass on commit 53e9dccbfb with the uncommitted
changes; logs and captures are in `~/.cache/kdev-control/runs/remote-repository-search/review-fixes/`.

- Tasks 01 to 03 exact verification commands (`go test -race` and `go test`, `go vet`,
  `vitest`, `typecheck`, `lint`, `git diff --check`): all exit 0 (`review-fixes/verify-exit.txt`).
- Task 04 exact verification commands (`pnpm install`, desktop and phone `pnpm e2e:run`
  projects with 3 of 3 passing each, `list-docs validate`, `lint-spec-files --all`,
  `git diff --check`): all exit 0 (`review-fixes/verify-t04-exit.txt`).
- Review fixes F1 to F5 (web hook) were each observed failing before the fix and pass after.
  F6 (backend refresh) failed with 8 paged calls where 4 were expected, and passes after.
- The failed-search E2E journey asserts exactly two GitLab searches; it passes on both projects.
- Attempt 1 evidence (kept): the four PickerList state breaks and the clear-during-read
  mutation were verified in the earlier pass (`t03-mutation-*.log`, `t01-mutation-clear-noop.log`).
- The package handoff check output is recorded in the final report of this pass.

Attempt 3 (final pass, uncommitted working tree on 53e9dccbfb). The wider web run
found an obsolete chip test, "does NOT render the spinner once repos have loaded". It
asserted the pre-change behavior. The test is rewritten to the loading-row contract
(AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1): the option is present and
selectable, and the loading row follows it. The GitHub refresh special case and its refresh test were removed because
`credentialCacheScope` already includes the credential purpose, so personal and
automation scopes never collide and the branch was unreachable.
Task 03 and task 04 inputs now include the chip test; task 01 and task 04 no longer
list the removed refresh test.

- Exact verification commands: task 01 race test, vet and `git diff --check` exit 0
  (43 top-level tests pass); task 03 vitest (17 files, 176 tests), typecheck, lint and
  diff check exit 0; task 04 desktop and phone E2E 3 passed each, `list-docs validate`,
  `lint-spec-files --all` and diff check exit 0.
- Extra runs: wider web vitest set 216 files and 2059 tests pass; `go test -tags fts5
  ./internal/github ./internal/gitlab` passes (2483 top-level PASS, 0 FAIL, Postgres-gated
  tests skipped).
- The first desktop E2E run stopped at the build disk preflight (`/tmp` had 1.8 GiB free,
  4 GiB required). The rerun set `TMPDIR` and `GOTMPDIR` to `~/.cache/kdev-control/tmp`.
  No files under `/tmp` were removed.
- Task 02 was not stale and was not rerun.
- Captures were retaken with `REMOTE_REPOSITORY_SEARCH_CAPTURE_DIR` and opened:
  `final/captures/` holds 10 PNGs for desktop and phone search states and failure.


## Risks

- The first GitHub search on a large account waits for the inventory. Four
  concurrent pages should take about 6 to 12 seconds for 2,000 repositories; the
  loading row covers the wait and later searches use the cache.
- Accounts too large for the 60-second deadline get a search error. Pasting a URL
  still works.
- The five-minute inventory can miss a repository created moments ago. Refresh
  reads it again.
- GitLab 14.0 and earlier reject `order_by=similarity`.
- Every picker using `useRemoteRepositories` gains search, including the scope
  editor, sidebar repository rules and agent projects.
