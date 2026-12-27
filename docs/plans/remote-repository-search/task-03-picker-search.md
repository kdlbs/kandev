---
id: "03-picker-search"
specification_version: 1
title: "Search providers from the repository picker"
status: done
wave: 2
depends_on: ["01-github-search", "02-gitlab-search"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002
acceptance_criteria:
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.2
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.4
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.5
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.2
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.4
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.5
system_design:
  - ../../specs/integrations/system-design/remote-repository-search.md
---

# Task 03: Search providers from the repository picker

## Summary

Send the debounced search text to GitHub and GitLab from the shared repository
hook and merge the results with the recent list. Make the three result lists tell
searching, failed and empty apart.

## In scope

- `useBuiltInRepositorySearch`, result merging, `displayName` matching, and
  per-provider error precedence.
- Loading from the first typed character, cancellation, URL suppression, and
  refresh of an active search.
- Loading row, error and empty states in `UnifiedChoiceList`, `RemoteChoiceList`
  and `PickerList`.
- The search sentence in `docs/public/tasks-and-workflows.md`.

## Out of scope

- Ranking tiers and recency, provider tabs, new copy, and plugin requests.

## Acceptance

1. A repository absent from the recent list appears after typing, and clearing
   the input restores the recent list without a request.
2. "No repositories found." appears only when every search settled without a
   match or an error. Matches stay selectable while loading and after a failure.
3. A late response for earlier text or another workspace changes nothing.

## ASCII UI preview

`UI-01: Search beyond the recent list` and `UI-02: Search failure`, from the
[full preview](plan.md#ascii-ui-preview). UI-01 covers AC 001.2, 001.4, 001.5,
002.1, 002.2 and 002.5; UI-02 covers AC 002.3.

```text
UI-01 searching                    UI-02 failed
[ billing-archive ] [All v] [R*]   [ billing-archive ] [All v] [R]
billing-archive-notes     Local    Could not load ...       [Retry]
(o) Loading repositories...        billing-archive-notes     Local
```

The phone sheet uses the same order, with fixed search controls, one scrolling
result list and rows of at least 44px.

## Scenarios

```json
{"version":1,"inputs":["apps/web/hooks/domains/integrations/remote-repository-sources.ts","apps/web/hooks/domains/integrations/use-remote-repositories.ts","apps/web/lib/api/domains/github-api.ts","apps/web/lib/api/domains/gitlab-api.ts","apps/web/lib/sidebar/repository-rule-catalog.ts","apps/web/components/task-create-dialog-repository-picker.tsx","apps/web/components/task-create-dialog-repository-picker-results.tsx","apps/web/components/task-create-dialog-repository-picker-ranking.ts","apps/web/components/remote-repository-picker.tsx","apps/web/hooks/domains/integrations/use-remote-repositories-search.test.tsx","apps/web/hooks/domains/integrations/use-remote-repositories.test.tsx","apps/web/hooks/domains/integrations/use-remote-repositories-github.test.tsx","apps/web/hooks/domains/integrations/remote-repository-sources.test.ts","apps/web/components/task-create-dialog-repository-picker.test.tsx","apps/web/components/task-create-dialog-repository-picker-ranking.test.ts","apps/web/components/remote-repository-picker.test.tsx","docs/public/tasks-and-workflows.md","apps/web/hooks/domains/integrations/remote-repository-search-source.ts","apps/web/components/task-create-dialog-repository-picker-errors.ts","apps/web/components/task-create-dialog-repository-picker-results.test.tsx","apps/web/hooks/domains/integrations/use-remote-repositories-search-lifecycle.test.tsx","apps/web/components/task-create-dialog-repository-picker-ranking-display-name.test.ts","apps/web/lib/sidebar/repository-rule-catalog.test.ts","apps/web/components/task-create-dialog-remote-repo-chip.test.tsx"],"scenarios":[
{"id":"hook-search","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.2","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.4","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.5","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.4","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.5"],"owner":"03-picker-search","setup":"Recent lists without the target, and searches that return it by path and by GitLab display name","action":"Type, clear, paste a URL, refresh with text, and repeat with GitHub-only and scope-editor options","expected":"Target found once per identity; clearing and URLs send no search; refresh sends refresh=true; restricted pickers call only their endpoint","check":"Vitest use-remote-repositories-search.test.tsx and ranking test","surfaces":[]},
{"id":"hook-stale-failure","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.2","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3"],"owner":"03-picker-search","setup":"Fake timers and deferred responses for both providers","action":"Type quickly, answer out of order, switch workspace, and fail one provider","expected":"One search per pause; loading from the first keystroke; only current results; one error for the failed provider beside the other's matches","check":"Vitest use-remote-repositories-search.test.tsx","surfaces":[]},
{"id":"list-states","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3"],"owner":"03-picker-search","setup":"Lists with and without matches, for all sources and for one provider","action":"Render loading, failed and settled states, then select a match","expected":"State table in the system design holds, the empty message never appears with loading or an error, and matches stay selectable","check":"Vitest picker component tests; Task 04 owns the rendered desktop and phone review","surfaces":[]}
]}
```

## Verification

Highest risk: a slow response for earlier text overwrites newer results.
`hook-stale-failure` resolves the requests in reverse order. "Finds a repository
outside the recent list" must fail before the change.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/integrations components/task-create-dialog-repository-picker.test.tsx components/task-create-dialog-repository-picker-ranking.test.ts components/remote-repository-picker.test.tsx components/github/github-repository-multi-select.test.tsx components/task/sidebar-filter/use-repository-rule-catalog.test.tsx components/task-create-dialog-remote-repo-chip.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
git diff --check
```

## Files likely touched

- `apps/web/hooks/domains/integrations/remote-repository-sources.ts` and
  `use-remote-repositories.ts`; extract the search source to its own file if the
  size limit requires it
- `apps/web/components/task-create-dialog-repository-picker*.tsx` and
  `apps/web/components/remote-repository-picker.tsx`
- `apps/web/lib/sidebar/repository-rule-catalog.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

- Task 01: complete GitHub search.
- Task 02: complete GitLab search.

## Risks

- All `useRemoteRepositories` consumers change together. Existing tests for the
  GitHub multi-select and sidebar rule catalog stay in the check.

## Parallelism

`sequential`

## Inputs

- System design: Picker source and Result states.
- `usePluginRepositorySource`, which already debounces and drops stale results.
- `/mobile-parity` and `apps/web/UI-COMPONENTS.md`.

## Results

Attempt record notes for this pass (working tree, not committed):

- `pnpm install --frozen-lockfile` in `apps` -> exit 0 (t03-install in verify-exit.txt).
- The official vitest command on the five files named in the work order -> 15 files, 131 tests passed (t03-vitest.log).
- `pnpm run typecheck` -> exit 0. `pnpm run lint` -> exit 0 after the two duplicate-literal warnings in
  `remote-repository-picker.test.tsx` were removed; the picker test now reads its test ID from a constant.
- `git diff --check` -> exit 0.
- The PickerList state test cases were added in this pass (Part B). They were not observed failing before
  the change; they were verified by the four temporary breaks listed in the attempt record.

Attempt record (one attempt per scenario):

```json
[
 {
  "id": "hook-search",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "bb8828c95ebb7bcc37856808366810c72dfcf679a72234b84b741594dc0896be",
  "observed": "Verbose run passes finds a repository outside the recent list by typing, clears back to the recent list without a request, and does not search when the typed text is a repository URL (t03-vitest-verbose.log). The official vitest run of the hook and picker files passed 131 of 131 tests in 15 files (t03-vitest.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest.log": "8b0506cff1d6befb9c8f49d710036987bca07fdb8ace59418ef9ee74cf7532eb",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest-verbose.log": "643572fd249a4f1715f9089e1958e070ca6f40260147b010c801a8ee1e3bdb0a",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a"
  },
  "verdict": "pass"
 },
 {
  "id": "hook-stale-failure",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "bb8828c95ebb7bcc37856808366810c72dfcf679a72234b84b741594dc0896be",
  "observed": "reports loading from the first keystroke until the search settles and ignores a late response for earlier text pass (t03-vitest-verbose.log). The failed-provider case beside other matches, keeps an eligible provider failure visible beside successful results, and the workspace-switch cases does not publish a stale repository result after a workspace change and ignores a result resolved before the next workspace request starts pass in use-remote-repositories.test.tsx (t03-hook-failure-verbose.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-hook-failure-verbose.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest.log": "8b0506cff1d6befb9c8f49d710036987bca07fdb8ace59418ef9ee74cf7532eb",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest-verbose.log": "643572fd249a4f1715f9089e1958e070ca6f40260147b010c801a8ee1e3bdb0a",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-hook-failure-verbose.log": "a0931fee9d9801d3c0e3803c6bf72399dcef6adc10f8497d4b128957d25a0a91"
  },
  "verdict": "pass"
 },
 {
  "id": "list-states",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "bb8828c95ebb7bcc37856808366810c72dfcf679a72234b84b741594dc0896be",
  "observed": "The five results-state tests in task-create-dialog-repository-picker-results.test.tsx and the five PickerList result-state tests in remote-repository-picker.test.tsx pass (t03-vitest-verbose.log). Each new PickerList case was made to fail by a temporary break of the component: loading-before-matches, error-after-matches, empty-while-loading and empty-despite-error each failed one test (t03-mutation-*.log). The component was restored byte for byte. Rendered review is owned by task 04.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-loading-before-matches.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-error-after-matches.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-empty-while-loading.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-empty-despite-error.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest.log": "8b0506cff1d6befb9c8f49d710036987bca07fdb8ace59418ef9ee74cf7532eb",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-vitest-verbose.log": "643572fd249a4f1715f9089e1958e070ca6f40260147b010c801a8ee1e3bdb0a",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-exit.txt": "fe26b7b206064703b74d049230190e1f849f3366caad53c3207b8e84fcec529a",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-loading-before-matches.log": "771f2a0f5258cc1d4adfc9fca0ea30331140f41e80e7f86c92cae8a2abe5123d",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-error-after-matches.log": "3b3bba3f178e4044c76100f91056683023913c33bb233eb4b015cc7b3c731d02",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-empty-while-loading.log": "3fc3bbf8cac6f43f609dd4457bceb209dedcb88d0112e879034df364183dcf49",
   "~/.cache/kdev-control/runs/remote-repository-search/t03-mutation-empty-despite-error.log": "de6bea95a8db1498f7c7652a67ad131e0ddd5eda3ee1d659bacbae3842d0d1c7"
  },
  "verdict": "pass"
 },
 {
  "id": "hook-search",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "3bf59916e8647fece90e503aead44819101cbc88ef048119476e1154d57bf7b2",
  "observed": "Vitest over the hook, picker, ranking and rule-catalog files passes (t03-vitest.log: 146 tests in 16 files; t03-vitest-extra.log: 5 tests in 2 files). The verbose hook run (t03-hook-verbose.log) passes the lifecycle cases: a workspace-switch row removal, the GitLab display-name search, one row per identity, providers github only, the scope-editor endpoint only, refresh with text sending refresh true once, and clearing the input with no request. The ranking case ranks a GitLab display-name match after a path match, and the rule catalog matches a GitLab display name through searchAliases. Attempt 1 did not cover the GitLab display-name cases (hook, ranking and catalog), the single identity, the provider restriction, the scope-editor endpoint, or refresh with text; those are new in attempt 2. The clear-input and refresh-dispatch regressions (F4 and F5) failed before the fix and pass now. The 300 ms real wait in the URL case is replaced by fake timers.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest-extra.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-hook-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-typecheck.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-lint.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest.log": "cb71d81731ad572f85d5d5dfc6b312f7c8fc1ab1bda0b9fdaa3e6e9b8e712930",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest-extra.log": "affd986bcb379e6547fdc8f2184f3651b4f2dec9add0714bf173331504f7653a",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-hook-verbose.log": "0cd9956788d3732c3b83bb7b6611c588e8e9cd523cf4cead6d0a7a89509fd930",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-typecheck.log": "5326490c10283303038f439191f9290b5ce28611738f244dce386fe7b57ff56f",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-lint.log": "e3ab88ab5ae29965fa3de1efac19b175a3896138ca567cdd69d036f00dd03189"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above. Attempt 1 did not cover the GitLab display-name cases, the single identity, the provider restriction, the scope-editor endpoint or refresh with text. Those cases were added and run in this attempt."
 },
 {
  "id": "hook-stale-failure",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "3bf59916e8647fece90e503aead44819101cbc88ef048119476e1154d57bf7b2",
  "observed": "The lifecycle file runs with fake timers. Before the fix, the workspace switch kept the previous workspace row (F1) and the status-only toggle sent 3 GitLab searches instead of 1 (F3); both pass now, as does the late response from the previous workspace after a switch. The one-provider failure gives exactly one error for that provider while the other provider's match stays, and a failed recent list plus a failed search for one provider gives only the search error. Several quick keystrokes send one search per provider. The GitHub responses in these cases are deferred; GitLab responses resolve directly. Attempt 1 did not cover these cases: its scenario recorded the existing recent-list and search tests, not the workspace-switch, status-toggle, one-provider failure, merged-error or keystroke cases. The F2 flash ('no render with loading false and no match before settlement') failed before the fix and passes now (t03-hook-verbose.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest-extra.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-hook-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-typecheck.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest.log": "cb71d81731ad572f85d5d5dfc6b312f7c8fc1ab1bda0b9fdaa3e6e9b8e712930",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest-extra.log": "affd986bcb379e6547fdc8f2184f3651b4f2dec9add0714bf173331504f7653a",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-hook-verbose.log": "0cd9956788d3732c3b83bb7b6611c588e8e9cd523cf4cead6d0a7a89509fd930",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-typecheck.log": "5326490c10283303038f439191f9290b5ce28611738f244dce386fe7b57ff56f"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above. Attempt 1 did not cover the workspace switch, the status-only toggle, the one-provider failure merge, the failed-recent-plus-failed-search merge or the quick-keystroke case. Those were added and run in this attempt."
 },
 {
  "id": "list-states",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "3bf59916e8647fece90e503aead44819101cbc88ef048119476e1154d57bf7b2",
  "observed": "The picker result tests pass in the t03-vitest.log run (146 tests in 16 files). No picker component changed in this pass, so attempt 1's PickerList mutation logs still stand. Rendered review is owned by task 04.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-lint.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-vitest.log": "cb71d81731ad572f85d5d5dfc6b312f7c8fc1ab1bda0b9fdaa3e6e9b8e712930",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t03-lint.log": "e3ab88ab5ae29965fa3de1efac19b175a3896138ca567cdd69d036f00dd03189"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above."
 },
 {
  "id": "hook-search",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "6a6176c0615271f016d32e7c38ea53ab7f80e255bb04db18ba147eee1e1af5ac",
  "observed": "Verbose vitest run (t03-vitest-verbose.log) passes 176 of 176 tests in 17 files, including 'finds a repository outside the recent list by typing' in use-remote-repositories-search.test.tsx and the lifecycle cases in use-remote-repositories-search-lifecycle.test.tsx. The rewritten chip test 'keeps loaded matches selectable and renders the loading row after them while a search is loading' passes.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-typecheck.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-lint.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/wide-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest.log": "c4a608528b99f364a002cd474d3d0b857a3a767fddc6d80706907cda372c624e",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest-verbose.log": "e552b025ffc455985b9900f5b52779d2bf6d2759d0d12fb58ddb948e8358c956",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-typecheck.log": "5326490c10283303038f439191f9290b5ce28611738f244dce386fe7b57ff56f",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-lint.log": "e3ab88ab5ae29965fa3de1efac19b175a3896138ca567cdd69d036f00dd03189",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/wide-vitest.log": "ce10f10accd188306bca176235dc1f9e084dbce74673914d1469d3ab718fbbd0"
  },
  "verdict": "pass",
  "resolution": "The obsolete chip test was rewritten and the chip test file was added to the inputs, so attempt 2 is stale. Attempt 2 is kept unchanged above."
 },
 {
  "id": "hook-stale-failure",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "6a6176c0615271f016d32e7c38ea53ab7f80e255bb04db18ba147eee1e1af5ac",
  "observed": "'ignores a late response for earlier text' passes in use-remote-repositories-search.test.tsx, and the lifecycle file's ordering cases pass, including the late response from the previous workspace after a switch (t03-vitest-verbose.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-typecheck.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-lint.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/wide-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest.log": "c4a608528b99f364a002cd474d3d0b857a3a767fddc6d80706907cda372c624e",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest-verbose.log": "e552b025ffc455985b9900f5b52779d2bf6d2759d0d12fb58ddb948e8358c956",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-typecheck.log": "5326490c10283303038f439191f9290b5ce28611738f244dce386fe7b57ff56f",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-lint.log": "e3ab88ab5ae29965fa3de1efac19b175a3896138ca567cdd69d036f00dd03189",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/wide-vitest.log": "ce10f10accd188306bca176235dc1f9e084dbce74673914d1469d3ab718fbbd0"
  },
  "verdict": "pass",
  "resolution": "The obsolete chip test was rewritten and the chip test file was added to the inputs, so attempt 2 is stale. Attempt 2 is kept unchanged above."
 },
 {
  "id": "list-states",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "6a6176c0615271f016d32e7c38ea53ab7f80e255bb04db18ba147eee1e1af5ac",
  "observed": "Picker result tests pass (t03-vitest-verbose.log): 'shows the failure before matches and keeps the matches selectable', 'shows the empty message only after a settled search with no match and no failure', 'lists matches before the loading row while a search is still loading' and 'shows only the loading row when a search has no matches yet'. The chip test row order passes. typecheck and lint exit 0 (t03-typecheck.log, t03-lint.log).",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest-verbose.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-typecheck.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-lint.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/wide-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest.log": "c4a608528b99f364a002cd474d3d0b857a3a767fddc6d80706907cda372c624e",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-vitest-verbose.log": "e552b025ffc455985b9900f5b52779d2bf6d2759d0d12fb58ddb948e8358c956",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-typecheck.log": "5326490c10283303038f439191f9290b5ce28611738f244dce386fe7b57ff56f",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-lint.log": "e3ab88ab5ae29965fa3de1efac19b175a3896138ca567cdd69d036f00dd03189",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t03-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/wide-vitest.log": "ce10f10accd188306bca176235dc1f9e084dbce74673914d1469d3ab718fbbd0"
  },
  "verdict": "pass",
  "resolution": "The obsolete chip test was rewritten and the chip test file was added to the inputs, so attempt 2 is stale. Attempt 2 is kept unchanged above."
 }
]
```
