---
id: "01-dismiss-warning"
specification_version: 1
title: "Dismiss warning"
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

## Out of scope

Bulk dismissal, prompt delivery, chat notice changes and new error actions.

## Acceptance

- Offer the action only for a visible restart warning with a known stamp.
- Dismiss only the observed warning and propagate the committed result.
- Keep changed warnings safe and provide localized failure and retry.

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
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/service/service_task_interruption.go",
    "apps/backend/internal/task/service/service_task_interruption_test.go",
    "apps/backend/internal/task/service/service_events.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_operations_interruption_test.go",
    "apps/backend/internal/orchestrator/interrupted_task_warning.go",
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
    "apps/web/hooks/domains/kanban/workflow-snapshot-live-markers.ts",
    "apps/web/e2e/tests/task/task-interrupted-icon.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-interrupted-icon.spec.ts",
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
      "expected": "Stale write changes nothing. Fresh write removes only interruption keys and publishes false. Unauthorized writes fail.",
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
      "action": "Apply an authoritative full task DTO with interrupted false and an empty interruption stamp, then apply a partial DTO with both fields omitted",
      "expected": "The full snapshot clears stale warning state. A partial snapshot preserves cached state, and an overlapping newer live marker remains authoritative.",
      "check": "Task DTO serialization, NotFound correction event, and useAllWorkflowSnapshots authoritative/partial/live-marker regressions",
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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/handlers ./internal/task/service -run 'Interruption|Interrupted|DismissTaskTurnError' -count=1 -v)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test lib/ws/handlers/tasks-activity.test.ts components/task/task-switcher-action-items.test.tsx hooks/use-task-interruption.test.tsx hooks/domains/kanban/use-all-workflow-snapshots.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm lint)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-interrupted-icon.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-interrupted-icon.spec.ts)
git diff --check
```

## Files likely touched

Use the paths in Scenarios. Reconcile inputs with actual changes before verification.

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
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-lint.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.KYR8RmOX.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/traces/desktop/task-task-interrupted-icon-8a40c-angle-only-for-marked-tasks-chromium/trace.zip",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/revision-and-working-tree.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log": "4d0d5893e856d79db33b200801b51c9649b87f2ac98ca154c5a1ea06e6b10786",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.KYR8RmOX.log": "191ea61d2b5b4b2765ce77dc30199c362bd5a7b17b8ea6fd8487cf7c4ac345b5",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/revision-and-working-tree.txt": "a27d6c657adee370629969aa509b9b6aa708aa0ceb893a85a41eb327c02f6192",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/traces/desktop/task-task-interrupted-icon-8a40c-angle-only-for-marked-tasks-chromium/trace.zip": "4d2558ff5041eb736553592c0ef96c6eda62557e175a152871c95a47268c1fbb"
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
    "resolution": "Scoped the task row to its unique fixture identity and narrowed the failure assertion to the rendered toast.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.jZfZnqAv.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.jZfZnqAv.log": "9c1a27da84eea74c35b0caa51a9f3e0c30db0d88401b0c50a87687b73c452f79"
    },
    "verdict": "fail"
  },
  {
    "id": "dismiss",
    "attempt": 3,
    "revision": "094fe7eb06+dirty",
    "digest": "64ed9fb64bc26affe50888842d1b93aab3f275bec61a3937866e296377a1bcd8",
    "observed": "The phone browser attempt timed out while tapping a nested action locator inside the sheet.",
    "resolution": "Replaced the nested locator with the visible action control and verified sheet reachability after scrolling.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.0jaQyZjd.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.0jaQyZjd.log": "a621cab38b83a8beb69857b57d9481da4d4338412474f40fef21b6c6b2038c80"
    },
    "verdict": "fail"
  },
  {
    "id": "dismiss",
    "attempt": 4,
    "revision": "094fe7eb06+dirty",
    "digest": "2ac2e6c4c2776e980c45d23113528b878faf9a64ca80e34cc8f9b2f502c853aa",
    "observed": "Desktop and phone checks passed: only eligible single tasks offer dismissal; localized failure feedback leaves the warning available for retry; success removes the warning live and after reload while preserving the turn error, selection, conversation history and sibling task; a later interruption shows a fresh warning. The phone failure toast remains exposed after the action sheet closes. Typecheck, i18n, web lint, focused unit tests, Go regressions and changed-Go lint passed. Public docs, spec and PR coverage checks, format and diff checks passed.",
    "resolution": "After the locator fixes, kept the failure toast outlet mounted beyond sheet dismissal and reran both browser projects with traces and reviewed captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-lint.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/web-focused.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/web-static.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.UXkux6Nz.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.zvx4Mqbk.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.KYR8RmOX.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.U13EesTh.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/traces/desktop/task-task-interrupted-icon-8a40c-angle-only-for-marked-tasks-chromium/trace.zip",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/traces/phone/task-mobile-task-interrupt-146ae-gle-for-an-interrupted-task-mobile-chrome/trace.zip",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/spec-validation.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/public-docs.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/pr-docs-coverage.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/format-check.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/diff-check.log",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/revision-and-working-tree.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-dismissed-desktop.png": "22db05a74bec4d2c399d96716596246ee31eca063685c3fc2d763b596cb25ed4",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-failure-desktop.png": "8c2ede09d7c2375a3a612f99fe56ce538a7fda7f20af62e15700115da1f4278d",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-menu-desktop.png": "b205e3148e47d544e6280224cfaee56173968789aed9c955fb383116a36ac214",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-new-desktop.png": "61e5b32936691a4724eb9587cb3cfd3e5090e5062a9b2c78483d8fccb1116238",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-reloaded-desktop.png": "809d82c4a93ea92cf1fe082d6c32d0325b6b48aa2d4b2977b25b08186a5767e9",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-stale-desktop.png": "1ea1b07639cd871142c1391e18371f2c8b41c0ef88e07c49aa8ce27447c3633d",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-focused.log": "4d0d5893e856d79db33b200801b51c9649b87f2ac98ca154c5a1ea06e6b10786",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/diff-check.log": "449e304db87edf176467b42e6d7852e0e41c6a5fed745e7c206402c37b0946dd",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/format-check.log": "bb091191a2570fc85dbdb92049c6a37c5a58873ba9cb95a0f8732fbb3ce162b3",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.KYR8RmOX.log": "191ea61d2b5b4b2765ce77dc30199c362bd5a7b17b8ea6fd8487cf7c4ac345b5",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.U13EesTh.log": "827106cc2a5ab5115d6040044c188128f10be870dec948be0616b42e4c5ad1f0",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.UXkux6Nz.log": "767e5dbdf707c082f6bd95cc752dfa30d62f657b9c94c38c0a6b2761220e5ffd",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/kandev-run.e2e.zvx4Mqbk.log": "f8ea715626d04d0bf62cbe9a2d563d3eb07c576f14e65a522fa03cad9b0cb5f5",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/pr-docs-coverage.log": "4290618f36e937f3397adf05c856377b1aa62d54df2353263ddd0c5818c0bd8b",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/public-docs.log": "f9f3243326185043e96e1dd1b345b8510d0538b468f9754aeaa5c90de90e99f9",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/revision-and-working-tree.txt": "a27d6c657adee370629969aa509b9b6aa708aa0ceb893a85a41eb327c02f6192",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/spec-validation.log": "c57d276419098077fcae3947dfd86508e5f78a18fe04d5a105149648c7682564",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/web-focused.log": "d5324086caa0c0360489118adc693e89f476b4546b739e72f5385a3887724697",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/logs/web-static.log": "28e5c8e24a4c7e28f99cabf580df4bdce6d90a81164d99dc335fa98910ae09e7",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png": "49a776e84c588f5e2beb0ede044f942b83800b5d3f7484db94dc7ec06fb9e859",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png": "161235a0f540575f99aecdaf52de8331823fb68ccf9edb14eb71eb0a44ce0138",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png": "db2aa8c358f9288b1ff6ed1de632c3e32f051a748da5781b22efcefacfa8ae16",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-new-phone.png": "b2c3eb5aa3efe2405b2a0606acd73c626b3da3cde1b4e3748a107e0f60af6c91",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png": "b2c3eb5aa3efe2405b2a0606acd73c626b3da3cde1b4e3748a107e0f60af6c91",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/traces/desktop/task-task-interrupted-icon-8a40c-angle-only-for-marked-tasks-chromium/trace.zip": "4d2558ff5041eb736553592c0ef96c6eda62557e175a152871c95a47268c1fbb",
      "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/traces/phone/task-mobile-task-interrupt-146ae-gle-for-an-interrupted-task-mobile-chrome/trace.zip": "bc20e4e57f42362c2a754871280f268bd384ac3472c4bb5fe7270af912a85835"
    },
    "verdict": "pass",
    "review": {
      "desktop/menu": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-menu-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning action stays in the existing single-task group before turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "Both actions fit the sidebar menu with clear labels and aligned spacing."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-failure-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed dismissal leaves the same action available for retry.",
        "visual_verdict": "pass",
        "visual": "The failure toast is legible and the task warning remains visible."
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-stale-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A stale click keeps the replacement warning available.",
        "visual_verdict": "pass",
        "visual": "The warning remains visible and the conflict feedback does not obscure task controls."
      },
      "desktop/dismissed": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Dismissal removes the warning action while leaving turn-error dismissal available.",
        "visual_verdict": "pass",
        "visual": "The remaining action is clear in the existing menu group."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-reloaded-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The ordinary task status persists after reload.",
        "visual_verdict": "pass",
        "visual": "The task row stays aligned without the warning icon."
      },
      "desktop/new-warning": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/desktop/task-interrupted-icon--interrupted-warning-new-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "The warning icon is clear beside the task status."
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both actions remain reachable in the existing scrolling task sheet.",
        "visual_verdict": "pass",
        "visual": "Action labels are legible at narrow width and stay within the sheet."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The toast remains visible after the sheet closes, and the task action can be reopened for retry.",
        "visual_verdict": "pass",
        "visual": "The toast overlays the row but leaves the action button available and the sheet content is not clipped."
      },
      "phone/dismissed": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning action disappears while turn-error dismissal remains available.",
        "visual_verdict": "pass",
        "visual": "The remaining action is visible after scrolling the sheet."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The ordinary task status remains after reload.",
        "visual_verdict": "pass",
        "visual": "The task row fits the phone viewport without horizontal overflow."
      },
      "phone/new-warning": {
        "capture": "~/.cache/kdev-control/runs/dismiss-task-warning-20261220/phone/mobile-task-interrupted-icon--interrupted-warning-new-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "The warning icon and task action remain clear within the phone layout."
      }
    }
  },
  {
    "id": "stale",
    "attempt": 2,
    "revision": "5df559b241+dirty",
    "digest": "6f0790bde96fc12ae2fb8ee5eec36b1e96d1ec5284ad91314a3797dfc7593415",
    "observed": "Deleting the older interrupted sibling kept the latest interrupted_at value, changed the full interruption stamp, and published the current task projection.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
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
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-desktop-trace.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-phone-trace.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/desktop/trace.zip",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/phone/trace.zip"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log": "8c01fa624eebd8d0a6783e25b3d18dcdd7bcfe31bf8a9e8ba713ba4db42b9c9d",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log": "c457bf681ccf397b54ec4541a5299c64c9d46bc6b276a8d9bf7e660671ea3935",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log": "cf862cacf4e4eee1870103c84c99203c9a5679bf723296b5ead2bbfdfa9eb08c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-desktop-trace.log": "0e418299702d7a4045072c409f0e7083d7e55bb82f5f220be7a9bae627c02c7a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-phone-trace.log": "03c0cf4c07f8916853910aef994be5426570100fbc288c9fd82d207fa48bf1c9",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/desktop/trace.zip": "6bc6dd83862cba90c2bc2b7170a7f46178c7049c6f7a75450f219c814d43f002",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/phone/trace.zip": "c36f27a8fe97de69f63a8f6d09140ced7bbff5f7765e0e24acc08732c0d70b43",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png": "631521682f0e0c3b9327179fdeeebbf6ac3b0f67cf3041e2df5a0594cf2f7c58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png": "1b334336d67e96be825307e59cb1ecf1381f32f26cac636a7aef5c8c45d83485",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png": "6d3e92b15bf836e55aaa8ba5a37000d6b1a86ca0122cb4737d61ca3d47744c76",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png": "f494b97dfac26f4e02f20bd8fd2d61291f72c6df4e9e9b2032aec4ea923a9fe1",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png": "3dda8e4a19bb49afa9a0bfaddfc4a7ef4a56990e7960edad463e1eb452486ec9",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png": "867b5916680ea4ffe6cf0607d7e09de21c2414b5e9b88e865c3c320745fc142c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png": "8f8bdf946034ea735e0286f2bc8edae5620abd20d513d412c842ede00b24eb52",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png": "23bd888178b870c20d350699e184022eaf7c822dc90dc5c80772d8a491cc5bac",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png": "661c026c998dac23492243989be2079fea5d35dc654d7b7a74e18e8325c37d8b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png": "c9049e8e227871e7e56860d502e6369e867b1a42d8ebc0a9bb0420dc3607f87e",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png": "ca6cdded5d0de060b4c6017c79cb340e4b932450fd735ffa9eeac1e135902005",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png": "0e9fb547f398800b47b6799bf740616582955d2fda8d3d424542d503b3e38e5f",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png": "e79d935e1e6ca5c3ae314bd76b9a31b0d09d00bbf86888f7f1b0a909d652890f"
    },
    "verdict": "pass",
    "resolution": "Share pending dismissal state by task across menu mounts, clear it after settlement, and refresh the phone reload/new-warning captures.",
    "review": {
      "desktop/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Restart dismissal stays in the existing single-task action group and remains separate from turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "Both action labels fit the desktop sidebar menu."
      },
      "desktop/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending status is shared across the menu unmount and remount.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning is visibly disabled while the delayed request is in flight."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed request keeps the warning and makes the action retryable after settling.",
        "visual_verdict": "pass",
        "visual": "The warning and failure toast remain legible."
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A stale observed stamp preserves the replacement warning.",
        "visual_verdict": "pass",
        "visual": "Conflict feedback and the replacement warning remain visible."
      },
      "desktop/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action and keeps turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "The independent turn-error action is visible."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reloaded state clears the dismissed warning and preserves the sibling warning.",
        "visual_verdict": "pass",
        "visual": "Both desktop task rows and their indicators are legible."
      },
      "desktop/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "The fresh dismissal action is visible in the desktop menu."
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning action stays in the existing phone task action sheet.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning and turn-error dismissal are both visible."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending status survives unmount and remount of the phone action sheet.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning is visibly disabled during the delayed request."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed request keeps the warning and makes the action retryable after the sheet closes.",
        "visual_verdict": "pass",
        "visual": "The failure toast and task action remain readable at phone width."
      },
      "phone/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action and keeps turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "The remaining action is visible in the phone sheet."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reload capture closes the action sheet and shows the dismissed task beside its unaffected sibling.",
        "visual_verdict": "pass",
        "visual": "Both task rows and the sibling warning are visible in the phone layout."
      },
      "phone/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning is scrolled into the phone viewport."
      }
    }
  },
  {
    "id": "snapshot-recovery",
    "attempt": 1,
    "revision": "5df559b241+dirty",
    "digest": "6f0790bde96fc12ae2fb8ee5eec36b1e96d1ec5284ad91314a3797dfc7593415",
    "observed": "Task DTOs serialize interrupted=false and an empty stamp; not-found dismissal publishes the current projection. Full snapshots clear stale markers, partial snapshots preserve omitted markers, and a newer overlapping live marker remains authoritative.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log": "8c01fa624eebd8d0a6783e25b3d18dcdd7bcfe31bf8a9e8ba713ba4db42b9c9d",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log": "c457bf681ccf397b54ec4541a5299c64c9d46bc6b276a8d9bf7e660671ea3935",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log": "cf862cacf4e4eee1870103c84c99203c9a5679bf723296b5ead2bbfdfa9eb08c"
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
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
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
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-desktop-trace.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-phone-trace.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/desktop/trace.zip",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/phone/trace.zip"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log": "8c01fa624eebd8d0a6783e25b3d18dcdd7bcfe31bf8a9e8ba713ba4db42b9c9d",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log": "c457bf681ccf397b54ec4541a5299c64c9d46bc6b276a8d9bf7e660671ea3935",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log": "cf862cacf4e4eee1870103c84c99203c9a5679bf723296b5ead2bbfdfa9eb08c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-desktop-trace.log": "0e418299702d7a4045072c409f0e7083d7e55bb82f5f220be7a9bae627c02c7a",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/e2e-phone-trace.log": "03c0cf4c07f8916853910aef994be5426570100fbc288c9fd82d207fa48bf1c9",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/desktop/trace.zip": "6bc6dd83862cba90c2bc2b7170a7f46178c7049c6f7a75450f219c814d43f002",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/traces/phone/trace.zip": "c36f27a8fe97de69f63a8f6d09140ced7bbff5f7765e0e24acc08732c0d70b43",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png": "631521682f0e0c3b9327179fdeeebbf6ac3b0f67cf3041e2df5a0594cf2f7c58",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png": "1b334336d67e96be825307e59cb1ecf1381f32f26cac636a7aef5c8c45d83485",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png": "6d3e92b15bf836e55aaa8ba5a37000d6b1a86ca0122cb4737d61ca3d47744c76",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png": "f494b97dfac26f4e02f20bd8fd2d61291f72c6df4e9e9b2032aec4ea923a9fe1",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png": "3dda8e4a19bb49afa9a0bfaddfc4a7ef4a56990e7960edad463e1eb452486ec9",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png": "867b5916680ea4ffe6cf0607d7e09de21c2414b5e9b88e865c3c320745fc142c",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png": "8f8bdf946034ea735e0286f2bc8edae5620abd20d513d412c842ede00b24eb52",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png": "23bd888178b870c20d350699e184022eaf7c822dc90dc5c80772d8a491cc5bac",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png": "661c026c998dac23492243989be2079fea5d35dc654d7b7a74e18e8325c37d8b",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png": "c9049e8e227871e7e56860d502e6369e867b1a42d8ebc0a9bb0420dc3607f87e",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png": "ca6cdded5d0de060b4c6017c79cb340e4b932450fd735ffa9eeac1e135902005",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png": "0e9fb547f398800b47b6799bf740616582955d2fda8d3d424542d503b3e38e5f",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png": "e79d935e1e6ca5c3ae314bd76b9a31b0d09d00bbf86888f7f1b0a909d652890f"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing correction-round checks to the declared input set, including the workflow snapshot regression test.",
    "review": {
      "desktop/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-menu-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Restart dismissal stays in the existing single-task action group and remains separate from turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "Both action labels fit the desktop sidebar menu."
      },
      "desktop/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-pending-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending status is shared across the menu unmount and remount.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning is visibly disabled while the delayed request is in flight."
      },
      "desktop/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-failure-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed request keeps the warning and makes the action retryable after settling.",
        "visual_verdict": "pass",
        "visual": "The warning and failure toast remain legible."
      },
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-stale-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A stale observed stamp preserves the replacement warning.",
        "visual_verdict": "pass",
        "visual": "Conflict feedback and the replacement warning remain visible."
      },
      "desktop/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action and keeps turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "The independent turn-error action is visible."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-reloaded-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reloaded state clears the dismissed warning and preserves the sibling warning.",
        "visual_verdict": "pass",
        "visual": "Both desktop task rows and their indicators are legible."
      },
      "desktop/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/desktop-pr-assets/task-interrupted-icon--interrupted-warning-new-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "The fresh dismissal action is visible in the desktop menu."
      },
      "phone/menu": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-menu-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning action stays in the existing phone task action sheet.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning and turn-error dismissal are both visible."
      },
      "phone/pending": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-pending-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Pending status survives unmount and remount of the phone action sheet.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning is visibly disabled during the delayed request."
      },
      "phone/failure": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-failure-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A failed request keeps the warning and makes the action retryable after the sheet closes.",
        "visual_verdict": "pass",
        "visual": "The failure toast and task action remain readable at phone width."
      },
      "phone/dismissed": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Successful dismissal removes only the warning action and keeps turn-error dismissal.",
        "visual_verdict": "pass",
        "visual": "The remaining action is visible in the phone sheet."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-reloaded-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reload capture closes the action sheet and shows the dismissed task beside its unaffected sibling.",
        "visual_verdict": "pass",
        "visual": "Both task rows and the sibling warning are visible in the phone layout."
      },
      "phone/new-warning": {
        "capture": "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/phone-pr-assets/mobile-task-interrupted-icon--interrupted-warning-new-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "A later interruption restores the warning action.",
        "visual_verdict": "pass",
        "visual": "Dismiss warning is scrolled into the phone viewport."
      }
    }
  },
  {
    "id": "snapshot-recovery",
    "attempt": 2,
    "revision": "5df559b241+dirty",
    "digest": "845c9e368b2f166b8a87fdc3b7ded09d2e480a934dccd7d369f53e24fa6463d4",
    "observed": "Task DTOs serialize interrupted=false and an empty stamp; not-found dismissal publishes the current projection. Full snapshots clear stale markers, partial snapshots preserve omitted markers, and a newer overlapping live marker remains authoritative.",
    "evidence": [
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-focused.log": "2ddb90dbb6019f43303e7ca23a4f18c0622cfacde598cb37fdef4d344a3eec53",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-dto-refresh.log": "8c01fa624eebd8d0a6783e25b3d18dcdd7bcfe31bf8a9e8ba713ba4db42b9c9d",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/backend-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-focused-refresh.log": "c457bf681ccf397b54ec4541a5299c64c9d46bc6b276a8d9bf7e660671ea3935",
      "~/.cache/kdev-control/runs/review-6048-5df559b241/fix-round-1/web-static-refresh.log": "cf862cacf4e4eee1870103c84c99203c9a5679bf723296b5ead2bbfdfa9eb08c"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing correction-round checks to the declared input set, including the workflow snapshot regression test."
  }
]
```
