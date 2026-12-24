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
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33
  - AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34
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
   dispatch keys. Confirm only inside the validated initial acceptance callback.
3. Route blocked and delivered through the same task service method with
   session ID. Serialize both operations through publication, skip duplicate
   and stale writes, and preserve other metadata. Bound cleanup after caller
   cancellation. Verify the existing chat update and history paths.

Exclude changes to manual, Office, Send Now, pause policy and provider
classification. No new resume work is scheduled. Test deferred and cancelled
launches as negative controls.

## Acceptance conditions

- Only B's successful turn qualifies for a finished notification.
- Only acceptance of the matching instruction clears its warning, live and
  after reload, regardless of failure callback ordering.
- Stale attempts, duplicate callbacks, missing IDs and queued or foreign rows
  cannot change other messages or trigger another prompt.

## ASCII UI preview

### UI-01: Task chat after fallback

[Shared desktop and phone preview](plan.md#ascii-ui-preview) for
AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34. Verify the same scrolling user row.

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
    "apps/backend/internal/orchestrator/task_operations.go",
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
    "apps/backend/cmd/mock-agent/main.go",
    "apps/backend/cmd/mock-agent/dynamic_fallback_delivery_test.go",
    "apps/web/components/task/chat/messages/chat-message.tsx",
    "apps/web/e2e/helpers/dynamic-unclassified-fallback.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/dynamic-fallback-delivery.ts",
    "apps/web/e2e/helpers/notifications-capture.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/session/dynamic-fallback-delivery.spec.ts",
    "apps/web/e2e/tests/session/mobile-dynamic-fallback-delivery.spec.ts",
    ".changelog/pr-6156.json"
  ],
  "scenarios": [
    {
      "id": "delivery-order", "owner": "01-settle-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34"],
      "risk": "high", "cadence": "early",
      "setup": "Two identical saved instructions, one blocked writer and a controlled acceptance callback",
      "action": "Run both orders, overlapping writes and duplicate acceptance. Repeat with cache miss and a held queue row.",
      "expected": "Only the replayed row ends delivered. No stale blocked event, duplicate update or unrelated metadata loss.",
      "check": "Go handler, service and orchestrator regressions below with independent history and event reads",
      "surfaces": []
    },
    {
      "id": "failed-turn", "owner": "01-settle-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33"],
      "setup": "Running task with an owned turn and a classified limit before output",
      "action": "Relaunch, inspect completion and finish the successor. Repeat with stale generation or failed stop.",
      "expected": "Only the failed predecessor has error_terminated. Only the successful successor qualifies. Stale or refused relaunch leaves the active turn alone.",
      "check": "Go relaunch and gateway tests below with stored turns and notification decision by ID",
      "surfaces": []
    },
    {
      "id": "fallback-chat", "owner": "01-settle-fallback",
      "ac": ["AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33","AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.34"],
      "cadence": "focused",
      "setup": "Existing two-candidate dynamic task with routing enabled, A at quota, B held before acceptance and turn-finished capture enabled",
      "action": "Send Continue, observe recovery, release B, wait for its answer and reload. Repeat with B rejecting.",
      "expected": "One original message, warning only while blocked and on rejection, one finished occurrence for successful B alone",
      "check": "Managed Playwright commands below, inspect UI-01 and compare captured turn IDs with persisted history",
      "surfaces": ["desktop/blocked","desktop/accepted","desktop/reloaded","phone/blocked","phone/accepted","phone/reloaded"]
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
For resumed direct prompts, capture the exact message ID in the retry cache
before the missing-runtime fallback. For status updates, assert no-deadline
callers receive a bound context and cancellation during admission or message
work returns without retaining the admission lease.

Use the dynamic fallback helper with a candidate-specific mock failure
and controlled acceptance. Keep B independent of A's provider session
counter. Record turn IDs in the notification test sink, excluding fixture
setup. Capture both layouts at each named state, inspect wrapping, warning
visibility and accessibility, and compare the user row ID before and after
reload. Save evidence privately and record verdicts by scenario.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test(AutomaticRelaunch|DynamicRelaunch|RelaunchDynamicTaskAfterFailure|ErrorTerminatedTurnDoesNotNotify|SetUserMessageDeliveryStatus|ForwardMessageAsPrompt_)' ./internal/orchestrator ./internal/backendapp ./internal/task/service ./internal/task/handlers)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/session/dynamic-fallback-delivery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-dynamic-fallback-delivery.spec.ts)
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
    "verdict": "pass",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and adjacent blocked warning make the pending state clear without another choice.",
        "visual_verdict": "pass",
        "visual": "The warning is readable above the single user row and does not clip or obstruct the composer."
      },
      "desktop/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same instruction remains and the successor reply confirms delivery; no user retry is needed.",
        "visual_verdict": "pass",
        "visual": "The cleared warning leaves a clean transcript with the reply and composer unobstructed."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload preserves the delivered instruction and reply without repeating the action.",
        "visual_verdict": "pass",
        "visual": "The delivered row remains readable with no warning or clipping after reload."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked warning sits immediately before the single saved instruction and clearly signals pending recovery.",
        "visual_verdict": "pass",
        "visual": "The warning and message wrap within the phone width; the composer remains reachable and unobstructed."
      },
      "phone/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and successor response show completion without a second send.",
        "visual_verdict": "pass",
        "visual": "The response, delivered row and composer fit the phone layout without clipping."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delivered status survives reload without extra user action.",
        "visual_verdict": "pass",
        "visual": "The same message and reply remain readable, with the composer still available."
      }
    }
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
    "resolution": "The first post-hook refresh failed because a delayed notification for a pre-send setup turn arrived after the capture array was cleared. The test now compares only post-baseline turn IDs and explicitly rejects a notification for the blocked turn. Both browser projects then passed on this head.",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and adjacent blocked warning make the pending state clear without another choice.",
        "visual_verdict": "pass",
        "visual": "The warning is readable above the single user row and does not clip or obstruct the composer."
      },
      "desktop/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same instruction remains and the successor reply confirms delivery; no user retry is needed.",
        "visual_verdict": "pass",
        "visual": "The cleared warning leaves a clean transcript with the reply and composer unobstructed."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload preserves the delivered instruction and reply without repeating the action.",
        "visual_verdict": "pass",
        "visual": "The delivered row remains readable with no warning or clipping after reload."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked warning sits immediately before the single saved instruction and clearly signals pending recovery.",
        "visual_verdict": "pass",
        "visual": "The warning and message wrap within the phone width; the composer remains reachable and unobstructed."
      },
      "phone/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and successor response show completion without a second send.",
        "visual_verdict": "pass",
        "visual": "The response, delivered row and composer fit the phone layout without clipping."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delivered status survives reload without extra user action.",
        "visual_verdict": "pass",
        "visual": "The same message and reply remain readable, with the composer still available."
      }
    }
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
    "resolution": "The release entry and its declared plan input changed the order digest. Both managed browser projects were rerun with the current source builds; all four tests passed.",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and adjacent blocked warning make the pending state clear without another choice.",
        "visual_verdict": "pass",
        "visual": "The warning is readable above the single user row and does not clip or obstruct the composer."
      },
      "desktop/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same instruction remains and the successor reply confirms delivery; no user retry is needed.",
        "visual_verdict": "pass",
        "visual": "The cleared warning leaves a clean transcript with the reply and composer unobstructed."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload preserves the delivered instruction and reply without repeating the action.",
        "visual_verdict": "pass",
        "visual": "The delivered row remains readable with no warning or clipping after reload."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked warning sits immediately before the single saved instruction and clearly signals pending recovery.",
        "visual_verdict": "pass",
        "visual": "The warning and message wrap within the phone width; the composer remains reachable and unobstructed."
      },
      "phone/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and successor response show completion without a second send.",
        "visual_verdict": "pass",
        "visual": "The response, delivered row and composer fit the phone layout without clipping."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delivered status survives reload without extra user action.",
        "visual_verdict": "pass",
        "visual": "The same message and reply remain readable, with the composer still available."
      }
    }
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
    "resolution": "Reused the existing desktop and phone E2E captures because no UI source changed. The new backend successor-prompt regression closes the created-session composition gap found in Review.",
    "review": {
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and adjacent blocked warning make the pending state clear without another choice.",
        "visual_verdict": "pass",
        "visual": "The warning is readable above the single user row and does not clip or obstruct the composer."
      },
      "desktop/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same instruction remains and the successor reply confirms delivery; no user retry is needed.",
        "visual_verdict": "pass",
        "visual": "The cleared warning leaves a clean transcript with the reply and composer unobstructed."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload preserves the delivered instruction and reply without repeating the action.",
        "visual_verdict": "pass",
        "visual": "The delivered row remains readable with no warning or clipping after reload."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked warning sits immediately before the single saved instruction and clearly signals pending recovery.",
        "visual_verdict": "pass",
        "visual": "The warning and message wrap within the phone width; the composer remains reachable and unobstructed."
      },
      "phone/accepted": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-accepted.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original instruction and successor response show completion without a second send.",
        "visual_verdict": "pass",
        "visual": "The response, delivered row and composer fit the phone layout without clipping."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/dynamic-fallback-delivery-2026-12-23/phone-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The delivered status survives reload without extra user action.",
        "visual_verdict": "pass",
        "visual": "The same message and reply remain readable, with the composer still available."
      }
    }
  }
]
```
