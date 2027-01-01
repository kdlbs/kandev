---
id: "02-unattached-dispatch"
specification_version: 1
title: "Hold and explain prompts without an endpoint"
status: done
wave: 2
depends_on: ["01-load-transport"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-001.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
---

# Task 02: Hold and explain prompts without an endpoint

## Summary

When no endpoint can be attached, do not send an automated prompt into a step that it could never complete. Keep it in the queue, show why, and let a person decide. People can always keep talking to the agent, and a refused completion says whether to wait or to act.

## In scope

- The hold for prompts that Kandev created, on steps that require the signal.
- The lifecycle-only mark on a held turn, so that it owns nothing.
- The workflow entry check before a held prompt is sent.
- The reason on the turn, the conversation notice and the refusal messages.
- One sentence in the public workflow guide.

## Out of scope

- Attachment itself, which task 01 owns.
- New queue controls or settings.

## Acceptance

- An automated prompt is never sent to a signal-gated step without an endpoint. It stays in the queue, with one notice, and does not retry in a loop.
- A person's message is always sent, including from the queue and with Send Now. A held prompt from an earlier step visit never is.
- A held turn can never authorize a completion, and the previous owner turn keeps its late-call rights.
- Refusals separate permanent, temporary and unknown cases, and store nothing.

## ASCII UI preview

**UI-01: Held prompt notice**, for AC-TASKS-STEP-AUTHORITY-001.2. See the [full preview](plan.md#ascii-ui-preview), including phone.

```text
| (!) Step prompt on hold. This agent can't signal completion in  |
|     a reused conversation. Send it anyway, move the task, or    |
|     continue in a new conversation.                             |
| Queued: "Review the changes..."                      [Send now] |
```

Required: one warning row that wraps on phone without horizontal scrolling. The queue list is unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/auto_start_created_state_lost.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/workflow_endpoint_hold_test.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt_fencing_test.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt_queue.go",
    "apps/backend/internal/orchestrator/workflow_endpoint_hold.go",
    "apps/backend/internal/orchestrator/workflow_endpoint_hold_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/workflow_invocation_load_test.go",
    "apps/backend/internal/backendapp/turn_adapters.go",
    "apps/backend/internal/task/models/step_completion_entry.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/provisional_turn.go",
    "apps/backend/internal/task/repository/sqlite/provisional_turn_test.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/step_complete_self_started_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_unattached_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_held_turn_test.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/workflow_invocation.go",
    "apps/backend/internal/mcp/server/workflow_invocation_test.go",
    "apps/backend/cmd/mock-agent/main.go",
    "apps/web/components/task/chat/messages/status-message.tsx",
    "apps/web/components/task/chat/messages/status-message.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/tests/workflow/workflow-endpoint-hold.helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-endpoint-hold.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-endpoint-hold.spec.ts",
    "docs/public/workflow-tips.md"
  ],
  "scenarios": [
    {
      "id": "dispatch-rules",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "02-unattached-dispatch",
      "risk": "high",
      "cadence": "early",
      "setup": "Return each unattached reason for a routed prompt, on a step with and without the completion signal.",
      "action": "Dispatch a step start, a wait result, a queued message from a person, a direct message and Send Now on a held prompt.",
      "expected": "With the signal, only the step start and wait result are held. Each stays queued once with one notice, and only a background-work hold gets another attempt, once after each turn. A direct message is sent while a prompt is held. Without the signal, everything is sent. Sent prompts record the reason on their turn.",
      "check": "TestUnattachedEndpointDispatch",
      "surfaces": []
    },
    {
      "id": "held-turn",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "02-unattached-dispatch",
      "risk": "high",
      "cadence": "early",
      "setup": "Close owner turn T1 without a signal in the current entry. Hold an unverified prompt on turn T2, once as a step start and once from the queue, with its message recorded on T2. Include a prompt that joined a turn in which the agent already ran.",
      "action": "Signal and register a wait through T2's route, then signal through T1's route. In a second run, send the held prompt with Send Now as T3, then signal through T2 and T3.",
      "expected": "T2 is closed and lifecycle-only, keeps its message, and both of its calls are refused with nothing stored. The joined turn is unchanged. T1's late signal is accepted as before the hold. In the second run T3 is a new turn with a new route, T2 is still refused and only T3 completes the step.",
      "check": "TestStepCompleteHeldTurn and TestHeldPromptKeepsAdoptedTurnOpen",
      "surfaces": []
    },
    {
      "id": "held-persistence",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "02-unattached-dispatch",
      "setup": "Hold a step start with a live execution, and again with an execution that disappears before the prompt is saved. Include a start whose admission check no longer passes.",
      "action": "Watch for a drain or resume. Then move the task to another step by hand, or away and back, and drain the queue or use Send Now.",
      "expected": "Saving starts no resume or launch. A failed admission check saves nothing. After the move, the held prompt is discarded and never sent, and the new step's own prompt is unaffected.",
      "check": "TestHeldPromptPersistence",
      "surfaces": []
    },
    {
      "id": "late-client",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "02-unattached-dispatch",
      "setup": "Use the load-only mock agent with connection during session/load turned off. Move a task to a signal-gated step that starts automatically in the reused session, so that its prompt is held.",
      "action": "Use Send Now. The prompt makes the agent connect and call step_complete_kandev.",
      "expected": "The prompt is held first, with the task on its step. After Send Now the task moves exactly once and the held prompt is gone from the queue. The late call after a hold is proved by held-turn, because a held agent has no turn in which to call.",
      "check": "workflow-endpoint-hold.spec.ts, late client test, in chromium",
      "surfaces": []
    },
    {
      "id": "refusal",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "02-unattached-dispatch",
      "setup": "Commit a route whose latest turn carries each reason, and one whose latest turn carries none. Include an owner that still holds an endpoint from an earlier step.",
      "action": "Signal as the owner and as a peer. Repeat with a missing turn reader, a failed turn listing and no turns.",
      "expected": "The owner gets the guidance for the recorded reason. Unsupported never suggests waiting. No reason, and each lookup failure, keeps the existing unavailable message. The peer gets the owner message. No signal, receipt or wait changes in any case.",
      "check": "TestStepCompleteUnattachedOwner, TestStepCompleteUnattachedOwnerCallsThroughEarlierRoute and TestSelfStartedOwnerRefusals",
      "surfaces": []
    },
    {
      "id": "held-notice",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "02-unattached-dispatch",
      "setup": "Use a mock agent that advertises neither restore method. Move a task to a signal-gated step that starts automatically in the reused session.",
      "action": "Open the task, reload it, send a direct message, then use Send Now on the held prompt.",
      "expected": "The notice and the queued prompt appear once and survive the reload. The message is answered. Send Now delivers the held prompt. The task stays on its step and can be moved by hand. The phone view has no horizontal overflow.",
      "check": "workflow-endpoint-hold.spec.ts in chromium and mobile-workflow-endpoint-hold.spec.ts in mobile-chrome",
      "surfaces": ["desktop/held", "phone/held"]
    }
  ]
}
```

## Verification

Start with `dispatch-rules`. The most likely mistake is classifying by launch origin, which would hold queued messages from people. That case exposes it. Next run `held-turn` and confirm that, before the turn is marked, the call through T2 is accepted. Then confirm that `refusal` fails with the generic message before the change.

Run the commands in order.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'UnattachedEndpoint|HeldTurn|HeldPrompt|WorkflowWait|AutoStart|SendNow|QueuedMessage|BuiltinIntent' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Held|WorkflowEndpoint' ./internal/orchestrator/messagequeue)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'StepComplet|SelfStarted|ResumedOwner|WorkflowOwner|WorkflowWait' ./internal/mcp/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'ProvisionalTurn|HeldTurn' ./internal/task/repository/sqlite ./internal/task/service)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/status-message.test.tsx)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-endpoint-hold.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/workflow/mobile-workflow-endpoint-hold.spec.ts)
git diff --check
```

## Files likely touched

- The files listed in the scenario inputs, and `task.json` for the other supported locales.

## Dependencies

- Task 01 provides the typed reasons.

## Risks

- A held entry must not trigger another drain, or the queue will spin.
- `handlers.go` returns the "workflow step changed" error before the owner message. The recorded reason must be checked first, but after the exact receipt lookup.

## Parallelism

`sequential`

## Inputs

- `workflow-endpoint-reattachment.md`.
- `persistAutoStartPromptAtWorkflowEntry`, `validateWorkflowStartPromptEntry`, `recordAutoStartMessage` and `rollbackPromptClaim`.
- `LatestAgentTurn`, `currentTurnAuthority` and `releaseProvisionalTurnTx` for the held turn.
- `isBuiltinIntentError` and its callers for holding without a retry loop.
- `CreateSessionLifecycleMessageIdempotent` in `event_handlers_wakeup_hold.go` for the notice.
- `newSelfStartedFixture` and its `signal` and `requireUntouched` helpers.
- `apps/web/LOCALIZATION.md` and `/mobile-parity`. The notice adds no layout or touch control, so the existing status message is the mobile exemplar.
- In `docs/public/workflow-tips.md`, extend item 4 of the safe authoring details: Kandev holds a step prompt when the agent cannot signal from a reused conversation.

## Results

```json
[
  {
    "id": "dispatch-rules",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "7287a33f348ebb9747035525262931e1521dae1dc19b0acdd70579c16734e0a6",
    "observed": "Automated step-start and wait prompts were held exactly once when no endpoint was attachable; person-authored direct and queued messages still dispatched, and no-signal steps kept their existing dispatch behavior.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/01-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/01-orchestrator.log": "bfd8a3f9c0df25797162630033a0ce05e21bc6d874418a9dcf465b7663d9279c"
    },
    "verdict": "pass"
  },
  {
    "id": "held-turn",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "7287a33f348ebb9747035525262931e1521dae1dc19b0acdd70579c16734e0a6",
    "observed": "A held turn was closed and lifecycle-only, both completion calls were refused without storing a receipt, the prior owner retained its late-call right, and Send Now opened a new turn whose completion moved the task once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/02-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/03-turns.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/04-late-endpoint-proof.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/02-handlers.log": "36b8ed0907a3d4667bfaba3f9cd5b19133c8f0d49b4aeb772a549599f6fc273c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/03-turns.log": "118703c2a92cd099f88d0926d05c8856ca1e2ac09ec1b3f3a16cb7a3e4c24b98",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/04-late-endpoint-proof.log": "172301f133ee4f2ccace418318441eb97d32ede3908d0f927cf8cff6b7c29670"
    },
    "verdict": "pass"
  },
  {
    "id": "held-persistence",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "7287a33f348ebb9747035525262931e1521dae1dc19b0acdd70579c16734e0a6",
    "observed": "Persisting a held prompt did not drain, resume, or launch; failed admission saved nothing, and a prompt held on an earlier step visit was discarded after the move.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/01-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/01-orchestrator.log": "bfd8a3f9c0df25797162630033a0ce05e21bc6d874418a9dcf465b7663d9279c"
    },
    "verdict": "pass"
  },
  {
    "id": "late-client",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "7287a33f348ebb9747035525262931e1521dae1dc19b0acdd70579c16734e0a6",
    "observed": "The desktop mock client connected after Send Now, delivered the held prompt, and advanced the task exactly once. Earlier desktop runs exposed an unattached restore incorrectly marking the execution failed, then a late verified route being refused; both regressions were fixed before this passing run.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/09-desktop-captured-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/04-late-endpoint-proof.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/09-desktop-captured-e2e.log": "32a978a8abc3f25535efaadf3a171ad99672cf2f0616f8a4e9411bed64d38169",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/04-late-endpoint-proof.log": "172301f133ee4f2ccace418318441eb97d32ede3908d0f927cf8cff6b7c29670"
    },
    "verdict": "pass"
  },
  {
    "id": "refusal",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "7287a33f348ebb9747035525262931e1521dae1dc19b0acdd70579c16734e0a6",
    "observed": "Recorded permanent, temporary, and unknown unattached reasons returned the matching owner guidance; missing or failed turn lookups preserved the generic unavailable response, peers received the owner message, and no refusal stored a signal.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/02-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/04-late-endpoint-proof.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/02-handlers.log": "36b8ed0907a3d4667bfaba3f9cd5b19133c8f0d49b4aeb772a549599f6fc273c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/04-late-endpoint-proof.log": "172301f133ee4f2ccace418318441eb97d32ede3908d0f927cf8cff6b7c29670"
    },
    "verdict": "pass"
  },
  {
    "id": "held-notice",
    "attempt": 1,
    "revision": "0e3c13eb2518fa490d981ca6df9f2521a14beea8 + dirty worktree",
    "digest": "7287a33f348ebb9747035525262931e1521dae1dc19b0acdd70579c16734e0a6",
    "observed": "The desktop notice and one queued prompt survived reload; direct messages were answered and Send Now completed. On the Pixel 5 project the notice wrapped without horizontal overflow, the direct message and queue actions worked by touch, and the prompt was delivered before the manual move. The first mobile run used the keyboard shortcut instead of the touch send button; the test was corrected and the mobile flow passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/09-desktop-captured-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/10-phone-captured-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/05-status-message-vitest.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/06-i18n.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/09-desktop-captured-e2e.log": "32a978a8abc3f25535efaadf3a171ad99672cf2f0616f8a4e9411bed64d38169",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/10-phone-captured-e2e.log": "94f757e85596599e154042fdf0fbcf4df67de43add6e35d749b9d235861aba5d",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/05-status-message-vitest.log": "6241942908d1a4c85a78200a26dddb29ff16a211efc0002a3d8fb2ce55214ea9",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/06-i18n.log": "015f13b1c61b6231668931f5168b3f4d240523290f811d59361cf5bc34cc9cb6",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/desktop-held-prompt.png": "57be917eacbe09628d3b6264e119e5892d1b055a33ce2e405dc05f21aa94c93b",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/phone-held-prompt.png": "8a91e18af7b22c40a9df2ad54c13530bcff64d7e922577e8ec4d96d6b82e3cc5"
    },
    "verdict": "pass",
    "review": {
      "desktop/held": {
        "capture": "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/desktop-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning explains the available recovery choices in place; the existing queue indicator and composer remain available without an extra setup path.",
        "visual_verdict": "pass",
        "visual": "At 1280 × 720 CSS pixels, the warning is a single orange status row with an alert icon, wraps cleanly, and does not crowd the composer or surrounding controls.",
        "viewport": "1280 × 720 CSS pixels; Chromium desktop project",
        "state": "Held prompt after page reload",
        "steps": "Opened the task and reloaded it; the screenshot records the persistent notice and queued count. The same run exercised a direct message and Send Now.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      },
      "phone/held": {
        "capture": "/home/worker/.cache/kdev-control/runs/task-e39af770-impl/task02-final/phone-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The notice gives the recovery choices in the conversation, and the queue chip and composer remain reachable on the phone without adding a separate screen.",
        "visual_verdict": "pass",
        "visual": "At the Pixel 5 project viewport of 393 × 727 CSS pixels, the warning wraps to four readable lines with no horizontal overflow; the queue count and composer remain visible.",
        "viewport": "393 × 727 CSS pixels; Pixel 5 mobile-chrome project",
        "state": "Held prompt before reload",
        "steps": "Opened the task; captured the notice; verified no document horizontal overflow; reloaded, sent a direct message with the touch send button, opened the queue by touch, and sent the held prompt.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      }
    }
  },
  {
    "id": "dispatch-rules",
    "attempt": 2,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "58546c9f69606f4c81dc0d907aff8d57840ab52111267cb437cc95810d67bb3b",
    "observed": "Automated step-start prompts were held exactly once when no endpoint was attachable; person-authored messages still dispatched and no-signal steps kept existing behavior.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/15-orchestrator-after-fixture-fix.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/15-orchestrator-after-fixture-fix.log": "7a3711624c51e7373af8a80845b3ad69439d2ac656a65ba3b4d07cd997298b6d"
    },
    "verdict": "pass",
    "resolution": "Reran orchestrator dispatch and queue regressions after adding a real completion target to the fixture."
  },
  {
    "id": "held-turn",
    "attempt": 2,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "58546c9f69606f4c81dc0d907aff8d57840ab52111267cb437cc95810d67bb3b",
    "observed": "A held turn was closed as lifecycle-only, completion calls were refused without a receipt, the prior owner retained its late-call right, and Send Now opened a new turn that moved the task once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/17-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/18-turn-repository.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/17-handlers.log": "31de7bdedbdfc7e9f21522d370443c5742e16c8165f4c08587117e144233e765",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/18-turn-repository.log": "f1b2fc74499baa4906915fc54e766f8194bb682fd223e93890f93fc74bcebb7a"
    },
    "verdict": "pass",
    "resolution": "Refreshed handler and turn persistence checks on the final candidate."
  },
  {
    "id": "held-persistence",
    "attempt": 2,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "58546c9f69606f4c81dc0d907aff8d57840ab52111267cb437cc95810d67bb3b",
    "observed": "Persisting a held prompt did not drain, resume, or launch; failed admission saved nothing, and a prompt held on an earlier step visit was discarded after the move.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/15-orchestrator-after-fixture-fix.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/15-orchestrator-after-fixture-fix.log": "7a3711624c51e7373af8a80845b3ad69439d2ac656a65ba3b4d07cd997298b6d"
    },
    "verdict": "pass",
    "resolution": "Reran queue persistence regressions with current workflow completion-target fixture data."
  },
  {
    "id": "late-client",
    "attempt": 2,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "58546c9f69606f4c81dc0d907aff8d57840ab52111267cb437cc95810d67bb3b",
    "observed": "The managed desktop mock client connected after Send Now, delivered the held prompt, and advanced the task exactly once; lifecycle and MCP route checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log": "50b30b5e8401b9675f3110803a3f7da1c87eaf30064ba24495dc4fc0cb9dd7b6",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/03-mcp-server.log": "33117ced90f420e141c616574646112628e5bca4562e432c9a9fc00ce6231a8c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/04-lifecycle.log": "527f491905950a2862aedab0392b0b217d3e2ea2417ddf6af1676c1ef3209de9"
    },
    "verdict": "pass",
    "resolution": "Refreshed the desktop late-client journey and retained current MCP/lifecycle handshake proof."
  },
  {
    "id": "refusal",
    "attempt": 2,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "58546c9f69606f4c81dc0d907aff8d57840ab52111267cb437cc95810d67bb3b",
    "observed": "Permanent, temporary, and unknown unattached reasons returned owner guidance; missing or failed turn lookups preserved the generic response, peers received the owner message, and no refusal stored a signal.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/17-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/18-turn-repository.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/17-handlers.log": "31de7bdedbdfc7e9f21522d370443c5742e16c8165f4c08587117e144233e765",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/18-turn-repository.log": "f1b2fc74499baa4906915fc54e766f8194bb682fd223e93890f93fc74bcebb7a"
    },
    "verdict": "pass",
    "resolution": "Reran refusal and provisional-turn regressions on current inputs."
  },
  {
    "id": "held-notice",
    "attempt": 2,
    "revision": "1215732064e403eee3fe63686473b10384b4da0d",
    "digest": "58546c9f69606f4c81dc0d907aff8d57840ab52111267cb437cc95810d67bb3b",
    "observed": "Desktop and Pixel 5 runs showed the persistent warning and one queued item; direct send and Send Now worked, mobile touch controls remained usable, status rendering passed, and all locale checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/16-mobile.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/19-status-vitest.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/20-i18n.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/21-desktop-build-e2e.log": "50b30b5e8401b9675f3110803a3f7da1c87eaf30064ba24495dc4fc0cb9dd7b6",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/16-mobile.log": "9c72e216866fe20cf83396f98cb8aff7c22030637de2fc53846eaccce3f438e6",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/19-status-vitest.log": "fcaf2fe006100c13041611d4d7802956876d54b1449abd0cc70b5c1f5ffd6901",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased/20-i18n.log": "abf9a7dba39bedd9a30b56983ce0474139fcf59cbf0f516c01bbd253e493e542",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png": "650efad808d7be80886529d77270bf29b016f330a8314055c9931bac4b326744",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png": "8b0eee8b553ab0d84c76618c6782021493a792c991c16f92ac64872ff49d179b"
    },
    "verdict": "pass",
    "resolution": "Captured and inspected fresh desktop and mobile screenshots after the managed E2E build; status and localization checks passed.",
    "review": {
      "desktop/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning gives the recovery choices beside the held workflow; the queue count and composer remain available.",
        "visual_verdict": "pass",
        "visual": "At 1280 × 720 CSS pixels, the orange warning wraps cleanly and does not crowd the composer or surrounding controls.",
        "viewport": "1280 × 720 CSS pixels; Chromium desktop project",
        "state": "Held prompt with one queued item after reload",
        "steps": "Opened the held task after reload and captured the persistent notice and queued count. The same run exercised a direct message and Send Now.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      },
      "phone/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The notice gives the recovery choices in the conversation, and the queue chip and composer remain reachable on the phone.",
        "visual_verdict": "pass",
        "visual": "At the Pixel 5 project viewport of 393 × 727 CSS pixels, the warning wraps to four readable lines with no horizontal overflow.",
        "viewport": "393 × 727 CSS pixels; Pixel 5 mobile-chrome project",
        "state": "Held prompt before reload",
        "steps": "Opened the task; captured the notice; verified no horizontal overflow; reloaded, sent a direct message using the touch send button, opened the queue by touch, and sent the held prompt.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      }
    }
  },
  {
    "id": "dispatch-rules",
    "attempt": 3,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "13e6db92ecd66fbb59591a29e88af2072a2abd5b7fa717e25117d8786812952f",
    "observed": "Automated step-start prompts were held exactly once when no endpoint was attachable; person-authored messages still dispatched and no-signal steps kept existing behavior.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/07-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/07-orchestrator.log": "6c83664cb860eb20fcfa22f85032c384fe556a1216a4b9aac8b839910c82311d"
    },
    "verdict": "pass",
    "resolution": "Reran orchestrator dispatch and queue regressions after integrating current ad hoc prompt ownership."
  },
  {
    "id": "held-turn",
    "attempt": 3,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "13e6db92ecd66fbb59591a29e88af2072a2abd5b7fa717e25117d8786812952f",
    "observed": "A held turn was closed as lifecycle-only, completion calls were refused without a receipt, the prior owner retained its late-call right, and Send Now opened a new turn that moved the task once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/08-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/09-turn-repository.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/08-handlers.log": "eda849c846391944ac6e08a99c1eceb0259d55669a1ea6370a4eab60abc7f41f",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/09-turn-repository.log": "fcf6cbb39e43081affdd827d5adf646b36c8a71f486040563d79ebc2fd81e439"
    },
    "verdict": "pass",
    "resolution": "Refreshed handler and turn persistence checks on the latest-main candidate."
  },
  {
    "id": "held-persistence",
    "attempt": 3,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "13e6db92ecd66fbb59591a29e88af2072a2abd5b7fa717e25117d8786812952f",
    "observed": "Persisting a held prompt did not drain, resume, or launch; failed admission saved nothing, and a prompt held on an earlier step visit was discarded after the move.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/07-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/07-orchestrator.log": "6c83664cb860eb20fcfa22f85032c384fe556a1216a4b9aac8b839910c82311d"
    },
    "verdict": "pass",
    "resolution": "Reran queue persistence regressions with current workflow completion-target fixture data."
  },
  {
    "id": "late-client",
    "attempt": 3,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "13e6db92ecd66fbb59591a29e88af2072a2abd5b7fa717e25117d8786812952f",
    "observed": "The managed desktop mock client connected after Send Now, delivered the held prompt, and advanced the task exactly once; current lifecycle and MCP route checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log": "22318492ef6fcb3d5ad32b4e22234a477dec9f2a64c710071d45cfa4891a6a9d",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/03-mcp-server.log": "baff3016411428b2853154808a010c88f9dbe2bfd1698305e8c058913d7a53bb",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/04-lifecycle.log": "17a92aa5030e0af20169eb9e66cf3aa4d73e7a672e8cc4c64134cc66af77d3b0"
    },
    "verdict": "pass",
    "resolution": "Refreshed the desktop late-client journey and retained current MCP/lifecycle handshake proof."
  },
  {
    "id": "refusal",
    "attempt": 3,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "13e6db92ecd66fbb59591a29e88af2072a2abd5b7fa717e25117d8786812952f",
    "observed": "Permanent, temporary, and unknown unattached reasons returned owner guidance; missing or failed turn lookups preserved the generic response, peers received the owner message, and no refusal stored a signal.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/08-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/09-turn-repository.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/08-handlers.log": "eda849c846391944ac6e08a99c1eceb0259d55669a1ea6370a4eab60abc7f41f",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/09-turn-repository.log": "fcf6cbb39e43081affdd827d5adf646b36c8a71f486040563d79ebc2fd81e439"
    },
    "verdict": "pass",
    "resolution": "Reran refusal and provisional-turn regressions on current inputs."
  },
  {
    "id": "held-notice",
    "attempt": 3,
    "revision": "ca8efaa9f43332f5b55a4f64efbbe955f80a88d7",
    "digest": "13e6db92ecd66fbb59591a29e88af2072a2abd5b7fa717e25117d8786812952f",
    "observed": "Desktop and Pixel 5 runs showed the persistent warning and one queued item; direct send and Send Now worked, mobile touch controls remained usable, status rendering passed, and all locale checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/14-mobile.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/10-status-vitest.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/11-i18n.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/21-desktop-build-e2e.log": "22318492ef6fcb3d5ad32b4e22234a477dec9f2a64c710071d45cfa4891a6a9d",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/14-mobile.log": "25e1fcf4510b62c0ce5ebaa430d56b92a84306f96549f636e48cca704f8b5ddf",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/10-status-vitest.log": "279b77c7177ec53502560a407b87b1727f46faa4bfdef14f9fdbe28b00eb3b2c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-latest/11-i18n.log": "04c10a1944c8524f6489a65aa5f7b92519cee9fa9e891e0fdd17bfb170972573",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png": "7d8652edffbed68164a63cd1399c96b2f85067f3cd7a207d65c22a2a2b499b82",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png": "498ae2a7fecaf8173aa256d29a202d46f37c524d049f3657372c20f9862e2396"
    },
    "verdict": "pass",
    "resolution": "Captured and inspected fresh desktop and mobile screenshots after rebuilding and rerunning E2E on latest main.",
    "review": {
      "desktop/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning gives the recovery choices beside the held workflow; the queue count and composer remain available.",
        "visual_verdict": "pass",
        "visual": "At 1280 × 720 CSS pixels, the orange warning wraps cleanly and does not crowd the composer or surrounding controls.",
        "viewport": "1280 × 720 CSS pixels; Chromium desktop project",
        "state": "Held prompt with one queued item after reload",
        "steps": "Opened the held task after reload and captured the persistent notice and queued count. The same run exercised a direct message and Send Now.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      },
      "phone/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The notice gives the recovery choices in the conversation, and the queue chip and composer remain reachable on the phone.",
        "visual_verdict": "pass",
        "visual": "At the Pixel 5 project viewport of 393 × 727 CSS pixels, the warning wraps to four readable lines with no horizontal overflow.",
        "viewport": "393 × 727 CSS pixels; Pixel 5 mobile-chrome project",
        "state": "Held prompt before reload",
        "steps": "Opened the task; captured the notice; verified no horizontal overflow; reloaded, sent a direct message using the touch send button, opened the queue by touch, and sent the held prompt.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      }
    }
  },
  {
    "id": "dispatch-rules",
    "attempt": 4,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "28d0a84dbfcda1f239ce000e226e6b7907f076a28e0e39f87629294019e2f657",
    "observed": "Automated step-start and wait prompts were held once without an attachable endpoint; person-authored direct and queued messages still dispatched, and no-signal steps kept existing behavior.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/07-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/07-orchestrator.log": "2ad956933e93605a96abd31cec089780b87bcef368b57157ec305ca8b8d0d100"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "held-turn",
    "attempt": 4,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "28d0a84dbfcda1f239ce000e226e6b7907f076a28e0e39f87629294019e2f657",
    "observed": "Held turns remained lifecycle-only, refused completion without a receipt, preserved the previous owner’s late-call rights, and Send Now opened a new turn that moved the task once.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/08-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/09-turn-repository.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/10-turn-service.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/08-handlers.log": "ec4d4ea2f01b29756b85e52da661c1a0a023ce067638be6898bd21dd63c19199",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/09-turn-repository.log": "149da975d62558e859ea83b6f70ca0cf02d6bf53b37ca9df0af8677752f31fe8",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/10-turn-service.log": "3e81d2ce94ae27db337187dc7b77d4ab4ea1b7da9f561e6156ccfb9ded14af19"
    },
    "verdict": "pass",
    "resolution": "The first combined turn-storage command hit ENOSPC in the shared /tmp tmpfs after SQLite passed. Re-running the service regression with an invocation-owned GOTMPDIR on the filesystem with free space passed."
  },
  {
    "id": "held-persistence",
    "attempt": 4,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "28d0a84dbfcda1f239ce000e226e6b7907f076a28e0e39f87629294019e2f657",
    "observed": "Persisting an unattached prompt did not drain, resume, or launch; failed admission saved nothing, and a prompt held on an earlier step visit was discarded after the move.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/07-orchestrator.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/07-orchestrator.log": "2ad956933e93605a96abd31cec089780b87bcef368b57157ec305ca8b8d0d100"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "late-client",
    "attempt": 4,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "28d0a84dbfcda1f239ce000e226e6b7907f076a28e0e39f87629294019e2f657",
    "observed": "The managed desktop mock client connected after Send Now, delivered the held prompt, and advanced the task once; current MCP and lifecycle handshake checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/03-mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log": "b7319a2c204e4f5a5ec913aa38b71c3a194b9150ba6a125d996a536a5b681b5e",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/03-mcp-server.log": "33117ced90f420e141c616574646112628e5bca4562e432c9a9fc00ce6231a8c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/04-lifecycle.log": "e248ed438474a04473684e813f42e00814cbd19cc74957dd689df0580c0dbc27"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased current-main candidate."
  },
  {
    "id": "refusal",
    "attempt": 4,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "28d0a84dbfcda1f239ce000e226e6b7907f076a28e0e39f87629294019e2f657",
    "observed": "Permanent, temporary, and unknown unattached reasons returned owner guidance; missing or failed turn lookups preserved the generic response, peers received the owner message, and no refusal stored a signal.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/08-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/09-turn-repository.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/10-turn-service.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/08-handlers.log": "ec4d4ea2f01b29756b85e52da661c1a0a023ce067638be6898bd21dd63c19199",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/09-turn-repository.log": "149da975d62558e859ea83b6f70ca0cf02d6bf53b37ca9df0af8677752f31fe8",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/10-turn-service.log": "3e81d2ce94ae27db337187dc7b77d4ab4ea1b7da9f561e6156ccfb9ded14af19"
    },
    "verdict": "pass",
    "resolution": "The first combined turn-storage command hit ENOSPC in /tmp after SQLite passed. The isolated service regression passed with invocation-owned scratch on the filesystem with free space."
  },
  {
    "id": "held-notice",
    "attempt": 4,
    "revision": "e541225cf8d1492f0ef2f62483d41df0b24d5877",
    "digest": "28d0a84dbfcda1f239ce000e226e6b7907f076a28e0e39f87629294019e2f657",
    "observed": "Fresh managed desktop and phone journeys passed; the status-message test passed (31 tests), i18n and documentation checks passed, and the inspected captures showed the held notice and queued prompt without overflow.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.ePfGboYV.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/11-status-vitest.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/16-status-vitest-retry.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/17-status-vitest-polling.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/12-i18n.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/13-doc-catalog.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/14-spec-lint.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.1p7AwEqt.log": "b7319a2c204e4f5a5ec913aa38b71c3a194b9150ba6a125d996a536a5b681b5e",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/run-quiet/kandev-run.e2e.ePfGboYV.log": "13a197f85e5958cb8e8ee5d93b8d5cb0a54c3a50e79879391a0e0512bee40592",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/11-status-vitest.log": "ce6763806ef21da5f6d8a05b047566414a0d9a23d46e6f6409b4d726dbbe21dd",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/16-status-vitest-retry.log": "ce6763806ef21da5f6d8a05b047566414a0d9a23d46e6f6409b4d726dbbe21dd",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/17-status-vitest-polling.log": "0bb2dcb0f9582d1f57fcc3aa42596b2b55be18b49d96188d9288908c36084c53",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/12-i18n.log": "f69a616e525dadd39d4e8eadec077002e324a7aa1f30e64a73b1b85957994dd5",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/13-doc-catalog.log": "96dc6626102a60d03fa42659e01ed85c8b6a832e74305dbb119e9a7cadeeebf1",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/rebased-final/14-spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png": "fdf461245de8d69378db5989876bb49644ef984390fe8412f0b90cb024d88c42",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png": "437f810ecf7ccfa8475dfcab2bc9d78428b120468faf6065836fd1cef10b9bac"
    },
    "verdict": "pass",
    "resolution": "The first two Vitest attempts hit the shared host inotify instance ceiling (500 visible instances against a limit of 512). The focused test passed with CHOKIDAR_USEPOLLING=1 and one worker.",
    "review": {
      "desktop/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning gives the recovery choices beside the held workflow; the queue count and composer remain available.",
        "visual_verdict": "pass",
        "visual": "At 1280 x 720 CSS pixels, the orange warning wraps cleanly and does not crowd the composer or surrounding controls.",
        "viewport": "1280 x 720 CSS pixels; Chromium desktop project",
        "state": "Held prompt with one queued item after reload",
        "steps": "Opened the held task after reload and captured the persistent notice and queued count; the same journey exercised a direct message and Send Now.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      },
      "phone/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The notice gives the recovery choices in the conversation, and the queue chip and composer remain reachable on the phone.",
        "visual_verdict": "pass",
        "visual": "At the Pixel 5 project viewport of 393 x 727 CSS pixels, the warning wraps to four readable lines with no horizontal overflow.",
        "viewport": "393 x 727 CSS pixels; Pixel 5 mobile-chrome project",
        "state": "Held prompt before reload",
        "steps": "Opened the task and captured the notice; verified no horizontal overflow; reloaded, sent a direct message using the touch send button, opened the queue by touch, and sent the held prompt.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      }
    }
  },
  {
    "id": "dispatch-rules",
    "attempt": 5,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "41f2b06d7554e134b254b2d2b88d3adc6b4098ac0651cf32afb258ffac8e1537",
    "observed": "Focused orchestrator and MCP handler dispatch-rule regressions passed on the integrated candidate.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log": "9746d990fc50192a981c569d50a47089318629677aefa58d4dce0a251689b186",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log": "bc5457e8aee5b4b9ef6a24b17170769b1d92d80650420311bab627aa7458b49f"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "held-turn",
    "attempt": 5,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "41f2b06d7554e134b254b2d2b88d3adc6b4098ac0651cf32afb258ffac8e1537",
    "observed": "Orchestrator, MCP handler, and turn repository/service held-turn regressions passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/turn-repository.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log": "9746d990fc50192a981c569d50a47089318629677aefa58d4dce0a251689b186",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log": "bc5457e8aee5b4b9ef6a24b17170769b1d92d80650420311bab627aa7458b49f",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/turn-repository.log": "d6f4caf7c61b7ba700ca47fd839836133b9e220c3c9e951d5aa9c55aa1f58e64"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "held-persistence",
    "attempt": 5,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "41f2b06d7554e134b254b2d2b88d3adc6b4098ac0651cf32afb258ffac8e1537",
    "observed": "Held-turn persistence regressions passed in the orchestrator and turn repository/service packages.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/turn-repository.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log": "9746d990fc50192a981c569d50a47089318629677aefa58d4dce0a251689b186",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/turn-repository.log": "d6f4caf7c61b7ba700ca47fd839836133b9e220c3c9e951d5aa9c55aa1f58e64"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "late-client",
    "attempt": 5,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "41f2b06d7554e134b254b2d2b88d3adc6b4098ac0651cf32afb258ffac8e1537",
    "observed": "MCP handshake regressions and the desktop endpoint-hold journey passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-server.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-server.log": "73e342b06f9884cd7280f4fdf0924e9db4cd0cd1aa929856c06c6d3832fb6e4c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log": "bc5457e8aee5b4b9ef6a24b17170769b1d92d80650420311bab627aa7458b49f",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log": "1a497b57607e0e4aaf92aef277c672b51dc5f5ecf8936973ba5a89c7ec0e592c"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "refusal",
    "attempt": 5,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "41f2b06d7554e134b254b2d2b88d3adc6b4098ac0651cf32afb258ffac8e1537",
    "observed": "Unattached-owner refusal regressions passed in the orchestrator and MCP handlers.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/orchestrator.log": "9746d990fc50192a981c569d50a47089318629677aefa58d4dce0a251689b186",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/mcp-handlers.log": "bc5457e8aee5b4b9ef6a24b17170769b1d92d80650420311bab627aa7458b49f"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario on the rebased candidate and current work-order inputs."
  },
  {
    "id": "held-notice",
    "attempt": 5,
    "revision": "9309138eb9d69ba51ead83fab1e8e70ddc34fdd5 + dirty worktree",
    "digest": "41f2b06d7554e134b254b2d2b88d3adc6b4098ac0651cf32afb258ffac8e1537",
    "observed": "The current candidate passed browser status and desktop/mobile endpoint-hold journeys; unchanged UI surfaces retain their previously reviewed desktop and phone captures.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/status-vitest.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.V8hYv0tC.log",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.EjcrKlma.log",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/status-vitest.log": "d6cd48999cc8cd3a81edb7b0becfd2d3acfa111e1ad93a3d8ccd604a7c5bffe3",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.UJ73RELO.log": "1a497b57607e0e4aaf92aef277c672b51dc5f5ecf8936973ba5a89c7ec0e592c",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.V8hYv0tC.log": "4246218f99acbdb9fcdda0bdff13f9f09a0b96cb02912a777d33cae5c830adac",
      "/home/worker/.cache/kdev-control/runs/task-e39af770-open-pr/integrated-refresh/tmp/kandev-run.e2e.EjcrKlma.log": "2ddd55a50caab99f89f36159738657cfc4397c40ef3fa6cc1716da94b517e531",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png": "fdf461245de8d69378db5989876bb49644ef984390fe8412f0b90cb024d88c42",
      "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png": "437f810ecf7ccfa8475dfcab2bc9d78428b120468faf6065836fd1cef10b9bac"
    },
    "verdict": "pass",
    "resolution": "The mobile --reuse-build attempt stopped before Playwright because Go reported missing shared cache entries. The exact mobile test passed with --no-build against the fresh managed artifacts built and exercised by the desktop run. Production UI files did not change in the base update; the fresh desktop and mobile journeys passed against the integrated backend.",
    "review": {
      "desktop/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/workflow-endpoint-hold--desktop-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning gives the recovery choices beside the held workflow; the queue count and composer remain available.",
        "visual_verdict": "pass",
        "visual": "At 1280 x 720 CSS pixels, the orange warning wraps cleanly and does not crowd the composer or surrounding controls.",
        "viewport": "1280 x 720 CSS pixels; Chromium desktop project",
        "state": "Held prompt with one queued item after reload",
        "steps": "Opened the held task after reload and captured the persistent notice and queued count; the same journey exercised a direct message and Send Now.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      },
      "phone/held": {
        "capture": "/home/worker/.kandev/tasks/https-github-com-kdl_logag36w/kdlbs-kandev/apps/web/.pr-assets/mobile-workflow-endpoint-hold--phone-held-prompt.png",
        "simplicity_verdict": "pass",
        "simplicity": "The notice gives the recovery choices in the conversation, and the queue chip and composer remain reachable on the phone.",
        "visual_verdict": "pass",
        "visual": "At the Pixel 5 project viewport of 393 x 727 CSS pixels, the warning wraps to four readable lines with no horizontal overflow.",
        "viewport": "393 x 727 CSS pixels; Pixel 5 mobile-chrome project",
        "state": "Held prompt before reload",
        "steps": "Opened the task and captured the notice; verified no horizontal overflow; reloaded, sent a direct message using the touch send button, opened the queue by touch, and sent the held prompt.",
        "proof_environment": "Local managed Playwright host run",
        "simulated_provider": "mock-agent"
      }
    }
  }
]
```
