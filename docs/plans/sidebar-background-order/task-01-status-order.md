---
id: "01-status-order"
specification_version: 1
title: "Rank background tasks in Status views"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003
system_design:
  - ../../specs/ui/system-design/sidebar-effective-task-tree-state.md
acceptance_criteria:
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3
---

# Task 01: Rank background tasks in Status views

## Summary

Make Status distinguish background-only trees. Keep the same ordering across
complete lists, bounded queries and live activity changes.

## In scope

Add shared failing cases first. Propagate both purple signals into local and
server ranking, then verify refresh, selection and recovery.

## Out of scope

Runtime policy, schema changes, new controls and changes to Running.

## Acceptance

- Shared fixtures agree on both directions and tree precedence.
- Server ranking promotes an off-page task before slicing.
- Desktop and phone converge after live transitions and reconnect.

## ASCII UI preview

UI-01. Desktop sidebar and phone task list, Status descending then newest activity.
Covers AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1, AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2, AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3 in the desktop and phone live-order tests.

```text
Before                      After                       After tests finish
(yellow) Build    45m       (yellow) Build    45m       (yellow) Build    45m
(green)  Review    1m       (purple) Tests     5m       (green)  Review    1m
(purple) Tests     5m       (green)  Review    1m       (green)  Tests     5m
```

Only row order changes. Parentheses stand for existing icons. Times and names
are illustrative, with no newer activity on job exit. Keep the selected row
and its current styling on both layouts.

See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/orchestrator/parked_projection.go",
    "apps/backend/internal/orchestrator/parked_projection_test.go",
    "apps/backend/internal/orchestrator/turn_activity.go",
    "apps/backend/internal/task/models/sidebar_task_view.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_base.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_conformance_test.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_sql.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_page_window.go",
    "apps/backend/internal/task/repository/sqlite/sidebar_task_query_running_test.go",
    "apps/backend/internal/task/repository/testdata/sidebar-local-conformance.json",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/sidebar_task.go",
    "apps/backend/internal/task/service/sidebar_task_test.go",
    "apps/web/components/task/mobile/session-task-switcher-sheet-item.test.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-item.ts",
    "apps/web/components/task/task-session-sidebar-item.ts",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/e2e/tests/task/mobile-parked-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-sidebar-running-first-activity-sort.spec.ts",
    "apps/web/e2e/tests/task/parked-background-work-helpers.ts",
    "apps/web/e2e/tests/task/parked-background-work.spec.ts",
    "apps/web/e2e/tests/task/sidebar-running-first-activity-sort-helpers.ts",
    "apps/web/e2e/tests/task/sidebar-running-first-activity-sort.spec.ts",
    "apps/web/lib/sidebar/apply-view-effective-state.test.ts",
    "apps/web/lib/sidebar/apply-view.ts",
    "apps/web/lib/sidebar/effective-task-tree-state.ts",
    "apps/web/lib/sidebar/sidebar-local-conformance.test.ts",
    "apps/web/lib/sidebar/sidebar-local-order.ts",
    "apps/web/lib/sidebar/sidebar-local-projection.ts",
    "apps/web/lib/sidebar/sidebar-local-view.ts",
    "apps/web/lib/sidebar/sidebar-task-page-cache.ts",
    "apps/web/lib/ws/handlers/session-activity.ts",
    "apps/web/lib/ws/handlers/task-lookup.ts",
    "apps/web/lib/ws/handlers/task-status-summary.ts",
    "apps/web/lib/ws/handlers/tasks-activity.test.ts",
    "apps/web/lib/ws/handlers/tasks-status-summary.test.ts"
  ],
  "scenarios": [
    {
      "id": "tree-rank",
      "ac": [
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2"
      ],
      "owner": "01-status-order",
      "setup": "Seed generating, parked, explicit background with RUNNING, idle, backlog and nested mixed trees. Include two purple peers.",
      "action": "Compare ascending and descending Status with activity ties. Filter the active child, collapse its parent and repeat with Running and grouping.",
      "expected": "Exact same IDs locally and in SQL. Foreground wins over parked, then background beats idle descending. Reverse ranks ascending, keep secondary direction, counts, groups and Running intact.",
      "check": "Run Go and Vitest conformance and effective state tests. Save ordered IDs and unchanged control results.",
      "surfaces": []
    },
    {
      "id": "page-refresh",
      "ac": [
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3"
      ],
      "owner": "01-status-order",
      "setup": "Use small pages with a later idle row and missing signals.",
      "action": "Turn on parking for that row, fetch pages again then clear it.",
      "expected": "Global first page promotes then releases that ID. Concatenated stable pages contain every ID once.",
      "check": "Run TestSidebarBackgroundPageRefresh and retain page IDs for each snapshot. Check authorized snapshot injection, foreign scope exclusion, tombstones and prompt invalidation in the service, orchestrator and WebSocket suites.",
      "surfaces": []
    },
    {
      "id": "live-order",
      "ac": [
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.1",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.2",
        "AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003.3"
      ],
      "owner": "01-status-order",
      "setup": "Select an active UI-01 task and seed 99 more active rows so a newly parked row crosses the 100-row page boundary.",
      "action": "Choose Status descending then latest activity. Keep 100 active rows on page one, start and park a background job, settle one covering task to admit the parked row, resume generation, park again and finish. Reconnect and reload.",
      "expected": "UI-01 order follows accepted updates without reload. A parked row moves from outside page one into its last position when a covering active task settles, then leaves again after settling. Reconnect and reload agree with the final page membership.",
      "check": "Run both live Status order Playwright cases. Assert server page IDs and rendered row membership around the live boundary, verify activity icon transitions, capture ordered and settled states, inspect against UI-01 and shared UI review.",
      "surfaces": [
        "desktop/ordered",
        "desktop/settled",
        "phone/ordered",
        "phone/settled"
      ]
    }
  ]
}
```

## Verification

Run the scenario checks above locally. The highest risk is a correct-looking
first page that omits an older background task. Seed the 100-row page boundary
before the job starts and retain before/after IDs plus screenshots on each
viewport. Use the real server projection and rendered membership for the paged
case. Run the existing shared
[UI review](../../../.agents/skills/qa/references/ui-review.md) on those captures.
Record the revision, commands and observed results per scenario.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run TestParked -count=1 && go test -trimpath ./internal/task/service -run TestQuerySidebarTaskPage -count=1)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'TestSidebar(LocalViewSQLiteConformance|BackgroundPageRefresh|TaskWideRunningRank)' -count=1)
(cd apps/web && pnpm test lib/sidebar/sidebar-local-conformance.test.ts lib/sidebar/apply-view-effective-state.test.ts lib/ws/handlers/tasks-status-summary.test.ts components/task/mobile/session-task-switcher-sheet-item.test.ts lib/ws/handlers/tasks-activity.test.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/sidebar-running-first-activity-sort.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-sidebar-running-first-activity-sort.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/task/parked-background-work.spec.ts -- --retries=0 -g "live Status order")
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/task/mobile-parked-background-work.spec.ts -- --retries=0 -g "live Status order")
git diff --check
```

## Files likely touched

See the scenario inputs for the exact paths. Update the manifest for any
additional service wiring, query model and invalidation files before recording proof.

## Dependencies

None.

## Risks

A generic RUNNING state can mask purple activity. A stale read can undo promotion.
Check both SQL dialects when adapting the query. SQLite fixtures alone leave
PostgreSQL execution unverified.

## Parallelism

sequential

## Inputs

Requirement 003, Background priority in the paired design and the existing
Running and local conformance cases listed above.

## Results
Initial failures are retained in the private run folders. The cycle-order regression was reproduced before its fix. The refreshed live browser journey mounts the Status view before launching the job, seeds 99 covering tasks, and asserts that live invalidation admits the parked task at the 100-row boundary. The journey waits for task-created, park, foreground-resume, repark, and settle notifications before checking the UI. Attempt 5 records the web tests, typecheck, lint, formatting, desktop and phone live-boundary cases, and the interrupted fresh backend replay. Existing attempt-4 backend evidence is reused because no backend source or test file changed in this fixup. The backend replay limitation is recorded explicitly; it is not counted as a new pass.

```json
[
  {
    "id": "tree-rank",
    "attempt": 1,
    "revision": "d4e3867497 + working tree",
    "digest": "440fb97628caf20bbfc1ba322c096d2456e0f8731bb798119df0a55a69f08cd1",
    "observed": "Vitest passed 196 tests. SQL and local order were yellow, purple, older, idle descending and idle, purple, older, yellow ascending. A generating grandchild promoted the parent. Clearing the included children restored idle placement. Existing group and Running controls passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/web.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/typecheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/web.log": "ec349b98d7b20f2f3c22c24b81f9abb1a2866496bdb58285d5f93610931590ef",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/go.log": "5e262d14797cda2e85f66302c4307b059c319c51e471a46ae7f5adf8b33dbd57",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/typecheck.log": "c51dbe8aa94ac2c3638181ec4c43c60b7540f89a95b47a0f08bae2b02648f846"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "page-refresh",
    "attempt": 1,
    "revision": "d4e3867497 + working tree",
    "digest": "440fb97628caf20bbfc1ba322c096d2456e0f8731bb798119df0a55a69f08cd1",
    "observed": "TestSidebarBackgroundPageRefresh passed on PostgreSQL 17 and SQLite. First page contained c-active and b-background, then c-active and a-idle while parked, then the original pair. The remaining ID appeared alone on page two in every snapshot.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/go.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/go.log": "5e262d14797cda2e85f66302c4307b059c319c51e471a46ae7f5adf8b33dbd57"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "live-order",
    "attempt": 1,
    "revision": "d4e3867497 + working tree",
    "digest": "440fb97628caf20bbfc1ba322c096d2456e0f8731bb798119df0a55a69f08cd1",
    "observed": "Desktop Chromium and emulated mobile Chrome each showed build, tests, review then build, review, tests without reload. The two-task HTTP page and selected URL agreed. Reload confirmed final order. Separate controls exercised running trees and foreground resume. Peer ties, filtered subtree and off-page promotion were verified in focused tests.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/desktop.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/phone.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/desktop-control.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/phone-control.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/resume.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/desktop.log": "abbe8d227ca92a522fef7c19f6d60d028d14833a2c07b041043bdf83544890ca",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/phone.log": "18de9199ea223b1aa69b069b87f005c7133351f8562800474d01e50a9f49da05",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/desktop-control.log": "5f86fcba9e1b38f6f5fab691aa42b863f942df4ce12d423fc64508c3c7e445ce",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/phone-control.log": "77eaddba085ac6bd90d1db6c8d3ff648fecc7232b3f2f42af5f8e572479c6ab8",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/resume.log": "e158469d9fb6037a3ac157780db2f76a1b1cab7e4fa21a6df5fc48e61cdf9ad7",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png": "758ad055a18def6856e8039534a42bad04510d5de502cfd76bf7a22dd87f50cd",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png": "f65f164e12b81e62aad8054c6a96a717788161cbd84b127e289a2e548af00c61",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png": "bc3ac5554b6fb3b3ba7fa5ae6682c614b71b53d7b1fa5ce486ff607166f10b30",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png": "33880d67b9e4ecc4254cc82e2e935a1874054295a036c740497df20bcf0be928"
    },
    "verdict": "pass",
    "review": {
      "desktop/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control or manual refresh. Selection follows the same task.",
        "visual_verdict": "pass",
        "visual": "Purple ring between the running indicator and the selected check.The time and repository lines remain aligned."
      },
      "desktop/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control or manual refresh. Selection follows the same task.",
        "visual_verdict": "pass",
        "visual": "The selected review row is second. The last row has a check.The time and repository lines remain aligned."
      },
      "phone/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control or manual refresh. Selection follows the same task.",
        "visual_verdict": "pass",
        "visual": "Purple ring between the running indicator and the selected check. The phone labels and menus fit inside the drawer."
      },
      "phone/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control or manual refresh. Selection follows the same task.",
        "visual_verdict": "pass",
        "visual": "The selected review row is second. The last row has a check. The phone labels and menus fit inside the drawer."
      }
    }
  },
  {
    "id": "tree-rank",
    "attempt": 2,
    "resolution": "Extended the shared cases and phone projection coverage.",
    "revision": "d4e3867497 + review corrections",
    "digest": "17379c458e03ec1df80890fc8745e56c546101149b8069dc91ed73e68c4b4fdf",
    "observed": "205 web tests passed. SQLite and local views agreed on nested RUNNING background work, prompt masking, backlog, both directions, state grouping, filtering and the independent Running sort.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/web.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/typecheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/web.log": "fd33eea5d40281a6b2d2d2a889ea75d7cd50afde9a9dfe829c91884828b7a3bb",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/go.log": "60ddb0b95ca864159f63cb735f0a2e80c65b50f32eb53709902dbe91d0328db8",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/typecheck.log": "c51dbe8aa94ac2c3638181ec4c43c60b7540f89a95b47a0f08bae2b02648f846"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "page-refresh",
    "attempt": 2,
    "resolution": "Three prompt transition regressions failed before the change. Use board fallback and refresh unknown off-page rows on prompt transitions.",
    "revision": "d4e3867497 + review corrections",
    "digest": "17379c458e03ec1df80890fc8745e56c546101149b8069dc91ed73e68c4b4fdf",
    "observed": "Both engines placed a collapsed parked tree on page one ahead of b-background, then removed it on a permission prompt. Service and orchestrator tests verified authorization, snapshot replacement, sort eligibility and removal of settled or deleted IDs. Single and multi-board caches and off-page rows refreshed when prompts appeared and cleared.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/parked.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/service.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/web.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/parked.log": "c8d188218f65f43922c95f8ae0783b12b2e40a5611fa304fad0b62d5896dd67d",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/service.log": "14825d7c636374d74c25550e6fdde33fee3fde0b062ac5b41323037e264a17df",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/go.log": "60ddb0b95ca864159f63cb735f0a2e80c65b50f32eb53709902dbe91d0328db8",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/web.log": "fd33eea5d40281a6b2d2d2a889ea75d7cd50afde9a9dfe829c91884828b7a3bb",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/red.log": "701ea0151c24518c02ce2dedd5ce2d1e57079b181b0007ad0ff59977c8059115"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "live-order",
    "attempt": 2,
    "resolution": "Mounted both views before the launch and resumed work while the list remained open.",
    "revision": "d4e3867497 + review corrections",
    "digest": "17379c458e03ec1df80890fc8745e56c546101149b8069dc91ed73e68c4b4fdf",
    "observed": "Desktop and emulated phone showed tests below build when parked, above build after a user message and below it again after settling into background work. Finishing the job moved tests below the newer review peer without reload. Server page membership and selection agreed before and after reload. Both Running control suites passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/desktop.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/phone.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/desktop-control.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/phone-control.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/desktop.log": "6643db83b818df18868f24952591aa2239eba29c14b2b6b24099895b206946f3",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/phone.log": "fec1f290aa1315ac28152dbf72883fa69f5e3e0d5af5aad767097fadbf045ec1",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/desktop-control.log": "4facb2cf827fb720740bd22955b2abfb7060a9b741b7ad46f3e5645d5af1a11f",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/phone-control.log": "f747fa996a50d1c0aa7d7fbac6df3877b6d64d1762de5a202b19ceb835a6fce5",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png": "92ad1a2893d93316e7b67971a0da773c080f28b9a3a2e7ad786cab97c9a24a07",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png": "dc66c4ca5c753514e682788bd77d8c7dc81b6351397479e9b65af6ed7b27310c",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png": "704ca2f242c0f4bf23d651326a661516a6c676ee9579f0a17338f97ba32aeb52",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png": "2aa8d984431f8687355656858cad7cd8a46757202af0501c34b803db11c3ecfb"
    },
    "verdict": "pass",
    "review": {
      "desktop/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Purple task clearly separates the selected running row and the completed row.Timestamps remain aligned under the titles."
      },
      "desktop/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Two check icons align under the running row. Review now precedes tests.Timestamps remain aligned under the titles."
      },
      "phone/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Purple task clearly separates the selected running row and the completed row. Labels and menus fit the drawer."
      },
      "phone/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-review/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Two check icons align under the running row. Review now precedes tests. Labels and menus fit the drawer."
      }
    }
  },
  {
    "id": "tree-rank",
    "attempt": 3,
    "resolution": "The shared SQL case initially failed without a runtime snapshot. Populate parked IDs from fixture tasks. Removed the unused state bucket export and corrected the comparator references.",
    "revision": "d4e3867497 + review corrections",
    "digest": "25ad891e961717081b4bfc48a1d74b499fee3b09dc147ba2b2b835f06a64c5d6",
    "observed": "All 135 web conformance cases passed, also covered in the 205-test focused run. Typecheck and changed-file lint passed. Both SQL and local paths ranked a parked-only root and a parked child of a resting parent, with generating and permission signals taking precedence. SQLite and local views agreed on nested RUNNING background work, prompt masking, backlog, both directions, state grouping, filtering and the independent Running sort.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/web.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/web-all.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/typecheck.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/red.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/oxlint.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/web.log": "59314cb04b1dbaad4324807894421779fe6dd2639b7049b2a491fcdba3fb36d5",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/web-all.log": "6d7cadb16c0dec26d635fc13769fb8fd7bc8b4dafee276c8c1cf321acd5a7e2a",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/go.log": "93172ada3ed237809b99d997b3918a6004ffb942769c78ebfab7932039abb607",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/typecheck.log": "c51dbe8aa94ac2c3638181ec4c43c60b7540f89a95b47a0f08bae2b02648f846",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/red.log": "a70319eab25e630f73af633bc5f4efb19edb6803404c86f1c52f45ab4e724186",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/oxlint.log": "349563866298a31d91636ad38e36acd6a49b5e1b89a033c3a0d3540cf87bfa62"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "page-refresh",
    "attempt": 3,
    "resolution": "Reran both engines and the projection and authorization checks alongside the extended shared fixture.",
    "revision": "d4e3867497 + review corrections",
    "digest": "25ad891e961717081b4bfc48a1d74b499fee3b09dc147ba2b2b835f06a64c5d6",
    "observed": "Both engines placed a collapsed parked tree on page one ahead of b-background, then removed it on a permission prompt. Service and orchestrator tests verified authorization, snapshot replacement, sort eligibility and removal of settled or deleted IDs. Single and multi-board caches and off-page rows refreshed when prompts appeared and cleared.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/parked.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/service.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/engines.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/web-all.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/parked.log": "18a232998055d378db343def4193fb7da5b0cc7e39a74162aa7b8ed4a4b901ec",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/service.log": "1662ba6ec5c40663cd4366f4d194ad1fbdbced3290b194d325663d73c069e74c",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/engines.log": "bbeda45f27fc474e0ffe3b3cf377976dd6bb226d0e32d2e5e247db8c5053a459",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/web-all.log": "6d7cadb16c0dec26d635fc13769fb8fd7bc8b4dafee276c8c1cf321acd5a7e2a"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "live-order",
    "attempt": 3,
    "resolution": "Reran the live and control cases together per browser after making the bucket order private.",
    "revision": "d4e3867497 + review corrections",
    "digest": "25ad891e961717081b4bfc48a1d74b499fee3b09dc147ba2b2b835f06a64c5d6",
    "observed": "Desktop and emulated phone showed tests below build when parked, above build after a user message and below it again after settling into background work. Finishing the job moved tests below the newer review peer without reload. Server page membership and selection agreed before and after reload. Both Running control suites passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/desktop.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/phone.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/desktop.log": "71e0914da968c9b2d960820e88d6155008c3a0c8f24f4569b21d37536cb2a291",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/phone.log": "dcf8c2a791864db4caacc43ddbefe2030c8d523095af51bd5d016d5c651dc8e2",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png": "a4335ed8d2eff3b4a2bc2ecdd6c3a8cabe99852935fce03a1ff39ef3355e9838",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png": "a1615c2d4cec5d4fd312c3b4ec500ec32206e9d9ac500ec15c6b34b8bf76af8c",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png": "45d08775646e9a195eb35d1f6f5f9e56954a48ee4040e7ba3232a5f8ba38de90",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png": "ad983d2e04f618834f5adc257469b087dbbf62bc0c73bca4634996864a3554b9"
    },
    "verdict": "pass",
    "review": {
      "desktop/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Purple task clearly separates the selected running row and the completed row.Timestamps remain aligned under the titles."
      },
      "desktop/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Two check icons align under the running row. Review now precedes tests.Timestamps remain aligned under the titles."
      },
      "phone/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Purple task clearly separates the selected running row and the completed row. Labels and menus fit the drawer."
      },
      "phone/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-parity/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "No manual refresh or selection change. The selected build remains highlighted.",
        "visual_verdict": "pass",
        "visual": "Two check icons align under the running row. Review now precedes tests. Labels and menus fit the drawer."
      }
    }
  },
  {
    "id": "tree-rank",
    "attempt": 4,
    "resolution": "Refreshed all scenario evidence after the test-only lint cleanup.",
    "revision": "6b005bfddad9efa496c23d3a8a21c697251ac4f9",
    "digest": "88ac817e57116ecb7c4937c0fd77fb3bec59aedf5c51803b10c000f846ce36a5",
    "observed": "Both repository engines and local projections passed the shared nested Status fixtures, including parked-only tasks, prompt precedence, RUNNING background work, backlog, both directions, state grouping, filtering and the independent Running sort. All 205 focused web tests and typecheck passed. The desktop and phone Running controls passed as part of the six browser cases.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/web.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/typecheck.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-running.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-running.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-publication/commit-retry.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log": "b05c333022293495bd1d933ca9cde34cdd6a642094fb51cb6cee8281bdebdcd4",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log": "0a60c05a046dfd2a8a514969e6bd44db6109fd77ab1ff157491c57c934390225",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/web.log": "e482045fe4bea0b6d74fde90bc6423d6e2fe47a91f176c9bd3a400d5723c4eb4",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/typecheck.log": "c51dbe8aa94ac2c3638181ec4c43c60b7540f89a95b47a0f08bae2b02648f846",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-running.log": "28d762961acca87c2120ceed911785e5e4b0dbd9eeef62d5f0a5a2b92a0f7c04",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-running.log": "2efeb278b80b57bcbcfa5ca7a61c5fe00be160fc0515ac27584600d9969a27fe",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-publication/commit-retry.log": "3ab73635dc0eb18c30258788caa6999448cdba09786cfc5e01af0fec8692c620"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "page-refresh",
    "attempt": 4,
    "resolution": "Refreshed all scenario evidence after the test-only lint cleanup.",
    "revision": "6b005bfddad9efa496c23d3a8a21c697251ac4f9",
    "digest": "88ac817e57116ecb7c4937c0fd77fb3bec59aedf5c51803b10c000f846ce36a5",
    "observed": "SQLite and PostgreSQL page refresh checks passed for parked promotion, permission-prompt removal and nested descendants. Service and orchestrator tests passed for workspace authorization, server snapshot injection, sort eligibility and settled or deleted IDs. Single and multi-board cache tests passed for prompt transitions on and off, including off-page tasks.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/web.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log": "b05c333022293495bd1d933ca9cde34cdd6a642094fb51cb6cee8281bdebdcd4",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log": "0a60c05a046dfd2a8a514969e6bd44db6109fd77ab1ff157491c57c934390225",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/web.log": "e482045fe4bea0b6d74fde90bc6423d6e2fe47a91f176c9bd3a400d5723c4eb4"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "live-order",
    "attempt": 4,
    "resolution": "Refreshed all scenario evidence after the test-only lint cleanup.",
    "revision": "6b005bfddad9efa496c23d3a8a21c697251ac4f9",
    "digest": "88ac817e57116ecb7c4937c0fd77fb3bec59aedf5c51803b10c000f846ce36a5",
    "observed": "All six desktop and emulated phone browser cases passed. Live Status sorting promoted the task when it parked, restored foreground priority on a user message, and demoted it after it settled. The selected task and first-page membership stayed correct across updates and reload. Four fresh ordered and settled screenshots were visually checked and compressed.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-running.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-running.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-live.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-live.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/manifest.json"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-running.log": "28d762961acca87c2120ceed911785e5e4b0dbd9eeef62d5f0a5a2b92a0f7c04",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-running.log": "2efeb278b80b57bcbcfa5ca7a61c5fe00be160fc0515ac27584600d9969a27fe",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-live.log": "eef7020c8d184e1f7a7d7c9906d4ffd98a33aa90439f075d2ed45aec987b6d6c",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-live.log": "a6f2974896f9a0f3946264d3b06626ead017aa5d3e718abcc2cec8156f50f29d",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/manifest.json": "dda5140b537394be1addecf2b32ca24a0d2a99a02cc732b9805a897bb08bdb6f",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png": "1d6596a930f882734431231be31a9aef0dd01a83cc2c78aa84e4274c88af8397",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png": "66de0682b7ac7a333e4402a155e91fd36437a025691103202efa0945681ffd1e",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png": "6edff3415c9db45d0dda4a92a57e6fd42b9214948c12e67f81eb7352b7c9c762",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png": "2126d14b6e9584edef4d72c2e17e80d55349863dc3ea86f6caafa09c4bc03a97"
    },
    "verdict": "pass",
    "review": {
      "desktop/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "The purple row sits between the selected running task and the completed idle task."
      },
      "desktop/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "After settling, the task moves below the newer completed task without a reload."
      },
      "phone/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "The phone drawer shows the same running, purple background, then idle order."
      },
      "phone/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "The phone drawer moves the settled task below the idle peer without a reload."
      }
    }
  },
  {
    "id": "tree-rank",
    "attempt": 5,
    "revision": "51e883f6a38e76e6f8a0843dbedc627f4f8a890f + verified working tree",
    "digest": "1c3faf4fb8d55c74bb0cadda1b18cce6b717e3dcde3d41f67a7f79fd2b4a2a03",
    "observed": "The malformed-cycle regression asserts both input orders return ranks [2, 2, 1] and place the background peer after both cycle members. The focused web suite passed 206 tests; typecheck, full web Oxlint, and Prettier passed. The first Oxlint run caught the new case making its describe callback 110 lines; moving it into a separate describe fixed the limit. SQLite/local conformance and Running controls reuse attempt-4 evidence for unchanged backend and control inputs. A fresh -trimpath replay passed the orchestrator tests, but the service compile remained active for over seven minutes under shared-host load and was stopped; the SQLite replay did not start.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/web-fixed.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/typecheck-fixed.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/oxlint-fixed.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/prettier-fixed.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/go-refresh.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-running.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-running.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/web-fixed.log": "64f57a680a32a290091b3e9c9ffbc0c994468c5de1998239a42a0b62f77a15d1",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/oxlint-fixed.log": "c0c3db823b15e69be58fd63bad772bd1a62b63e82e9f14a2d26ea9f2337ffd4a",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/prettier-fixed.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/go-refresh.log": "4bcb9a2b89e4a6a800b38e44e3a923295ccf6af3067172cd5cb812f77d0ea060",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log": "b05c333022293495bd1d933ca9cde34cdd6a642094fb51cb6cee8281bdebdcd4",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log": "0a60c05a046dfd2a8a514969e6bd44db6109fd77ab1ff157491c57c934390225",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-desktop-running.log": "28d762961acca87c2120ceed911785e5e4b0dbd9eeef62d5f0a5a2b92a0f7c04",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/e2e-phone-running.log": "2efeb278b80b57bcbcfa5ca7a61c5fe00be160fc0515ac27584600d9969a27fe",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/typecheck-fixed.log": "c51dbe8aa94ac2c3638181ec4c43c60b7540f89a95b47a0f08bae2b02648f846"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Refreshes attempt-4 evidence for the current plan inputs; reuses only backend and control evidence whose source and test inputs are unchanged, and records the incomplete fresh backend replay explicitly."
  },
  {
    "id": "page-refresh",
    "attempt": 5,
    "revision": "51e883f6a38e76e6f8a0843dbedc627f4f8a890f + verified working tree",
    "digest": "1c3faf4fb8d55c74bb0cadda1b18cce6b717e3dcde3d41f67a7f79fd2b4a2a03",
    "observed": "Desktop Chromium and mobile Chrome passed the live 100-row page-boundary journey. The parked task remained off page one while all 100 active rows covered it; settling one covering task caused live invalidation to admit the parked task at position 100. Foreground resume, reparking, settled demotion and reload membership all passed using causal WebSocket waits. SQLite/PostgreSQL, service and orchestrator page-refresh evidence is reused from attempt 4 because those backend source and test inputs are unchanged. The fresh -trimpath service replay did not finish, and the SQLite replay did not start; see go-refresh.log.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-desktop-live.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-phone-live.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/go-refresh.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-desktop-live.log": "f21515f8403f02c6be77e8d381b0a08bf7dc4e845af808d0d412b8ddf1e78c26",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-phone-live.log": "7063e599b26fcb31301d576f80333414f4a9e856af2ee36469ca968dc5328ec3",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/go-refresh.log": "4bcb9a2b89e4a6a800b38e44e3a923295ccf6af3067172cd5cb812f77d0ea060",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/go.log": "b05c333022293495bd1d933ca9cde34cdd6a642094fb51cb6cee8281bdebdcd4",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-4/sqlite.log": "0a60c05a046dfd2a8a514969e6bd44db6109fd77ab1ff157491c57c934390225"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Refreshes attempt-4 evidence for the current plan inputs; reuses only backend and control evidence whose source and test inputs are unchanged, and records the incomplete fresh backend replay explicitly."
  },
  {
    "id": "live-order",
    "attempt": 5,
    "revision": "51e883f6a38e76e6f8a0843dbedc627f4f8a890f + verified working tree",
    "digest": "1c3faf4fb8d55c74bb0cadda1b18cce6b717e3dcde3d41f67a7f79fd2b4a2a03",
    "observed": "All six desktop Chromium and mobile Chrome browser cases passed: the two Running control cases on each viewport and the two live Status cases. Live page membership crossed the 100-row boundary, the task resumed foreground priority, reparking restored its parked position, and settling removed it from page one without reload. The selected task remained stable and reload agreed with final membership. Visual review reuses the four existing ordered/settled desktop and phone captures because row styling and layout are unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-desktop-live.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-phone-live.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-desktop-running.log",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-phone-running.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-desktop-live.log": "f21515f8403f02c6be77e8d381b0a08bf7dc4e845af808d0d412b8ddf1e78c26",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-phone-live.log": "7063e599b26fcb31301d576f80333414f4a9e856af2ee36469ca968dc5328ec3",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-desktop-running.log": "142f37db64fea35825a8910dca98a0cd25ad458a4263e2080a9af487a2321c4f",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/.kandev-artifacts/runs/status-order-attempt-5/e2e-phone-running.log": "d514bd1ddc0ee7b5434f5e948bd24c144999a09fd59f673a43b1a5d98435bd47",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png": "1d6596a930f882734431231be31a9aef0dd01a83cc2c78aa84e4274c88af8397",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png": "66de0682b7ac7a333e4402a155e91fd36437a025691103202efa0945681ffd1e",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png": "6edff3415c9db45d0dda4a92a57e6fd42b9214948c12e67f81eb7352b7c9c762",
      "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png": "2126d14b6e9584edef4d72c2e17e80d55349863dc3ea86f6caafa09c4bc03a97"
    },
    "verdict": "pass",
    "review": {
      "desktop/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "The purple row sits between the selected running task and the completed idle task."
      },
      "desktop/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/parked-background-work-live-status-order-while-a-background-job-settles--desktop-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "After settling, the task moves below the newer completed task without a reload."
      },
      "phone/ordered": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-ordered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "The phone drawer shows the same running, purple background, then idle order."
      },
      "phone/settled": {
        "capture": "/home/worker/.kandev/tasks/the-purple-running-t_vmyd1b7c/kdlbs-kandev/apps/web/.pr-assets/status-background-order/mobile-parked-background-work-live-status-order-while-a-background-job-settles--phone-settled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected running task stays selected through the live updates.",
        "visual_verdict": "pass",
        "visual": "The phone drawer moves the settled task below the idle peer without a reload."
      }
    },
    "resolution": "Refreshes attempt-4 evidence for the current plan inputs; reuses only backend and control evidence whose source and test inputs are unchanged, and records the incomplete fresh backend replay explicitly."
  }
]
```
