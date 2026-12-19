---
id: "01-route-live-requests"
specification_version: 1
title: "Route live requests and prove isolation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-V2-002
  - REQ-AGENTS-ACP-V2-003
acceptance_criteria:
  - AC-AGENTS-ACP-V2-002.2
  - AC-AGENTS-ACP-V2-003.3
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Route live requests and prove isolation

## Summary

Restore the normal approval and question paths when an agent wakes after
its parent prompt finishes. Exercise the same session through to idle and
a queued successor.

## In scope

1. Reproduce the dropped request with the wire fixture. Assert a handler
   invocation before accepting any response. Check the ordinary prompt control.
2. Share a validated interaction lifetime across permissions and form questions.
   Keep the existing foreground path. Use the existing adapter lock for ownership
   and perform waits outside it. Reject stale replies even if handlers ignore
   cancellation. Log bounded cancellation reasons without payloads.
3. Mark validated requests as activity before handler dispatch. Align fresh
   state checks on resume. Verify request-only settlement, permission expiry,
   form lifetime, queue admission and surviving agentctl recovery.
4. Extend the mock and both browser journeys. Synchronize on observed requests,
   answers and idle boundaries. Keep the existing forced failure as a control.

## Out of scope

No new approval defaults, UI components, protocol extensions, persistence,
provider publication or change to background child authorization.

## Acceptance

- A valid live root request reaches the configured policy or input handler once.
- A response cannot authorize another request, connection or notification cycle.
- Desktop and phone expose the existing actions and recover after settlement.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_activity_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/backend/cmd/mock-agent/acp_preview_wake.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/web/e2e/helpers/claude-notification-recovery.ts",
    "apps/web/e2e/helpers/claude-wake-requests.ts",
    "apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/event_handlers_git.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/external_user_follow_up.go",
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/permission_guard.go",
    "apps/backend/internal/orchestrator/steer.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/orchestrator/wake_request_settlement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/wake_reconnect_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/config.go"
  ],
  "scenarios": [
    {
      "id": "permission",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2"
      ],
      "setup": "Complete a prompt, then emit live root running and requires_action with manual approval.",
      "action": "Send session/request_permission before the tool row and again after a tool update. Approve one and reject the other.",
      "expected": "Each reaches the handler once and returns the selected offered option. The ordinary prompt control still works.",
      "check": "TestWireWakePermission checks raw replies, call counts and root IDs.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "question",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2"
      ],
      "setup": "Open a live root cycle, including requires_action as the first state.",
      "action": "Submit an offered form answer, withdraw a second form and try an unsupported schema.",
      "expected": "Only the accepted value returns to its request. Withdrawal cancels and invalid form projection declines.",
      "check": "TestWireWakeElicitation checks handler and wire payloads.",
      "cadence": "focused",
      "surfaces": []
    },
    {
      "id": "isolation",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2"
      ],
      "setup": "Hold two requests on one wake-up with separate cancellation signals.",
      "action": "Withdraw one. Race a late answer on the other with idle, explicit interrupt, successful reset, ACP close and a later prompt after settlement. Repeat with foreign and child IDs. Send an ordinary follow-up while pending.",
      "expected": "The sibling survives single-request withdrawal. Ordinary sends remain queued. Explicit interrupt reaches the correct root once. Old answers cannot cross cycles. Replay, idle, foreign and background-only events do not prompt. Normal child routing remains intact.",
      "check": "TestWireWakeIsolation uses barriers and race detection. Assert no duplicate handler invocation or synthetic completion.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "settlement",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2"
      ],
      "setup": "Finish a parent prompt. Repeat on resume with replay_complete followed by requires_action as the first live root state, without running.",
      "action": "Dispatch a permission or form as the only activity. Reject the permission or decline the form. Send idle/end_turn twice without any message or tool update. Repeat with a state-only cycle and terminal exit control.",
      "expected": "The persisted request turn closes once and chat leaves running. No phantom completion for empty cycles, stale replay or terminal output alone. Duplicate idle cannot close a successor.",
      "check": "TestWireWakeSettlement in notification_recovery_test.go checks emitted events. TestWakeRequestSettlement asserts persisted turn IDs and terminal state in the orchestrator.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "reconnect",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2",
        "AC-AGENTS-ACP-V2-003.3"
      ],
      "setup": "Hold a permission and form on a live agentctl session. Record IDs and permission deadline.",
      "action": "Disconnect the backend stream and reattach to that same agentctl and ACP session with preview switched off. Answer both. Separately replace the ACP connection and try the old replies.",
      "expected": "Each surviving action remains answerable once under its original identity and deadline. New prompts remain gated by rollback policy. Old responses cannot affect a replacement.",
      "check": "TestWakeReconnect exercises pending reconciliation and handler call counts across stream recovery and process replacement.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "timeout",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2"
      ],
      "setup": "Start a live wake-up with one manual permission and one supported form. Use a short configured permission deadline in the adapter fixture.",
      "action": "Leave both unanswered through permission expiry. Attempt late approval, answer the form and send idle/end_turn. Deliver an old cancellation after pending ID reuse.",
      "expected": "Only the permission returns cancelled. The matching persisted action expires without user rejection. The form remains live and the newer action is untouched. Only idle settles the turn.",
      "check": "TestWireWakeTimeout checks wire responses. TestWakeRequestSettlement checks matching request and pending IDs plus stored status.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "chat",
      "owner": "01-route-live-requests",
      "ac": [
        "AC-AGENTS-ACP-V2-002.2"
      ],
      "setup": "Launch the mock Claude v2 profile with manual approval on desktop and phone. Finish a parent prompt and release its background job.",
      "action": "Approve a read and answer a form. In a separate request-only wake-up, queue a follow-up while approval is pending with auto-run enabled. Reject the read and send idle/end_turn directly. Reload. Separately withdraw a permission through the same cancellation event used for timeout and reload.",
      "expected": "One prompt per request. No cancellation or queue dispatch on send. After rejection the mock receives the selected option and the queued follow-up runs once after settlement. The expired permission stays inactive after reload without a user rejection.",
      "check": "Both notification recovery specs assert the mock transcript and visible state. Retain traces and screenshots of pending and settled states for UI review.",
      "cadence": "focused",
      "surfaces": [
        "desktop/permission",
        "desktop/question",
        "desktop/settled",
        "phone/permission",
        "phone/question",
        "phone/settled",
        "desktop/expired",
        "phone/expired"
      ]
    }
  ]
}
```

## Verification

Run the wire regression before the fix and retain the failing response.
Then pass the early cases before integrating the mock. Hold a handler across
explicit interrupt and subsequent admission using a barrier, reuse the session and tool ID, and release the old
approval. Require cancellation of the old request and a separate decision for
the successor. Test duplicate state updates, missing stop reason, a fresh
post-replay cycle and simultaneous pending requests. Exercise automatic policy
with its existing controls and verify human questions still wait for input.

Exercise timeout with a short adapter deadline rather than a production-length
browser wait. Verify the browser end of the same cancellation event by
withdrawing the request through the mock. Confirm expiration survives reload.
Use a real pending interaction on a surviving agentctl stream in the lifecycle
test. A page refresh alone cannot prove transport recovery.

Live callbacks cannot survive process loss. Verify that a new connection
cannot answer an old request. Preserve pending interactions on a surviving
connection. There is no new persisted queue, pause API or separate HTTP entry.
Use the scenario IDs above in Results with revision, command, observed
effect, trace or screenshot path and verdict. Review both viewports for
readable prompts, reachable actions and no stale controls after reload.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire(Wake|Permission|Elicitation|BackgroundShellExit|UnsolicitedNotification)' -count=3)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator ./internal/agent/runtime/lifecycle -run 'Test(WakeRequestSettlement|WakeReconnect|NativeAsync)' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 ./cmd/mock-agent -count=1)
bash scripts/lint-go-changed $(git diff --name-only HEAD -- 'apps/backend/*.go') $(git ls-files --others --exclude-standard -- 'apps/backend/*.go')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium tests/session/acp-v2-notification-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-acp-v2-notification-recovery.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_activity_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go`
- `apps/backend/cmd/mock-agent/acp_preview.go`
- `apps/web/e2e/helpers/claude-notification-recovery.ts`
- `apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts`
- `apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts`
- `apps/backend/internal/orchestrator/wake_request_settlement_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/wake_reconnect_test.go`

## Dependencies

None. Use local Go and the managed Playwright environment with mock providers.

## Risks

A late reply can cross a turn boundary. A terminal exit alone can also resemble
a wake-up. Exercise both cases without relying on elapsed time.

## Parallelism

sequential

## Inputs

Read the linked ACP v2 design, active requirement, process permission handler,
notification recovery fixture and existing wire interaction tests. Trace
`getActiveTurnID` in `apps/backend/internal/orchestrator/service.go`,
`persistPermissionRequestMessage` in `apps/backend/internal/orchestrator/event_handlers_git.go`
and `handlePermissionCancelledEvent` in `event_handlers_streaming.go`.

## Results

All seven scenarios passed on the final working tree. The required race,
package, changed-Go lint, browser, documentation, and diff checks passed; both
viewports were inspected for simplicity and visual quality on the retained
captures, and mock traces are retained with the desktop and phone runs.

```json
[
  {
    "id": "permission",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "TestWireWakePermission passed under -race in the required count=3 run and the full acpv2 package passed. Live root running and requires_action permission requests before and after tool updates reached the configured handler once and returned only selected offered options; the ordinary prompt control still worked. Retained desktop and phone traces record selected:allow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  },
  {
    "id": "question",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "TestWireWakeElicitation passed under -race: requires_action-first wakes opened ownership, offered form answers returned only the accepted value, request cancellation returned cancel, and an unsupported schema declined without invoking the handler. Retained traces record accept:yes for /claude-wake-requests on both viewports.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  },
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "TestWireWakeIsolation passed under -race across repeats: withdrawing one request preserved its sibling, ordinary sends stayed queued, explicit interrupt reached the root cancel once and cancelled its reply, callbacks were rejected until idle, late answers could not cross cycles or reset/replacement/close, foreign and background-only frames stayed unowned, and known child routing remained intact.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  },
  {
    "id": "settlement",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "TestWireWakeSettlement and TestWakeRequestSettlement passed under -race: a request-only wake turn settled exactly once on idle, duplicate idle could not close a successor, post-replay requires_action counted as fresh, state-only or terminal-only cycles produced no completion, and the orchestrator closed matching request-owned turns while expiring only the matching request and pending ID. Supporting changed-Go lint, frozen pnpm install, documentation validation, spec lint, and diff-check logs also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  },
  {
    "id": "reconnect",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "TestWakeReconnect passed under -race: dropping and reattaching the backend stream kept the same pending permission and form identities, creation time and options, each answerable once; rollback policy blocked new prompts; a replacement ACP process rejected the old permission identity and old form waiter while its own requests succeeded once.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  },
  {
    "id": "timeout",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "TestWireWakeTimeout and TestWakeRequestSettlement passed under -race: the permission returned cancelled at the short adapter deadline while the concurrent form stayed live and answerable, late approval and old cancellation could not affect reused pending IDs, and only idle settled the request-owned turn with the matching action marked expired.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  },
  {
    "id": "chat",
    "attempt": 1,
    "revision": "db013013c8 with verified uncommitted implementation changes",
    "digest": "d335161690c6c3b31589c340d722318ff7c2e53858e4a1fc34434bf1b85105c5",
    "observed": "Fresh Docker-mode runs passed both tests in each notification recovery spec (desktop chromium and mobile-chrome, 2 passed each), keeping the original forced-failure recovery control. The new wake journeys approved a request and answered the form, queued a follow-up while approval was pending under auto-run and drained it once after rejection, and reloaded an expired permission without stale actions or a user rejection. Host trace reruns retained transcripts showing selected:allow/accept:yes, selected:reject followed by one queued prompt, and withdrawn expiry.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl"
    ],
    "verdict": "pass",
    "proof_environment": "Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.",
    "simulated_provider": "Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.",
    "review": {
      "desktop/permission": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing approval card shows one pending Read action with only Deny and Approve choices; no new navigation or copy is added.",
        "visual": "The warning icon, title, state label, and both controls are visible without clipping; the composer stays available below."
      },
      "desktop/question": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing clarification panel presents one question with two direct options and a guarded Submit action; no extra choice is required.",
        "visual": "The question, helper text, options, and disabled Submit button align cleanly inside the panel; the queue-while-pending composer remains visible."
      },
      "desktop/settled": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Reloaded history shows the answered question and leaves only the normal composer action; stale wake controls are absent.",
        "visual": "The answered yes row is legible, permission actions are gone, and the chat column and composer remain unclipped."
      },
      "phone/permission": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone approval card keeps only Deny and Approve for the pending Read action, reusing the existing card.",
        "visual": "Both buttons remain large and reachable inside the card; the title, state, and composer are readable without horizontal clipping."
      },
      "phone/question": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone question sheet presents one question and two options above the existing queue-while-pending composer, with Submit disabled until selection.",
        "visual": "Top controls, question text, options, and composer fit the phone viewport without clipping or overlapping the answer choices."
      },
      "phone/settled": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The reloaded phone transcript keeps the answered yes completion and removes stale permission controls, leaving the normal composer.",
        "visual": "The settled answer row is clear and fully visible; no controls overlap and the composer remains reachable."
      },
      "desktop/expired": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The withdrawn request is presented as a single inactive Expired row with no actionable controls or user rejection.",
        "visual": "The Expired label is readable beside the warning icon; no buttons remain and the composer is enabled."
      },
      "phone/expired": {
        "capture": "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone expired permission appears as a single inactive Expired row with no answer buttons.",
        "visual": "The Expired row is legible above the composer with no clipping or hidden primary action."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png": "01bca8ed7ebc1e58c65948170c291f1cc2fa01e412a31d3555774ff847d47a1d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png": "f5c195d2c8f520cf49fddab8c5b39ec0719684a0dd5cd89000066132ca4f3273",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png": "f43d23aaa229a22eabadc220d03de02461df24cb8fcc70b188edd497e91fe6b4",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png": "6e04d8c412ef2d8295bd4e5bcf0e27013177f103758afb7ea6580b2986ef651c",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png": "b9f99789cce731a1506cdcef538fce79d9701825fe620dc9637db37f30f53bc2",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png": "5d030a84237b0ca291a0258c5173ccf7a14d910d2c9a21a83cda0de86721e14d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png": "6089c54a67f7fd0723a440c893bd14e2f1cf45285a7243311651393d4779b4ce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png": "d074aea58e9bf2a3d31b7efa1bbeab8e70d11684df52dd0e228a30908bdd4c96",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log": "17d056c96c8cee30bc30999ae814dce030707ee9f7cf962b319b7bfaadeacb74",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log": "a57ef2737cff7ae170c4422bd816c4b587082fed28c83b59b9ba9eb18992335b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log": "356472226d6f8e6ec62df39970d30081a1c95209dc3a615bb319a6956b32117b",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log": "e82abba871b0dfbf63ea3e60eacefe803831167a835f1b262b367f6537ec3bf0",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log": "8668a2c656bde07f289a2c597c3e3a5c3270523e4c562be9cf4faa22c64d12ee",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log": "094be8e3b445edef896ed42282b1ac7631b1879b73ab3be3d03f7c0706f8384a",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log": "beaf8c3f65a8dd025cd6b31690e4047e44a72c3efbc7d98f9c94da46464fd28d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log": "e49eaef34d6a81799ebd6f3b26084772e8200bc0a9c7c477fdb6b284e805f19d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log": "81dfc36748f7c3fbc44e81ebdf7b70a74a93e20b7abc1f08837a51233d8cec67",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl": "646a946f67c9019e7636d85e1c0b793bbccdbea36588fbd871b2ca45a3014d31",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl": "d32981a696272d1af361537d9121fbcb6cd3f9fc8c5ddc11a893974f30d1a468",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl": "8ee7af0f258e409375cbbb384531acd69132fab689d10239db8f7b7eb7678a51",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl": "363905fc1bb9f0a75ea0fa922e1f3a8b2493274c1309ebdb2e8060079c487012",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl": "201494e1511fbc63382d314b0e59e27898750bb05ff35ea69b96f6ffbc04448d",
      "/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl": "8cc24b4f2eabc25601227d888c50b4b5b2b5ee9856b842827db271fb968015a1"
    }
  }
]
```
