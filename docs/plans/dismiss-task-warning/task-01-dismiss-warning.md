---
id: 01-dismiss-warning
specification_version: 1
title: Dismiss warning
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-INTERRUPTED-TASK-INDICATOR-001
system_design:
  - ../../specs/tasks/system-design/interrupted-task-indicator.md
acceptance_criteria:
  - AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.11
  - AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12
  - AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.13
---



# Task 01: Dismiss warning

## Summary

Acknowledge the restart indicator from one task's menu. Keep the warning
consistent across views without changing the underlying conversation.

## In scope

Implement the [technical approach](plan.md#technical-approach), translate
all locales and document the action in sessions-and-review.md.
Also correct the two E2E assertion failures reported on PR #6048 without
changing product behavior.

## Out of scope

Bulk dismissal, product prompt-delivery behavior, chat notice changes and new
error actions.

## Acceptance

- Offer the action only for a visible restart warning with a known stamp.
- Dismiss only the observed warning and propagate the committed result.
- Keep changed warnings safe and provide localized failure and retry.
- Accept both observed Bubblewrap permission-message wordings and verify
  prompt delivery after reload even if recovery has already consumed the queue.

## ASCII UI preview

UI-01 and UI-02 cover AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.11, AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12, AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.13 in the desktop and phone browser checks.

```text
UI-01 Desktop sidebar                 UI-02 Phone switcher
[!] Task  (right-click)               [!] Task  [...]
  +--------------------+              +--------------------+
  | Dismiss warning    |              | Task               |
  | Dismiss turn error |              | Dismiss warning    |
  +--------------------+              | Dismiss turn error |
                                      +--------------------+
Success  [ordinary status] Task       Failure  [!] Task + error toast
```

Keep these localized rows together in the existing menu or scrolling sheet.
Each row appears independently. The sketch shows both for illustration.
Selection closes the menu. A failed action remains available on reopen.
The pending action is disabled. Spacing and icon artwork are illustrative.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6048.json",
    "apps/backend/internal/task/dto/task_interruption_test.go",
    "apps/backend/internal/task/repository/sqlite/task_interruption.go",
    "apps/backend/internal/task/repository/sqlite/task_interruption_regression_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_interruption_test.go",
    "apps/backend/internal/task/models/task_interruption.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/task_handoffs_cas.go",
    "apps/backend/internal/task/service/service_task_interruption.go",
    "apps/backend/internal/task/service/service_task_interruption_test.go",
    "apps/backend/internal/task/service/service_events.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_operations_interruption_test.go",
    "apps/backend/internal/orchestrator/interrupted_task_warning.go",
    "apps/backend/internal/orchestrator/resume_attempt.go",
    "apps/backend/internal/orchestrator/resume_attempt_interruption_test.go",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/lib/kanban/map-task.ts",
    "apps/web/lib/ws/handlers/task-merge.ts",
    "apps/web/lib/ws/handlers/tasks-activity.test.ts",
    "apps/web/lib/api/domains/task-interruption-api.ts",
    "apps/web/hooks/use-task-interruption.ts",
    "apps/web/hooks/use-task-interruption.test.tsx",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.test.ts",
    "apps/web/lib/state/task-interruption-update.ts",
    "apps/web/scripts/lib/zh-hant-overrides.json",
    "apps/web/hooks/domains/kanban/workflow-snapshot-live-markers.ts",
    "apps/web/e2e/tests/task/task-interrupted-icon.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-interrupted-icon.spec.ts",
    "apps/web/e2e/tests/docker/userns-sandbox.spec.ts",
    "apps/web/e2e/tests/session/session-recovery.spec.ts",
    "apps/web/e2e/helpers/interrupted-prompt-recovery.ts",
    "apps/web/components/task/task-session-sidebar-aggregate.ts",
    "apps/web/components/task/task-session-sidebar-item.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-item.ts",
    "apps/web/components/task/task-switcher-types.ts",
    "apps/web/components/task/task-switcher-action-items.tsx",
    "apps/web/components/task/task-switcher-action-items.test.tsx",
    "apps/web/components/task/task-switcher-context-menu.test.tsx",
    "apps/web/components/task/task-switcher-context-menu-items.tsx",
    "apps/web/components/task/task-switcher-context-menu.tsx",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/components/task/mobile/task-switcher-drawer.tsx",
    "apps/web/lib/ws/handlers/kanban.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "stale",
      "ac": [
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12",
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.13"
      ],
      "owner": "01-dismiss-warning",
      "risk": "high",
      "cadence": "early",
      "setup": "Seed two scoped markers plus legacy state and a turn error",
      "action": "Replace one token at equal time before submitting the old stamp, then submit the fresh stamp",
      "expected": "Stale write changes nothing. Fresh write hides the warning and preserves scoped acknowledgements, unrelated metadata and the turn error. Unauthorized writes fail.",
      "check": "TestDismissTaskInterruption with persisted readback and event assertions",
      "surfaces": []
    },
    {
      "id": "dismiss",
      "ac": [
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.11",
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12",
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.13"
      ],
      "owner": "01-dismiss-warning",
      "setup": "Marked task with turn error, plain and terminal controls, and a second marked task",
      "action": "Open sidebar menu or phone sheet, force request failure, retry, reload board and seed a fresh interruption",
      "expected": "Only eligible single task offers dismissal. A pending request stays disabled when the menu remounts, then becomes retryable after failure. Failure leaves warning and toast. Success restores normal icon live and after reload, keeps error, selection, history and sibling task intact. New warning appears.",
      "check": "Both managed Playwright specs and focused Vitest checks below",
      "surfaces": [
        "desktop/menu",
        "desktop/pending",
        "desktop/failure",
        "desktop/stale",
        "desktop/dismissed",
        "desktop/reloaded",
        "desktop/new-warning",
        "phone/menu",
        "phone/pending",
        "phone/failure",
        "phone/dismissed",
        "phone/reloaded",
        "phone/new-warning-reloaded-rows",
        "phone/new-warning"
      ]
    },
    {
      "id": "snapshot-recovery",
      "ac": [
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12"
      ],
      "owner": "01-dismiss-warning",
      "risk": "high",
      "cadence": "early",
      "setup": "Cache a dismissed warning while a workflow snapshot request is in flight, with no overlapping live update",
      "action": "Apply an authoritative full task DTO with omitted false and empty interruption fields, then apply a partial live DTO with both fields omitted",
      "expected": "The full snapshot clears stale warning state. A partial snapshot preserves cached state, an overlapping newer live marker remains authoritative, and a 404 dismissal response clears the submitted stale stamp locally.",
      "check": "Task DTO serialization, not-found correction event, useAllWorkflowSnapshots authoritative/partial/live-marker regressions, and useTaskInterruption 404 reconciliation",
      "surfaces": []
    },
    {
      "id": "dismissal-recovery-retry",
      "ac": [
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12"
      ],
      "owner": "01-dismiss-warning",
      "risk": "high",
      "cadence": "early",
      "setup": "Store a scoped interruption marker and a matching recovery settlement token, then dismiss the warning",
      "action": "Retry the exact recovery settlement and write a previously loaded full task after dismissal",
      "expected": "The same settlement cannot restore a dismissed marker, stale full-task metadata cannot restore any interruption key, and a distinct later interruption becomes visible.",
      "check": "Dismissed interruption retry and stale full-task write repository regressions",
      "surfaces": []
    },
    {
      "id": "resume-after-dismissal",
      "ac": [
        "AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12"
      ],
      "owner": "01-dismiss-warning",
      "risk": "high",
      "cadence": "early",
      "setup": "A recovery-owned session has pending recovery metadata, while its task has unrelated metadata and no interruption scalar",
      "action": "Capture the successful full task read and finish recovery settlement",
      "expected": "The empty marker is captured as authoritative and pending recovery metadata is cleared",
      "check": "CaptureInterruptedMarkerWithUnrelatedTaskMetadata",
      "surfaces": []
    }
  ]
}
```

## Verification

Run stale first for 001.12 and 001.13. Retain the Go test log showing
that an equal-time replacement survives a delayed click. Include legacy-only
and malformed markers and inspect unrelated raw metadata. For dismiss
(001.11 through 001.13), retain Vitest output, browser traces and reviewed
captures for each listed state. For snapshot-recovery (001.12), retain DTO,
service, orchestrator and snapshot regression output. Check keyboard
activation, accessible labels, pending state across menu remount, retry after
failure, bulk omission, duplicate prevention and that no prompt is sent.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/handlers ./internal/task/service ./internal/orchestrator -run 'Interruption|Interrupted|DismissTaskTurnError|CaptureInterruptedMarker' -count=1 -v)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test lib/ws/handlers/tasks-activity.test.ts components/task/task-switcher-action-items.test.tsx hooks/use-task-interruption.test.tsx hooks/domains/kanban/use-all-workflow-snapshots.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm lint)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-interrupted-icon.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-interrupted-icon.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --project chromium e2e/tests/session/session-recovery.spec.ts --grep 'session startup keeps the composer editable and queues a submitted prompt' --repeat-each=2 --retries=0)
(cd apps/web && pnpm e2e:run --host --project containers e2e/tests/docker/userns-sandbox.spec.ts --grep 'enables bwrap user namespaces only for opted-in profiles' --retries=0)
git diff --check
```

## Files likely touched

Use the paths in Scenarios. Reconcile inputs with actual changes before verification.
- `apps/web/e2e/tests/docker/userns-sandbox.spec.ts`
- `apps/web/e2e/tests/session/session-recovery.spec.ts`

## Dependencies

None.

## Risks

A live update can replace the menu target. Never substitute the newest stamp
for the one the user saw.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/interrupted-task-indicator.md),
[design](../../specs/tasks/system-design/interrupted-task-indicator.md),
useTaskTurnError and the interrupted icon fixtures.

## Results

```json
[
  {
    "id": "stale",
    "attempt": 1,
    "revision": "094fe7eb06+dirty",
    "digest": "2ac2e6c4c2776e980c45d23113528b878faf9a64ca80e34cc8f9b2f502c853aa",
    "observed": "The delayed stamp was rejected with a stale result and the replacement warning remained. The matching stamp removed only interruption metadata, preserved unrelated raw metadata and the turn error, and published the current projection. Authorization and invalid-stamp cases returned their expected errors.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log": "4d0d5893e856d79db33b200801b51c9649b87f2ac98ca154c5a1ea06e6b10786"
    },
    "verdict": "pass"
  },
  {
    "id": "dismiss",
    "attempt": 1,
    "revision": "094fe7eb06+dirty",
    "digest": "64ed9fb64bc26affe50888842d1b93aab3f275bec61a3937866e296377a1bcd8",
    "observed": "Desktop browser attempt failed because the task row locator matched duplicate fixture titles.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.uIStznil.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.uIStznil.log": "f224231b97d1a13d79e96fdb57d023817755a709fcfcc092f14b3543650aaf17"
    },
    "verdict": "fail"
  },
  {
    "id": "dismiss",
    "attempt": 2,
    "revision": "094fe7eb06+dirty",
    "digest": "64ed9fb64bc26affe50888842d1b93aab3f275bec61a3937866e296377a1bcd8",
    "observed": "The desktop retry reached the failure state but the toast text locator matched the toast and an inline copy.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.jZfZnqAv.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.jZfZnqAv.log": "9c1a27da84eea74c35b0caa51a9f3e0c30db0d88401b0c50a87687b73c452f79"
    },
    "verdict": "fail",
    "resolution": "Scoped the task row to its unique fixture identity and narrowed the failure assertion to the rendered toast."
  },
  {
    "id": "dismiss",
    "attempt": 3,
    "revision": "094fe7eb06+dirty",
    "digest": "64ed9fb64bc26affe50888842d1b93aab3f275bec61a3937866e296377a1bcd8",
    "observed": "The phone browser attempt timed out while tapping a nested action locator inside the sheet.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.0jaQyZjd.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.0jaQyZjd.log": "a621cab38b83a8beb69857b57d9481da4d4338412474f40fef21b6c6b2038c80"
    },
    "verdict": "fail",
    "resolution": "Replaced the nested locator with the visible action control and verified sheet reachability after scrolling."
  },
  {
    "id": "dismiss",
    "attempt": 4,
    "revision": "094fe7eb06+dirty",
    "digest": "2ac2e6c4c2776e980c45d23113528b878faf9a64ca80e34cc8f9b2f502c853aa",
    "observed": "Desktop and phone checks passed: only eligible single tasks offer dismissal; localized failure feedback leaves the warning available for retry; success removes the warning live and after reload while preserving the turn error, selection, conversation history and sibling task; a later interruption shows a fresh warning. The phone failure toast remains exposed after the action sheet closes. Typecheck, i18n, web lint, focused unit tests, Go regressions and changed-Go lint passed. Public docs, spec and PR coverage checks, format and diff checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log": "4d0d5893e856d79db33b200801b51c9649b87f2ac98ca154c5a1ea06e6b10786"
    },
    "verdict": "pass",
    "resolution": "After the locator fixes, kept the failure toast outlet mounted beyond sheet dismissal and reran both browser projects with traces and reviewed captures."
  },
  {
    "id": "stale",
    "attempt": 2,
    "revision": "5df559b241+dirty",
    "digest": "6f0790bde96fc12ae2fb8ee5eec36b1e96d1ec5284ad91314a3797dfc7593415",
    "observed": "Deleting the older interrupted sibling kept the latest interrupted_at value, changed the full interruption stamp, and published the current task projection.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53"
    },
    "verdict": "pass",
    "resolution": "Compare full warning identity on deletion so token-set changes with an unchanged latest timestamp publish task.updated."
  },
  {
    "id": "dismiss",
    "attempt": 5,
    "revision": "5df559b241+dirty",
    "digest": "6f0790bde96fc12ae2fb8ee5eec36b1e96d1ec5284ad91314a3797dfc7593415",
    "observed": "The 3.5-second 503 flow kept Dismiss warning disabled after desktop and phone menu remounts, then re-enabled it after failure; retry succeeded. Reload and fresh-warning captures verify phone row visibility and the scrolled action.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53"
    },
    "verdict": "pass",
    "resolution": "Share pending dismissal state by task across menu mounts, clear it after settlement, and refresh the phone reload/new-warning captures."
  },
  {
    "id": "snapshot-recovery",
    "attempt": 1,
    "revision": "5df559b241+dirty",
    "digest": "6f0790bde96fc12ae2fb8ee5eec36b1e96d1ec5284ad91314a3797dfc7593415",
    "observed": "Task DTOs serialize interrupted=false and an empty stamp; not-found dismissal publishes the current projection. Full snapshots clear stale markers, partial snapshots preserve omitted markers, and a newer overlapping live marker remains authoritative.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53"
    },
    "verdict": "pass"
  },
  {
    "id": "stale",
    "attempt": 3,
    "revision": "5df559b241+dirty",
    "digest": "845c9e368b2f166b8a87fdc3b7ded09d2e480a934dccd7d369f53e24fa6463d4",
    "observed": "Deleting the older interrupted sibling kept the latest interrupted_at value, changed the full interruption stamp, and published the current task projection.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing correction-round checks to the declared input set, including the workflow snapshot regression test."
  },
  {
    "id": "dismiss",
    "attempt": 6,
    "revision": "5df559b241+dirty",
    "digest": "845c9e368b2f166b8a87fdc3b7ded09d2e480a934dccd7d369f53e24fa6463d4",
    "observed": "The 3.5-second 503 flow kept Dismiss warning disabled after desktop and phone menu remounts, then re-enabled it after failure; retry succeeded. Reload and fresh-warning captures verify phone row visibility and the scrolled action.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing correction-round checks to the declared input set, including the workflow snapshot regression test."
  },
  {
    "id": "snapshot-recovery",
    "attempt": 2,
    "revision": "5df559b241+dirty",
    "digest": "845c9e368b2f166b8a87fdc3b7ded09d2e480a934dccd7d369f53e24fa6463d4",
    "observed": "Task DTOs serialize interrupted=false and an empty stamp; not-found dismissal publishes the current projection. Full snapshots clear stale markers, partial snapshots preserve omitted markers, and a newer overlapping live marker remains authoritative.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing correction-round checks to the declared input set, including the workflow snapshot regression test."
  },
  {
    "id": "stale",
    "attempt": 4,
    "revision": "ec12cda588cade76b1b7395f922d7c568de8b561+dirty",
    "digest": "db53d3819bca1888552d6df9e341d00afdc15cf3a8febfade3669df50e970131",
    "observed": "A matching dismissal survives the exact recovery settlement retry and a stale full-task write; deleting an older interrupted sibling publishes the changed warning identity when interrupted_at stays unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log": "57441d5ff8b22151f030c82283c821b971fcaab9ee78b5f10909a751aaacbd58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log": "c14a6243a21744cb8133c81c016543bf8e0afd9e0490a00034d3ff74365824e4",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Keep dismissed scoped tokens as acknowledgements, preserve live interruption keys across stale full-row writes, and publish changes to the complete stamp."
  },
  {
    "id": "dismiss",
    "attempt": 7,
    "revision": "ec12cda588cade76b1b7395f922d7c568de8b561+dirty",
    "digest": "db53d3819bca1888552d6df9e341d00afdc15cf3a8febfade3669df50e970131",
    "observed": "The 3.5-second simulated 503 flow kept dismissal disabled across desktop and phone remounts, then made retry available after failure. The later retry succeeded; dismissed and newly interrupted states survived reload, and the fresh phone row/sibling capture has the sheet closed while the dismissal action is separately scrolled into view.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-focused-final.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-reconciliation-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-typecheck.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-lint.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/format-check.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-desktop.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-phone.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-desktop-trace.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-phone-trace.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/traces/desktop-trace.zip",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/traces/phone-trace.zip",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/manifest.json",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/manifest.json",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-reloaded-rows-phone.png",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log": "57441d5ff8b22151f030c82283c821b971fcaab9ee78b5f10909a751aaacbd58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log": "c14a6243a21744cb8133c81c016543bf8e0afd9e0490a00034d3ff74365824e4",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-focused-final.log": "4aade276bc163a67e1663620bb7ca2a8383c638b0c6ac8e0a894cd68d6443b6a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-reconciliation-refresh.log": "54bc4dc9787049f0e1d98ccd62f4808523c4635743f22a68e55b4eabfafc7ec7",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-typecheck.log": "ceb2125a4aa5c9b2e48a13b806c66db7ab4f146d8abcd7cafc9b4fba5773dc8c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-lint.log": "cf862cacf4e4eee1870103c84c99203c9a5679bf723296b5ead2bbfdfa9eb08c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/format-check.log": "0abf9844b615c7bc680c64b69edb0752c4522575b20e3d5679ba9c74e25c1391",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-desktop.log": "a233eb89dd0897e1d4f1fca7161cacef7986daef0b99af9319673176c9dd55b3",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-phone.log": "64b328c1e92ec7139f5ef12c2df953b9f8aec4bd966d2c7db8e0b7b176ec401a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-desktop-trace.log": "885dce1dda898846522e70e80600cc8ec9f70c0bbbfe174d051ca90da9c8fee8",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/e2e-phone-trace.log": "c0af376e44a15296903e449e3025e4aa99ea289f7f6d97225fd703078a72a8f5",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/traces/desktop-trace.zip": "021fecc511b9b9d7f7d66f06d158601e72eed3550f6dbb58376a3e10fed106df",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/traces/phone-trace.zip": "e620ffe580e7d5e5f66fd548c1b8bf750e096b344bb05abaae3a5d589f7f31bc",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/manifest.json": "e315575bd768a7709de5b311ff355e9a2a4f16f607327d5402eaee1ab21a4c5b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/manifest.json": "7540023634af5c8f4dee8211874da53d77e9af000426af0aa70affab9705be09",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png": "345b1a46e664d420c4a6c5deb49b35710c5a0ae72d81773a84f78207bbf7131b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png": "a64583bb12eddaa41b864f932c4515784337dc4be585d55ad4397f15c1ea3330",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png": "14369253ec48614e5464d63784726282b2e6b6dc3f3f0730d13a39b003bb96be",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png": "40241ccb851fa1a58c515bc9dbb1d7ee8a31808db4077bbc3c8ab05b4de61095",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png": "75f3482135beb32a1d0711e9ae881afd2f339f08c8b3a8146ef57a4e7c64e36a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png": "e4f3e4718edf0f11bc82d8c7ddbc026d2e362fe443b8e99b91bcac0904ecc057",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png": "b8382fa9f140573a5e8ecbedb72b86e381b8b4e1653941e51c5c6adda96e9bc1",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png": "db2aa8c358f9288b1ff6ed1de632c3e32f051a748da5781b22efcefacfa8ae16",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png": "0b78406c415b31506f9577f99c503900e58f6d7ff52f0be3b2832709043a388b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png": "4ce2c5594d1e4092591990c583d11139f1ed089da385b46edf81556defc057b2",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png": "49a776e84c588f5e2beb0ede044f942b83800b5d3f7484db94dc7ec06fb9e859",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png": "baf0b0c617a87c4374174dba1fd339bb598d639e849cb40424b2640fccb94b2e",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-reloaded-rows-phone.png": "5ce55714f3f2b250fb76e124478ca1d179ee5880943433571ef3cdf89b7e0a3d",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png": "27ee52db494d0c64cdf223bd2a5cc14f14cf03212d01ad7c54bd5420340a5882"
    },
    "verdict": "pass",
    "resolution": "Share pending state by task across menu mounts, reconcile confirmed responses by observed stamp, and replace the old phone reload/new-warning evidence with visible row and action captures.",
    "review": {
      "desktop/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning action stays with the existing single-task actions.",
        "visual_verdict": "pass",
        "visual": "Both labels fit the desktop menu clearly."
      },
      "desktop/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending state stays disabled after reopening the menu.",
        "visual_verdict": "pass",
        "visual": "The disabled action remains legible in the desktop menu."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failure keeps the warning and allows retry after settlement.",
        "visual_verdict": "pass",
        "visual": "The task warning and failure feedback remain visible."
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A stale click leaves the replacement warning available.",
        "visual_verdict": "pass",
        "visual": "Conflict feedback does not obscure the warning."
      },
      "desktop/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action.",
        "visual_verdict": "pass",
        "visual": "Turn-error dismissal remains available in the existing group."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload clears the dismissed warning and leaves the sibling intact.",
        "visual_verdict": "pass",
        "visual": "Both desktop task rows are visible and aligned."
      },
      "desktop/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "The fresh warning is clear beside task status."
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both actions stay reachable in the existing scrolling task sheet.",
        "visual_verdict": "pass",
        "visual": "The labels fit the narrow phone sheet."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending status survives reopening the phone action sheet.",
        "visual_verdict": "pass",
        "visual": "The disabled dismissal action is legible at phone width."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failure keeps the warning retryable after the sheet closes.",
        "visual_verdict": "pass",
        "visual": "Failure feedback and task controls remain readable."
      },
      "phone/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action.",
        "visual_verdict": "pass",
        "visual": "The independent turn-error action is visible after scrolling."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reloaded rows show the dismissed task beside its unaffected sibling.",
        "visual_verdict": "pass",
        "visual": "Both task rows fit in the phone viewport."
      },
      "phone/new-warning-reloaded-rows": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-reloaded-rows-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reloaded rows show the new warning and unaffected sibling with the sheet closed.",
        "visual_verdict": "pass",
        "visual": "The fresh warning row and sibling are both visible."
      },
      "phone/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The fresh dismissal action is scrolled into view in the phone sheet.",
        "visual_verdict": "pass",
        "visual": "The action label fits without clipping."
      }
    }
  },
  {
    "id": "snapshot-recovery",
    "attempt": 3,
    "revision": "ec12cda588cade76b1b7395f922d7c568de8b561+dirty",
    "digest": "db53d3819bca1888552d6df9e341d00afdc15cf3a8febfade3669df50e970131",
    "observed": "Authoritative full workflow reads normalize omitted false/empty interruption fields and clear stale warning state. Partial events preserve cached values, newer live markers win over older snapshots, 404 dismissal responses repair matching local projections, and a successful full task read with no marker clears recovery metadata.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-focused-final.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-reconciliation-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-typecheck.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log": "57441d5ff8b22151f030c82283c821b971fcaab9ee78b5f10909a751aaacbd58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log": "c14a6243a21744cb8133c81c016543bf8e0afd9e0490a00034d3ff74365824e4",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-focused-final.log": "4aade276bc163a67e1663620bb7ca2a8383c638b0c6ac8e0a894cd68d6443b6a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-reconciliation-refresh.log": "54bc4dc9787049f0e1d98ccd62f4808523c4635743f22a68e55b4eabfafc7ec7",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-typecheck.log": "ceb2125a4aa5c9b2e48a13b806c66db7ab4f146d8abcd7cafc9b4fba5773dc8c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/web-lint.log": "cf862cacf4e4eee1870103c84c99203c9a5679bf723296b5ead2bbfdfa9eb08c"
    },
    "verdict": "pass",
    "resolution": "Treat full task snapshots as authoritative for both interruption fields, preserve partial live updates, and capture an empty marker as a complete recovery snapshot."
  },
  {
    "id": "dismissal-recovery-retry",
    "attempt": 1,
    "revision": "ec12cda588cade76b1b7395f922d7c568de8b561+dirty",
    "digest": "db53d3819bca1888552d6df9e341d00afdc15cf3a8febfade3669df50e970131",
    "observed": "The exact settlement retry after dismissal does not restore the warning, and a previously loaded full task write cannot restore interruption keys; a distinct later interruption remains visible.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log": "57441d5ff8b22151f030c82283c821b971fcaab9ee78b5f10909a751aaacbd58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log": "c14a6243a21744cb8133c81c016543bf8e0afd9e0490a00034d3ff74365824e4",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Persist dismissed session tokens as private tombstones and protect all interruption metadata keys in guarded full-row writes."
  },
  {
    "id": "resume-after-dismissal",
    "attempt": 1,
    "revision": "ec12cda588cade76b1b7395f922d7c568de8b561+dirty",
    "digest": "db53d3819bca1888552d6df9e341d00afdc15cf3a8febfade3669df50e970131",
    "observed": "Recovery captures the successful full task read as an authoritative empty interruption marker even when unrelated metadata is present, then removes pending recovery metadata.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused.log": "57441d5ff8b22151f030c82283c821b971fcaab9ee78b5f10909a751aaacbd58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-focused-refresh.log": "c14a6243a21744cb8133c81c016543bf8e0afd9e0490a00034d3ff74365824e4",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/logs/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Record successful full reads as captured snapshots whether or not the scalar interruption marker is present."
  },
  {
    "id": "stale",
    "attempt": 5,
    "revision": "08b862ad128650c7f4649f1328e245964ec40dc4+dirty",
    "digest": "946c7ed7fa46f22c70cd5d254d2d62b06a218574bf51cd68a1d5beaee80d3487",
    "observed": "Focused SQLite, handler, service and orchestrator regressions passed, including equal-timestamp warning identity publication and stale-write preservation. PostgreSQL subtests were skipped without KANDEV_TEST_POSTGRES_DSN.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log": "bc6b5985cdbeaa07f0207b968379a438cf8812d4bb33d2276b76d047a0c5b682"
    },
    "verdict": "pass",
    "resolution": "Declared the exact-head CI correction files and reran the scoped package checks on the resulting inputs."
  },
  {
    "id": "dismiss",
    "attempt": 8,
    "revision": "08b862ad128650c7f4649f1328e245964ec40dc4+dirty",
    "digest": "946c7ed7fa46f22c70cd5d254d2d62b06a218574bf51cd68a1d5beaee80d3487",
    "observed": "The desktop and phone warning flows passed. Seventy focused web tests, typecheck, i18n validation and web lint passed. Both CI failure cases passed locally: the Bubblewrap assertion accepts both permission-message wordings, and the recovery test verifies one prompt response after reload even if the queue has already drained. Reused the unchanged reviewed UI captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-focused.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-quality.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/session-recovery-repeat2.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/docker-userns.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/feature-desktop.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/feature-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log": "bc6b5985cdbeaa07f0207b968379a438cf8812d4bb33d2276b76d047a0c5b682",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/docker-userns.log": "4a627d7acbb95bb3ad0e1f5db3b88c47bca656e5410b0fc8a6a39b08b720fc45",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/feature-desktop.log": "e6b984e2174dc85da57f8f950ab232862107be063ed821a3a6b3b607b9dddaa9",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/feature-phone.log": "d63b603c786fbac2f59b7c396fec953fa4713956669edca530645aa715c2bfd0",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/session-recovery-repeat2.log": "358bfcb5b5f30c9111af11d488d5fe9fe9ec6e6cf04f0595c4eeee128f2a6c95",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-focused.log": "5fcbafbfe27633922e581b875bdf36f3e6d91c0d1ce954321fbb475a70a760fe",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-quality.log": "b601bb2f1ff0008c2a697a25b7236ce637984ae72258aadbb23cfa615fe0c28e",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png": "75f3482135beb32a1d0711e9ae881afd2f339f08c8b3a8146ef57a4e7c64e36a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png": "14369253ec48614e5464d63784726282b2e6b6dc3f3f0730d13a39b003bb96be",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png": "345b1a46e664d420c4a6c5deb49b35710c5a0ae72d81773a84f78207bbf7131b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png": "b8382fa9f140573a5e8ecbedb72b86e381b8b4e1653941e51c5c6adda96e9bc1",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png": "a64583bb12eddaa41b864f932c4515784337dc4be585d55ad4397f15c1ea3330",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png": "e4f3e4718edf0f11bc82d8c7ddbc026d2e362fe443b8e99b91bcac0904ecc057",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png": "40241ccb851fa1a58c515bc9dbb1d7ee8a31808db4077bbc3c8ab05b4de61095",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png": "49a776e84c588f5e2beb0ede044f942b83800b5d3f7484db94dc7ec06fb9e859",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png": "4ce2c5594d1e4092591990c583d11139f1ed089da385b46edf81556defc057b2",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png": "db2aa8c358f9288b1ff6ed1de632c3e32f051a748da5781b22efcefacfa8ae16",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png": "27ee52db494d0c64cdf223bd2a5cc14f14cf03212d01ad7c54bd5420340a5882",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-reloaded-rows-phone.png": "5ce55714f3f2b250fb76e124478ca1d179ee5880943433571ef3cdf89b7e0a3d",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png": "0b78406c415b31506f9577f99c503900e58f6d7ff52f0be3b2832709043a388b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png": "baf0b0c617a87c4374174dba1fd339bb598d639e849cb40424b2640fccb94b2e"
    },
    "verdict": "pass",
    "resolution": "Declared the exact-head CI correction files and reran the scoped package checks on the resulting inputs.",
    "review": {
      "desktop/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning action stays with the existing single-task actions.",
        "visual_verdict": "pass",
        "visual": "Both labels fit the desktop menu clearly."
      },
      "desktop/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending state stays disabled after reopening the menu.",
        "visual_verdict": "pass",
        "visual": "The disabled action remains legible in the desktop menu."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failure keeps the warning and allows retry after settlement.",
        "visual_verdict": "pass",
        "visual": "The task warning and failure feedback remain visible."
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A stale click leaves the replacement warning available.",
        "visual_verdict": "pass",
        "visual": "Conflict feedback does not obscure the warning."
      },
      "desktop/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action.",
        "visual_verdict": "pass",
        "visual": "Turn-error dismissal remains available in the existing group."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload clears the dismissed warning and leaves the sibling intact.",
        "visual_verdict": "pass",
        "visual": "Both desktop task rows are visible and aligned."
      },
      "desktop/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "The fresh warning is clear beside task status."
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both actions stay reachable in the existing scrolling task sheet.",
        "visual_verdict": "pass",
        "visual": "The labels fit the narrow phone sheet."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending status survives reopening the phone action sheet.",
        "visual_verdict": "pass",
        "visual": "The disabled dismissal action is legible at phone width."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failure keeps the warning retryable after the sheet closes.",
        "visual_verdict": "pass",
        "visual": "Failure feedback and task controls remain readable."
      },
      "phone/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action.",
        "visual_verdict": "pass",
        "visual": "The independent turn-error action is visible after scrolling."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reloaded rows show the dismissed task beside its unaffected sibling.",
        "visual_verdict": "pass",
        "visual": "Both task rows fit in the phone viewport."
      },
      "phone/new-warning-reloaded-rows": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-reloaded-rows-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reloaded rows show the new warning and unaffected sibling with the sheet closed.",
        "visual_verdict": "pass",
        "visual": "The fresh warning row and sibling are both visible."
      },
      "phone/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-2/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The fresh dismissal action is scrolled into view in the phone sheet.",
        "visual_verdict": "pass",
        "visual": "The action label fits without clipping."
      }
    }
  },
  {
    "id": "snapshot-recovery",
    "attempt": 4,
    "revision": "08b862ad128650c7f4649f1328e245964ec40dc4+dirty",
    "digest": "946c7ed7fa46f22c70cd5d254d2d62b06a218574bf51cd68a1d5beaee80d3487",
    "observed": "Backend DTO, not-found correction and workflow snapshot regressions passed; seventy focused web tests and web quality checks passed. Full snapshots still clear stale markers, partial snapshots preserve omitted markers, and live changes remain authoritative.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-focused.log",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-quality.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log": "bc6b5985cdbeaa07f0207b968379a438cf8812d4bb33d2276b76d047a0c5b682",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-focused.log": "5fcbafbfe27633922e581b875bdf36f3e6d91c0d1ce954321fbb475a70a760fe",
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/web-quality.log": "b601bb2f1ff0008c2a697a25b7236ce637984ae72258aadbb23cfa615fe0c28e"
    },
    "verdict": "pass",
    "resolution": "Declared the exact-head CI correction files and reran the scoped package checks on the resulting inputs."
  },
  {
    "id": "dismissal-recovery-retry",
    "attempt": 2,
    "revision": "08b862ad128650c7f4649f1328e245964ec40dc4+dirty",
    "digest": "946c7ed7fa46f22c70cd5d254d2d62b06a218574bf51cd68a1d5beaee80d3487",
    "observed": "Focused backend regressions passed for recovery settlement retry and stale full-task writes; dismissed interruption state was not restored. PostgreSQL subtests were skipped without KANDEV_TEST_POSTGRES_DSN.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log": "bc6b5985cdbeaa07f0207b968379a438cf8812d4bb33d2276b76d047a0c5b682"
    },
    "verdict": "pass",
    "resolution": "Declared the exact-head CI correction files and reran the scoped package checks on the resulting inputs."
  },
  {
    "id": "resume-after-dismissal",
    "attempt": 2,
    "revision": "08b862ad128650c7f4649f1328e245964ec40dc4+dirty",
    "digest": "946c7ed7fa46f22c70cd5d254d2d62b06a218574bf51cd68a1d5beaee80d3487",
    "observed": "Focused orchestrator regressions passed for the immutable empty marker snapshot and recovery settlement; pending recovery metadata remained cleared. PostgreSQL subtests were skipped without KANDEV_TEST_POSTGRES_DSN.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-08b862ad/fixup-tests/backend-focused.log": "bc6b5985cdbeaa07f0207b968379a438cf8812d4bb33d2276b76d047a0c5b682"
    },
    "verdict": "pass",
    "resolution": "Declared the exact-head CI correction files and reran the scoped package checks on the resulting inputs."
  }
]
```
