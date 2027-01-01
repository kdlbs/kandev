---
id: "02-retry-only-e2e-reliability"
specification_version: 1
title: "Repair retry-only E2E cases"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-E2E-DURATION-AWARE-SHARDING-002
acceptance_criteria:
  - AC-PLATFORM-E2E-DURATION-AWARE-SHARDING-002.3
system_design:
  - ../../specs/platform/system-design/e2e-duration-aware-sharding.md
---

# Task 02: Repair retry-only E2E cases

## Summary

Diagnose and repair the nine tests that passed only after retry in current main E2E run 52957682766. Preserve each initial failure and use the uploaded trace or error context to identify its cause.

## In scope

- Inspect the retry summary and diagnostic artifacts for each listed case.
- Reproduce each case with retries disabled.
- Fix the specific synchronization, fixture, or product defect supported by the trace.
- Run each repaired case three times with retries disabled.

## Out of scope

- Increasing global or per-test timeouts, retries, or sleeps to mask failures.
- Changing unrelated product behavior or test fixtures without a failure-specific cause.
- Treating a test as repaired solely because the retry passed.

## Acceptance

- Each listed case has a documented cause tied to its first failing attempt.
- Every confirmed cause receives a narrow repair in the owning test or product layer.
- Each repaired case passes three focused executions with retries disabled.
- The final repair-candidate E2E report contains no retry-only result for these nine cases.

## Cases from current main

| Project | Test | First-attempt evidence |
| --- | --- | --- |
| chromium | `tests/chat/copilot-skill-budget-warning.spec.ts`: shows one quiet status row across idle changes and reload | Warning text assertion received the warning plus the “4 of 4” count. |
| chromium | `tests/git/turn-changes-history-conflict.spec.ts`: hides the unavailable comparison and keeps the assistant reply | No `session.turn.changes.updated` notification arrived within 15 seconds. |
| chromium | `tests/pr/pr-multi-popover.spec.ts`: active running PR wins over a conflicted draft before and after reload | In-progress CI bubble was not visible within the assertion window. |
| chromium | `tests/session/agent-startup-process-diagnostics.spec.ts`: shows the confirmed mise startup refusal and preserves distinct failure history | Recovery card heading was absent on two attempts; third passed. |
| chromium | `tests/session/session-error-recovery-ui.spec.ts`: automatic recovery has one owner without bootstrap metadata | Expected “Your changed files will appear here” text was absent. |
| chromium | `tests/session/session-primary-removal.spec.ts`: keeps a remote removal's unowned split neighbor unread | Expected session chat element was not visible. |
| chromium | `tests/task/local-executor-branch-split.spec.ts`: payload sends base branch verbatim, no checkout branch split | First attempt hit the 60-second test timeout; retry passed. |
| chromium | `tests/task/task-pagination.spec.ts`: narrow fine-pointer List uses saved-view pagination | Assertion expected page 1 but observed page 2 through the first assertion window. |
| containers | `tests/ssh/cleanup-reconciliation.spec.ts`: preserves a replacement session directory and its controller | Archive request returned 404 “task not archived.” |

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/mock-agent/copilot_skill_budget_fixture.go","apps/backend/cmd/mock-agent/copilot_skill_budget_fixture_test.go","apps/web/e2e/helpers/automatic-recovery-owner.ts","apps/web/e2e/tests/chat/copilot-skill-budget-warning-helpers.ts","apps/web/e2e/tests/chat/copilot-skill-budget-warning.spec.ts","apps/web/e2e/tests/git/turn-changes-history-conflict.spec.ts","apps/web/e2e/tests/pr/pr-multi-popover.spec.ts","apps/web/e2e/tests/session/agent-startup-process-diagnostics.spec.ts","apps/web/e2e/tests/session/session-error-recovery-ui.spec.ts","apps/web/e2e/tests/session/session-primary-removal.spec.ts","apps/web/e2e/tests/ssh/cleanup-reconciliation.spec.ts","apps/web/e2e/tests/task/local-executor-branch-split.spec.ts","apps/web/e2e/tests/task/task-pagination.spec.ts","docs/specs/platform/requirements/e2e-duration-aware-sharding.md","docs/specs/platform/system-design/e2e-duration-aware-sharding.md"],"scenarios":[{"id":"retry-only-chromium-replays","ac":["AC-PLATFORM-E2E-DURATION-AWARE-SHARDING-002.3"],"owner":"02-retry-only-e2e-reliability","setup":"Use the retry summary and first-attempt artifacts from current main E2E run 52957682766.","action":"Replay the eight Chromium signatures with retries disabled, repair confirmed causes, and record unreproduced cases without broadening waits.","expected":"The confirmed Copilot and recovery causes are repaired; all eight Chromium signatures pass three focused executions with retries disabled.","check":"scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/chat/copilot-skill-budget-warning.spec.ts tests/session/session-error-recovery-ui.spec.ts --grep \"shows one quiet status row across idle changes and reload|automatic recovery has one owner without bootstrap metadata\" --workers=1 --retries=0 --repeat-each=3 && scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/git/turn-changes-history-conflict.spec.ts tests/pr/pr-multi-popover.spec.ts tests/session/agent-startup-process-diagnostics.spec.ts tests/session/session-primary-removal.spec.ts tests/task/local-executor-branch-split.spec.ts tests/task/task-pagination.spec.ts --grep \"hides the unavailable comparison and keeps the assistant reply|active running PR wins over a conflicted draft before and after reload|shows the confirmed mise startup refusal and preserves distinct failure history|keeps a remote removal's unowned split neighbor unread|payload sends base_branch=picked-base verbatim, no checkout_branch split|narrow fine-pointer List uses saved-view pagination\" --workers=1 --retries=0 --repeat-each=3","surfaces":[]},{"id":"retry-only-ssh-hosted-check","ac":["AC-PLATFORM-E2E-DURATION-AWARE-SHARDING-002.3"],"owner":"02-retry-only-e2e-reliability","phase":"delivery","blocking_gate":"delivery","verification_kind":"hosted","prerequisites":["Current-head hosted containers E2E job"],"approval":{"scope":"delivery","approved_by":"user","rationale":"The user explicitly authorized opening a PR and running post-publication fixup; the local workspace has no Docker daemon for this container test."},"setup":"Run the SSH cleanup case in the PR's hosted containers E2E job on the exact current head.","action":"Inspect the test result and retry diagnostics for the replacement-directory scenario.","expected":"The SSH cleanup scenario passes on the current head without a retry-only result.","check":"KANDEV_E2E_CONTAINERS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project containers tests/ssh/cleanup-reconciliation.spec.ts --grep \"preserves a replacement session directory and its controller\" --workers=1 --retries=0 --repeat-each=3","surfaces":[]}]}
```

## Verification

For each case, preserve the current failure artifact, run the focused test with `--retries=0`, and inspect state transition timing before editing. After a narrow fix, run it three times without retries. Do not increase test timeouts or add fixed sleeps.

```bash
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/chat/copilot-skill-budget-warning.spec.ts tests/git/turn-changes-history-conflict.spec.ts tests/pr/pr-multi-popover.spec.ts tests/session/agent-startup-process-diagnostics.spec.ts tests/session/session-error-recovery-ui.spec.ts tests/session/session-primary-removal.spec.ts tests/task/local-executor-branch-split.spec.ts tests/task/task-pagination.spec.ts --grep "shows one quiet status row across idle changes and reload|hides the unavailable comparison and keeps the assistant reply|active running PR wins over a conflicted draft before and after reload|shows the confirmed mise startup refusal and preserves distinct failure history|automatic recovery has one owner without bootstrap metadata|keeps a remote removal's unowned split neighbor unread|payload sends base_branch=picked-base verbatim, no checkout_branch split|narrow fine-pointer List uses saved-view pagination" --workers=1 --retries=0 --repeat-each=3
KANDEV_E2E_CONTAINERS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project containers tests/ssh/cleanup-reconciliation.spec.ts --grep "preserves a replacement session directory and its controller" --workers=1 --retries=0 --repeat-each=3
```

## Files likely touched

- One or more listed E2E test files and only the product or fixture files demonstrated by their traces.
- Do not change global retry or timeout settings.

## Dependencies

None.

## Risks

- The nine cases have unrelated first-attempt failure signatures; a common cause must be demonstrated before consolidating fixes.
- Repeated no-retry executions cost more CI time, but a single passing retry is insufficient evidence.

## Parallelism

Can run independently from work order 01.

## Inputs

- E2E run 52957682766 retry summary: 9 passed-after-retry cases, stable test keys, attempt statuses, error categories, and per-attempt artifacts.
- Requirement AC-PLATFORM-E2E-DURATION-AWARE-SHARDING-002.3 and its reliability design.

## Results

- 2026-12-31: The Copilot warning race was reproduced. The mock fixture could finish its setup prompt before the startup warning was committed, so the warning-only assertion saw the warning and reply together. Added an opt-in setup-release signal and made the E2E fixture release the setup reply only after the startup warning is visible. Added a focused Go test for the gate. The Copilot case passed three runs with retries disabled.
- 2026-12-31: The recovery assertion expected an empty Changes panel while the trace showed a real commit item. Removed that invalid empty-state assertion and retained the assertion that unavailable workspace entries are absent. The recovery case passed three runs with retries disabled.
- 2026-12-31: Turn-change history, PR multi-popover, startup diagnostics, primary removal, local branch split, and pagination passed the current focused Chromium replay with retries disabled (`33 passed` across three repetitions); their original failures were not reproduced and those tests were not changed.
- 2026-12-31: The SSH case now waits for the task's persisted unarchived state after backend restart before calling archive. The container E2E target cannot run in this workspace because the Docker daemon is unavailable, so this repair remains unverified until the PR's hosted containers check completes.
- These results do not satisfy the order's all-nine acceptance criteria yet. Keep this work order in progress until exact-head CI verifies SSH and the remaining retry-only signatures are resolved or receive evidence-based dispositions.

```json
[
  {
    "id": "retry-only-chromium-replays",
    "attempt": 1,
    "observed": "Copilot warning and recovery ownership cases each passed three no-retry runs; six other retry-only Chromium signatures passed a three-repeat replay (33 passed total). The mock-agent fixture gate test also passed.",
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with the current working-tree changes included in the input digest",
    "digest": "6c66d4f838b415aae55a30a7a978c874263d011e454b97a3fa541be6f64edbaf",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/chromium-replays-6.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/copilot-recovery-3x.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/copilot-mock-agent-test.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/chromium-replays-6.log": "814cf15de104a1c7d7ad5ca3c157e8c7ba11be15ced4f531105d603c73062f46",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/copilot-recovery-3x.log": "f5dc02897f531dfcd8ffed859e0f1eee6944aa8df52e1cb494ab4155e6a7bd2d",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31/copilot-mock-agent-test.log": "08a0bf5a255a0f635259af6d3129a45963aff9968a30c48d41d9fb8083a02951"
    }
  }
]
```

## Resume

```json
{"progress":"The desktop footer and eight Chromium retry-only signatures have focused no-retry evidence; the SSH container repair awaits hosted CI.","files":"apps/backend/cmd/mock-agent/copilot_skill_budget_fixture.go; apps/web/e2e/tests/ssh/cleanup-reconciliation.spec.ts","evidence":"/home/worker/.cache/kdev-control/runs/main-ci-repair-2026-12-31","remaining":"Verify the replacement-directory SSH case on the exact hosted PR head and reconcile retry diagnostics.","next":"After PR publication, wait 15 minutes and run PR fixup against the current head."}
```
