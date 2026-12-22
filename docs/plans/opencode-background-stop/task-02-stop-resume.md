---
id: "02-stop-resume"
specification_version: 1
title: "Stop and resume automatic work"
status: done
wave: 2
depends_on: ["01-native-control"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-008
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-008.6
  - AC-AGENTS-BACKGROUND-WORK-008.7
  - AC-AGENTS-BACKGROUND-WORK-008.8
  - AC-AGENTS-BACKGROUND-WORK-008.9
system_design:
  - ../../specs/agents/system-design/background-work-opencode.md
---

# Stop and resume automatic work

## Summary

Connect verified control to explicit user cancellation and durable admission.
Start with TestOpenCodeAutomaticCancel at Adapter.Cancel and run the first
command before implementation. Assert notification success alone returns too
early on the old path. Use channels for deterministic races.

## In scope

Implement the design under the existing cancellation guard. Bind provider
evidence before Stop. Persist pause intent only on chip activation. Hold queue
drain through reconciliation. Fence late projection by owner and sequence.
Extend TestOpenCodeStopResume in cancel_turn_test.go and add
TestOpenCodePausedReplay in opencode_paused_replay_test.go. Extend the mock
with a separate automatic execution mode and observable call count. Keep
the original observation-only cases.

Add a session action to the background handlers with server-side authorization
and eligibility checks. Carry confirmed mode, pending state, error and revision
through snapshots, subscription, API and useBackgroundWork. Add WakeupChip
beside BackgroundWorkChip. Use Tooltip on desktop, Drawer on touch and the
localized labels below in every task locale. Extend background-work.test.tsx
for keyboard focus, mixed job states, stale responses and terminal cleanup.
Capture both views and read back model/tool counts after Stop with and without
opt-in. Test failed acknowledgement and genuine provider failure separately.

## Out of scope

No separate job controls or global changes to escalation or job cancellation.

## Acceptance

1. Confirm only after provider evidence, including timeout and repeated Stop.
2. Restart and replay cannot wake a paused owner or lose queued input.
3. Desktop and phone agree with provider activity through failure and recovery.

## ASCII UI preview

UI-01. Composer after manual Stop, then after confirmation. AC-AGENTS-BACKGROUND-WORK-008.7 through .9.
The status row stays above the editor. Count and action are independent.
Spacing is illustrative.

```text
[2 Background Jobs] [|| Pause wakeups]
                   Keep background jobs running, but stop job results
                   and scheduled prompts from restarting the agent
                   until you resume or send a message.

[2 Background Jobs] [> Resume wakeups]
                   Let job results and scheduled prompts restart the
                   agent again. Running jobs are unaffected.
```

Show the explanation above the button on hover or keyboard focus. Preserve
the last confirmed label while pending. On failure retain it and offer retry.
With no verified work or known pending wake, omit the initial offer.

UI-02. Phone after tapping either chip. Show a bottom drawer with the same
localized explanation and one explicit action. Closing leaves state unchanged.

```text
[2 Background Jobs] [|| Pause wakeups]
-------------------------------------
Pause wakeups                     [x]
Keep background jobs running, ...
[          Pause wakeups            ]
```

Use 44px touch targets and allow wrapping without displacing send. Verify
both views under visible-stop and chip-help in task 02.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/packages/opencode-plugin/src/behaviors/registry.ts",
    "apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts",
    "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/orchestrator/cancel_turn.go",
    "apps/backend/internal/orchestrator/cancel_turn_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/opencode_paused_replay_test.go",
    "apps/backend/cmd/mock-agent/opencode_background_fixture.go",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "apps/backend/internal/task/handlers/background_work_handlers.go",
    "apps/backend/internal/task/service/background_work_actions.go",
    "apps/web/lib/api/domains/background-work-api.ts",
    "apps/web/lib/types/background-work.ts",
    "apps/web/hooks/domains/session/use-background-work.ts",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/background-work/wakeup-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/automatic_control.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/automatic_control_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control_test.go",
    "apps/packages/opencode-plugin/test/automatic-control.test.mjs",
    "apps/packages/opencode-plugin/test/helpers/automatic-control.mjs",
    "apps/web/e2e/tests/task/opencode-wakeup-fixture.ts",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/api/agent_background.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/types/streams/background_work_contract.go",
    "apps/backend/internal/task/repository/sqlite/session_manual_stop.go",
    "apps/backend/internal/task/service/background_work_actions_test.go",
    "apps/packages/opencode-plugin/README.md",
    "apps/packages/opencode-plugin/package.json",
    "apps/packages/opencode-plugin/src/index.ts",
    "apps/packages/opencode-plugin/test/scheduled-turns.test.mjs",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_cancel_test.go",
    "mockups/compact-wakeups-desktop.png",
    "mockups/compact-wakeups-phone.png",
    "mockups/wakeups-desktop.png",
    "mockups/wakeups-phone.png",
    "mockups/wakeups-unknown.png",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "cancel-owner",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-008.6"
      ],
      "owner": "02-stop-resume",
      "setup": "Automatic execution without prompt RPC and a delayed terminal",
      "action": "Cancel twice, detach one waiter, race natural completion and timeout",
      "expected": "One operation. No premature success. Failure stays retryable. Ordinary prompt and successor survive.",
      "check": "(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run '^TestOpenCodeAutomaticCancel$' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "recover",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-008.7",
        "AC-AGENTS-BACKGROUND-WORK-008.8"
      ],
      "owner": "02-stop-resume",
      "setup": "Queued input and two jobs with mixed states, paused metadata stored",
      "action": "Reopen repository and services, replay old frames and finish the other job, inject schedule, fail resume then explicitly send",
      "expected": "Read back one closed turn, retained results, no new calls while paused, FIFO once after resume and no stale effects on successor or sibling",
      "check": "(cd apps/backend && go test -trimpath ./internal/orchestrator ./internal/task/repository/sqlite -run 'TestOpenCodeStopResume|TestOpenCodePausedReplay|TestCancelTurn_' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "visible-stop",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-008.6",
        "AC-AGENTS-BACKGROUND-WORK-008.7",
        "AC-AGENTS-BACKGROUND-WORK-008.8"
      ],
      "owner": "02-stop-resume",
      "setup": "Desktop and phone automatic tool loop with draft",
      "action": "Stop twice, force timeout then retry. Ignore the offer and observe a wake. Stop again, choose Pause wakeups, reload, deliver result while a schedule remains, then send.",
      "expected": "No offer on failure. Default wake works. Confirmed pause prevents model and tool calls and phantom turns, keeps draft, permits one continuation. Capture each state.",
      "check": "(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/opencode-background-work.spec.ts) and (cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-opencode-background-work.spec.ts) with UI review and provider counter readback",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "chip-help",
      "owner": "02-stop-resume",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-008.7",
        "AC-AGENTS-BACKGROUND-WORK-008.8",
        "AC-AGENTS-BACKGROUND-WORK-008.9"
      ],
      "setup": "Supported manual stop with mixed live and ended jobs, schedule-only and no-work variants. Compare natural idle and unverified jobs.",
      "action": "Hover and tab to both labels, dismiss with Escape, use touch drawer, cancel then confirm, fail and retry, resume, finish last job and test new send.",
      "expected": "Only eligible manual stops offer a chip. Accurate help before each action, stable focus, no mutation on dismissal, no false paused state, no clipping. Verified exhaustion or send clears offer. Capture UI-01 and UI-02.",
      "check": "(cd apps/web && pnpm test components/task/chat/background-work/background-work.test.tsx && pnpm run i18n:check) and (cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/opencode-background-work.spec.ts) and (cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-opencode-background-work.spec.ts) with UI review and provider counter readback",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run from the root after frozen workspace installation in apps. Record selected
cases, initial failure, final results and sanitized evidence per scenario.
A skipped provider check supplies no evidence.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run '^TestOpenCodeAutomaticCancel$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/orchestrator ./internal/task/repository/sqlite -run 'TestOpenCodeStopResume|TestOpenCodePausedReplay|TestCancelTurn_' -count=1 -v)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/opencode-background-work.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-opencode-background-work.spec.ts)
(cd apps && KANDEV_OPENCODE_CONFORMANCE=1 pnpm --filter @kandev/opencode-plugin test:conformance)
(cd apps/web && pnpm test components/task/chat/background-work/background-work.test.tsx && pnpm run i18n:check)
git diff --check
```

## Files likely touched

- `apps/packages/opencode-plugin/test/conformance.test.mjs`
- `apps/packages/opencode-plugin/src/behaviors/registry.ts`
- `apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts`
- `apps/packages/opencode-plugin/src/behaviors/automatic-control.ts`
- `apps/packages/opencode-plugin/src/protocol.ts`
- `apps/backend/internal/agentctl/server/opencodeplugin/protocol.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/registry.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/orchestrator/cancel_turn.go`
- `apps/backend/internal/orchestrator/cancel_turn_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go`
- `apps/backend/internal/task/repository/sqlite/opencode_paused_replay_test.go`
- `apps/backend/cmd/mock-agent/opencode_background_fixture.go`
- `apps/web/e2e/tests/task/opencode-background-work.spec.ts`
- `apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts`

## Dependencies

01-native-control must prove interruption and guarded suppression before integration.

## Risks

Post-start notification may follow a tool effect. Assert provider-side counts
and ownership, including a sibling session as a positive control.

## Parallelism

sequential

## Inputs

[Plan and evidence](plan.md), linked requirement 008 and the design section
on user stop during automatic execution.

## Results

The missing native callback initially prevented the adapter regression from building.
The guard now requires provider acknowledgement on both ACP transports. The
session action reuses the authenticated background action route. Inspections
bind to the latest cancellation message. Changes use a conditional metadata
revision and reconcile against the plugin's own durable pause setting.

The browser fixture simulates the plugin reply at the WebSocket boundary.
It exercises manual cancellation, explanations, draft preservation, reload
and send. The provider counters come from separate real CLI tests against
a local model stub. No browser drove a live provider. The first browser build
became stale during development. After rebuilding, the initial desktop test
waited for an empty placeholder despite the preserved draft. Submitting the
existing draft directly resolved it. Both projects passed with the rebuilt
artifacts and strict WebSocket checks. Captures are private local evidence.

```json
[
  {
    "id": "cancel-owner",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "1fcc13e98eddd0334973157fabb83cbc24005b3be7b82583634a8e5214df6e4b",
    "observed": "The first test lacked a native callback. ACP v1 waited for acknowledgement and rejected an unconfirmed interrupt. ACP v2 retained the interaction on failure and retired it on retry. Both adapters passed. A disconnected automatic turn now fails cancellation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/red.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/cancel.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/adapters.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/v2test.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/disconnected.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/red.log": "6e6d11ab7d73f3b5b05c2352a5f0bdd49d2bc59afcf5767694f99e10656f6cdf",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/cancel.log": "7d71fd1e59532cab1cec7a7af5c784c42818a28df2205bef184114d0b8b87874",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/adapters.log": "e1be3ef4c3f67a416bcab04ede7183a9c9b54aa2692007e3a0018e82843e3a35",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/v2test.log": "d6a4ef029aa258741eae6b4d648b97b17ea2ed0a307c70c7d43baa46db9c89d1",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/disconnected.log": "4d5885268f1b22a364cc06cbff68003a0732c068adf5393b5448fac3fff6bcfe",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log": "7cc51e6ecaaa851bd86bbc12f511b1a17ce537c4489e3ee7a5bdadae81ceaa06"
    },
    "verdict": "pass"
  },
  {
    "id": "recover",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "1fcc13e98eddd0334973157fabb83cbc24005b3be7b82583634a8e5214df6e4b",
    "observed": "The repository rejects replay after a successor. Only the current manual cancellation and revision authorize control. Explicit cancellation is idempotent. Shared control held the prompt after a failed resume. Packaged process restart retained the pause.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/recover.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/services.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/revision.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/adapters.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/queue2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/recover.log": "328bc3044e1fe5f3da0db51c3ec5e6f3c5e702b14e9eb674d12ca00f9a212945",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/services.log": "b3792d74ca081d515eb76d3c146b9ec05918aa0064d57e4452973c67077beaed",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/revision.log": "3da7ef50b1e5118d99e5a410c032673d29b9bd3ec578e1596a84b055fa2f0367",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/adapters.log": "e1be3ef4c3f67a416bcab04ede7183a9c9b54aa2692007e3a0018e82843e3a35",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log": "7cc51e6ecaaa851bd86bbc12f511b1a17ce537c4489e3ee7a5bdadae81ceaa06",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/queue2.log": "5ba596146d0ef501422224b766eda19da6dafd40367ca188ef7e090faf0521eb"
    },
    "verdict": "pass"
  },
  {
    "id": "visible-stop",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "1fcc13e98eddd0334973157fabb83cbc24005b3be7b82583634a8e5214df6e4b",
    "observed": "Manual Stop, pause, reload, resume and draft submission passed on both surfaces. Plugin counters, default wake, process restart, interruption failures and stale revisions were verified separately.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop-run.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone-run.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/ui3.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/i18n2.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/types-final.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/revision.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/disconnected.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-help.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-resume.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/offer.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/resumed-page.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/offer.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-help.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-resume.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/resumed-page.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop-run.log": "aa64f15696e4b0d9aaf142e8fa63352bc1750463a1e6e8607cd4cfca24053056",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone-run.log": "df60ed01310627a6e7ee181a30dcc5985c97c440080effe19a2ea0fde17d31d2",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/ui3.log": "b7079aa9ab68311d5a03e22f707d7b3117b13e082535173731b0ea7f2a7ad6ce",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/i18n2.log": "ee3234596a903c99f9ee440e97fa5028f7e6fa84a405319e29c9a2321619c21d",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/types-final.log": "126acc093b42bc21cfa611daf4594fd64cb8bff1eb133ffbdf6674a6b354cc7a",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/revision.log": "3da7ef50b1e5118d99e5a410c032673d29b9bd3ec578e1596a84b055fa2f0367",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/disconnected.log": "4d5885268f1b22a364cc06cbff68003a0732c068adf5393b5448fac3fff6bcfe",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log": "7cc51e6ecaaa851bd86bbc12f511b1a17ce537c4489e3ee7a5bdadae81ceaa06",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-help.png": "e56e6aa1b03bad934e02d3d10b1f79df84ee4257bbcfc0e6cd8c46210e8c7253",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-resume.png": "cc21c0dc8409fa1a4553f6663d481aaee22cdf3c7959745c6bbfdd8124f00c55",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/offer.png": "802c10e4e4fceb649802bc6bb047d63b6ec850d67bc3f3030d912e2983e55c17",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/resumed-page.png": "e932210b4451e6e97240305cb4d92fed5b20a267bb5e04ff47e91f4041cba331",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/offer.png": "e11b03682aa352c0d1c9f7a9fff6fbc23bdab9c7a4aab469b48e589f20da7402",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-help.png": "40eba800a58f7d15917ce7fb96b7ba7821e4a86384b7c5eee44729866d260ade",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-resume.png": "ab18a09e9b61cfa3dd943102d4e908c09109437bd81bf29102f022ce448a24e9",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/resumed-page.png": "1bc99c9364410b029e2411d3d3618ec8d2dc7e6f140417b5de528cab280405bf"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One compact action changes mode. Hover and focus reveal the consequence before clicking.",
        "visual": "At 1280x720 the tooltip sits above the compact chip. The amber resume state and focus ring leave the editor unobstructed."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The first tap explains the change and a second tap confirms. The draft stays editable.",
        "visual": "In mobile Chromium with the Pixel 5 preset, both descriptions wrap inside the sheet. The full-width action fits and the amber chip leaves room for send."
      }
    },
    "proof_environment": "local Chromium and mobile Chrome emulation",
    "simulated_provider": true
  },
  {
    "id": "chip-help",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772",
    "digest": "1fcc13e98eddd0334973157fabb83cbc24005b3be7b82583634a8e5214df6e4b",
    "observed": "Hover, keyboard focus, touch confirmation, state change and draft preservation passed. Component tests covered rejection, exhaustion, successor input and late replies.",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop-run.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone-run.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/ui3.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/i18n2.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/types-final.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/revision.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/disconnected.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-help.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-resume.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/offer.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/resumed-page.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/offer.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-help.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-resume.png",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/resumed-page.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop-run.log": "aa64f15696e4b0d9aaf142e8fa63352bc1750463a1e6e8607cd4cfca24053056",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone-run.log": "df60ed01310627a6e7ee181a30dcc5985c97c440080effe19a2ea0fde17d31d2",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/ui3.log": "b7079aa9ab68311d5a03e22f707d7b3117b13e082535173731b0ea7f2a7ad6ce",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/i18n2.log": "ee3234596a903c99f9ee440e97fa5028f7e6fa84a405319e29c9a2321619c21d",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/types-final.log": "126acc093b42bc21cfa611daf4594fd64cb8bff1eb133ffbdf6674a6b354cc7a",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/revision.log": "3da7ef50b1e5118d99e5a410c032673d29b9bd3ec578e1596a84b055fa2f0367",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/disconnected.log": "4d5885268f1b22a364cc06cbff68003a0732c068adf5393b5448fac3fff6bcfe",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/expanded-fixed.log": "7cc51e6ecaaa851bd86bbc12f511b1a17ce537c4489e3ee7a5bdadae81ceaa06",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-help.png": "e56e6aa1b03bad934e02d3d10b1f79df84ee4257bbcfc0e6cd8c46210e8c7253",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-resume.png": "cc21c0dc8409fa1a4553f6663d481aaee22cdf3c7959745c6bbfdd8124f00c55",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/offer.png": "802c10e4e4fceb649802bc6bb047d63b6ec850d67bc3f3030d912e2983e55c17",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/resumed-page.png": "e932210b4451e6e97240305cb4d92fed5b20a267bb5e04ff47e91f4041cba331",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/offer.png": "e11b03682aa352c0d1c9f7a9fff6fbc23bdab9c7a4aab469b48e589f20da7402",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-help.png": "40eba800a58f7d15917ce7fb96b7ba7821e4a86384b7c5eee44729866d260ade",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-resume.png": "ab18a09e9b61cfa3dd943102d4e908c09109437bd81bf29102f022ce448a24e9",
      "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/resumed-page.png": "1bc99c9364410b029e2411d3d3618ec8d2dc7e6f140417b5de528cab280405bf"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/opencode-wakeup-guard/desktop/desktop-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One compact action changes mode. Hover and focus reveal the consequence before clicking.",
        "visual": "At 1280x720 the tooltip sits above the compact chip. The amber resume state and focus ring leave the editor unobstructed."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/opencode-wakeup-guard/phone/phone-help.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The first tap explains the change and a second tap confirms. The draft stays editable.",
        "visual": "In mobile Chromium with the Pixel 5 preset, both descriptions wrap inside the sheet. The full-width action fits and the amber chip leaves room for send."
      }
    },
    "proof_environment": "local Chromium and mobile Chrome emulation",
    "simulated_provider": true
  }
]
```

## PR review follow-up

The scheduled ACP v1 owner now receives Stop while it holds the prompt gate.
ACP v2 treats resume failure as a retryable admission failure. The runtime
rejects stale control requests after a foreground prompt, and automatic queue
drain preserves a pause tied to the latest manual stop. A mutation requires
provider confirmation before the UI changes state.

Focused Go checks also cover `adapter/transport/acpv2`,
`adapter/transport/shared`, `agent/runtime/lifecycle` and `task/service`.
The cancellation proof combines adapter acknowledgement, orchestrator waiter
and settlement checks, and native CLI interruption. Recovery proof combines
repository stop identity, queue tests, and an isolated CLI process restart.
There is no single end-to-end test that reopens both stores and replays the
whole queue while the native provider restarts.
