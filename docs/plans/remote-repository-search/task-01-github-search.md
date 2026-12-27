---
id: "01-github-search"
specification_version: 1
title: "Search every accessible GitHub repository"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002
acceptance_criteria:
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.3
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.5
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.5
system_design:
  - ../../specs/integrations/system-design/remote-repository-search.md
---

# Task 01: Search every accessible GitHub repository

## Summary

Make `q` on both GitHub repository-list endpoints search every eligible
repository. The service filters a cached complete inventory instead of the first
page of 100.

## In scope

- `Client.ListAccessibleReposPage(ctx, page int) ([]GitHubRepo, error)` for the
  token, installation, `gh`, mock and no-op clients.
- Removing `query` from `Client.ListAccessibleRepos` and updating its stubs.
- The batched, deduplicated and cached inventory, refresh, relevance order, and
  truncation after scope and visibility filtering.
- Mock lists ordered by most recent push, so a quiet repository falls outside
  the recent list.

## Out of scope

- The recent list's request, cache time and response.
- `/api/v1/github/repos/search`, which has no UI caller.

## Acceptance

1. A repository on a later page is found by a mixed-case substring of its full
   name, and an exact name survives truncation behind more than 100 newer
   partial matches.
2. Queries within five minutes share one inventory, including concurrent ones. A
   refresh or credential change reads it again.
3. A failed page returns an error and caches nothing. No result leaves the saved
   scope or automation visibility, except scope in the scope editor.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/github/client.go","apps/backend/internal/github/pat_client.go","apps/backend/internal/github/gh_client.go","apps/backend/internal/github/mock_client.go","apps/backend/internal/github/noop_client.go","apps/backend/internal/github/controller.go","apps/backend/internal/github/service_accessible_repos.go","apps/backend/internal/github/ttl_cache.go","apps/backend/internal/github/service_accessible_repos_test.go","apps/backend/internal/github/service_routing_test.go","apps/backend/internal/github/controller_test.go","apps/backend/internal/github/pat_client_test.go","apps/backend/internal/github/gh_client_commands_test.go","apps/backend/internal/github/mock_client_test.go","apps/backend/internal/github/pat_client_accessible_pages_test.go","apps/backend/internal/github/service_accessible_repos_search_test.go"],"scenarios":[
{"id":"github-complete-search","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.3"],"owner":"01-github-search","setup":"Inventory of 250 repositories with a quiet exact match on page 3, a duplicate and a short page 2","action":"Search by mixed-case name and by owner/name","expected":"The quiet match is first, results are unique and at most 100, and the short page does not end the read","check":"Go service tests TestSearchAccessibleRepos and per-client page tests","surfaces":[]},
{"id":"github-search-boundary","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.5"],"owner":"01-github-search","setup":"More than 100 newer matches outside the saved scope or hidden from automation, and one allowed quiet match","action":"Search as a workspace picker and as the scope editor","expected":"The picker returns only the allowed match; the scope editor also returns repositories outside the saved scope but none hidden from automation","check":"Go test TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility","surfaces":[]},
{"id":"github-inventory-reuse","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.5"],"owner":"01-github-search","setup":"Client that counts, blocks and fails selected pages","action":"Search concurrently, search again, refresh, clear credentials during a read, and fail one page","expected":"One shared read, then new reads after refresh and clear; the failure is returned and the next search retries","check":"Go service tests with the race detector","surfaces":[]}
]}
```

## Verification

Highest risk: a repository outside the eligible set is returned, or a partial
inventory looks complete. `github-search-boundary` and the failed-page case
expose these. The two `Test...` regressions named in the plan must fail before
the change.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/github -run 'AccessibleRepo|ScopeEditorRepos' -count=1)
(cd apps/backend && go vet -tags fts5 ./internal/github)
git diff --check
```

## Files likely touched

- `apps/backend/internal/github/client.go`, `pat_client.go`, `gh_client.go`,
  `mock_client.go`, `noop_client.go`
- `apps/backend/internal/github/service_accessible_repos.go`, `controller.go`
- The tests listed in the scenario inputs

## Dependencies

None.

## Risks

- Up to four concurrent `gh` processes run per read. Each still passes the
  existing rate admission.

## Parallelism

`parallel-safe` with Task 02.

## Inputs

- System design: GitHub search, Failure and recovery, Security.
- `ttlCache.doOrFetchWithTTL`, `invalidateKey` and `PATClient.get`.

## Results

Attempt record notes for this pass (the code at the reviewed working tree, not committed):

- `go test -race -tags fts5 ./internal/github -run 'AccessibleRepo|ScopeEditorRepos' -count=1` -> `ok` (t01-go-test.log).
- `go vet -tags fts5 ./internal/github` and `git diff --check` -> exit 0 (verify-exit.txt).
- One regression was added in this pass: `TestSearchAccessibleRepos_ClearDuringReadDropsInventory`
  in `service_accessible_repos_search_test.go`. It passes now. With `ClearAccessibleReposCaches`
  made a no-op it fails (t01-mutation-clear-noop.log); the service file was restored and checked
  byte for byte afterwards.
- A mutation of the generation write in `ttl_cache.go` did not fail it, because the per-key epoch
  also drops the stale write. That guard is covered by the existing TTL cache tests, not by this test.
- `gofmt` was applied to the changed Go test; the formatting check passes.

Attempt record (one attempt per scenario):

```json
[
 {
  "id": "github-complete-search",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "43d540fcc42299bc6251278fd8edb3ffdf1951853c4b538eca602a312f8903fb",
  "observed": "Verification command passed under -race (t01-go-test.log, exit 0 in verify-exit.txt). The verbose run lists PASS for TestSearchAccessibleRepos_FindsRepoBeyondFirstPage, _ExactMatchSurvivesTruncation, _ShortPageDoesNotEndRead, _DeduplicatesByFullName, TestPATClientListAccessibleReposPageRequestsInventoryPage, TestPATClientListAccessibleReposPageInstallationEndpoint and TestGHClient_ListAccessibleReposPageArgv.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test.log": "91564e4debc0691c9493d6f7d6f281292a72dd785a53626f8262ca2962d03160",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test-verbose.log": "4265788021f34455ebead39b64ec7e9f5605a8bd3cf6b9b3e238055d2c66a769",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a"
  },
  "verdict": "pass"
 },
 {
  "id": "github-search-boundary",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "43d540fcc42299bc6251278fd8edb3ffdf1951853c4b538eca602a312f8903fb",
  "observed": "TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility and TestSearchAccessibleRepos_ExactMatchSurvivesTruncation pass in the verbose run (t01-go-test-verbose.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test.log": "91564e4debc0691c9493d6f7d6f281292a72dd785a53626f8262ca2962d03160",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test-verbose.log": "4265788021f34455ebead39b64ec7e9f5605a8bd3cf6b9b3e238055d2c66a769",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a"
  },
  "verdict": "pass"
 },
 {
  "id": "github-inventory-reuse",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "43d540fcc42299bc6251278fd8edb3ffdf1951853c4b538eca602a312f8903fb",
  "observed": "TestSearchAccessibleRepos_ConcurrentSearchesShareOneRead, _RefreshRereadsInventory and _PageErrorFailsAndCachesNothing pass. TestSearchAccessibleRepos_ClearDuringReadDropsInventory was added for the clear-credentials case: it passes with the code and fails (exit 1, \"search after clear reused the inventory read\") when ClearAccessibleReposCaches is made a no-op (t01-mutation-clear-noop.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-mutation-clear-noop.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test.log": "91564e4debc0691c9493d6f7d6f281292a72dd785a53626f8262ca2962d03160",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-go-test-verbose.log": "4265788021f34455ebead39b64ec7e9f5605a8bd3cf6b9b3e238055d2c66a769",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a",
   "~/.cache/kdev-control/runs/remote-repository-search/t01-mutation-clear-noop.log": "a54b23ffe9ad47c14ecd92bfe1eb34dc1bd2c9d506e26999b11ce502c6f3e676"
  },
  "verdict": "pass"
 },
 {
  "id": "github-complete-search",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "fc64ab3e35530450b44d5de921efaa204a5828923a6fcbfb1527cde7a9679b25",
  "observed": "Verification command passed under -race: t01-go-test.log says ok and verify-exit.txt records exit=0. The verbose run (t01-go-test-verbose.log) lists PASS for TestSearchAccessibleRepos_FindsRepoBeyondFirstPage, _ExactMatchSurvivesTruncation, _ShortPageDoesNotEndRead, _DeduplicatesByFullName, TestPATClientListAccessibleReposPageRequestsInventoryPage, TestPATClientListAccessibleReposPageInstallationEndpoint and TestGHClient_ListAccessibleReposPageArgv. The full ./internal/github package also passes (t01-go-test-full-package.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-full-package.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-vet.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test.log": "f0d60b4a821e6cffca33f63672d6ab1528df972f1734cb785b0dd1f16835e83a",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-verbose.log": "5308962618ad970f5b6b0d2132537ad1921f1e5d1f0888460501799ab7a99173",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-full-package.log": "f84c4ce3e79d0c084d8419cfc5a9322e8cad1165aa812edcc4272a05e6c859e3",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-vet.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above."
 },
 {
  "id": "github-search-boundary",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "fc64ab3e35530450b44d5de921efaa204a5828923a6fcbfb1527cde7a9679b25",
  "observed": "TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility and TestSearchAccessibleRepos_ExactMatchSurvivesTruncation pass in t01-go-test-verbose.log. The review fix moved the candidate read into readWorkspaceAccessibleRepos; the scope and automation filters are unchanged and these tests still pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-verbose.log": "5308962618ad970f5b6b0d2132537ad1921f1e5d1f0888460501799ab7a99173",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test.log": "f0d60b4a821e6cffca33f63672d6ab1528df972f1734cb785b0dd1f16835e83a"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above."
 },
 {
  "id": "github-inventory-reuse",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "fc64ab3e35530450b44d5de921efaa204a5828923a6fcbfb1527cde7a9679b25",
  "observed": "TestSearchAccessibleRepos_ConcurrentSearchesShareOneRead, _RefreshRereadsInventory, _PageErrorFailsAndCachesNothing and _ClearDuringReadDropsInventory pass (t01-go-test-verbose.log). Review fix F6 added TestAccessibleRepoRefreshSharedScopeReadsInventoryOnce and TestAccessibleRepoRefreshDistinctScopesReadBothInventories; both pass. Before the fix the shared-scope test failed with 'refresh paged calls = 8 (personal 4, automation 4), want 4 for one shared inventory read'. After the fix the automation read is not refreshed when its cache scope equals the personal scope.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-full-package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-verbose.log": "5308962618ad970f5b6b0d2132537ad1921f1e5d1f0888460501799ab7a99173",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test.log": "f0d60b4a821e6cffca33f63672d6ab1528df972f1734cb785b0dd1f16835e83a",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t01-go-test-full-package.log": "f84c4ce3e79d0c084d8419cfc5a9322e8cad1165aa812edcc4272a05e6c859e3"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above."
 },
 {
  "id": "github-complete-search",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "91d916fd2e1c3f5fa4be26e1fddb834be53b7a0d31f5285062454b34667d5144",
  "observed": "Race-enabled run of the exact verification command exits 0 (t01-go-test-race.exit). The verbose run (t01-go-test-race-v.log) lists PASS for TestSearchAccessibleRepos_FindsRepoBeyondFirstPage, _ExactMatchSurvivesTruncation, _ShortPageDoesNotEndRead, _DeduplicatesByFullName, TestPATClientListAccessibleReposPageRequestsInventoryPage and TestGHClient_ListAccessibleReposPageArgv; 43 top-level tests pass and none fail. go vet and git diff --check exit 0. The full github and gitlab packages pass (go-github-gitlab-v.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race-v.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race.exit",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-vet.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/go-github-gitlab-v.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race-v.log": "9d7e4da89003da756bd57397f1ddd97a91e8902ab6c44753cdbd0637ad1a09ff",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race.exit": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-vet.log": "79b2ecc1ed5c0d5766ea103aa684aaae427c1ce5b4043a731676b1ab7d729290",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/go-github-gitlab-v.log": "6de6d716dd3d7938d187342e3f3e36eefd4e001946cd6334912213f1ebce654d"
  },
  "verdict": "pass",
  "resolution": "The refresh branch was removed and the candidate read inlined, and the refresh regression file was deleted, so the inputs changed and attempt 2 is stale. Attempt 2 is kept unchanged above."
 },
 {
  "id": "github-search-boundary",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "91d916fd2e1c3f5fa4be26e1fddb834be53b7a0d31f5285062454b34667d5144",
  "observed": "TestAccessibleRepoSearchHonorsScopeAndAutomationVisibility and TestSearchAccessibleRepos_ExactMatchSurvivesTruncation pass under -race (t01-go-test-race-v.log). The scope and automation filter is back in listWorkspaceAccessibleRepos with the original condition, and requireCurrentHost still runs before ranking and truncation.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race-v.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race.exit",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-vet.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/go-github-gitlab-v.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race-v.log": "9d7e4da89003da756bd57397f1ddd97a91e8902ab6c44753cdbd0637ad1a09ff",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race.exit": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-vet.log": "79b2ecc1ed5c0d5766ea103aa684aaae427c1ce5b4043a731676b1ab7d729290",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/go-github-gitlab-v.log": "6de6d716dd3d7938d187342e3f3e36eefd4e001946cd6334912213f1ebce654d"
  },
  "verdict": "pass",
  "resolution": "The refresh branch was removed and the candidate read inlined, and the refresh regression file was deleted, so the inputs changed and attempt 2 is stale. Attempt 2 is kept unchanged above."
 },
 {
  "id": "github-inventory-reuse",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "91d916fd2e1c3f5fa4be26e1fddb834be53b7a0d31f5285062454b34667d5144",
  "observed": "TestSearchAccessibleRepos_ConcurrentSearchesShareOneRead, _RefreshRereadsInventory, _PageErrorFailsAndCachesNothing and _ClearDuringReadDropsInventory pass under -race (t01-go-test-race-v.log). The shared-scope refresh tests were deleted with the refresh branch, so the single-read property for a shared cache scope on refresh is no longer tested and is not observed here. With the branch removed, refresh invalidates the automation scope as well, so a shared scope is read twice on refresh.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race-v.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race.exit",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-vet.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/go-github-gitlab-v.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race-v.log": "9d7e4da89003da756bd57397f1ddd97a91e8902ab6c44753cdbd0637ad1a09ff",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-test-race.exit": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-go-vet.log": "79b2ecc1ed5c0d5766ea103aa684aaae427c1ce5b4043a731676b1ab7d729290",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t01-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/go-github-gitlab-v.log": "6de6d716dd3d7938d187342e3f3e36eefd4e001946cd6334912213f1ebce654d"
  },
  "verdict": "pass",
  "resolution": "The refresh branch was removed and the candidate read inlined, and the refresh regression file was deleted, so the inputs changed and attempt 2 is stale. Attempt 2 is kept unchanged above."
 }
]
```
