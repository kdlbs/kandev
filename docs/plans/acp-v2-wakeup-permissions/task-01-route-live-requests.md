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
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/emit_gate.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_activity_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/backend/cmd/mock-agent/acp_preview_wake.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/delivery_origin_test.go",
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
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/permission_guard.go",
    "apps/backend/internal/orchestrator/steer.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/orchestrator/wake_request_settlement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_async_turn_identity_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/wake_reconnect_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/config.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order_test.go",
    "apps/backend/internal/agentctl/server/api/codex_user_input.go",
    "apps/backend/internal/agentctl/server/api/codex_user_input_test.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/process/delivery_limits_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/types/user_input.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/adapters_form_turn_origin_test.go",
    "apps/backend/internal/mcp/handlers/handlers_ask.go",
    "apps/backend/internal/mcp/handlers/handlers_ask_origin_test.go",
    "apps/backend/internal/mcp/handlers/message_task_initial_launch_test.go",
    "apps/backend/internal/mcp/origin/context.go",
    "apps/backend/internal/mcp/server/backend_client.go",
    "apps/backend/internal/mcp/server/backend_client_test.go",
    "apps/backend/internal/office/service/agent_error_session_verdict_test.go",
    "apps/backend/internal/task/service/service_message_turn_origin_test.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/task/service/service_requests.go",
    "apps/backend/internal/task/service/service_turns.go",
    ".changelog/pr-6019.json"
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
      "check": "TestWireWakePermission checks raw replies, call counts and root IDs. TestWireRejectedUpdateDoesNotBlockLaterRequests proves malformed session/update frames cannot block later permission or form requests.",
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
      "expected": "Only the accepted value returns to its request. Withdrawal cancels and invalid form projection declines. An agent-started form without a proven delivery origin is never published and creates no turn; prompt and non-ACP forms still work.",
      "check": "TestWireWakeElicitation checks handler and wire payloads; the rejected-update wire controls cover form recovery after malformed notifications. TestCodexUserInputWakeFormRequiresCommittedDeliveryOrigin and TestCodexUserInputPreservesPromptAndNonACPWithoutDeliveryOrigin cover fail-closed origin handling and preserved paths. TestWireWakeFailedOriginFormRecoversWithoutUnownedTurnActivity covers sole-form cancellation, one idle completion and stale rejection. Bounded admission and close/late-callback fence tests plus delivery-origin cancellation tests cover the deadline and manager journal read.",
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
      "expected": "The persisted request turn closes once and chat leaves running. No phantom completion for empty cycles, stale replay or terminal output alone. Settlement needs the same delivery stream and a terminal strictly after the turn origin; missing, foreign, older or duplicate origins cannot close the turn or its successor. A failed-origin form leaves no unowned turn: its idle boundary drains a queued successor without advancing workflow, and later duplicates stay inert.",
      "check": "TestWireWakeSettlement in notification_recovery_test.go checks emitted events. TestWakeRequestSettlement asserts persisted turn IDs, causal origin metadata and terminal state for untagged, foreign-stream, older, equal-sequence and delayed duplicate cases. TestWakeFailedOriginFormRecoveryDrainsQueuedSuccessor and TestWakeFailedOriginFormDoesNotAdvanceWorkflowOnIdle cover sole-form idle recovery and queued successor delivery.",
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
      "expected": "Each surviving action remains answerable once under its original identity and deadline, and the original permission deadline still expires after reattach without being reset. New prompts remain gated by rollback policy. Old responses cannot affect a replacement.",
      "check": "TestWakeReconnect exercises pending reconciliation, handler call counts, deadline expiry after stream recovery and process replacement.",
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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/mcp/origin ./internal/mcp/server ./internal/mcp/handlers ./internal/task/service ./internal/backendapp ./internal/office/service -run 'Test(CodexUserInput|NativeUserInput|DeliveryOrigin|ChannelBackendClient|HandleAskUserQuestion|PeerMessageInitialLaunch|CreateMessage.*Origin|CreateClarificationMessages|AgentErrorSessionVerdict_DeferredMarkerWriteFailureRetries)' -count=1)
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
{"id":"permission","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"TestWireWakePermission passed under -race in the required count=3 run and the full acpv2 package passed. Live root running and requires_action permission requests before and after tool updates reached the configured handler once and returned only selected offered options; the ordinary prompt control still worked. Retained desktop and phone traces record selected:allow.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"question","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"TestWireWakeElicitation passed under -race: requires_action-first wakes opened ownership, offered form answers returned only the accepted value, request cancellation returned cancel, and an unsupported schema declined without invoking the handler. Retained traces record accept:yes for /claude-wake-requests on both viewports.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"isolation","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"TestWireWakeIsolation passed under -race across repeats: withdrawing one request preserved its sibling, ordinary sends stayed queued, explicit interrupt reached the root cancel once and cancelled its reply, callbacks were rejected until idle, late answers could not cross cycles or reset/replacement/close, foreign and background-only frames stayed unowned, and known child routing remained intact.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-full-tests.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"settlement","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"TestWireWakeSettlement and TestWakeRequestSettlement passed under -race: a request-only wake turn settled exactly once on idle, duplicate idle could not close a successor, post-replay requires_action counted as fresh, state-only or terminal-only cycles produced no completion, and the orchestrator closed matching request-owned turns while expiring only the matching request and pending ID. Supporting changed-Go lint, frozen pnpm install, documentation validation, spec lint, and diff-check logs also passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-lint.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/pnpm-install.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/docs-validate.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/spec-lint.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"reconnect","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"TestWakeReconnect passed under -race: dropping and reattaching the backend stream kept the same pending permission and form identities, creation time and options, each answerable once; rollback policy blocked new prompts; a replacement ACP process rejected the old permission identity and old form waiter while its own requests succeeded once.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"timeout","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"TestWireWakeTimeout and TestWakeRequestSettlement passed under -race: the permission returned cancelled at the short adapter deadline while the concurrent form stayed live and answerable, late approval and old cancellation could not affect reused pending IDs, and only idle settled the request-owned turn with the matching action marked expired.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/go-orch-lifecycle-race.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"chat","attempt":1,"revision":"6bdcabe338 base with integrated candidate commits","digest":"c4ec8af6bac6ea5a6e3b9477589d59f35c03313bda8fed2a3ac4ba938df456ca","observed":"Fresh Docker-mode runs passed both tests in each notification recovery spec (desktop chromium and mobile-chrome, 2 passed each), keeping the original forced-failure recovery control. The new wake journeys approved a request and answered the form, queued a follow-up while approval was pending under auto-run and drained it once after rejection, and reloaded an expired permission without stale actions or a user rejection. Host trace reruns retained transcripts showing selected:allow/accept:yes, selected:reject followed by one queued prompt, and withdrawn expiry.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-attempt1.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-desktop-traces.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/e2e-mobile-traces.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-approval-question.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-queue.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/desktop/desktop-expired.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-approval-question.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-queue.jsonl","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/traces/mobile/phone-expired.jsonl"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","review":{"desktop/permission":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The existing approval card shows one pending Read action with only Deny and Approve choices; no new navigation or copy is added.","visual":"The warning icon, title, state label, and both controls are visible without clipping; the composer stays available below."},"desktop/question":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The existing clarification panel presents one question with two direct options and a guarded Submit action; no extra choice is required.","visual":"The question, helper text, options, and disabled Submit button align cleanly inside the panel; the queue-while-pending composer remains visible."},"desktop/settled":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Reloaded history shows the answered question and leaves only the normal composer action; stale wake controls are absent.","visual":"The answered yes row is legible, permission actions are gone, and the chat column and composer remain unclipped."},"phone/permission":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone approval card keeps only Deny and Approve for the pending Read action, reusing the existing card.","visual":"Both buttons remain large and reachable inside the card; the title, state, and composer are readable without horizontal clipping."},"phone/question":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone question sheet presents one question and two options above the existing queue-while-pending composer, with Submit disabled until selection.","visual":"Top controls, question text, options, and composer fit the phone viewport without clipping or overlapping the answer choices."},"phone/settled":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The reloaded phone transcript keeps the answered yes completion and removes stale permission controls, leaving the normal composer.","visual":"The settled answer row is clear and fully visible; no controls overlap and the composer remains reachable."},"desktop/expired":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The withdrawn request is presented as a single inactive Expired row with no actionable controls or user rejection.","visual":"The Expired label is readable beside the warning icon; no buttons remain and the composer is enabled."},"phone/expired":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone expired permission appears as a single inactive Expired row with no answer buttons.","visual":"The Expired row is legible above the composer with no clipping or hidden primary action."}}},
{"id":"permission","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Resolved the review blockers: permission and form turns require a durable stream/sequence origin instead of scanning conversation rows, and malformed session/update frames are validated before sequencing with bounded waits and line buffers.","observed":"TestWireRejectedUpdateDoesNotBlockLaterRequests and the sequencer/reader tests passed under -race across three repeats for malformed and control permission/form requests, including later requests on the same connection and close unblocking. Valid updates still complete before request callbacks; TestWireWakePermission passed under -race and the full acpv2 package passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-ordering-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-full-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-api-tests.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"question","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Propagated a fenced committed delivery origin through trusted agentctl bridge metadata, MCP handler context, clarification message request, and newly created turn metadata; missing or forged origins fail closed.","observed":"Ordering/reader tests passed under -race proving rejected updates no longer block form callbacks; codex bridge, handler forwarding, message adapter, and task-service tests prove the exact origin is carried and forged payload fields cannot create one. TestWireWakeElicitation passed under -race count=3 and the full acpv2 package passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-ordering-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-full-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-targeted.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-api-tests.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"isolation","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Re-verified the existing interaction isolation behavior after the origin and ordering corrections.","observed":"TestWireWakeIsolation passed under -race in the required count=3 run: sibling withdrawal, queued sends, explicit interrupt, late answers, replay/idle freshness, foreign/background boundaries, and child routing remained intact.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-full-tests.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"settlement","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Removed the full-conversation request-row fallback. Ordinary request turns now settle only when stream matches and terminal sequence is strictly after the recorded causal origin; tests cover untagged, foreign-stream, equal/older, delayed duplicate, and successor turns.","observed":"TestWakeRequestSettlement and TestWireWakeSettlement passed under -race. Untagged form turns, foreign streams, equal/older sequences and delayed duplicates stayed open; same-stream later idle closed the form turn once, and duplicate idle could not close a successor. Existing permission and cancellation controls passed. Lint, documentation validation, spec lint, and diff-check passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-orch-lifecycle-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-ordering-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-lint.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/docs-validate.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/spec-lint.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"reconnect","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Added short permission-timeout test plumbing and a reattach subtest that proves the original permission deadline still expires after the backend stream reconnects rather than being reset.","observed":"TestWakeReconnect passed under -race including surviving_stream_keeps_original_permission_deadline: reattached halfway through a short deadline, the permission kept its original request/pending IDs and CreatedAt, then expired with a cancelled provider reply without being reset; the concurrent form stayed answerable. Existing survival and replacement checks also passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-orch-lifecycle-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/wake-reconnect.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"timeout","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Re-verified timeout expiry, late-answer rejection, and matching persisted-action expiry after the sequencing and origin changes.","observed":"TestWireWakeTimeout and TestWakeRequestSettlement passed under -race: short deadline returned cancelled, every late approval was rejected, only the matching pending action expired, and the concurrent form remained live.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/go-orch-lifecycle-race.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files."},
{"id":"chat","attempt":2,"revision":"344c6d7ee8 plus review correction changes","digest":"31a0df10d6a2044a7ef166170eb6aaa03e7b3e5b2d8e48996d2b271912dac544","resolution":"Re-ran the desktop and mobile ACP v2 notification recovery browser suites on the rebuilt candidate and triaged the hosted legacy E2E failure as an unrelated legacy-path timeout (see triage.md); the legacy desktop spec passed locally.","observed":"Fresh desktop chromium and mobile-chrome runs passed both tests in each ACP v2 notification recovery spec, preserving the forced-failure control and the wake approval/form/queue/expiry journeys. The locally rerun legacy Claude notification recovery spec also passed, consistent with the hosted failure being a shard timing/environment flake rather than a candidate regression. Captures remain valid because the UI was not changed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/e2e-desktop.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/e2e-mobile.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/e2e-legacy-desktop.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/triage.md","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/office-repeat.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes/office-verdict-prefix-failure.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","review":{"desktop/permission":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-permission.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The existing approval card shows one pending Read action with only Deny and Approve choices; no new navigation or copy is added.","visual":"The warning icon, title, state label, and both controls are visible without clipping; the composer stays available below."},"desktop/question":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-question.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The existing clarification panel presents one question with two direct options and a guarded Submit action; no extra choice is required.","visual":"The question, helper text, options, and disabled Submit button align cleanly inside the panel; the queue-while-pending composer remains visible."},"desktop/settled":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-settled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Reloaded history shows the answered question and leaves only the normal composer action; stale wake controls are absent.","visual":"The answered yes row is legible, permission actions are gone, and the chat column and composer remain unclipped."},"phone/permission":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-permission.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone approval card keeps only Deny and Approve for the pending Read action, reusing the existing card.","visual":"Both buttons remain large and reachable inside the card; the title, state, and composer are readable without horizontal clipping."},"phone/question":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-question.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone question sheet presents one question and two options above the existing queue-while-pending composer, with Submit disabled until selection.","visual":"Top controls, question text, options, and composer fit the phone viewport without clipping or overlapping the answer choices."},"phone/settled":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-settled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The reloaded phone transcript keeps the answered yes completion and removes stale permission controls, leaving the normal composer.","visual":"The settled answer row is clear and fully visible; no controls overlap and the composer remains reachable."},"desktop/expired":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/acp-v2-notification-recovery--desktop-expired.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The withdrawn request is presented as a single inactive Expired row with no actionable controls or user rejection.","visual":"The Expired label is readable beside the warning icon; no buttons remain and the composer is enabled."},"phone/expired":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-implementation/captures/mobile-acp-v2-notification-recovery--phone-expired.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone expired permission appears as a single inactive Expired row with no answer buttons.","visual":"The Expired row is legible above the composer with no clipping or hidden primary action."}}},
{"id":"permission","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Fixed both new review blockers: failed or missing delivery-origin proof now fails closed before an agent-started form can open an unowned turn, and delivery-fence admission plus wait are cancellable and close-safe with late callbacks ignored.","observed":"TestWireWakePermission passed under -race count=3 in the required acpv2 run. TestWithDeliveryFenceBoundsBlockedAdmission, TestWithDeliveryFenceBoundsWaitingForCapture, close and late-callback tests passed under -race and TestDeliveryOrigin* proved timeout fail-closed behavior. The ordinary prompt control and malformed-update controls remained green.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-ordering-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-full-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-api-tests.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log":"1453f44900a7406695e7de14d31824aa0542b85b5611f031d955ee150d8dcaf6","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-ordering-race.log":"950337c4e67499b1d3feea648cd0a5b920d02623a227045a37383238b714d12b","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-full-tests.log":"71cb189dacdb7f149bb03e849313c413c8463a2868bc32cbcd8929592a18ce0f","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-api-tests.log":"43fa7d3b01f0ff99677aa9c5a0533c6a01f46a93c504e6b7f8727e2727ac9dbb"}},
{"id":"question","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Foreground prompt forms are marked turn-owned and stay unchanged, while non-ACP forms remain origin-optional. Agent-started forms require a committed delivery origin; unavailable origins return an error without publishing ask_user_question. Manager journal capture now runs off the sole update consumer with the fence deadline, and abandoned callbacks are no-ops.","observed":"TestCodexUserInputWakeFormRequiresCommittedDeliveryOrigin and TestCodexUserInputPreservesPromptAndNonACPWithoutDeliveryOrigin passed. TestWireWakeFailedOriginFormRecoversWithoutUnownedTurnActivity passed: the sole failed-origin form cancelled, one synthetic idle completion emitted, duplicate idle stayed inert, and a successor prompt completed. Bounded admission/wait, close, late-callback and manager DeliveryOrigin fence tests passed. Required targeted packages passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-ordering-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-api-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-process-tests.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-targeted.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log":"1453f44900a7406695e7de14d31824aa0542b85b5611f031d955ee150d8dcaf6","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-ordering-race.log":"950337c4e67499b1d3feea648cd0a5b920d02623a227045a37383238b714d12b","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-api-tests.log":"43fa7d3b01f0ff99677aa9c5a0533c6a01f46a93c504e6b7f8727e2727ac9dbb","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-process-tests.log":"289acebf50502a9a9c84016f3f83849f95ecb211ee842b76cae01fa4591efb73","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-targeted.log":"5c2a067c001af37e6c94b1d79b41a974f4ab2a5d2cd3baa5fb2f9433d74c2657"}},
{"id":"isolation","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Re-verified interaction isolation after replacing emitMu admission with a cancellable gate and adding fail-closed form-origin handling.","observed":"TestWireWakeIsolation passed under -race in the required count=3 run: sibling withdrawal, queued sends, explicit interrupt, late answers, replay/idle freshness, foreign and background boundaries, and child routing remained intact. Fence cancellation/close tests passed and the full acpv2 package passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-full-tests.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log":"1453f44900a7406695e7de14d31824aa0542b85b5611f031d955ee150d8dcaf6","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-full-tests.log":"71cb189dacdb7f149bb03e849313c413c8463a2868bc32cbcd8929592a18ce0f"}},
{"id":"settlement","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Preserved strict stream-and-sequence request-origin settlement and added safe idle recovery: a sole failed-origin form creates no clarification message or turn, its native idle drains a queued successor without advancing workflow, and no unowned turn remains.","observed":"TestWakeRequestSettlement and the new TestWakeFailedOriginFormRecoveryDrainsQueuedSuccessor and TestWakeFailedOriginFormDoesNotAdvanceWorkflowOnIdle passed under -race in go-orch-lifecycle-race.log. Untagged, foreign-stream, equal/older and delayed duplicate terminals still failed closed; queued successor dispatched once and workflow did not advance. Lint, docs validation, spec lint and diff-check passed.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-orch-lifecycle-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-ordering-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-lint.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/docs-validate.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/spec-lint.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-orch-lifecycle-race.log":"5e00263d4326118d5e7670f5dbd8f691768c5f540af32dd1cbe71846b7a7db69","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-ordering-race.log":"950337c4e67499b1d3feea648cd0a5b920d02623a227045a37383238b714d12b","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log":"1453f44900a7406695e7de14d31824aa0542b85b5611f031d955ee150d8dcaf6","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-lint.log":"c5ccd2241440bb61d1a0f79e1ab5ce4256ade06e1d3f4f276c3d0d4b93ff8420","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/docs-validate.log":"ae18d1a67dbdaa8f9eb63206ff67b8692e1f57de8c51bc27b60ee9e94aa53a9d","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/spec-lint.log":"24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"}},
{"id":"reconnect","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Re-verified surviving pending interactions and original deadlines with the revised fence gate and manager journal capture.","observed":"TestWakeReconnect passed under -race and in its dedicated run: pending permission and form identities, options and original permission deadline survived stream recovery without reset, replacement rejected obsolete replies, and form-only wake requests still dispatched with a committed origin.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-orch-lifecycle-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/wake-reconnect.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-orch-lifecycle-race.log":"5e00263d4326118d5e7670f5dbd8f691768c5f540af32dd1cbe71846b7a7db69","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/wake-reconnect.log":"6cfe62394fbec23f690a3a13e80e57b8ffd0e02a36d1e3f00772d8a4a595ab2d"}},
{"id":"timeout","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Re-verified timeout expiry, late-answer rejection, matching-action expiry and bounded fence deadlines after the origin and fence corrections.","observed":"TestWireWakeTimeout and TestWakeRequestSettlement passed under -race: only the permission was cancelled at the short adapter deadline, late approvals were rejected, the concurrent form stayed live and answerable, and only idle settled the turn. The new fence tests returned within deadline bounds under blocked admission and blocked capture.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-orch-lifecycle-race.log"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-acpv2-race.log":"1453f44900a7406695e7de14d31824aa0542b85b5611f031d955ee150d8dcaf6","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/go-orch-lifecycle-race.log":"5e00263d4326118d5e7670f5dbd8f691768c5f540af32dd1cbe71846b7a7db69"}},
{"id":"chat","attempt":3,"revision":"45d383a907 plus review correction changes","digest":"62320c424e9e340cdfa00b3de6c0497b1d713a07e0e63806dc842d2c127498fd","resolution":"Re-ran both ACP v2 notification recovery browser specs on the final working tree with refreshed captures. Hosted run 50535842012 was triaged again: all four PostgreSQL SSO jobs failed on the missing .github/scripts/sso_editor_clock_overlay.py during setup, with no .github diff and no ACP causation.","observed":"Fresh desktop Chromium and mobile-chrome runs passed both tests in each spec (2 passed each), covering the forced-failure control, wake permission/question/queue/expiry journeys, refreshed pending and settled captures, and reloaded state. Hosted SSO failures are unrelated workflow setup failures retained in triage.md.","evidence":["/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/e2e-desktop.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/e2e-mobile.log","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/triage.md"],"verdict":"pass","proof_environment":"Local host Go race/lint runners, Docker-mode Playwright Chromium desktop 1280x720 and mobile-chrome Pixel 5 runs, and host mock-agent trace reruns.","simulated_provider":"Mock claude-acp v2 agent with manual approval and controlled release/withdraw files.","review":{"desktop/permission":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-permission.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The existing approval card shows one pending Read action with only Deny and Approve choices; no new navigation or copy is added.","visual":"The warning icon, title, state label, and both controls are visible without clipping; the composer stays available below."},"desktop/question":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-question.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The existing clarification panel presents one question with two direct options and a guarded Submit action; no extra choice is required.","visual":"The question, helper text, options, and disabled Submit button align cleanly inside the panel; the queue-while-pending composer remains visible."},"desktop/settled":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-settled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Reloaded history shows the answered question and leaves only the normal composer action; stale wake controls are absent.","visual":"The answered yes row is legible, permission actions are gone, and the chat column and composer remain unclipped."},"phone/permission":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-permission.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone approval card keeps only Deny and Approve for the pending Read action, reusing the existing card.","visual":"Both buttons remain large and reachable inside the card; the title, state, and composer are readable without horizontal clipping."},"phone/question":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-question.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone question sheet presents one question and two options above the existing queue-while-pending composer, with Submit disabled until selection.","visual":"Top controls, question text, options, and composer fit the phone viewport without clipping or overlapping the answer choices."},"phone/settled":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-settled.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The reloaded phone transcript keeps the answered yes completion and removes stale permission controls, leaving the normal composer.","visual":"The settled answer row is clear and fully visible; no controls overlap and the composer remains reachable."},"desktop/expired":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-expired.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The withdrawn request is presented as a single inactive Expired row with no actionable controls or user rejection.","visual":"The Expired label is readable beside the warning icon; no buttons remain and the composer is enabled."},"phone/expired":{"capture":"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-expired.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone expired permission appears as a single inactive Expired row with no answer buttons.","visual":"The Expired row is legible above the composer with no clipping or hidden primary action."}},"sha256":{"/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/e2e-desktop.log":"4fd6f8eaa59da05aaf0d8fd71d1bdf9ca868a96098101afe48641757a11919c9","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/e2e-mobile.log":"e7c52d861bc0070f034484fddb0b914d4bcb3f903ad5affe3e79da8bb2dff307","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/triage.md":"cf83729bea9bbe5d7f5179dc9b45c632abab554addae97212318f4e97bbb214e","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-permission.png":"37f260fd41963cda263d959fa7e61dea6010771eae8a91cc5d446d1324b03d98","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-question.png":"bd9305b0e79372793e9981cd0f13ea6c38692f8491d6b92f9821e7a6cfa96ef8","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-settled.png":"7021bf3a16f5d116da2a9e59237f43bd75b7aca5f111e7f09ed59c7b2d22ffa7","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-permission.png":"ca8da10dbc863995ee4a42dc3ed961db384769fffef0668f8375288f7e0c0684","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-question.png":"5a314bf6651c52331a24c527ce83252aa25cd8dfc93bd391bbdee588de39a999","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-settled.png":"2ac65f82a90688fdf81edb0ce0270644bd075b965eb0107a1c9b3554df381894","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/acp-v2-notification-recovery--desktop-expired.png":"f4fc499ae37324ca05e8b1362279c984df8b132210ef90d5a24408fa71d1a435","/root/.cache/kdev-control/runs/20261219-acp-v2-wakeup-review-fixes-03/captures/mobile-acp-v2-notification-recovery--phone-expired.png":"c9f8a2d06e2b613f38b279fb8944c4511dfab332a33fffe1b1ac3de3271d26e1"}}
]
```
