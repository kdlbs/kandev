---
id: "01-wait-delivery"
specification_version: 1
title: "Confirm CI results and identify workflow messages"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-006
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-006.1
  - AC-TASKS-STEP-AUTHORITY-006.2
  - AC-TASKS-STEP-AUTHORITY-006.3
  - AC-TASKS-STEP-AUTHORITY-006.4
system_design:
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 01: Confirm CI results and identify workflow messages

## Summary

Keep an agent asleep while current checks remain pending. Preserve the reason for each genuine notification from the queue through chat history.

## In scope

Use the [CI comparison and attribution design](../../specs/tasks/system-design/workflow-completion-continuity.md#ci-outcomes-and-message-origin).
Start with the alternating status regression. Cover registration, event delivery, scheduled fallback and restart with the same decision.
Use the existing versioned evaluation release for a silent baseline update. Keep wait kinds separate from workflow step metadata.
Check server delivery before applying the correction exception. Localize the badge in every task catalog.

## Out of scope

No new workflow settings, external writes, changes to real subscriptions, history rewrites or new notification service.

## Acceptance

- Pending progress and ambiguous aggregates create no prompt. A confirmed change resumes the intended session once within budget.
- Recording a verified prompt preserves the result. Untrusted claims cannot bypass correction or cancellation.
- Desktop and phone users see the source before and after reload, without affecting human or peer messages.

## ASCII UI preview

### UI-01: Task chat on desktop and phone

[Full preview](plan.md#ascii-ui-preview), AC-TASKS-STEP-AUTHORITY-006.3. Keep the label above the body in the scrolling conversation.

```text
Queued or delivered       Legacy delivery
[Workflow - CI]           [Workflow]
CI for PR #42 failed.     The deadline for CI expired.
```

Wrap the label on narrow phones. Keep the source readable without a pointer. Copy and spacing are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/github/check_summary.go",
    "apps/backend/internal/github/check_display.go",
    "apps/backend/internal/github/check_selection.go",
    "apps/backend/internal/github/client_helpers.go",
    "apps/backend/internal/github/graphql.go",
    "apps/backend/internal/github/service_automation_auth.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/workflow_completion_public_surface_test.go",
    "apps/backend/internal/mcp/handlers/task_pr_enrich.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_fairness_test.go",
    "apps/backend/internal/orchestrator/workflow_public_journey_test.go",
    "apps/backend/internal/orchestrator/workflow_interrupt.go",
    "apps/backend/internal/orchestrator/workflow_interrupt_test.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/queue_send_now_claim.go",
    "apps/backend/internal/orchestrator/messagequeue/send_now.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/web/lib/state/slices/session/types.ts",
    "apps/web/components/task/chat/messages/workflow-step-message-badge.tsx",
    "apps/web/components/task/chat/messages/workflow-step-message-badge.test.tsx",
    "apps/web/components/task/chat/messages/chat-message.tsx",
    "apps/web/components/task/chat/messages/chat-message.test.tsx",
    "apps/web/components/task/chat/queued-ghost-message.tsx",
    "apps/web/components/task/chat/queued-ghost-message.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/chat/agent-message-attribution-helpers.ts",
    "apps/web/e2e/tests/chat/agent-message-attribution.spec.ts",
    "apps/web/e2e/tests/chat/mobile-agent-message-attribution.spec.ts"
  ],
  "scenarios": [
    {
      "id": "ci-observation",
      "ac": ["AC-TASKS-STEP-AUTHORITY-006.1", "AC-TASKS-STEP-AUTHORITY-006.2"],
      "owner": "01-wait-delivery",
      "risk": "high",
      "cadence": "early",
      "setup": "Use a fixed head with a cancelled title job, its queued replacement and a changing number of passing jobs.",
      "action": "Register a wait. Alternate raw failure and detailed pending through registration, events, scheduled checks and restart. Inject incomplete reads. Finish with a real failure, register again and exercise a rerun and success.",
      "expected": "No interim turns or count alerts. One delivery for each newly confirmed outcome. A stale head never supplies a result. Legacy cursor conversion stays silent.",
      "check": "Run the focused Go tests below. Compare cursor equality, evaluation counters, persisted results, queue receipts and actual prompt counts, including the 75-minute case.",
      "surfaces": []
    },
    {
      "id": "delivery-record",
      "ac": ["AC-TASKS-STEP-AUTHORITY-006.1", "AC-TASKS-STEP-AUTHORITY-006.2", "AC-TASKS-STEP-AUTHORITY-006.4"],
      "owner": "01-wait-delivery",
      "setup": "Use the public MCP fixture with a linked test PR, a second wait and a pending question. Use separate cases for timeout, exhausted budget and changed head.",
      "action": "Discover and register. Confirm a change, answer the question, restart around dispatch and replay. Race genuine input, a forged origin and a departed owner against separate pending deliveries.",
      "expected": "One matching transcript after release. No step move or synthetic correction. Recorded reason survives later input. A real correction still wins before delivery. No obsolete owner receives a prompt.",
      "check": "Run the Go fixture and store tests below. Read the transcript, wait result, settlement, correction sequence and queue receipt independently. Confirm one notice per exceptional outcome without a false CI state.",
      "surfaces": []
    },
    {
      "id": "chat-origin",
      "ac": ["AC-TASKS-STEP-AUTHORITY-006.3"],
      "owner": "01-wait-delivery",
      "setup": "Use isolated attribution fixtures matching the server queue and transcript, including a verified legacy pair without kind, a peer and a human control.",
      "action": "Open task chat, inspect the queue, allow delivery and reload. Repeat on the phone with long translated labels.",
      "expected": "One readable source label per wait. No sender change on controls. No clipping, horizontal scroll or hover requirement.",
      "check": "Run the web commands below. Inspect UI-01 on chromium and mobile-chrome. Compare accessible text with stored metadata. Retain captures and record separate simplicity and visual quality judgments.",
      "surfaces": ["desktop/queued", "desktop/delivered", "desktop/reloaded", "phone/queued", "phone/delivered", "phone/reloaded"]
    }
  ]
}
```

## Verification

The highest risk is a false failure starting another model turn on every registration.
First extend `TestTaskPRWorkflowWaitCursorIsOpaqueAndTracksChecks` to change only the passing count.
Reproduce the conflicting observations in `TestWorkflowWaitBudget` before editing the decision.
Check that a confirmed failure with other active jobs still wakes the agent.
Assert a silent pending interval before a repeated failure. Include a lost event and concurrent recovery.
Use simulated GitHub responses. Never change live tasks for a test.

Run from the repository root. Retain the first failure and final test output with the UI captures.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^(TestTaskPRWorkflowWaitCursorIsOpaqueAndTracksChecks|TestWorkflowWaitCIRegistration|TestWorkflowWaitDiscoveryPayloadKeepsSourceReferencesScoped|TestWorkflowWaitBudget|TestWorkflowWait|TestWorkflowInterrupt|TestWorkflowWaitStore|TestWorkflowPublicJourney|TestWorkflowCompletionPublicTools)$' ./internal/github ./internal/mcp/handlers ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp)
make install-web
(cd apps/web && pnpm exec vitest run components/task/chat/messages/workflow-step-message-badge.test.tsx components/task/chat/messages/chat-message.test.tsx components/task/chat/queued-ghost-message.test.tsx)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/agent-message-attribution.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --reuse-build --project mobile-chrome tests/chat/mobile-agent-message-attribution.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The scenario inputs identify the files. Start with `github/workflow_wait.go`, both reconcilers, the message insert and the shared badge.
Reuse the existing attribution fixtures. Regenerate Traditional Chinese and pseudo catalogs after translation.

## Dependencies

None. The browser checks require the production build of the same candidate.

## Risks

A cached or partial response must not settle a wait. A client-supplied marker must never suppress genuine input.
Keep the existing protections for server queue rows. Compare replay IDs before changing how Kandev writes the transcript.

## Parallelism

Sequential.

## Inputs

[Subscription requirements](../../specs/tasks/requirements/workflow-completion.md) and [continuity design](../../specs/tasks/system-design/workflow-completion-continuity.md).
Use the original [wait work order](../workflow-completion/task-06-wait.md) for prior coverage only.

## Results

```json
[
  {
    "id": "ci-observation",
    "attempt": 1,
    "revision": "328a38018ffa110f3b4153be9eaff396dd0a1533",
    "digest": "f3fae0889763bc690fed2bb379e272ef645428e449b7f24ee6efa051d3cfd59d",
    "observed": "A simulated 75-minute wait alternated pending and cancelled-job summaries through restart. No interim messages appeared. Success produced one receipt. A failure needed current evidence, and pending rearmed a repeat failure. Stale feedback and count changes did not produce results.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red.log",
      "~/.cache/kdev-control/runs/wait-150661/go3.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red.log": "b1ed50d01f593cfaca55f191123b17de61cdfc2c0be480f680500728c6815a30",
      "~/.cache/kdev-control/runs/wait-150661/go3.log": "172d4ac60064d736be37e0d9903365444ccaccfb1931c1f10d4a4c47391bdf66"
    }
  },
  {
    "id": "delivery-record",
    "attempt": 1,
    "revision": "328a38018ffa110f3b4153be9eaff396dd0a1533",
    "digest": "f3fae0889763bc690fed2bb379e272ef645428e449b7f24ee6efa051d3cfd59d",
    "observed": "The public tool discovered and registered CI. Replaying a verified delivery left one transcript and preserved the result. A second wait survived recording. Forged metadata counted as user input. Tests also covered questions, departure, deadline, budget and a replacement head.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red-audit2.log",
      "~/.cache/kdev-control/runs/wait-150661/go3.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red-audit2.log": "6c2f0acc6e7b166c2fe9630c254b6de4e2d9aa3024c786feebf85edf84896970",
      "~/.cache/kdev-control/runs/wait-150661/go3.log": "172d4ac60064d736be37e0d9903365444ccaccfb1931c1f10d4a4c47391bdf66"
    }
  },
  {
    "id": "chat-origin",
    "attempt": 1,
    "revision": "328a38018ffa110f3b4153be9eaff396dd0a1533",
    "digest": "f3fae0889763bc690fed2bb379e272ef645428e449b7f24ee6efa051d3cfd59d",
    "observed": "The component regression failed before implementation. The browser fixtures use the server queue shape and persisted test messages to isolate rendering. Desktop Chromium and mobile Chrome emulation passed on a fresh production-mode esbuild bundle of the same source. The managed Vite build exceeded 4 GiB before browser startup. No Vite build result is claimed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red-origin.log",
      "~/.cache/kdev-control/runs/wait-150661/web-final.log",
      "~/.cache/kdev-control/runs/wait-150661/i18n-final.log",
      "~/.cache/kdev-control/runs/wait-150661/final-web.log",
      "~/.cache/kdev-control/runs/wait-150661/desktop-suite.log",
      "~/.cache/kdev-control/runs/wait-150661/phone.log",
      "~/.cache/kdev-control/runs/wait-150661/component-bundle.log",
      "~/.cache/kdev-control/runs/wait-150661/render.cjs",
      "~/.cache/kdev-control/runs/wait-150661/isolated-backend",
      "~/.cache/kdev-control/runs/wait-150661/kandev-run.e2e.GoYlHBcM.log",
      "~/.cache/kdev-control/runs/wait-150661/vite-direct.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/queued": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-queued.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open queue identifies the source without another click.",
        "visual_verdict": "pass",
        "visual": "The single label sits above the preview and leaves the actions clear."
      },
      "desktop/delivered": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-delivered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The label distinguishes a server prompt from a person who used the same words.",
        "visual_verdict": "pass",
        "visual": "The CI label aligns with the message edge and stays clear of the body."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "History keeps the same labels without a tooltip.",
        "visual_verdict": "pass",
        "visual": "The generic label and the CI label each sit above the correct bubble."
      },
      "phone/queued": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-queued.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping the queue reveals the source beside the existing controls.",
        "visual_verdict": "pass",
        "visual": "The French label wraps onto two lines at 320 CSS pixels. All letters and the controls remain visible."
      },
      "phone/delivered": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-delivered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can read both the older workflow source and the new CI source without tapping.",
        "visual_verdict": "pass",
        "visual": "The French CI label fits on one line above the wrapped body. The composer remains separate."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The source remains visible on return without opening message details.",
        "visual_verdict": "pass",
        "visual": "Both labels keep their alignment and remain within the chat width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red-origin.log": "f0ab41c1a375593a4363542f0daacdb0e19326548affa06464d9ee440ce1e89b",
      "~/.cache/kdev-control/runs/wait-150661/web-final.log": "9db92ef80a879b0caf74baeafa2b7e6040a3529c6eadcd7612d92846bdb09712",
      "~/.cache/kdev-control/runs/wait-150661/i18n-final.log": "08d97f8bb71c87390f33203a98667c3cc06bba8a2fc77d6eabb82df09b37859a",
      "~/.cache/kdev-control/runs/wait-150661/final-web.log": "8cafa6d7f49e616749f935998bfaa4a6e2d457c2ad30d16211a1aefea70ba1b0",
      "~/.cache/kdev-control/runs/wait-150661/desktop-suite.log": "1de9fcc175f8635e28f0d755f82b1fc761614e0e182401bf6a7a13f2264d66fc",
      "~/.cache/kdev-control/runs/wait-150661/phone.log": "eb2d2fc0c75293e12579ae22852e59d09f717bec06fb383ea3c4f166267771b1",
      "~/.cache/kdev-control/runs/wait-150661/component-bundle.log": "9c579abed1001a523603fe15b5c8d90162436cd5d865e4d2200d5a51a95aba28",
      "~/.cache/kdev-control/runs/wait-150661/render.cjs": "bad567b44598454891ffe3bc15d02df3c8ce1dc476e43cb092c5a325a50dfea5",
      "~/.cache/kdev-control/runs/wait-150661/isolated-backend": "64990bc2bf38cfc213610669f3cee093ad6b8becb9e8b7ff791dd5c882de1bb1",
      "~/.cache/kdev-control/runs/wait-150661/kandev-run.e2e.GoYlHBcM.log": "8091801978958c49ec6ace920c94ce95155a62c2edee7961dd86cd5a33bac63b",
      "~/.cache/kdev-control/runs/wait-150661/vite-direct.log": "71b02e6e0c80c96074becd85fb3474d254c2528662a8f064d4a0ffde70befee1",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-queued.png": "2a0121409470207a4de3e2ba1ae5ef334bc5ae49536c13afa1a8755136dd5e15",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-delivered.png": "dfe651d41b8882075144a014b04538f2f2fd2b38c92cf36708ee31a8b21caead",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-reloaded.png": "5c9115cb326c1434476d86d8d58ae89d1cf7d3a59bf5644ca4efe7fabda3ff0c",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-queued.png": "28954d780a36acfdc2e02aef55626c433582af1422dc65f21cf707705f31a7bc",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-delivered.png": "2dc9406a239c795f2425d86ce67d575992361bc26c7a8588b7fa82e76846659a",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-reloaded.png": "8cbcee09bf74d7e7116b0b23f04ed9267df92c85ab4c760723a0b780de6ac3a0"
    }
  },
  {
    "id": "ci-observation",
    "attempt": 2,
    "revision": "89ec279bb5ebd97fbd8b193a012dab6610df4a49",
    "digest": "0a4b3ebadc2394fca07ffb7d0474880b0c72635870c77cf416c153fe5ba997dc",
    "observed": "A current selected failure with active jobs produced a result despite a pending aggregate. An older head and cancelled runs stayed silent.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red-review.log",
      "~/.cache/kdev-control/runs/wait-150661/green-review.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red-review.log": "61e2730933098490948ff042f1a0854c42180a82fc0de5e0260f03942975ae5d",
      "~/.cache/kdev-control/runs/wait-150661/green-review.log": "94663be0806000ef553e1b75c151899787f106bc0a9a511174834cf6cfbb74fd"
    },
    "resolution": "Used the selected active failure when the batch still reports pending. Kept the original server receipt for a single Send Now delivery."
  },
  {
    "id": "delivery-record",
    "attempt": 2,
    "revision": "89ec279bb5ebd97fbd8b193a012dab6610df4a49",
    "digest": "0a4b3ebadc2394fca07ffb7d0474880b0c72635870c77cf416c153fe5ba997dc",
    "observed": "Send Now preserved the queue identity and the CI result. Normal replay did not duplicate the transcript. A subsequent human message still counted as a correction.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red-review.log",
      "~/.cache/kdev-control/runs/wait-150661/green-review.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red-review.log": "61e2730933098490948ff042f1a0854c42180a82fc0de5e0260f03942975ae5d",
      "~/.cache/kdev-control/runs/wait-150661/green-review.log": "94663be0806000ef553e1b75c151899787f106bc0a9a511174834cf6cfbb74fd"
    },
    "resolution": "Used the selected active failure when the batch still reports pending. Kept the original server receipt for a single Send Now delivery."
  },
  {
    "id": "chat-origin",
    "attempt": 2,
    "revision": "89ec279bb5ebd97fbd8b193a012dab6610df4a49",
    "digest": "0a4b3ebadc2394fca07ffb7d0474880b0c72635870c77cf416c153fe5ba997dc",
    "observed": "The component regression failed before implementation. The browser fixtures use the server queue shape and persisted test messages to isolate rendering. Desktop Chromium and mobile Chrome emulation passed on a fresh production-mode esbuild bundle of the same source. The managed Vite build exceeded 4 GiB before browser startup. No Vite build result is claimed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red-origin.log",
      "~/.cache/kdev-control/runs/wait-150661/web-final.log",
      "~/.cache/kdev-control/runs/wait-150661/i18n-final.log",
      "~/.cache/kdev-control/runs/wait-150661/final-web.log",
      "~/.cache/kdev-control/runs/wait-150661/desktop-suite.log",
      "~/.cache/kdev-control/runs/wait-150661/phone.log",
      "~/.cache/kdev-control/runs/wait-150661/component-bundle.log",
      "~/.cache/kdev-control/runs/wait-150661/render.cjs",
      "~/.cache/kdev-control/runs/wait-150661/isolated-backend",
      "~/.cache/kdev-control/runs/wait-150661/kandev-run.e2e.GoYlHBcM.log",
      "~/.cache/kdev-control/runs/wait-150661/vite-direct.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/queued": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-queued.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open queue identifies the source without another click.",
        "visual_verdict": "pass",
        "visual": "The single label sits above the preview and leaves the actions clear."
      },
      "desktop/delivered": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-delivered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The label distinguishes a server prompt from a person who used the same words.",
        "visual_verdict": "pass",
        "visual": "The CI label aligns with the message edge and stays clear of the body."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "History keeps the same labels without a tooltip.",
        "visual_verdict": "pass",
        "visual": "The generic label and the CI label each sit above the correct bubble."
      },
      "phone/queued": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-queued.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping the queue reveals the source beside the existing controls.",
        "visual_verdict": "pass",
        "visual": "The French label wraps onto two lines at 320 CSS pixels. All letters and the controls remain visible."
      },
      "phone/delivered": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-delivered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can read both the older workflow source and the new CI source without tapping.",
        "visual_verdict": "pass",
        "visual": "The French CI label fits on one line above the wrapped body. The composer remains separate."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The source remains visible on return without opening message details.",
        "visual_verdict": "pass",
        "visual": "Both labels keep their alignment and remain within the chat width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red-origin.log": "f0ab41c1a375593a4363542f0daacdb0e19326548affa06464d9ee440ce1e89b",
      "~/.cache/kdev-control/runs/wait-150661/web-final.log": "9db92ef80a879b0caf74baeafa2b7e6040a3529c6eadcd7612d92846bdb09712",
      "~/.cache/kdev-control/runs/wait-150661/i18n-final.log": "08d97f8bb71c87390f33203a98667c3cc06bba8a2fc77d6eabb82df09b37859a",
      "~/.cache/kdev-control/runs/wait-150661/final-web.log": "8cafa6d7f49e616749f935998bfaa4a6e2d457c2ad30d16211a1aefea70ba1b0",
      "~/.cache/kdev-control/runs/wait-150661/desktop-suite.log": "1de9fcc175f8635e28f0d755f82b1fc761614e0e182401bf6a7a13f2264d66fc",
      "~/.cache/kdev-control/runs/wait-150661/phone.log": "eb2d2fc0c75293e12579ae22852e59d09f717bec06fb383ea3c4f166267771b1",
      "~/.cache/kdev-control/runs/wait-150661/component-bundle.log": "9c579abed1001a523603fe15b5c8d90162436cd5d865e4d2200d5a51a95aba28",
      "~/.cache/kdev-control/runs/wait-150661/render.cjs": "bad567b44598454891ffe3bc15d02df3c8ce1dc476e43cb092c5a325a50dfea5",
      "~/.cache/kdev-control/runs/wait-150661/isolated-backend": "64990bc2bf38cfc213610669f3cee093ad6b8becb9e8b7ff791dd5c882de1bb1",
      "~/.cache/kdev-control/runs/wait-150661/kandev-run.e2e.GoYlHBcM.log": "8091801978958c49ec6ace920c94ce95155a62c2edee7961dd86cd5a33bac63b",
      "~/.cache/kdev-control/runs/wait-150661/vite-direct.log": "71b02e6e0c80c96074becd85fb3474d254c2528662a8f064d4a0ffde70befee1",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-queued.png": "2a0121409470207a4de3e2ba1ae5ef334bc5ae49536c13afa1a8755136dd5e15",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-delivered.png": "dfe651d41b8882075144a014b04538f2f2fd2b38c92cf36708ee31a8b21caead",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-reloaded.png": "5c9115cb326c1434476d86d8d58ae89d1cf7d3a59bf5644ca4efe7fabda3ff0c",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-queued.png": "28954d780a36acfdc2e02aef55626c433582af1422dc65f21cf707705f31a7bc",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-delivered.png": "2dc9406a239c795f2425d86ce67d575992361bc26c7a8588b7fa82e76846659a",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-reloaded.png": "8cbcee09bf74d7e7116b0b23f04ed9267df92c85ab4c760723a0b780de6ac3a0"
    },
    "resolution": "Used the selected active failure when the batch still reports pending. Kept the original server receipt for a single Send Now delivery. The web code and the metadata contract are unchanged. Reused the browser and localization checks."
  },
  {
    "id": "ci-observation",
    "attempt": 3,
    "revision": "b2ede89c3e0981b9cf8ffc86810f90e34ab08dd0",
    "digest": "6e53025ec400dc9f8a9ca2450dd95f099d25e5d14c595797a433c9cd0b894612",
    "observed": "Registration reported a repeated failure after a concurrent pending observation. Feedback from another host was ignored. The same host confirmed the failure.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red3.log",
      "~/.cache/kdev-control/runs/wait-150661/green4.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red3.log": "60913d7e0375922e713fccc041de1dd54ba71827aa16a9e108d5a289eec98757",
      "~/.cache/kdev-control/runs/wait-150661/green4.log": "272e63af564c57d28b59def61a65fe7fc3b955d2f5463eac4f2ff6961c6ea292"
    },
    "resolution": "Retry failed visit reads and stop on failed writes. Keep bulk dispatch separate from workflow receipts. Check the claimed baseline and the GitHub host."
  },
  {
    "id": "delivery-record",
    "attempt": 3,
    "revision": "b2ede89c3e0981b9cf8ffc86810f90e34ab08dd0",
    "digest": "6e53025ec400dc9f8a9ca2450dd95f099d25e5d14c595797a433c9cd0b894612",
    "observed": "The queue retained the original row on a visit read error. A rejected settlement stopped the prompt. Send All excluded the workflow entry from a combined user message.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/red3.log",
      "~/.cache/kdev-control/runs/wait-150661/green4.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/red3.log": "60913d7e0375922e713fccc041de1dd54ba71827aa16a9e108d5a289eec98757",
      "~/.cache/kdev-control/runs/wait-150661/green4.log": "272e63af564c57d28b59def61a65fe7fc3b955d2f5463eac4f2ff6961c6ea292"
    },
    "resolution": "Retry failed visit reads and stop on failed writes. Keep bulk dispatch separate from workflow receipts. Check the claimed baseline and the GitHub host."
  },
  {
    "id": "chat-origin",
    "attempt": 3,
    "revision": "b2ede89c3e0981b9cf8ffc86810f90e34ab08dd0",
    "digest": "6e53025ec400dc9f8a9ca2450dd95f099d25e5d14c595797a433c9cd0b894612",
    "observed": "Desktop and mobile Chromium observed both live frames and showed the expected label after delivery and reload. The same isolated web bundle ran with the rebuilt server.",
    "evidence": [
      "~/.cache/kdev-control/runs/wait-150661/e2e4.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/queued": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-queued.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open queue identifies the source without another click.",
        "visual_verdict": "pass",
        "visual": "The single label sits above the preview and leaves the actions clear."
      },
      "desktop/delivered": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-delivered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The label distinguishes a server prompt from a person who used the same words.",
        "visual_verdict": "pass",
        "visual": "The CI label aligns with the message edge and stays clear of the body."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "History keeps the same labels without a tooltip.",
        "visual_verdict": "pass",
        "visual": "The generic label and the CI label each sit above the correct bubble."
      },
      "phone/queued": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-queued.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping the queue reveals the source beside the existing controls.",
        "visual_verdict": "pass",
        "visual": "The French label wraps onto two lines at 320 CSS pixels. All letters and the controls remain visible."
      },
      "phone/delivered": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-delivered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can read both the older workflow source and the new CI source without tapping.",
        "visual_verdict": "pass",
        "visual": "The French CI label fits on one line above the wrapped body. The composer remains separate."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The source remains visible on return without opening message details.",
        "visual_verdict": "pass",
        "visual": "Both labels keep their alignment and remain within the chat width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-queued.png": "2a0121409470207a4de3e2ba1ae5ef334bc5ae49536c13afa1a8755136dd5e15",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-delivered.png": "dfe651d41b8882075144a014b04538f2f2fd2b38c92cf36708ee31a8b21caead",
      "~/.cache/kdev-control/runs/wait-150661/agent-message-attribution--wait-desktop-reloaded.png": "5c9115cb326c1434476d86d8d58ae89d1cf7d3a59bf5644ca4efe7fabda3ff0c",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-queued.png": "28954d780a36acfdc2e02aef55626c433582af1422dc65f21cf707705f31a7bc",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-delivered.png": "2dc9406a239c795f2425d86ce67d575992361bc26c7a8588b7fa82e76846659a",
      "~/.cache/kdev-control/runs/wait-150661/mobile-agent-message-attribution--wait-phone-reloaded.png": "8cbcee09bf74d7e7116b0b23f04ed9267df92c85ab4c760723a0b780de6ac3a0",
      "~/.cache/kdev-control/runs/wait-150661/e2e4.log": "7edc3b6d973a8133b3e313d60d67f6c09dde1ae9a49dd2442d453605a9671791"
    },
    "resolution": "Wait for the live message and update frames before checking attribution. Reuse unchanged layout captures and locale checks."
  }
]
```
