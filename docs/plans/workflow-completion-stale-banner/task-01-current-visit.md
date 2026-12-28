---
id: "01-current-visit"
specification_version: 1
title: "Scope completion status to the current visit"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-004.2
  - AC-TASKS-STEP-AUTHORITY-005.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 01: Scope completion status to the current visit

## Summary

Completion status and recovery actions appear only for the step visit that
produced them. A manual move clears the banner.

## In scope

- The current-visit repository read and its three callers.
- Repository, service and browser regressions.

## Out of scope

- Row deletion, proof admission, scheduler and wording changes.

## Acceptance

- After a move, the summary and recovery GET are empty and retry returns 409.
- Leaving and re-entering the same step does not restore the old status.
- A blocker on the current visit still shows with its retry action.

## ASCII UI preview

View "selected conversation after a manual move": the banner is absent on
desktop and phone. [Full preview](plan.md#ascii-ui-preview).
AC-TASKS-STEP-AUTHORITY-005.2.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/repository/sqlite/workflow_completion.go","apps/backend/internal/task/repository/sqlite/workflow_completion_current_test.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/service/workflow_completion.go","apps/backend/internal/task/handlers/workflow_commit_test.go","apps/web/e2e/helpers/workflow-completion-manual-move.ts","apps/backend/internal/backendapp/gateway.go","apps/web/e2e/tests/workflow/workflow-completion.spec.ts","apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts"],"scenarios":[{"id":"manual-move-clears","ac":["AC-TASKS-STEP-AUTHORITY-004.2","AC-TASKS-STEP-AUTHORITY-005.2"],"owner":"01-current-visit","setup":"task with a blocked completion evaluation","action":"move the task manually and reload","expected":"no completion banner; retry rejected","check":"Go regressions and managed Playwright","surfaces":["desktop","phone"]}]}
```

## Verification

Write the repository regression first and confirm it fails.

```bash
(cd apps/backend && go test ./internal/task/repository/sqlite ./internal/task/handlers -run 'WorkflowCompletion' -count=1)
(cd apps/backend && go test ./internal/backendapp -run 'StatusSummary' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/workflow/workflow-completion.spec.ts --project=chromium)
(cd apps/web && pnpm e2e:run tests/workflow/mobile-workflow-completion.spec.ts --project=mobile-chrome)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- Test fixtures that store an evaluation without a matching transition ID will
  stop projecting it and need a real visit.

## Parallelism

`sequential`

## Inputs

- System design, "Task status and recovery wire contract".
- `GetCurrentWorkflowWaitForTask` and its projection test as the pattern.

## Results

```json
[{"id": "manual-move-clears", "attempt": 1, "revision": "2c279f9b64", "digest": "841a9253b998dbc49130cbe1f2baaf8ea848c465d6635bcf8dbb5f7a6b1dab3c", "observed": "Blocker shown on the gated step, gone after a manual move and reload; recovery GET empty and retry 409", "evidence": ["~/.cache/kdev-control/runs/stale-banner/workflow-completion.log", "~/.cache/kdev-control/runs/stale-banner/mobile-workflow-completion.log", "~/.cache/kdev-control/runs/stale-banner/go.log"], "sha256": {"~/.cache/kdev-control/runs/stale-banner/workflow-completion.log": "a7cc3ff99d7f48d368ef06d8a897e3d76863e35a16ddb46691c9773e133c84b7", "~/.cache/kdev-control/runs/stale-banner/mobile-workflow-completion.log": "ecadbd21dc803e0215f66c615163e191327985ff53c9ab08bba8b08a55dba654", "~/.cache/kdev-control/runs/stale-banner/go.log": "ea8597e25919620692bbfa52f48264a2906979c0a276a2efbc62f549bdefa76d", "~/.cache/kdev-control/runs/stale-banner/1250-after.png": "59b4ede34f24a2ea48b767eda2f1baf8fd97523b4373c51f422486b8323b37b3", "~/.cache/kdev-control/runs/stale-banner/390-after.png": "ac13bc5fc46ee59d24eeb0bfa84204618e869d4a452bda678a82b2c45c322625"}, "verdict": "pass", "review": {"desktop": {"capture": "~/.cache/kdev-control/runs/stale-banner/1250-after.png", "simplicity_verdict": "pass", "simplicity": "The stale status leaves without any user action", "visual_verdict": "pass", "visual": "No banner remains after the move and reload"}, "phone": {"capture": "~/.cache/kdev-control/runs/stale-banner/390-after.png", "simplicity_verdict": "pass", "simplicity": "The stale status leaves without any user action", "visual_verdict": "pass", "visual": "The conversation reclaims the banner space"}}}, {"id": "manual-move-clears", "attempt": 2, "resolution": "Reran the journeys after shortening the design paragraph to fit the file size limit", "revision": "2c279f9b64", "digest": "757947aa396b88aef82bfcaca99f33ee4031c57e7d800e34b4676f28459928f7", "observed": "Blocker shown on the gated step, gone after a manual move and reload; recovery GET empty and retry 409", "evidence": ["~/.cache/kdev-control/runs/stale-banner/desktop-2.log", "~/.cache/kdev-control/runs/stale-banner/phone-2.log", "~/.cache/kdev-control/runs/stale-banner/go-2.log"], "sha256": {"~/.cache/kdev-control/runs/stale-banner/desktop-2.log": "bd4a486edace539ed47652b6514f6487d9bdfcdc29818125e89198b5572ada40", "~/.cache/kdev-control/runs/stale-banner/phone-2.log": "5ab7999dd3143e270b4e0d6a8329a882a21b448147ed8cd57b63062c26ab22fa", "~/.cache/kdev-control/runs/stale-banner/go-2.log": "38747cb622f3199ad06932202cc37b5a83fbd374ac0a7da34cce9cf45c7782d3", "~/.cache/kdev-control/runs/stale-banner/1250-after-2.png": "1651d86e47e42efc524d7b21b3bd6a9da4bbe589d1e9c43032c6b8d199536163", "~/.cache/kdev-control/runs/stale-banner/390-after-2.png": "5b38757aba095318b321aef500b0f0d68152c2c7dd25e257e4ffd206c36a2bf4"}, "verdict": "pass", "review": {"desktop": {"capture": "~/.cache/kdev-control/runs/stale-banner/1250-after-2.png", "simplicity_verdict": "pass", "simplicity": "The stale status leaves without any user action", "visual_verdict": "pass", "visual": "No banner remains after the move and reload"}, "phone": {"capture": "~/.cache/kdev-control/runs/stale-banner/390-after-2.png", "simplicity_verdict": "pass", "simplicity": "The stale status leaves without any user action", "visual_verdict": "pass", "visual": "The conversation reclaims the banner space"}}}]
```
