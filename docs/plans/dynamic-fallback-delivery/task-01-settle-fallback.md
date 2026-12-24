---
id: "01-settle-fallback"
specification_version: 1
title: Settle failed turn and accepted message
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35
system_design:
  - ../../specs/agents/system-design/dynamic-agent-routing-02.md
---

# Task 01: Settle failed turn and accepted message

## Summary

Correct both outcomes of [the traced fallback](plan.md#technical-approach)
in one pass. Begin with the failing Go regressions listed in the plan.

## Scope

1. After stop and guarded reset, use the normal error marker on the failed
   predecessor before completion. Check ownership and preserve CI reconciliation.
   Verify the actual completion payload against the gateway predicate.
2. Keep the saved message ID from the handler through prompt capture, cold
   reconstruction and further automatic retries. Keep it separate from new
   dispatch keys. Bind acceptance to the exact initial prompt generation and
   startup attempt. Confirm on its first attributable provider output or effect
   while the turn is active; use successful terminal completion only when the
   prompt produced no output or effects. Dispatch alone, pre-output cancellation
   and rejection leave the row blocked.
3. Route blocked and delivered through the same task service method with
   session ID. Serialize both operations through publication, skip duplicate
   and stale writes, and preserve other metadata. Bound cleanup after caller
   cancellation. Verify the existing chat update and history paths.

Exclude changes to manual, Office, Send Now, pause policy and provider
classification. No new resume work is scheduled. Test deferred and cancelled
launches as negative controls.

## Acceptance conditions

- Only B's successful turn qualifies for a finished notification.
- The first attributable output or effect from the matching initial prompt
  clears its warning while the turn is active, live and after reload,
  regardless of failure callback ordering. A successful silent completion is
  the fallback. An ACP rejection or cancellation before output leaves the same
  row blocked.
- Clearing delivery does not settle the turn or send a finished notification.
- Stale attempts, duplicate callbacks, missing IDs and queued or foreign rows
  cannot change other messages or trigger another prompt.

## ASCII UI preview

### UI-01: Task chat after fallback

[Shared desktop and phone preview](plan.md#ascii-ui-preview) for
AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35. Verify the same scrolling user row.

```text
Pending:   You: Continue  [Delivery is blocked]
Accepted:  You: Continue
           Agent B: Working...
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/agent_delivery_submission.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_transient.go",
    "apps/backend/internal/orchestrator/event_handlers_transient_delivery_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_startup.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/initial_prompt_work_acceptance_test.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_interaction.go",
    "apps/backend/internal/orchestrator/executor/executor_start_ownership_test.go",
    "apps/backend/internal/orchestrator/dynamic_launch_test.go",
    "apps/backend/internal/orchestrator/dynamic_relaunch_messages_test.go",
    "apps/backend/internal/orchestrator/prompt_launch_fallback_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/gateway_git_association_test.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/handlers/message_handlers_resume_readiness_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/task/service/service_message_delivery_status_test.go",
    "apps/backend/internal/task/service/service_message_delivery_status_race_test.go",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/cmd/mock-agent/SCENARIOS.md",
    "apps/backend/cmd/mock-agent/main.go",
    "apps/backend/cmd/mock-agent/dynamic_fallback_delivery_test.go",
    "apps/web/components/task/chat/messages/chat-message.tsx",
    "apps/web/e2e/helpers/dynamic-unclassified-fallback.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/dynamic-fallback-delivery.ts",
    "apps/web/e2e/helpers/dynamic-fallback-delivery-scenario.ts",
    "apps/web/e2e/helpers/notifications-capture.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/session/dynamic-fallback-delivery.spec.ts",
    "apps/web/e2e/tests/session/mobile-dynamic-fallback-delivery.spec.ts",
    ".changelog/pr-6156.json"
  ],
  "scenarios": [
    {
      "id": "delivery-order", "owner": "01-settle-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35"],
      "risk": "high", "cadence": "early",
      "setup": "Two identical saved instructions, one blocked writer and separate initial-prompt dispatch and work-acceptance callbacks bound to exact generation and startup attempt",
      "action": "Run both write orders, overlapping writes and duplicate acceptance. Hold B after first output, verify the same row live and after reload before completion, then cancel a no-output prompt.",
      "expected": "The first attributable output or effect from the matching prompt ends blocked delivery while the turn stays active; a successful silent terminal completion is the fallback. Dispatch followed by cancellation or ACP rejection stays blocked; no stale blocked event, early finished notification, duplicate update or unrelated metadata loss occurs.",
      "check": "Go handler, service and orchestrator regressions below with independent history and event reads",
      "surfaces": []
    },
    {
      "id": "failed-turn", "owner": "01-settle-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34"],
      "setup": "Running task with an owned turn and a classified limit before output",
      "action": "Relaunch, inspect completion and finish the successor. Repeat with stale generation or failed stop.",
      "expected": "Only the failed predecessor has error_terminated. Only the successful successor qualifies. Stale or refused relaunch leaves the active turn alone.",
      "check": "Go relaunch and gateway tests below with stored turns and notification decision by ID",
      "surfaces": []
    },
    {
      "id": "fallback-chat", "owner": "01-settle-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34","AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.35"],
      "cadence": "focused",
      "setup": "Each accepted, held and rejected scenario gets an isolated profile A and candidate B. Confirm A is current before send, with turn-finished capture enabled.",
      "action": "Run accepted, held and rejected cases together per project. Hold B after first output and reload before completion. For rejection, capture B's actual prompt dispatch, distinct successor turn and ACP rejection, then reload both layouts.",
      "expected": "One original message, warning cleared while B is working and retained after B rejection and reload. The held turn has no early finished notification; rejected turns emit none.",
      "check": "Managed Playwright commands below, inspect UI-01, verify B's prompt trace and route, and compare both failed turn IDs and the same message ID with persisted history",
      "surfaces": ["desktop/blocked","desktop/accepted","desktop/reloaded","desktop/working-before-completion","desktop/working-reloaded-before-completion","desktop/rejected","desktop/rejected-reloaded","phone/blocked","phone/accepted","phone/reloaded","phone/working-before-completion","phone/working-reloaded-before-completion","phone/rejected","phone/rejected-reloaded"]
    }
  ]
}
```

## Verification

Run the named tests in [Tests](plan.md#tests) before and after the change.
Use a barrier to suspend the first status writer after read and contend with
acceptance. The highest risk is a stale final event even when storage looks
correct. Record ordered updates and fresh readback. Check no delivery at
launch, after cancellation or on a superseded callback. Clear the prompt
cache to exercise restart reconstruction. Check a third candidate receives
the same identity after two rejections.

For dynamic created-session recovery, inspect the real successor prompt with
and without `{{task_prompt}}`, and count the saved instruction exactly once.
Mark delivery on the first attributable output or effect from the exact
initial prompt; a successful silent terminal completion is the fallback.
Dispatch, pre-output cancellation and ACP rejection must leave the saved row
blocked.
For resumed direct prompts, capture the exact message ID in the retry cache
before the missing-runtime fallback. For status updates, assert no-deadline
callers receive a bound context and cancellation during admission or message
work returns without retaining the admission lease.

Use the dynamic fallback helper with an isolated candidate A for every
scenario and a candidate-specific mock failure. Assert A is current before
send and keep B independent of A's provider session counter. Hold B after its
first answer line and keep its terminal completion blocked until after the
live and reload checks. Arm the accepted successor notification wait before
releasing B; use a bounded negative window for rejection and the held turn.
Record turn IDs in the notification test sink, excluding fixture setup.
Capture both layouts at each named state, inspect wrapping, warning visibility
and accessibility, and compare the user row ID before and after reload. Save
evidence privately and record verdicts by scenario.

```bash
scripts/run-quiet backend-test -- go -C apps/backend test -race -trimpath -tags fts5 -count=1 -run 'Test(AutomaticRelaunch|DynamicRelaunch|RelaunchDynamicTaskAfterFailure|ErrorTerminatedTurnDoesNotNotify|SetUserMessageDeliveryStatus|ForwardMessageAsPrompt_|HandleDynamicFallbackDeliveryUsesCandidateModel|DynamicRelaunchCreatedSessionPreservesDirectPromptInWorkflowStep|DynamicRelaunchMarksSavedMessageDeliveredAfterPromptCompletion|InitialPromptCompletionCallback|InitialPromptWorkAcceptanceRequiresPromptAndStartupIdentity|InitialPromptWorkEvidenceRequiresProviderWork|TransientRetryPreservesSavedMessageThroughDynamicFallback|MockAvailableCommandsAdvertisesDynamicFallbackDelivery)$' ./internal/orchestrator ./internal/backendapp ./internal/task/service ./internal/task/handlers ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./cmd/mock-agent
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium e2e/tests/session/dynamic-fallback-delivery.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/session/mobile-dynamic-fallback-delivery.spec.ts
git diff --check
```

## Files likely touched

The scenario inputs name the implementation, fixture and test paths. Keep
the gateway and chat renderer as unchanged consumers. Update inputs if
other fixture files are needed.

## Dependencies

None.

## Risks

The status write may fail after acceptance. Log that error without
replaying the instruction. A launch result alone cannot prove acceptance.

## Parallelism

Sequential.

## Inputs

[Routing requirements](../../specs/agents/requirements/dynamic-agent-routing.md)
and [automatic fallback design](../../specs/agents/system-design/dynamic-agent-routing-02.md#automatic-fallback-before-the-first-result).
Reuse the created-session attempt fixture and message service event assertions.

## Results


```json
[
  {
    "id": "delivery-order",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24 + dirty task inputs",
    "digest": "1513f9bbb97f7669a2e7a8328e80b2a4f472638628bf55b8f75a1a5a7dfb25d0",
    "observed": "The blocked and delivered writers serialize through publication. Both write orders converge on delivered, duplicate acceptance is a no-op, stale blocked state cannot overwrite accepted state, and unrelated metadata remains intact. The saved row ID survives cache and cold reconstruction; no prompt is marked delivered before accepted launch callback. The race-enabled backend command passed across the affected service, handler, orchestrator and gateway packages.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/backend-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json": "1a4203b51bd15a7cda1772cbf78d9ff48a2a6d41ae724e592b837e32f2c50d86",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/backend-race.log": "70a7601bae956b7d7742483963a0d8f9703ce082a6824e7e784c093bb6d33780"
    },
    "verdict": "pass"
  },
  {
    "id": "failed-turn",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24 + dirty task inputs",
    "digest": "1513f9bbb97f7669a2e7a8328e80b2a4f472638628bf55b8f75a1a5a7dfb25d0",
    "observed": "The owned predecessor turn completes with error_terminated after guarded teardown and reset; a stale generation or refused stop does not settle a replacement turn. The gateway notification predicate rejects that predecessor, while the accepted successor is the sole qualifying turn. Race-enabled named orchestrator and gateway regressions passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/backend-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json": "1a4203b51bd15a7cda1772cbf78d9ff48a2a6d41ae724e592b837e32f2c50d86",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/backend-race.log": "70a7601bae956b7d7742483963a0d8f9703ce082a6824e7e784c093bb6d33780"
    },
    "verdict": "pass"
  },
  {
    "id": "fallback-chat",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24 + dirty task inputs",
    "digest": "1513f9bbb97f7669a2e7a8328e80b2a4f472638628bf55b8f75a1a5a7dfb25d0",
    "observed": "Managed production-build Playwright runs passed 2 Chromium and 2 mobile-chrome tests. Both accepted paths retain exactly one original saved message ID, clear its warning only after successor prompt acceptance, render the successor reply, and keep the delivered state after reload. Both rejected paths retain blocked status and the original ID, settle the predecessor with error_terminated, reach action_required, emit no turn-finished notification, and preserve the warning after reload. Initial attempts exposed composed-prompt matching, missing notification capture, combined-task page state and a candidate initialization fixture; each is retained with its resolution in summary.json and the private logs. Desktop and phone captures were inspected at blocked, accepted and reloaded states; rejected and rejected-reloaded captures were also inspected. The UI has no clipping or obstruction, and each required state is clear without added user steps. Proof environment is local_simulated with a simulated provider.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/managed-desktop.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/managed-mobile.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-composed-prompt.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-notification-capture.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-combined-rejected-path.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-rejected-initialize-fixture.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json": "1a4203b51bd15a7cda1772cbf78d9ff48a2a6d41ae724e592b837e32f2c50d86",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/managed-desktop.log": "4b67c5ad0fb8488a301b204369db2d0e0b544be9adec8f0bc6fd8b3ae63c58ae",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/managed-mobile.log": "faf20c8c735c256f041d50c067eb7d36a45e2a9500a98574f8e1dffef16f2482",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-composed-prompt.log": "20ca76d54a5b229917ade4143202819353d7e280d3309c4e44af5b02b477a177",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-notification-capture.log": "d0ce73cbcf286d71d971f338e7a4c0cbcaf7e23bee01c0983344e1b11582cb09",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-combined-rejected-path.log": "37fed707092eaf6567efb35ed6e77491b7d692af3e17996249e9ac78b653596a",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/failed-rejected-initialize-fixture.log": "e6735a2ab3df6fcde4e3ec0fcbcdfebc642e7fd0213be612b598b12c39109fd7",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png": "9ca7ee6d316429337eda77bc2d67a1d1348d32e0646291f0c5bc50017e91f72c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png": "6e52483f7aeead52099147b9a6c1f7b23c7f2ece6ff4a7cee5c84b7d6d8fcefe",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png": "f00c59cd0051465182a75553cb2a15347eb05cbb007c26f7790ca6503a4ac087",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png": "a01336306623e633ab21289d91cdad44292a7d6649df1aed65ef0324a4613d9c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png": "f0182d84955ae735f2bf7da9e79cba603df4eb2cb2f74ad3a6157ee7a5b0249d",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png": "8c1e48546a8c033d0366b48843690debfc02cea7a4bbb6e3116f467f228187c8",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png": "c94e7afca01e1e54d01b15caeb74ec7b5f38648b4da202411c4886e912c49c5e",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png": "83347e13193655794f8dcd47cbe5b4ae6fb1d3905c36b8804abc0c16c90a02ec",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png": "43b6fd78e7911f49cefc0a05b69f682913c63ef6e98a0a0a0d2bbddbe9b135f6",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png": "1c3a5342cabfe684fffecbc25b6d89ca067eab97220001a0032cbefacee226a0"
    },
    "verdict": "pass"
  },
  {
    "id": "delivery-order",
    "attempt": 2,
    "revision": "0e2cb354ddabe7c052234de0cff4333c15a32115",
    "digest": "8501d4ce112479c6b49d7690183986b1f06264090c137c511576ee2fb9b03a5e",
    "observed": "The race-enabled backend check passed on the final committed head across the orchestrator, gateway, task service, task handlers and mock-agent packages. It covers both write orders, duplicate acceptance, stale blocked state, independent history reads and preservation of unrelated metadata.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.YXHmGnvr.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.YXHmGnvr.log": "54b9e1fdb934038e63f663313b702f75dfa40bf21edc395467b910a75fc6131c"
    },
    "verdict": "pass",
    "resolution": "The E2E helper-only follow-up invalidated the shared work-order receipt. The named race suite was rerun on this final head; no backend behavior or test inputs changed after that run."
  },
  {
    "id": "failed-turn",
    "attempt": 2,
    "revision": "0e2cb354ddabe7c052234de0cff4333c15a32115",
    "digest": "8501d4ce112479c6b49d7690183986b1f06264090c137c511576ee2fb9b03a5e",
    "observed": "The race-enabled backend check passed on the final committed head. The owned predecessor is error-terminated after guarded teardown, stale/refused relaunch leaves a replacement turn untouched, and only the accepted successor qualifies for a finished notification.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.YXHmGnvr.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.YXHmGnvr.log": "54b9e1fdb934038e63f663313b702f75dfa40bf21edc395467b910a75fc6131c"
    },
    "verdict": "pass",
    "resolution": "The E2E helper-only follow-up invalidated the shared work-order receipt. The named race suite was rerun on this final head; no backend behavior or test inputs changed after that run."
  },
  {
    "id": "fallback-chat",
    "attempt": 2,
    "revision": "0e2cb354ddabe7c052234de0cff4333c15a32115",
    "digest": "8501d4ce112479c6b49d7690183986b1f06264090c137c511576ee2fb9b03a5e",
    "observed": "Managed production-build Playwright passed 2 Chromium and 2 mobile-chrome tests on the final committed head. Accepted paths keep the original message ID, clear the blocked warning only after acceptance, show the successor reply and retain delivered state after reload. Rejected paths stay blocked, settle the predecessor with error_terminated, reach action_required, emit no completion event for the blocked turn and retain the warning after reload. An intermediate refresh passed acceptance but failed rejection because it counted a delayed fixture-turn frame; the final assertions exclude baseline turn IDs while still checking the blocked turn itself. Desktop and phone screenshots were inspected; the UI has no clipping or obstruction.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.DtRr3PsN.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.ZQXmYOF0.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.mOS7bSuT.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json": "1a4203b51bd15a7cda1772cbf78d9ff48a2a6d41ae724e592b837e32f2c50d86",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.DtRr3PsN.log": "1e79106e0231b46bc0c3b09ff31de0c3753b3c50cda06b8cc74332c7744b17b1",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.ZQXmYOF0.log": "6271de119d7bd7ac8be92de9d602f476f063be2f3be1db817ea36e7e76ef3938",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.mOS7bSuT.log": "0da5c116bc0200951730215c4a7c462c8cbb4dabe6c66aa32511efaa0e13ea3c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png": "9ca7ee6d316429337eda77bc2d67a1d1348d32e0646291f0c5bc50017e91f72c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png": "6e52483f7aeead52099147b9a6c1f7b23c7f2ece6ff4a7cee5c84b7d6d8fcefe",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png": "f00c59cd0051465182a75553cb2a15347eb05cbb007c26f7790ca6503a4ac087",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png": "a01336306623e633ab21289d91cdad44292a7d6649df1aed65ef0324a4613d9c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png": "f0182d84955ae735f2bf7da9e79cba603df4eb2cb2f74ad3a6157ee7a5b0249d",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png": "8c1e48546a8c033d0366b48843690debfc02cea7a4bbb6e3116f467f228187c8",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png": "c94e7afca01e1e54d01b15caeb74ec7b5f38648b4da202411c4886e912c49c5e",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png": "83347e13193655794f8dcd47cbe5b4ae6fb1d3905c36b8804abc0c16c90a02ec",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png": "43b6fd78e7911f49cefc0a05b69f682913c63ef6e98a0a0a0d2bbddbe9b135f6",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png": "1c3a5342cabfe684fffecbc25b6d89ca067eab97220001a0032cbefacee226a0"
    },
    "verdict": "pass",
    "resolution": "The first post-hook refresh failed because a delayed notification for a pre-send setup turn arrived after the capture array was cleared. The test now compares only post-baseline turn IDs and explicitly rejects a notification for the blocked turn. Both browser projects then passed on this head."
  },
  {
    "id": "delivery-order",
    "attempt": 3,
    "revision": "0d4c273e4f7c79e79fc9bc44438fee9d3eb54ed4",
    "digest": "e38ab07da94d2c46c07c1a8863a0f232049ad280ecfeea9e56225461a487ff50",
    "observed": "The race-enabled backend check passed on the release-highlight candidate across the orchestrator, gateway, task service, task handlers and mock-agent packages. Both write orders converge on delivered, duplicate acceptance is a no-op, stale blocked state cannot overwrite accepted state, and unrelated metadata remains intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log": "331a10ea845f3cd44b62532d8434e5a36ec6e2d849a79482f2fb772b31847e64"
    },
    "verdict": "pass",
    "resolution": "The release entry and its declared plan input changed the order digest. The named race suite was rerun on this candidate and passed."
  },
  {
    "id": "failed-turn",
    "attempt": 3,
    "revision": "0d4c273e4f7c79e79fc9bc44438fee9d3eb54ed4",
    "digest": "e38ab07da94d2c46c07c1a8863a0f232049ad280ecfeea9e56225461a487ff50",
    "observed": "The race-enabled backend check passed on the release-highlight candidate. The owned predecessor is error-terminated after guarded teardown; stale/refused relaunch leaves a replacement turn untouched, and only the accepted successor qualifies for a finished notification.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log": "331a10ea845f3cd44b62532d8434e5a36ec6e2d849a79482f2fb772b31847e64"
    },
    "verdict": "pass",
    "resolution": "The release entry and its declared plan input changed the order digest. The named race suite was rerun on this candidate and passed."
  },
  {
    "id": "fallback-chat",
    "attempt": 3,
    "revision": "0d4c273e4f7c79e79fc9bc44438fee9d3eb54ed4",
    "digest": "e38ab07da94d2c46c07c1a8863a0f232049ad280ecfeea9e56225461a487ff50",
    "observed": "The managed production-build Playwright runs passed 2 Chromium and 2 mobile-chrome tests on the release-highlight candidate. Accepted paths keep the original message ID, clear the blocked warning only after acceptance, show the successor reply and retain delivered state after reload. Rejected paths stay blocked, settle the predecessor with error_terminated, reach action_required, emit no completion event for the blocked turn and retain the warning after reload. The screenshots retain the earlier desktop and phone visual review; UI source was unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.NfqygeB8.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.jQhe7xXq.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json": "1a4203b51bd15a7cda1772cbf78d9ff48a2a6d41ae724e592b837e32f2c50d86",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.NfqygeB8.log": "c2c8685416d7576cffbe915ae9fd8ddc93f010a621f62e7c2f0f3bc018277415",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.jQhe7xXq.log": "0894e0758697addb4768c02906e73af82e569c1220c39da247e47ead84aca5ce",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png": "9ca7ee6d316429337eda77bc2d67a1d1348d32e0646291f0c5bc50017e91f72c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png": "6e52483f7aeead52099147b9a6c1f7b23c7f2ece6ff4a7cee5c84b7d6d8fcefe",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png": "f00c59cd0051465182a75553cb2a15347eb05cbb007c26f7790ca6503a4ac087",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png": "a01336306623e633ab21289d91cdad44292a7d6649df1aed65ef0324a4613d9c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png": "f0182d84955ae735f2bf7da9e79cba603df4eb2cb2f74ad3a6157ee7a5b0249d",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png": "8c1e48546a8c033d0366b48843690debfc02cea7a4bbb6e3116f467f228187c8",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png": "c94e7afca01e1e54d01b15caeb74ec7b5f38648b4da202411c4886e912c49c5e",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png": "83347e13193655794f8dcd47cbe5b4ae6fb1d3905c36b8804abc0c16c90a02ec",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png": "43b6fd78e7911f49cefc0a05b69f682913c63ef6e98a0a0a0d2bbddbe9b135f6",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png": "1c3a5342cabfe684fffecbc25b6d89ca067eab97220001a0032cbefacee226a0"
    },
    "verdict": "pass",
    "resolution": "The release entry and its declared plan input changed the order digest. Both managed browser projects were rerun with the current source builds; all four tests passed."
  },
  {
    "id": "delivery-order",
    "attempt": 4,
    "revision": "932da27b507022fc9a2a1595d29cde311dd29631 + review repairs",
    "digest": "62f7bae14e082d87c35561602ba8ae483ebeaf656cb85d6ea6017054019a2869",
    "observed": "Race-enabled review regressions passed. The real created-session successor prompt keeps the saved instruction exactly once with and without {{task_prompt}}. Resume recovery caches the persisted message ID and dynamic fallback selects the same ID. Delivery status admission and read work are bounded for no-deadline callers; cancellation while waiting or working returns and releases admission. The existing blocked/delivered race regression remains green.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-race.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log": "331a10ea845f3cd44b62532d8434e5a36ec6e2d849a79482f2fb772b31847e64",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-race.log": "880ec466c9dce8fa73c572cc9bb2ca8f644e6b6bd47e9b6cfb83117af0227c56",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Review findings 5040160866, 5040160872, and 5040198620 are covered by the new prompt, resume-cache, and bounded cancellation regressions. The grouped race-enabled backend selection passed and changed-file Go lint reported zero issues."
  },
  {
    "id": "failed-turn",
    "attempt": 4,
    "revision": "932da27b507022fc9a2a1595d29cde311dd29631 + review repairs",
    "digest": "62f7bae14e082d87c35561602ba8ae483ebeaf656cb85d6ea6017054019a2869",
    "observed": "The updated candidate passes the existing automatic-relaunch, dynamic-relaunch, failed-turn and notification predicate regressions in the race-enabled backend selection. The review repair changes only successor prompt composition and preserves the existing predecessor settlement behavior.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-race.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.backend-test.EyosJYiH.log": "331a10ea845f3cd44b62532d8434e5a36ec6e2d849a79482f2fb772b31847e64",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-race.log": "880ec466c9dce8fa73c572cc9bb2ca8f644e6b6bd47e9b6cfb83117af0227c56",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Reused the current race-enabled selection for existing failed-turn and notification regressions; the review repair did not alter predecessor settlement."
  },
  {
    "id": "fallback-chat",
    "attempt": 4,
    "revision": "932da27b507022fc9a2a1595d29cde311dd29631 + review repairs",
    "digest": "62f7bae14e082d87c35561602ba8ae483ebeaf656cb85d6ea6017054019a2869",
    "observed": "The backend successor-prompt regression passes against the review repair, including exact-once saved-instruction composition for both workflow template forms. The earlier managed Chromium and mobile-chrome E2E proof and inspected captures remain valid because chat rendering was unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.NfqygeB8.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.jQhe7xXq.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-race.log",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/summary.json": "1a4203b51bd15a7cda1772cbf78d9ff48a2a6d41ae724e592b837e32f2c50d86",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.NfqygeB8.log": "c2c8685416d7576cffbe915ae9fd8ddc93f010a621f62e7c2f0f3bc018277415",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/kandev-run.e2e.jQhe7xXq.log": "0894e0758697addb4768c02906e73af82e569c1220c39da247e47ead84aca5ce",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png": "9ca7ee6d316429337eda77bc2d67a1d1348d32e0646291f0c5bc50017e91f72c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png": "6e52483f7aeead52099147b9a6c1f7b23c7f2ece6ff4a7cee5c84b7d6d8fcefe",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png": "f00c59cd0051465182a75553cb2a15347eb05cbb007c26f7790ca6503a4ac087",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png": "a01336306623e633ab21289d91cdad44292a7d6649df1aed65ef0324a4613d9c",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png": "f0182d84955ae735f2bf7da9e79cba603df4eb2cb2f74ad3a6157ee7a5b0249d",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png": "8c1e48546a8c033d0366b48843690debfc02cea7a4bbb6e3116f467f228187c8",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected.png": "c94e7afca01e1e54d01b15caeb74ec7b5f38648b4da202411c4886e912c49c5e",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-rejected-reloaded.png": "83347e13193655794f8dcd47cbe5b4ae6fb1d3905c36b8804abc0c16c90a02ec",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected.png": "43b6fd78e7911f49cefc0a05b69f682913c63ef6e98a0a0a0d2bbddbe9b135f6",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-rejected-reloaded.png": "1c3a5342cabfe684fffecbc25b6d89ca067eab97220001a0032cbefacee226a0",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-race.log": "880ec466c9dce8fa73c572cc9bb2ca8f644e6b6bd47e9b6cfb83117af0227c56",
      "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-24/review-fix-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Reused the existing desktop and phone E2E captures because no UI source changed. The new backend successor-prompt regression closes the created-session composition gap found in Review."
  },
  {
    "id": "delivery-order",
    "attempt": 5,
    "revision": "5cc6b233c2d85cdf89f5d572a3252a3b1e924643 + dirty review candidate",
    "digest": "c6cc39d5d6947c668c5af76235d4bc50734a7fc443eefe1fd94e5d50d014b036",
    "observed": "The race-enabled backend selection passed across orchestrator, backendapp, task service, task handlers and mock-agent; lifecycle and executor compiled. Dispatch acknowledgment leaves the blocked row unchanged, and the separate successful initial-prompt completion callback marks only the matching saved row delivered. Changed-file Go lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/summary.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.backend-test.1Aga6DHV.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.backend-lint.wDxnDfT1.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/docs-validation.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/specs-validation.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/summary.json": "8391e2b215d8d5b011bd9538c81f674837717e2ddbbc404b32a9920a1f2ad1f3",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.backend-test.1Aga6DHV.log": "3d171ec25278f93377dfffaa5cb8b3e98c71d789a3898bf555ab08fa2354c273",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.backend-lint.wDxnDfT1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/docs-validation.log": "3750873ab5828c1dac88d8abb662b998b9ec864704334d15703f7c64d5e64914",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/specs-validation.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "The Review repair adds a separate successful prompt-completion boundary. Refreshed race tests and lint passed with the lifecycle and executor callback path included in the declared inputs."
  },
  {
    "id": "failed-turn",
    "attempt": 5,
    "revision": "5cc6b233c2d85cdf89f5d572a3252a3b1e924643 + dirty review candidate",
    "digest": "c6cc39d5d6947c668c5af76235d4bc50734a7fc443eefe1fd94e5d50d014b036",
    "observed": "The race-enabled backend selection passed. Desktop and phone rejection evidence records distinct error-terminated predecessor and successor turns, a B prompt trace, action_required recovery, and zero finished notifications.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/summary.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.backend-test.1Aga6DHV.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.QiSSfyfR.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.W8xskxTs.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected-turn-evidence.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected-turn-evidence.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/summary.json": "8391e2b215d8d5b011bd9538c81f674837717e2ddbbc404b32a9920a1f2ad1f3",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.backend-test.1Aga6DHV.log": "3d171ec25278f93377dfffaa5cb8b3e98c71d789a3898bf555ab08fa2354c273",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.QiSSfyfR.log": "78590178433238d92842578f463311ea6f7a28a15754248f33c85db209939c4c",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.W8xskxTs.log": "202f37bb645ce2ab6c4de1df78b8fa17e0e35ade7bac1f2bee152dbe4582e7d7",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected-turn-evidence.json": "27143beaee3d2d126f6bb85352b201c12b3f4e6e61e83d35bf8ee0c49791d5bb",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected-turn-evidence.json": "8a068652da251459a8cd8e0599889b51dc3e0a5cbc82dd1f13b4467c9d8287c4"
    },
    "verdict": "pass",
    "resolution": "The new rejection case observes a real B prompt and a separate failed successor turn on both layouts; refreshed backend notification regressions passed."
  },
  {
    "id": "fallback-chat",
    "attempt": 5,
    "revision": "5cc6b233c2d85cdf89f5d572a3252a3b1e924643 + dirty review candidate",
    "digest": "c6cc39d5d6947c668c5af76235d4bc50734a7fc443eefe1fd94e5d50d014b036",
    "observed": "The final managed desktop and phone runs each passed both accepted and rejected cases. Each scenario uses an isolated A, verifies A before send, observes B receive one prompt and reach action_required on rejection, and records two distinct error-terminated turns with no finish notifications. The original message ID matches the stored ID after reload, the user row count remains one, and the blocked badge is visible after reload on both layouts. The accepted paths clear delivery state and retain it after reload. Captures for all ten states were inspected; the warning, message, recovery actions and composer remain readable without clipping or obstruction. The provider is a local simulated mock agent.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/summary.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.QiSSfyfR.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.W8xskxTs.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected-turn-evidence.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected-turn-evidence.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/summary.json": "8391e2b215d8d5b011bd9538c81f674837717e2ddbbc404b32a9920a1f2ad1f3",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.QiSSfyfR.log": "78590178433238d92842578f463311ea6f7a28a15754248f33c85db209939c4c",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/kandev-run.e2e.W8xskxTs.log": "202f37bb645ce2ab6c4de1df78b8fa17e0e35ade7bac1f2bee152dbe4582e7d7",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected-turn-evidence.json": "27143beaee3d2d126f6bb85352b201c12b3f4e6e61e83d35bf8ee0c49791d5bb",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected-turn-evidence.json": "8a068652da251459a8cd8e0599889b51dc3e0a5cbc82dd1f13b4467c9d8287c4"
    },
    "verdict": "pass",
    "resolution": "Review reproduced a false positive because the accepted case opened the shared seed profile circuit and the rejected case started at B. Each scenario now gets a fresh isolated A and asserts it before send; the evidence files record the A→B profile IDs, B prompt dispatch, distinct failed turns, zero notifications and the same blocked row ID after reload."
  },
  {
    "id": "delivery-order",
    "attempt": 6,
    "revision": "5cc6b233c2d85cdf89f5d572a3252a3b1e924643 + dirty review candidate",
    "digest": "fcb71f7dcd2d16ce5643bfc44280e82440edd4931bab94840c504eeea9b029d7",
    "observed": "The race-enabled backend selection passed. Transient retry preserves the exact saved message ID through dynamic fallback and successful prompt completion; the mock-agent command spelling regression passed. Changed-file Go lint reported 0 issues; format, documentation, specification, E2E sleep and diff checks passed. Old-head CI has a failed SSO PostgreSQL recovery job and a failed Backend Tests (4/4) job. The latter workflow is queued for a rerun and GitHub has not exposed its logs; current-head CI remains pending.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/summary.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/backend-race.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/old-head-sso-failure.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/old-head-backend-status.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/old-head-backend-log-unavailable.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/summary.json": "adf4799e496037d282eb7af51c2322892f8f0e43bc8b78883e15f43242def698",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/backend-race.log": "63ff3be1dab01dc286f89ede81154da2e3f966daf2f161c819ec521d6c6d19f4",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/old-head-sso-failure.log": "a208a3a682b774d2907716ff54ca336eca57847708ff68e214a0c99c67a2b195",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/old-head-backend-status.json": "5f7561bff0bb0775859e6ebffa0c657fe112a7941bdb6a9dae30803a6bbaa879",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/old-head-backend-log-unavailable.log": "f40746dd0521addb5f18792d24cd2b3495bf8e078d6539ac9939b8b72fe77037"
    },
    "verdict": "pass",
    "resolution": "The new transient retry regression reaches the real successor completion callback with the saved delivery ID, then verifies that same row becomes delivered."
  },
  {
    "id": "failed-turn",
    "attempt": 6,
    "revision": "5cc6b233c2d85cdf89f5d572a3252a3b1e924643 + dirty review candidate",
    "digest": "fcb71f7dcd2d16ce5643bfc44280e82440edd4931bab94840c504eeea9b029d7",
    "observed": "The desktop and phone E2E runs passed both accepted and rejected cases. Rejection records the actual B prompt, a distinct error-terminated successor turn, action_required recovery and no finished notifications; both layouts retain the saved blocked row after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/summary.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/desktop-e2e.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/mobile-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/summary.json": "adf4799e496037d282eb7af51c2322892f8f0e43bc8b78883e15f43242def698",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/desktop-e2e.log": "7c790527b3175358538f018ef086a52bc73365405dafdd78f427df76604c9f66",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/mobile-e2e.log": "9a9aa737fc89719fb5c9fa8272acd95ba0cc8b2c660de5143ebc5580afc9d2e8"
    },
    "verdict": "pass",
    "resolution": "The rejection regression now proves a real failed successor turn and notification suppression on both layouts."
  },
  {
    "id": "fallback-chat",
    "attempt": 6,
    "revision": "5cc6b233c2d85cdf89f5d572a3252a3b1e924643 + dirty review candidate",
    "digest": "fcb71f7dcd2d16ce5643bfc44280e82440edd4931bab94840c504eeea9b029d7",
    "observed": "Accepted and rejected scenarios passed together in Chromium and mobile-chrome. Each receives an isolated A, verifies A before send and observes B's real prompt. Accepted delivery waits for the successor notification before release; rejection uses a bounded negative window, retains the same message ID and blocked badge after reload, and has no finished notification. UI source did not change; the previously inspected captures remain applicable.",
    "evidence": [
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/summary.json",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/desktop-e2e.log",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/mobile-e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/summary.json": "adf4799e496037d282eb7af51c2322892f8f0e43bc8b78883e15f43242def698",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/desktop-e2e.log": "7c790527b3175358538f018ef086a52bc73365405dafdd78f427df76604c9f66",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair3/final/mobile-e2e.log": "9a9aa737fc89719fb5c9fa8272acd95ba0cc8b2c660de5143ebc5580afc9d2e8"
    },
    "verdict": "pass",
    "resolution": "The scenario runner gives every test its own isolated first candidate, asserts A before send, and verifies the successor dispatch and persisted row after reload. Reused the inspected captures because the changed code affects test setup and assertions, not product UI rendering."
  },
  {
    "id": "delivery-order",
    "attempt": 7,
    "revision": "34ad09ef4437838014fd572f4372a7b4213c59be + active-acceptance repair candidate",
    "digest": "4290c968355a6cf3d93e09e8371053a7b523ef5169171b507835e9de4f26bd0a",
    "observed": "The exact lifecycle boundary overlay accepts after first assistant output while the turn remains open. A pre-output cancelled stop does not accept. Silent successful completion and prompt/startup identity regressions pass alongside the cross-package race selection.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/summary.json",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/backend-race-regressions.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/lifecycle-boundary.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/backend-race-regressions.log": "c1aca7776853d8e6a10c868feb06c67a660295d7bb105ab4c370f2e9c8787645",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop-e2e.log": "4347794b3cde404d22ae36eea144ef1e0198aa8205902a1cd8f16d807a1c6281",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/lifecycle-boundary.log": "1a87816ddac8c20312a734ee787238cc742e2a044464ead4dc56bce83a67f352",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile-e2e.log": "70daf48442873966e71732dc284da2c8662aa087270375e3422dcbbea2310db9",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/summary.json": "13771be4446d5c5199f3ed7a227dd365e02267003ec135a9ed09458ddc3bbbf9"
    },
    "verdict": "pass",
    "resolution": "The Review repair moved delivery acceptance to the first attributable output or effect from the exact initial prompt and retained successful silent completion as the fallback."
  },
  {
    "id": "failed-turn",
    "attempt": 7,
    "revision": "34ad09ef4437838014fd572f4372a7b4213c59be + active-acceptance repair candidate",
    "digest": "4290c968355a6cf3d93e09e8371053a7b523ef5169171b507835e9de4f26bd0a",
    "observed": "The race-enabled backend selection and both browser projects pass. Rejected fallback cases observe B prompt dispatch, a distinct failed successor turn and action_required recovery; the same row remains blocked after reload and no finished notification fires.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/summary.json",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/backend-race-regressions.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/backend-race-regressions.log": "c1aca7776853d8e6a10c868feb06c67a660295d7bb105ab4c370f2e9c8787645",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop-e2e.log": "4347794b3cde404d22ae36eea144ef1e0198aa8205902a1cd8f16d807a1c6281",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile-e2e.log": "70daf48442873966e71732dc284da2c8662aa087270375e3422dcbbea2310db9",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/summary.json": "13771be4446d5c5199f3ed7a227dd365e02267003ec135a9ed09458ddc3bbbf9"
    },
    "verdict": "pass",
    "resolution": "The held scenario was added without changing rejection ownership: each case starts on its isolated candidate A and verifies the rejected B successor."
  },
  {
    "id": "fallback-chat",
    "attempt": 7,
    "revision": "34ad09ef4437838014fd572f4372a7b4213c59be + active-acceptance repair candidate",
    "digest": "4290c968355a6cf3d93e09e8371053a7b523ef5169171b507835e9de4f26bd0a",
    "observed": "Managed Chromium and mobile-chrome each pass accepted, held and rejected journeys. The held successor emits output but remains open; the same saved row is delivered live and after reload, and no turn-finished notification appears until the prompt is released. Rejection preserves the blocked row and emits no finish notification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/summary.json",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/backend-race-regressions.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/lifecycle-boundary.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/backend-race-regressions.log": "c1aca7776853d8e6a10c868feb06c67a660295d7bb105ab4c370f2e9c8787645",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop-e2e.log": "4347794b3cde404d22ae36eea144ef1e0198aa8205902a1cd8f16d807a1c6281",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop/desktop-working-before-completion.png": "4d73e2ed177ea0d89f029773a082fe699370020d142725469dc225e0558ad106",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop/desktop-working-reloaded-before-completion.png": "ef62705d99f990217c3d79ddfaea012649ddc9b13512fbde4ff6697d5896455b",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/lifecycle-boundary.log": "1a87816ddac8c20312a734ee787238cc742e2a044464ead4dc56bce83a67f352",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile-e2e.log": "70daf48442873966e71732dc284da2c8662aa087270375e3422dcbbea2310db9",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile/phone-working-before-completion.png": "14d076cd419a5ccf97381383787186172705b07368f863c5f10e2cc0c74cf433",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile/phone-working-reloaded-before-completion.png": "1196cd611458fbf33940be62e8abd4b574fc3c632ba266c29d58cb70406478df",
      "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/summary.json": "13771be4446d5c5199f3ed7a227dd365e02267003ec135a9ed09458ddc3bbbf9",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-accepted.png": "d7231fc519463bdadbf5a0a29c740d4a38f967a1fc81a57be005a612bf9e6e87",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-blocked.png": "5a78d322b0b3f4f75fe477a50fa485a1f7125c45de6720b9ff09a89556564226",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected-reloaded.png": "593ce115eb756513737a4c6ce28aeeb622c024172ba9005978f74bec241f5d14",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected.png": "2a78bc300a5fe6682faa68d663095270544af8bb9c0d72e5beb557a3869e50ba",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-reloaded.png": "0154160375382b90704c7f3c64c87baebd11ae753c6b84e2de3e7457b0ee27bb",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-accepted.png": "62e53bfc729acdc5ff0caf649f0906f534c70cb691512029915eab72f1f8cec5",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-blocked.png": "f03444d4602683e5cb2d4ade9f444963b40d32f0f6d170174344f712b6d5bfa3",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected-reloaded.png": "6bd2193b0d31da8c5a388bdc66664e40ff2c9dc11562f1509e68e1a616689e31",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected.png": "eef22c58cbed924113c7aaebf3df2cf3ed33633d307efc4cfb70225405aa2683",
      "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-reloaded.png": "2dcff669bcf2fd46223efa9275b11a197df44d35dce78a87fa80a7e2e2960b42"
    },
    "verdict": "pass",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original row is visibly blocked while recovery is pending.",
        "visual_verdict": "pass",
        "visual": "The badge and message are readable without clipping."
      },
      "desktop/accepted": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The successor response confirms delivery without a second send.",
        "visual_verdict": "pass",
        "visual": "The delivered row, response and composer remain clear."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload retains the delivered state and reply.",
        "visual_verdict": "pass",
        "visual": "The transcript remains readable after reload."
      },
      "desktop/rejected": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked row and recovery choices explain the current state.",
        "visual_verdict": "pass",
        "visual": "The warning and message remain legible above the recovery panel."
      },
      "desktop/rejected-reloaded": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/desktop-rejected-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same blocked row remains after reload.",
        "visual_verdict": "pass",
        "visual": "The warning, row and recovery state remain readable."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved row and blocked warning are visible while recovery is pending.",
        "visual_verdict": "pass",
        "visual": "The warning and message fit the phone width; the composer remains reachable."
      },
      "phone/accepted": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The successor response confirms delivery without another send.",
        "visual_verdict": "pass",
        "visual": "The reply and composer fit the phone layout."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delivered state persists after reload.",
        "visual_verdict": "pass",
        "visual": "The same message and reply remain readable."
      },
      "phone/rejected": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked message and recovery actions are visible together.",
        "visual_verdict": "pass",
        "visual": "The recovery panel and saved row are readable at phone width."
      },
      "phone/rejected-reloaded": {
        "capture": "~/.cache/kdev-control/runs/review6156-5cc6b233-repair2/final/evidence/phone-rejected-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload shows the same blocked row and warning.",
        "visual_verdict": "pass",
        "visual": "The warning and message are visible without clipping."
      },
      "desktop/working-before-completion": {
        "capture": "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop/desktop-working-before-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original message is delivered and the successor response remains visible while the turn is active.",
        "visual_verdict": "pass",
        "visual": "The saved row, response, working state and composer remain readable without clipping."
      },
      "desktop/working-reloaded-before-completion": {
        "capture": "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/desktop/desktop-working-reloaded-before-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original message is delivered and the successor response remains visible while the turn is active.",
        "visual_verdict": "pass",
        "visual": "The saved row, response, working state and composer remain readable without clipping."
      },
      "phone/working-before-completion": {
        "capture": "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile/phone-working-before-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original message is delivered and the successor response remains visible while the turn is active.",
        "visual_verdict": "pass",
        "visual": "The saved row, response, working state and composer fit the phone layout."
      },
      "phone/working-reloaded-before-completion": {
        "capture": "/root/.cache/kdev-control/runs/review6156-34ad09e-acceptance-2026-12-24/mobile/phone-working-reloaded-before-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original message is delivered and the successor response remains visible while the turn is active.",
        "visual_verdict": "pass",
        "visual": "The saved row, response, working state and composer fit the phone layout."
      }
    },
    "resolution": "The lifecycle boundary now clears delivery during successor work. The managed E2E holds terminal completion through live and reloaded checks on both layouts; the new captures were inspected and remain readable."
  }
]
```
