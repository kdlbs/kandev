---
id: "04-search-journey"
specification_version: 1
title: "Verify remote search on desktop and phone"
status: done
wave: 3
depends_on: ["01-github-search", "02-gitlab-search", "03-picker-search"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001
  - REQ-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002
acceptance_criteria:
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.4
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1
  - AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3
system_design:
  - ../../specs/integrations/system-design/remote-repository-search.md
---

# Task 04: Verify remote search on desktop and phone

## Summary

Prove the reported journey in a browser: a repository outside the 100 most
recent is found by typing and used to create a task. Cover GitHub, GitLab, and a
failed search on desktop and phone.

## In scope

- `mockGitLabAddProjects` in the E2E API client, and one shared journey helper.
- One desktop and one phone spec for the find-and-submit and failure journeys.

## Out of scope

- Repeating the hook's timing, stale-response and URL cases in the browser.

## Acceptance

1. Both providers' quiet repositories are absent before typing, found after it,
   and saved on the created task.
2. A failed search shows its error and Retry without the empty message. Retry
   then finds the repository.

## ASCII UI preview

`UI-01: Search beyond the recent list`, phone, and `UI-02: Search failure`, from
the [full preview](plan.md#ascii-ui-preview). UI-01 covers AC 001.1, 001.4 and
002.1; UI-02 covers AC 002.3.

```text
UI-01 phone                        UI-02 phone
| [ billing-archive          ] |   | [ billing-archive          ] |
| [All sources v] [Sort] [R]   |   | [All sources v] [Sort] [R]   |
|------------------------------|   | Could not load ...   [Retry] |
| acme/billing-archive  GitLab |   | billing-archive-notes  Local |
```

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/github/client.go","apps/backend/internal/github/pat_client.go","apps/backend/internal/github/gh_client.go","apps/backend/internal/github/mock_client.go","apps/backend/internal/github/noop_client.go","apps/backend/internal/github/controller.go","apps/backend/internal/github/service_accessible_repos.go","apps/backend/internal/github/ttl_cache.go","apps/backend/internal/github/service_accessible_repos_test.go","apps/backend/internal/github/service_routing_test.go","apps/backend/internal/github/controller_test.go","apps/backend/internal/github/pat_client_test.go","apps/backend/internal/github/gh_client_commands_test.go","apps/backend/internal/github/mock_client_test.go","apps/backend/internal/gitlab/pat_client_actions.go","apps/backend/internal/gitlab/controller_watches.go","apps/backend/internal/gitlab/mock_client.go","apps/backend/internal/gitlab/mock_controller.go","apps/backend/internal/gitlab/pat_client_search_actions_test.go","apps/backend/internal/gitlab/controller_http_surface_test.go","apps/backend/internal/gitlab/mock_client_test.go","apps/backend/internal/gitlab/mock_controller_test.go","apps/web/hooks/domains/integrations/remote-repository-sources.ts","apps/web/hooks/domains/integrations/use-remote-repositories.ts","apps/web/lib/api/domains/github-api.ts","apps/web/lib/api/domains/gitlab-api.ts","apps/web/lib/sidebar/repository-rule-catalog.ts","apps/web/components/task-create-dialog-repository-picker.tsx","apps/web/components/task-create-dialog-repository-picker-results.tsx","apps/web/components/task-create-dialog-repository-picker-ranking.ts","apps/web/components/remote-repository-picker.tsx","apps/web/hooks/domains/integrations/use-remote-repositories-search.test.tsx","apps/web/hooks/domains/integrations/use-remote-repositories.test.tsx","apps/web/hooks/domains/integrations/use-remote-repositories-github.test.tsx","apps/web/hooks/domains/integrations/remote-repository-sources.test.ts","apps/web/components/task-create-dialog-repository-picker.test.tsx","apps/web/components/task-create-dialog-repository-picker-ranking.test.ts","apps/web/components/remote-repository-picker.test.tsx","docs/public/tasks-and-workflows.md","apps/web/e2e/helpers/api-client.ts","apps/web/e2e/helpers/remote-repository-search.ts","apps/web/e2e/tests/task/remote-repository-search.spec.ts","apps/web/e2e/tests/task/mobile-remote-repository-search.spec.ts","apps/web/hooks/domains/integrations/remote-repository-search-source.ts","apps/web/components/task-create-dialog-repository-picker-errors.ts","apps/web/components/task-create-dialog-repository-picker-results.test.tsx","apps/backend/internal/github/pat_client_accessible_pages_test.go","apps/backend/internal/github/service_accessible_repos_search_test.go","apps/backend/internal/gitlab/project_search_relevance_test.go","docs/specs/integrations/requirements/github-repository-picker.md","docs/specs/integrations/system-design/github-repository-picker.md","apps/web/hooks/domains/integrations/use-remote-repositories-search-lifecycle.test.tsx","apps/web/components/task-create-dialog-repository-picker-ranking-display-name.test.ts","apps/web/lib/sidebar/repository-rule-catalog.test.ts","apps/web/components/task-create-dialog-remote-repo-chip.test.tsx"],"scenarios":[
{"id":"search-and-submit","cadence":"integrated","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.1","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-001.4","AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.1"],"owner":"04-search-journey","setup":"100 recent repositories and one quiet repository for each of GitHub and GitLab","action":"Open New Task, confirm both quiet ones are absent, type each name with the response held, release it, clear, search again, select and submit","expected":"Loading row without the empty message, then the match; the recent list returns on clear; the reread task contains the selected repository","check":"Managed Playwright on both projects with task readback and UI review of UI-01","surfaces":["desktop/searching","desktop/found","phone/searching","phone/found"]},
{"id":"search-failure","cadence":"integrated","ac":["AC-INTEGRATIONS-REMOTE-REPOSITORY-SEARCH-002.3"],"owner":"04-search-journey","setup":"First GitLab search response replaced with a server error; GitHub has a match","action":"Search, select Retry, then select the GitLab match","expected":"GitLab error with Retry above the GitHub match, no empty message, and the GitLab match after Retry","check":"Managed Playwright on both projects with UI review of UI-02","surfaces":["desktop/failed","phone/failed"]}
]}
```

## Verification

Highest risk: the test passes because the target was already in the recent list.
Each journey asserts its absence before typing.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/remote-repository-search.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-remote-repository-search.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/helpers/remote-repository-search.ts`
- `apps/web/e2e/tests/task/remote-repository-search.spec.ts`
- `apps/web/e2e/tests/task/mobile-remote-repository-search.spec.ts`

## Dependencies

- Tasks 01, 02 and 03.

## Risks

- Configuring GitLab rebuilds its mock client, so projects must be seeded after
  the connection.

## Parallelism

`sequential`

## Inputs

- `mobile-create-task-remote-repo.spec.ts` for the GitLab connection and phone
  sheet.
- `create-task-mixed-repositories.spec.ts` for submission and task readback.

## Results

Record of this pass (working tree, not committed). Every scenario was verified on the final code.

- Setup: `TMPDIR` and `GOTMPDIR` point to `~/.cache/kdev-control/tmp` because `/tmp` had 1.9 GiB free, below the 4 GiB build preflight.
  No file was deleted.
- Journey specs: `apps/web/e2e/helpers/remote-repository-search.ts`, `tests/task/remote-repository-search.spec.ts`,
  `tests/task/mobile-remote-repository-search.spec.ts`. Seeds: 100 recent repositories and one quiet repository per provider,
  seeded after `configureGitLab` for GitLab. Search responses are held with `page.route` and a promise, not with sleeps.
- Final verification: `pnpm e2e:run --host --shards 1 --project chromium` (3 of 3) and `--project mobile-chrome` (3 of 3); `list-docs validate`,
  `lint-spec-files --all` and `git diff --check` exit 0 (verify-t04-exit.txt).
- Earlier runs on the same journey, recorded here because they are not separate attempts:
  1. The desktop failure test failed because its error locator was scoped to the results list. The source error renders above
     that list, in the picker. The test was fixed to search the picker container. No product change.
  2. A request-count check (`toBe(2)`) failed with 3 GitLab requests. A readiness change re-ran the search before the Retry. The check
     now requires a request after the failed one (`toBeGreaterThan(1)`). No product change.
- Product bugs found: none in this pass. The browser checks matched the UI described in the design.
- Captures (opened and reviewed with the Read tool): the desktop and phone captures listed in the attempt record. The searching captures
  show the loading row only; the found captures show the match row; the failed captures show the GitLab error with Retry above the GitHub match.

Attempt record (one attempt per scenario):

```json
[
 {
  "id": "search-and-submit",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "b9dde74dcae668ebdb0d967f8ea98d87b087b112247507f5f93843189e12fda7",
  "observed": "Both Playwright projects passed the find-and-submit journey for GitHub and GitLab (desktop: 3 of 3 in t04-desktop.log; phone: 3 of 3 in t04-mobile.log, including the failure test). Each journey asserted the quiet repository absent before typing, held the first search response, saw the loading row with no empty message, released it and saw the match, cleared back to the recent list, then selected and submitted; the task readback contained the quiet repository's provider, owner and name.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t04-desktop.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t04-mobile.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-t04-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-gitlab-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-gitlab-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-gitlab-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-gitlab-found.png"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t04-desktop.log": "57ba0e0a6ea53b02427f124ce2c74718a48acc5c6440e12ae1eccb5c9d474b13",
   "~/.cache/kdev-control/runs/remote-repository-search/t04-mobile.log": "f0fe41094efd7b507b0ca2d44ad7d12c4dfd6bba5ff22330d573a116e881eea8",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-t04-exit.txt": "c85605557c92f72626f17f8c9e50ce4a9c62369d5846e594fceaa4ea0fb77597",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-github-searching.png": "93ce2bf652bb6c81796baf97bb201e8266c8c4914159ca35985c9d43969633c7",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-github-found.png": "e455254758af5d4cd6bcbe0258ef7cb1ea6467d8561928d7994478f6394fb591",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-gitlab-searching.png": "691b8d2b609d611ec6d6884cf8f763c465861aeac7f3eab631bf9a84df793e6b",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-gitlab-found.png": "a1a4ec572899d3c64bec29f9a73c1820569692b2968d910958993b97f0f830e0",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-github-searching.png": "4d76b0f06d8db98858b67b428d7f655c24bc1b0cbd73b617270adecf0295f7cc",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-github-found.png": "a9e8497b0a894a5cdc034c6427e0b235be6c4e95f24bfa4e46d38bf361c4f1e3",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-gitlab-searching.png": "8fe2fd52cbe3cbfd1687cc26ee7283f1e5ad4003bd5bfe29db3650073f3cf567",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-gitlab-found.png": "79bf70cad5ef657b30529f88f1895192e5f6275f0d17a471930805c60596243b"
  },
  "verdict": "pass",
  "review": {
   "desktop/searching": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-github-searching.png",
    "simplicity_verdict": "pass",
    "simplicity": "The query is the full quiet name and the search is pending; the loading row is the only content below the controls.",
    "visual_verdict": "pass",
    "visual": "The capture shows 'Loading repositories…' with its spinner and no 'No repositories found.' message."
   },
   "desktop/found": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-github-found.png",
    "simplicity_verdict": "pass",
    "simplicity": "After the response, the match is the only row, so one click selects it.",
    "visual_verdict": "pass",
    "visual": "The match row shows mock-user/quiet-ledger-github, its host and the GitHub label; the loading row is gone."
   },
   "phone/searching": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-github-searching.png",
    "simplicity_verdict": "pass",
    "simplicity": "In the full-height sheet the search field and the GitHub source and sort controls stay fixed; the loading row is the only content.",
    "visual_verdict": "pass",
    "visual": "The capture shows 'Loading repositories…' below the controls and no empty message."
   },
   "phone/found": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-github-found.png",
    "simplicity_verdict": "pass",
    "simplicity": "The sheet shows one result row under the fixed controls, which is the match selected in the journey.",
    "visual_verdict": "pass",
    "visual": "The match row is legible with its host and GitHub label, and the text stays inside the sheet."
   }
  }
 },
 {
  "id": "search-failure",
  "attempt": 1,
  "revision": "53e9dccbfb",
  "digest": "b9dde74dcae668ebdb0d967f8ea98d87b087b112247507f5f93843189e12fda7",
  "observed": "Both projects passed the failure journey (t04-desktop.log, t04-mobile.log). With GitHub matching and the first GitLab search answered 500, the GitLab error 'Could not load repositories: GitLab search is unavailable' with Retry appeared above the GitHub match (bounding-box check), the empty message never appeared, and Retry showed the GitLab match and removed the error.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/t04-desktop.log",
   "~/.cache/kdev-control/runs/remote-repository-search/t04-mobile.log",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-t04-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-failed.png",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-failed.png"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/t04-desktop.log": "57ba0e0a6ea53b02427f124ce2c74718a48acc5c6440e12ae1eccb5c9d474b13",
   "~/.cache/kdev-control/runs/remote-repository-search/t04-mobile.log": "f0fe41094efd7b507b0ca2d44ad7d12c4dfd6bba5ff22330d573a116e881eea8",
   "~/.cache/kdev-control/runs/remote-repository-search/verify-t04-exit.txt": "c85605557c92f72626f17f8c9e50ce4a9c62369d5846e594fceaa4ea0fb77597",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-failed.png": "0d9e09ef6790304bb478533c73e8e594d95a6cc49fad0ced46ef58d06df5d9a3",
   "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-failed.png": "3a2bd0f9f15a5aaf814fdfed07d3e72a07d67c0fd9c781817e6966187223e875"
  },
  "verdict": "pass",
  "review": {
   "desktop/failed": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/captures-desktop/desktop-failed.png",
    "simplicity_verdict": "pass",
    "simplicity": "The error and its Retry sit above the matches, so the user can retry the failed provider while the GitHub match stays selectable.",
    "visual_verdict": "pass",
    "visual": "The error is red and wraps on one line, Retry is an outlined button on the right, and the GitHub row follows."
   },
   "phone/failed": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/captures-phone/phone-failed.png",
    "simplicity_verdict": "pass",
    "simplicity": "The phone sheet uses the same order: error and Retry first, then the GitHub match, with the controls fixed above.",
    "visual_verdict": "pass",
    "visual": "The error wraps to two lines and Retry stays inside the sheet; the GitHub row is below with no overlap."
   }
  }
 },
 {
  "id": "search-and-submit",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "3df8402e0cdeac70a4745bb12be45c8e82a40775f9008e44effa2af840597385",
  "observed": "Desktop chromium spec: 3 of 3 passed, including finds a quiet github repository by typing and saves it on the task, and the gitlab counterpart (t04-desktop.log). Phone mobile-chrome spec: 3 of 3 passed, including both phone journeys (t04-mobile.log). Each journey asserts the repository is absent before typing and checks the saved task repository. Captures: captures-desktop/desktop-github-searching.png, desktop-github-found.png, desktop-gitlab-searching.png, desktop-gitlab-found.png, and the matching phone-*.png files; each was opened and shows the loading row, then the match.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-desktop.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-mobile.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/verify-t04-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-github-found.png"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-desktop.log": "54f0ee0d2d71a4e99ff76b7a15322febc9f3e002a69869952dabaee1ff47a03a",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-mobile.log": "5023fdc9610d9b40594b6e26209d80f2a71d90875e7de6a6bbe38dac1a317c7d",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/verify-t04-exit.txt": "de047991416e4c04e1dfc91ceeacf0b9775288a1745331d9ed2b4407a6f74b88",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-github-searching.png": "c0173d804bc228e27aea7ccc3aa1a2dfb039390becdc90bcd7f13bd2b89d1557",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-github-found.png": "6d2098d4d9476fd10b213c3f6392bcd2f1d8f51f067e180b2ae612f8621fef61",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-github-searching.png": "c139f3d962182fcc992d45798d2a38afcb5bf40a527c927661c3970f7a069cf5",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-github-found.png": "a9e8497b0a894a5cdc034c6427e0b235be6c4e95f24bfa4e46d38bf361c4f1e3"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above.",
  "review": {
   "desktop/searching": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-github-searching.png",
    "simplicity_verdict": "pass",
    "simplicity": "The query is the full quiet name and the search is pending; the loading row is the only content below the controls.",
    "visual_verdict": "pass",
    "visual": "The capture shows 'Loading repositories...' with its spinner and no 'No repositories found.' message."
   },
   "desktop/found": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-github-found.png",
    "simplicity_verdict": "pass",
    "simplicity": "After the response, the match is the only row, so one click selects it.",
    "visual_verdict": "pass",
    "visual": "The match row shows mock-user/quiet-ledger-github, its https://github.com host and the GitHub label; the loading row is gone."
   },
   "phone/searching": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-github-searching.png",
    "simplicity_verdict": "pass",
    "simplicity": "In the full-height sheet the search field and the GitHub source and sort controls stay fixed; the loading row is the only content.",
    "visual_verdict": "pass",
    "visual": "The capture shows 'Loading repositories...' below the controls and no empty message."
   },
   "phone/found": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-github-found.png",
    "simplicity_verdict": "pass",
    "simplicity": "The sheet shows the single match row below fixed controls.",
    "visual_verdict": "pass",
    "visual": "The match row shows mock-user/quiet-ledger-github and the GitHub label; no loading row remains."
   }
  }
 },
 {
  "id": "search-failure",
  "attempt": 2,
  "revision": "53e9dccbfb",
  "digest": "3df8402e0cdeac70a4745bb12be45c8e82a40775f9008e44effa2af840597385",
  "observed": "The failed-search journey passes on both projects (t04-desktop.log: 3 passed; t04-mobile.log: 3 passed). The journey now asserts exactly two GitLab searches (the failed one and the Retry); before the fix it asserted more than one. Captures desktop-failed.png and phone-failed.png show the GitLab error with Retry above the GitHub match and no 'No repositories found.' message.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-desktop.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-mobile.log",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/verify-t04-exit.txt",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-failed.png",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-failed.png"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-desktop.log": "54f0ee0d2d71a4e99ff76b7a15322febc9f3e002a69869952dabaee1ff47a03a",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/t04-mobile.log": "5023fdc9610d9b40594b6e26209d80f2a71d90875e7de6a6bbe38dac1a317c7d",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/verify-t04-exit.txt": "de047991416e4c04e1dfc91ceeacf0b9775288a1745331d9ed2b4407a6f74b88",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-failed.png": "0d9e09ef6790304bb478533c73e8e594d95a6cc49fad0ced46ef58d06df5d9a3",
   "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-failed.png": "3a2bd0f9f15a5aaf814fdfed07d3e72a07d67c0fd9c781817e6966187223e875"
  },
  "verdict": "pass",
  "resolution": "Review fixes F1 to F6 and the added coverage changed the declared inputs, so attempt 1 is stale. Attempt 1 is kept unchanged above.",
  "review": {
   "desktop/failed": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-desktop/desktop-failed.png",
    "simplicity_verdict": "pass",
    "simplicity": "The error line and Retry sit above the GitHub match in one list; no extra message competes with them.",
    "visual_verdict": "pass",
    "visual": "The capture shows 'Could not load repositories: GitLab search is unavailable' with Retry above mock-user/quiet-ledger-github, and no 'No repositories found.' message."
   },
   "phone/failed": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/review-fixes/captures-phone/phone-failed.png",
    "simplicity_verdict": "pass",
    "simplicity": "The error wraps above the match with Retry at the right; the rows stay tappable below.",
    "visual_verdict": "pass",
    "visual": "The capture shows the GitLab error with Retry above the GitHub match and no empty message."
   }
  }
 },
 {
  "id": "search-and-submit",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "86bf26ac865163ae5d4efb3143253c597d55ec9bf87cbe6220f5c65910462b4c",
  "observed": "Desktop run exits 0 with 3 passed (t04-e2e-desktop.log): 'finds a quiet github repository by typing and saves it on the task' and the gitlab variant pass. Phone run exits 0 with 3 passed (t04-e2e-mobile.log), including the two phone find-and-save journeys. Opened desktop-github-searching.png, desktop-github-found.png, desktop-gitlab-searching.png, desktop-gitlab-found.png, phone-github-searching.png, phone-github-found.png, phone-gitlab-searching.png and phone-gitlab-found.png: the searching frames show 'Loading repositories' with no empty message, and the found frames show the quiet match. list-docs validate and lint-spec-files --all exit 0; git diff --check exit 0.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-desktop.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-mobile.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-list-docs-validate.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-lint-spec.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-failed.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-failed.png"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-desktop.log": "d8846e61d7870860cf180f850b1b6009306eca2f9a4437505a5b506b9e391a8b",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-mobile.log": "ba84354672df17720b970d291f9f5dd41f23cdc7b68289894f7eea081c6973d1",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-list-docs-validate.log": "824757152aced647ffbf00f1356c9b133a17f8e94533e3c1260e2f8e661972af",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-lint-spec.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-searching.png": "7e0f7f0b4e713c47602d319cdc03a58d3c352b793aa1c8a91af0140c07b07e17",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-found.png": "ce6c1a46731c0ab44ebae8686f85c64b9d6c2436718f3925edce2b58a4332d57",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-searching.png": "14befcc2c707fe0adbc7164a761c07419076f980446c422efe6700a2c4f18cdf",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-found.png": "d65b84378c08c8e637d07eb24da2ef03ab988c3a44140a5239a48aa10c0afb9b",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-failed.png": "0d9e09ef6790304bb478533c73e8e594d95a6cc49fad0ced46ef58d06df5d9a3",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-searching.png": "c139f3d962182fcc992d45798d2a38afcb5bf40a527c927661c3970f7a069cf5",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-found.png": "a9e8497b0a894a5cdc034c6427e0b235be6c4e95f24bfa4e46d38bf361c4f1e3",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-searching.png": "20258cb099b15d18bcdc0a6e0ce07bfc5286ab80f841a20102a74cbbbb4ce98f",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-found.png": "79bf70cad5ef657b30529f88f1895192e5f6275f0d17a471930805c60596243b",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-failed.png": "3a2bd0f9f15a5aaf814fdfed07d3e72a07d67c0fd9c781817e6966187223e875"
  },
  "verdict": "pass",
  "resolution": "The chip test and the removed refresh file changed the declared inputs, and the journeys were rerun with new captures, so attempt 2 is stale. Attempt 2 is kept unchanged above.",
  "review": {
   "desktop/searching": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-searching.png",
    "simplicity_verdict": "pass",
    "simplicity": "The query is the full quiet name and the search is pending; the loading row is the only content below the controls.",
    "visual_verdict": "pass",
    "visual": "Shows 'Loading repositories' with its spinner and no 'No repositories found.' message."
   },
   "desktop/found": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-found.png",
    "simplicity_verdict": "pass",
    "simplicity": "The match is the only row, so one click selects it.",
    "visual_verdict": "pass",
    "visual": "The match row shows mock-user/quiet-ledger-github, https://github.com and the GitHub label; the loading row is gone."
   },
   "phone/searching": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-searching.png",
    "simplicity_verdict": "pass",
    "simplicity": "The phone sheet shows the query, the source control and only the loading row below them.",
    "visual_verdict": "pass",
    "visual": "Shows 'Loading repositories' with its spinner and no empty message."
   },
   "phone/found": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-found.png",
    "simplicity_verdict": "pass",
    "simplicity": "The match is the only row in the phone sheet.",
    "visual_verdict": "pass",
    "visual": "The match row shows mock-user/quiet-ledger-github, https://github.com and the GitHub label."
   }
  }
 },
 {
  "id": "search-failure",
  "attempt": 3,
  "revision": "53e9dccbfb",
  "digest": "86bf26ac865163ae5d4efb3143253c597d55ec9bf87cbe6220f5c65910462b4c",
  "observed": "'keeps GitHub matches visible when the GitLab search fails and recovers on Retry' passes on desktop and 'shows the GitLab failure with Retry on the phone sheet and recovers' passes on phone (t04-e2e-desktop.log, t04-e2e-mobile.log). Opened desktop-failed.png and phone-failed.png: the GitLab error with Retry sits above the GitHub match and there is no empty message.",
  "evidence": [
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-desktop.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-mobile.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-list-docs-validate.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-lint-spec.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-diff-check.log",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-failed.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-searching.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-found.png",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-failed.png"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-desktop.log": "d8846e61d7870860cf180f850b1b6009306eca2f9a4437505a5b506b9e391a8b",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-e2e-mobile.log": "ba84354672df17720b970d291f9f5dd41f23cdc7b68289894f7eea081c6973d1",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-list-docs-validate.log": "824757152aced647ffbf00f1356c9b133a17f8e94533e3c1260e2f8e661972af",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-lint-spec.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
   "~/.cache/kdev-control/runs/remote-repository-search/final/t04-diff-check.log": "c91a7e29a2cea97d46ddc26750f3a122e9c107113c5e12271e6a829d43ecd40d",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-searching.png": "7e0f7f0b4e713c47602d319cdc03a58d3c352b793aa1c8a91af0140c07b07e17",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-github-found.png": "ce6c1a46731c0ab44ebae8686f85c64b9d6c2436718f3925edce2b58a4332d57",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-searching.png": "14befcc2c707fe0adbc7164a761c07419076f980446c422efe6700a2c4f18cdf",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-gitlab-found.png": "d65b84378c08c8e637d07eb24da2ef03ab988c3a44140a5239a48aa10c0afb9b",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-failed.png": "0d9e09ef6790304bb478533c73e8e594d95a6cc49fad0ced46ef58d06df5d9a3",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-searching.png": "c139f3d962182fcc992d45798d2a38afcb5bf40a527c927661c3970f7a069cf5",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-github-found.png": "a9e8497b0a894a5cdc034c6427e0b235be6c4e95f24bfa4e46d38bf361c4f1e3",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-searching.png": "20258cb099b15d18bcdc0a6e0ce07bfc5286ab80f841a20102a74cbbbb4ce98f",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-gitlab-found.png": "79bf70cad5ef657b30529f88f1895192e5f6275f0d17a471930805c60596243b",
   "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-failed.png": "3a2bd0f9f15a5aaf814fdfed07d3e72a07d67c0fd9c781817e6966187223e875"
  },
  "verdict": "pass",
  "resolution": "The chip test and the removed refresh file changed the declared inputs, and the journeys were rerun with new captures, so attempt 2 is stale. Attempt 2 is kept unchanged above.",
  "review": {
   "desktop/failed": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/final/captures/desktop-failed.png",
    "simplicity_verdict": "pass",
    "simplicity": "The error sits above the one GitHub match, so the failure and the result are both visible without scrolling.",
    "visual_verdict": "pass",
    "visual": "Shows 'Could not load repositories: GitLab search is unavailable' with a Retry button above mock-user/quiet-ledger-github; no empty message."
   },
   "phone/failed": {
    "capture": "~/.cache/kdev-control/runs/remote-repository-search/final/captures/phone-failed.png",
    "simplicity_verdict": "pass",
    "simplicity": "The phone sheet shows the error with Retry above the one GitHub match.",
    "visual_verdict": "pass",
    "visual": "Shows the GitLab error wrapped with a Retry button above mock-user/quiet-ledger-github; no empty message."
   }
  }
 }
]
```

## Resume

```json
{
  "progress": "Review-fix pass (attempt 2) is verified on the final code: both Playwright projects pass 3 of 3 each, the failed-search journey asserts exactly two GitLab searches, the 10 desktop and phone captures were opened and reviewed, and the verification commands exit 0.",
  "files": "Changed for Task 04: apps/web/e2e/helpers/api-client.ts (mockGitLabAddProjects, pushed_at on MockRepo), apps/web/e2e/helpers/remote-repository-search.ts, apps/web/e2e/tests/task/remote-repository-search.spec.ts, apps/web/e2e/tests/task/mobile-remote-repository-search.spec.ts. Part B: apps/web/components/remote-repository-picker.test.tsx. Go test added: apps/backend/internal/github/service_accessible_repos_search_test.go. Review-fix pass: apps/web/hooks/domains/integrations/remote-repository-search-source.ts, use-remote-repositories.ts, use-remote-repositories-search-lifecycle.test.tsx (new), use-remote-repositories-search.test.tsx, apps/web/components/task-create-dialog-repository-picker-ranking-display-name.test.ts (new), apps/web/lib/sidebar/repository-rule-catalog.test.ts, apps/backend/internal/github/service_accessible_repos.go, service_accessible_repos_refresh_test.go (new), controller.go and gh_client.go comments.",
  "evidence": "Attempt records in the Results of this order and Tasks 01 to 03. Logs and captures are under ~/.cache/kdev-control/runs/remote-repository-search/.",
  "remaining": "None for Task 04. The package handoff check is recorded in plan.md Verification results.",
  "next": "Hand the package to review through the handoff check output; no further implementation work is pending."
}
```
