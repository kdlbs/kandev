---
id: "02-gitlab-search"
specification_version: 1
title: "Search GitLab projects by path and relevance"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001
acceptance_criteria:
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.3
system_design:
  - ../../specs/integrations/system-design/remote-repository-search.md
---

# Task 02: Search GitLab projects by path and relevance

## Summary

Make the existing GitLab project search match full paths and return the closest
100 names first. Give the GitLab mock seeded projects, so that browser tests can
hold one outside the recent list.

## In scope

- `search_namespaces=true`, `order_by=similarity` and limit clamping in
  `PATClient.SearchProjects` for non-empty queries.
- A handler limit of 100 in `httpSearchProjects`.
- `POST /api/v1/gitlab/mock/projects`. With seeded projects, the mock's recent
  list returns the 100 most recently active, and its search covers all of them.
  Without them, the current `kandev/sample` project stays.

## Out of scope

- The recent project list request and exact project lookup.

## Acceptance

1. A search sends the trimmed query with membership, namespace and similarity
   parameters. An empty query sends none of the search parameters.
2. The handler returns up to 100 projects and keeps the current error mapping.
3. A project seeded as the 101st most recent is absent from the mock's recent
   list and found by its search. Reset removes it.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/gitlab/pat_client_actions.go","apps/backend/internal/gitlab/controller_watches.go","apps/backend/internal/gitlab/mock_client.go","apps/backend/internal/gitlab/mock_controller.go","apps/backend/internal/gitlab/pat_client_search_actions_test.go","apps/backend/internal/gitlab/controller_http_surface_test.go","apps/backend/internal/gitlab/mock_client_test.go","apps/backend/internal/gitlab/mock_controller_test.go","apps/backend/internal/gitlab/project_search_relevance_test.go"],"scenarios":[
{"id":"gitlab-search-request","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.3"],"owner":"02-gitlab-search","setup":"HTTP test server that records requests","action":"Search for a namespaced path with limits 0, 100 and 500, then with blank text","expected":"Encoded path with membership, search_namespaces and similarity, limits 20, 100 and 100; blank text sends no search parameters; provider order is kept","check":"Go tests TestPATClientSearchProjectsMatchesNamespacesByRelevance and the handler surface test","surfaces":[]},
{"id":"gitlab-mock-catalog","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1"],"owner":"02-gitlab-search","setup":"Mock seeded with 101 projects of descending activity","action":"List, search for the last project, then reset","expected":"The list omits it, search finds it, and reset restores kandev/sample","check":"Go mock client and mock controller tests","surfaces":[]}
]}
```

## Verification

Highest risk: the request is accepted but matches only short names. The
namespaced path assertion exposes a missing `search_namespaces`.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/gitlab -run 'SearchProjects|UserProjects|MockClient|MockController|HTTP' -count=1)
(cd apps/backend && go vet -tags fts5 ./internal/gitlab)
git diff --check
```

## Files likely touched

- `apps/backend/internal/gitlab/pat_client_actions.go`, `controller_watches.go`
- `apps/backend/internal/gitlab/mock_client.go`, `mock_controller.go`
- The tests listed in the scenario inputs

## Dependencies

None.

## Risks

- GitLab 14.0 and earlier reject `order_by=similarity`; the picker shows an
  error and keeps its recent list.

## Parallelism

`parallel-safe` with Task 01.

## Inputs

- System design: GitLab search.
- [GitLab Projects API](https://docs.gitlab.com/api/projects/): `search`,
  `search_namespaces` and `order_by`.

## Results

Attempt record notes for this pass (code at the working tree, not committed):

- `go test -tags fts5 ./internal/gitlab -run 'SearchProjects|UserProjects|MockClient|MockController|HTTP' -count=1` -> `ok` (t02-go-test.log).
- `go vet -tags fts5 ./internal/gitlab` and `git diff --check` -> exit 0 (verify-exit.txt).
- The verbose run reports 99 PASS lines and no FAIL lines for the selected tests (t02-go-test-verbose.log).

Attempt record (one attempt per scenario):

```json
[
 {
  "id": "gitlab-search-request",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "cd5fee23dbe65587f85dd083c6194d14a39a1a13b519f73f33f9f498b6c9f4c9",
  "observed": "Verification command passed (t02-go-test.log, verify-exit.txt). The verbose run lists PASS for TestPATClientSearchProjectsMatchesNamespacesByRelevance, TestPATClientSearchProjectsBlankQuerySendsNoSearchParameters and TestHTTPSearchProjectsFiltersByQuery.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test.log": "7944f7e4a57a9afc8b9f19b5f3060e539b89e145c187fc3c4e208c5a87646f07",
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test-verbose.log": "952156f89bbd23ba814fce828b084565bce9eec3d86b938e2ecb7ef36b44b0fc",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a"
  },
  "verdict": "pass"
 },
 {
  "id": "gitlab-mock-catalog",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "cd5fee23dbe65587f85dd083c6194d14a39a1a13b519f73f33f9f498b6c9f4c9",
  "observed": "TestMockClientSeededProjectsRecentListAndSearch, TestMockControllerSeedsProjectsForSearch and TestMockControllerSeedsOnlyRequestedWorkspace pass in the verbose run (t02-go-test-verbose.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test.log": "7944f7e4a57a9afc8b9f19b5f3060e539b89e145c187fc3c4e208c5a87646f07",
   "~/.cache/kdev-control/runs/remote-repository-search/t02-go-test-verbose.log": "952156f89bbd23ba814fce828b084565bce9eec3d86b938e2ecb7ef36b44b0fc",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a"
  },
  "verdict": "pass"
 },
 {
  "id": "gitlab-mock-catalog",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "cd5fee23dbe65587f85dd083c6194d14a39a1a13b519f73f33f9f498b6c9f4c9",
  "observed": "Task 02 verification command passed: t02-go-test.log says ok for ./internal/gitlab and t02-go-vet.log is empty with exit 0 in verify-exit.txt. The verbose run (t02-go-test-verbose.log) has 126 PASS lines for the selected names, including the mock client and mock controller tests. No GitLab production file changed in this pass.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-vet.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test.log": "0522a1b98928960421f3e3cdb71aafd73ccb7e3a53b62ea947ced97feb05a814",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test-verbose.log": "685fd6c1083c2941a2b50ef2a7f465b8821ccb90003372c61646387f3219fade",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-vet.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above."
 },
 {
  "id": "gitlab-search-request",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "cd5fee23dbe65587f85dd083c6194d14a39a1a13b519f73f33f9f498b6c9f4c9",
  "observed": "TestPATClientSearchProjectsMatchesNamespacesByRelevance (with its default, maximum and above-maximum limit subtests) and TestPATClientSearchProjectsBlankQuerySendsNoSearchParameters pass in t02-go-test-verbose.log.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test-verbose.log": "685fd6c1083c2941a2b50ef2a7f465b8821ccb90003372c61646387f3219fade",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t02-go-test.log": "0522a1b98928960421f3e3cdb71aafd73ccb7e3a53b62ea947ced97feb05a814"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above."
 }
]
```
