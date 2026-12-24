---
id: "08-interrupt"
specification_version: 1
title: "Prioritize corrections during waits"
status: done
wave: 3
depends_on:
  - 06-wait
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-008
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-008.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 08 — Prioritize corrections during waits

## Summary

Serialize correction admission with wait settlement and dequeue. Use existing peer message admission with safe boundary checks. Preserve queue provenance and explicit human cancellation semantics.

## In scope

Verify clearing workflow_completion on supersession and on cancellation. Confirm reconnect shows the correction even if a stale wait callback arrives later.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-008. Use deterministic fakes at external boundaries and the real consuming service.

## Out of scope

Interrupting active mutations or bypassing questions.

## Acceptance

- Settle once, preserve all messages and barriers, deliver at first safe opportunity without terminating work.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/messagequeue/admission.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/orchestrator/peer_message_clarification_delivery_test.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/peer_message_initial_launch.go",
    "apps/backend/internal/orchestrator/workflow_interrupt_test.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/workflow_interrupt.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/backend/internal/task/models/workflow_completion.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/task/service/workflow_completion.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/task/statussummary/projector_derive.go",
    "apps/backend/internal/task/statussummary/projector_events.go",
    "apps/backend/internal/task/statussummary/rebuild.go",
    "apps/backend/internal/task/statussummary/workflow_commit_test.go",
    "apps/backend/internal/task/statussummary/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion_test.go",
    "apps/backend/internal/workflow/service/service.go"
  ],
  "scenarios": [
    {
      "id": "interrupt-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-008.1"
      ],
      "owner": "08-interrupt",
      "setup": "06:31 correction during active wait with pending question or unsafe write",
      "action": "Race success, steering, cancellation and delayed callbacks on both sides of dispatch",
      "expected": "Settle once, preserve all messages and barriers, deliver at first safe opportunity without terminating work",
      "check": "Go race test TestWorkflowInterrupt/interrupt-1. Inspect independent readback and side-effect counts with the Verification command. At minute 45 of the long CI run enqueue a correction with a matching notification while a refresh is in flight. One dispatch at the safe boundary, no second wake at minute 75 or timeout. Repeat with automatic move winning and expect zero wakes.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Start with the failing case in `apps/backend/internal/orchestrator/workflow_interrupt_test.go`. A ready callback could overtake the correction. Barrier-test both orders, hold the question open across restart and inspect transcript, active run count and job liveness. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator -run '^TestWorkflowInterrupt$')
```

## Files likely touched

- `apps/backend/internal/orchestrator/workflow_wait.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/messagequeue/admission.go`
- `apps/backend/internal/orchestrator/queued_dispatch.go`
- `apps/backend/internal/orchestrator/peer_message_clarification_delivery_test.go`
- `apps/backend/internal/orchestrator/queue_send_now.go`
- `apps/backend/internal/orchestrator/peer_message_initial_launch.go`
- `apps/backend/internal/orchestrator/workflow_interrupt_test.go`

- `apps/backend/internal/task/statussummary/projector.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/orchestrator/completion_verification.go`
- `apps/backend/internal/orchestrator/workflow_wait_budget_test.go`

## Dependencies

06-wait

## Risks

A ready callback could overtake the correction. Barrier-test both orders, hold the question open across restart and inspect transcript, active run count and job liveness.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
Pending.

```json
[
  {
    "id": "interrupt-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "b3655e7d9ec21615b6de8e0eae749a4b34a7b3130db08f882c0660f61f15ac1f",
    "command": "Orchestrator TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt/interrupt-1 passed under race for refresh races, supersession before dispatch, pending question barriers, cancellation proof clearing, automatic move departure and queue input admission notification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order08-interrupt-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order08-interrupt-final.log": "11dd82f3b9d6fe560693eb51424ccc2f416e7b4370d048c3880c6bee77e12a06"
    },
    "verdict": "pass"
  },
  {
    "id": "interrupt-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "5888b04ca079f377089b4818ba3cd86f1fc397973a5ef42a72e461edbd4119ee",
    "command": "Orchestrator TestWorkflowInterrupt race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the exact orchestrator TestWorkflowInterrupt race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order08-interrupt.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order08-interrupt.log": "6d57ffcd63cd944a2d5ff6e8e955f16c71e3527687eb83debeb8596b867edf02"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "interrupt-1",
    "attempt": 3,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "6a11cd0f95e377c8d44d13a3642493d698ce0df4e886c3512bdc878bfba41d68",
    "command": "Race-enabled TestWorkflowInterrupt selector from Verification",
    "observed": "The orchestrator TestWorkflowInterrupt race selector passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order08-interrupt.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order08-interrupt.log": "55d409c50dc4cb3768368627bce30f9027d251d235b7ac5a2ab9bdde7d5e7624"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "interrupt-1",
    "attempt": 4,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "564fb01486861675e06ae5ed136dba949abcaa0822e37d69d047869416dd35f9",
    "command": "Race-enabled TestWorkflowInterrupt selector and changed-package lint from Verification",
    "observed": "TestWorkflowInterrupt passed under race across correction, ready supersession, queued question, cancellation and late-callback subtests; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order08-interrupt.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order08-interrupt.log": "2f1cb55a16d8f76962cb883ef067e6e7bff024eeb49cd8fc1140c71648894e78"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "53c6f85d4b409e16f3b9b36c869ed94da9a2dc905faf9153e0f668a89feb6bd3",
    "command": "Race-enabled TestWorkflowInterrupt selector and changed-package lint from Verification",
    "observed": "After helper refactors, TestWorkflowInterrupt passed under race across correction, ready supersession, queued question, cancellation and late-callback subtests; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order08-interrupt.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order08-interrupt.log": "fcb47abb9ff6705379f498faa0a2eb7fa55346916c88377ad4ebad15e5c51953"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "c2a9f54df87c55e700366d1f137ee3f22f4f3a18461a05f8c51a0e574366a4f0",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the current wait scheduling inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order08-10.log": "a0b2b2b7f4368a1bb0a133dd841218e1698887e7b5f9b70b304465ecbc48d938"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "27317ef81d42b497e817dc724c3765d054b08937679356119be6af2adf91da36",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the current wait scheduling and schema inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order08-10.log": "b4716fb7f4df07822dd3a1ee299f1c74cf216261d562c16c768141cd7dbc91df"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 8,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "eab081fb83687c3e8c0b05f32edb82a6eed6fdb22cbdf6866c622d9b543005dd",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the current wait scheduling and schema inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order08-10.log": "de3572888f8881f6a0d6dac97cfd4671cbeeffd1611826ee5a51d68a2109008d"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 9,
    "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
    "digest": "0b0a4771ae1a259884c9cb8a263df33abffb7f02667d141a0d13537a36db4d83",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the current wait scheduling, event-precheck and shared handler inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Coalesced stale and duplicate verification/process observations before terminal budget spend, retained authoritative revalidation and bounded capacity, settled pending retries consistently, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order08-10.log": "16cc613ea90a8056c2d9f10225a961b56e4b8088df48c62435994540550ed409"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 10,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "2e77d59ccf54233b76e5bfafef7f8406f238ce47492f29755fbc9bc80b80ac07",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the current shared wait schema, hint-observation coalescing and event handling inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order08-10.log": "3a8997b8431b26607f4ac147d4b186a417b2f488137d0075943246c4cb6bd76d"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 11,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "09735911ff123b9a8496ebc87070b0ee054d9f75561f36a9a5be9c0c1fc6bfc8",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the merged base, current wait schema, pending-terminal-refresh scheduling, hint-observation coalescing and event handling inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order08-interrupt.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order08-interrupt.log": "1b21be5fb32a2dcbb15fed869eaabd5dd24cccab9cbd88c5a9823bd534f3337d"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 12,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "baa80860324f8232cf3d9f2f1e32376c450f149ab7973344f3ecc5c34a7a61a2",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race on the merged base covering correction/untyped supersession, pending questions, cancellation and late callbacks; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order08-interrupt.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evidence after merging current origin/main while retaining the PR #6088 review fixes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order08-interrupt.log": "b87146d1456939b740b122f67c165bd46690c7a5e4ccf96fefa5c0577593bf55"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 13,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "e3aec1cc96a6758097cf19860e1ceb28d2d99c275c1f96c15070b9fae3727ce4",
    "command": "TestWorkflowInterrupt race selector from Verification",
    "observed": "TestWorkflowInterrupt passed under race covering correction/untyped supersession, pending questions, cancellation and late callbacks with the interleaved duplicate-tick hint claim fix; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order08-interrupt.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order08-interrupt.log": "9851f4bfa39882359f97565f74f7a89cf89fb80f2998cd7f0dc82c0e7c87f7d1"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 14,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "ab8d7545ce128b0377adcfba021ad4276b098c9f0a5ba4adbeead5262c7384d6",
    "command": "TestWorkflowInterrupt correction, cancellation, pending question and late callback race selectors from Verification",
    "observed": "Correction/untyped supersession, pending questions, cancellation and late callbacks passed under race; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed interrupt evidence against the current owner and wait inputs.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 15,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "8ff6d343300da36b2e5103f775b7ae1d22e1193cede383b9c16b8fa8e10b44f4",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "Correction, cancellation, pending question and competing wait delivery selectors passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked against main 4efb6ccd6a16.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 16,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "c06c8bbe620d16c676d8e1bd6d3875cacf10464c14cdbc1c4f9326c8be20b9a5",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Current scoped Go verification on the rebased tree.",
    "observed": "Correction, cancellation, pending question and competing wait delivery selectors passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 17,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "dcfa0493e88f21773e01d6ba352ad5f6e14c1221f833570661380d9c0eb5c4e0",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "Correction, cancellation, pending question and competing wait delivery selectors passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "interrupt-1",
    "attempt": 18,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "706e4b5a7b2490490bea6ebdebaf33f413b6b5cf75cb49b671449c0c9b1bc8fa",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Correction, cancellation, pending question and competing wait delivery selectors passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  }
]
```
