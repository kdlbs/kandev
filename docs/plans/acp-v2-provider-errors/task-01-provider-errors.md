---
id: "01-provider-errors"
specification_version: 1
title: "Preserve terminal provider diagnostics"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-ACP-V2-002
acceptance_criteria:
  - AC-AGENTS-ACP-V2-002.3
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Preserve terminal provider diagnostics

## Summary

Restore the diagnostic lost when an accepted turn ends with an idle error.
Use the same projection for qualifying unsolicited failures.

## In scope

- First reproduce #6115 with newWireFixture. Send running then idle/error
  with code -32003, message "You've hit your 5-hour limit · resets 3:50am (UTC)"
  and data.errorKind rate_limit. Include unrelated data to check exclusion.
- In observeForeground capture only the transition from nonterminal to terminal
  in observeState. Decode optional JSON data for an ACP RequestError, ignoring
  undecodable data. Reuse ProviderErrorFromError and Valid. Extract the locked
  body of ProviderErrorContext to avoid locking twice.
- Pass the projection explicitly to finishTurn only for the matching error
  outcome. Keep ReportedPromptFailure and runtime retention. Reuse conversion
  in settleUnsolicitedNotification after activity and freshness checks.
- Extend the enabled mid-turn fixture with a second case using classifyKanbanFailure
  on the corresponding Claude watcher diagnostic after output. Preserve rate coverage.

## Out of scope

No new routing rules, raw payload retention, replay authority, notification
delivery fixes, web changes or live credential requirements.

## Acceptance

1. One correlated terminal event and returned failure agree on sanitized text.
   The projection retains provider, model when configured, RPC code and allowed
   error kind. RoutingInput and Classify produce hard quota with fallback and reset.
2. Missing errors retain the old message and nil diagnostic. A duplicate cannot
   replace evidence or affect a successor. Local failures cannot inherit it.
3. Eligible synthetic events preserve identity and settle once. Enabled routing
   advances once with bounded continuation. Disabled and unknown cases stay manual.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn_test.go","apps/backend/internal/agentctl/types/streams/provider_error_routing.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings_catalog_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/state_provider_error_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_stderr.go","apps/backend/internal/agentctl/types/streams/provider_error.go","apps/backend/internal/agent/runtime/routingerr/rules.go","apps/backend/internal/orchestrator/event_handlers_transient_messages.go","apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go","apps/backend/internal/orchestrator/dynamic_midturn_failover.go"],"scenarios":[
{"id":"quota","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Claude v2 wire fixture","action":"Send the reported idle error before and after acknowledgement, then repeat with a competing idle before acknowledgement","expected":"First accepted error wins once with quota_limited and 03:50 UTC","check":"TestClaudeLimitInAcceptedTurnReachesRouting","surfaces":[]},
{"id":"fallback","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Running prompt","action":"Omit idle error or mismatch acknowledgement after a quota idle","expected":"Generic or correlation error without provider evidence","check":"TestWireProviderErrorIsolation","surfaces":[]},
{"id":"notification","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Live and reattached root with activity","action":"Fail notification and repeat idle, then exercise successor ownership","expected":"One synthetic diagnostic with zero generation, successor keeps its own generation","check":"TestWireUnsolicitedNotification error cases","surfaces":[]},
{"id":"handoff","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Two candidates after output","action":"Deliver classified Claude quota with failover enabled and compare disabled and unclassified controls","expected":"Only eligible failure triggers one automatic try_next to candidate-2 with one saved continuation","check":"TestMidTurnFailover selected cases","surfaces":[]}
]}
```

## Verification

Run the first command before correction and record the generic error and nil
diagnostic. Repeat after correction. The principal risk is a correct message
with missing routing evidence. Record the actual classification, UTC clock,
route generation, action count and persisted continuation from the assertions.
For notification tests replace all three generic expectations for the supplied
failure fixture. Keep duplicate and successor checks. Record focused Go output
for each scenario. All checks are local and nonvisual.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^TestClaudeLimitInAcceptedTurnReachesRouting$' ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && go test -trimpath -count=1 -run '^(TestWireProviderErrorIsolation|TestWireUnsolicitedNotification.*Error.*)$' ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && go test -trimpath -count=1 -run '^TestMidTurnFailover_(EnabledHandsOffOnceWithContinuation|DisabledProfileKeepsManualRecovery|IneligibleFailuresKeepManualRecovery|DuplicateDeliveryHandsOffOnce)$' ./internal/orchestrator)
gofmt -l apps/backend/internal/agentctl/server/adapter/transport/acpv2/{prompt,updates,turn_test,state_provider_error_test,notification_recovery_test}.go apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go
git diff --check
```

## Files likely touched

Under apps/backend/internal/agentctl/server/adapter/transport/acpv2/ edit
prompt.go, updates.go, turn_test.go and notification_recovery_test.go and add
state_provider_error_test.go. Extend apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go.

## Dependencies

None.

## Risks

Calling the public context accessor inside projection deadlocks. Attaching
stored metadata to every finishTurn error can trigger a false handoff.

## Parallelism

sequential

## Inputs

[Turn requirements](../../specs/agents/requirements/acp-v2-preview.md),
[terminal errors](../../specs/agents/system-design/acp-v2-preview.md#terminal-provider-errors),
rejectPrompt and the existing notification and mid-turn fixtures.

## Results

Before the adapter change, the first verification command failed in all three
orders with the generic foreground message and nil provider error (red.txt).
After the fix all commands above passed, including the final model-change
ordering checks. The focused ACP v2 race check and agentctl build also passed.
The wire and orchestrator fixtures exercise separate boundaries. No live
account was exhausted.

```json
[
  {
    "id": "quota",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + working tree",
    "digest": "d7a1c69f522f1211b6cae82747137dfd20ed75b7e5f1f2975a8ef428bfe3d21f",
    "observed": "All three wire orders preserved the original diagnostic and model. Hard quota_limited, fallback allowed, 03:50 UTC reset.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115/quota-final.txt",
      "~/.cache/kdev-control/runs/acpv2-6115/red.txt",
      "~/.cache/kdev-control/runs/acpv2-6115/race.txt",
      "~/.cache/kdev-control/runs/acpv2-6115/build.txt",
      "~/.cache/kdev-control/runs/acpv2-6115/format.txt",
      "~/.cache/kdev-control/runs/acpv2-6115/diff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115/quota-final.txt": "25cf689a99f4a201a88e7429d39228bb18aae77f6628e2ce35a8a3110ccccf72",
      "~/.cache/kdev-control/runs/acpv2-6115/red.txt": "e977087ea0df4c0318277305b914ec55d9d400b03f2f71337e2c50108c2e036d",
      "~/.cache/kdev-control/runs/acpv2-6115/race.txt": "b558dc58b43b5ad787cec08a41d275062090827e7c615399dfa604b1a9960c82",
      "~/.cache/kdev-control/runs/acpv2-6115/build.txt": "8434c3154bda17cb7f33b374af3f791f86490a0fcf4dc70bf5906ba71ff451c6",
      "~/.cache/kdev-control/runs/acpv2-6115/format.txt": "b0a49ef4440a034b425fa0084c127307fa52f857fa68424535268fe2eeabf42c",
      "~/.cache/kdev-control/runs/acpv2-6115/diff.txt": "42f8a0e4ffb8c838249b69708dad11c81cb7cad32dcd2907eda9512d7c12eaef"
    },
    "verdict": "pass"
  },
  {
    "id": "fallback",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + working tree",
    "digest": "d7a1c69f522f1211b6cae82747137dfd20ed75b7e5f1f2975a8ef428bfe3d21f",
    "observed": "Missing data kept the generic failure. Mismatched acknowledgement carried no provider error.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115/isolation-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115/isolation-final.txt": "d5d9b8ef756e5c8c164e43cea69f08d831ce39d8dbeb06d1555d8940c88819b7"
    },
    "verdict": "pass"
  },
  {
    "id": "notification",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + working tree",
    "digest": "d7a1c69f522f1211b6cae82747137dfd20ed75b7e5f1f2975a8ef428bfe3d21f",
    "observed": "Live and resumed notifications settled once with provider metadata and zero generation. Successor retained generation 27.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115/isolation-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115/isolation-final.txt": "d5d9b8ef756e5c8c164e43cea69f08d831ce39d8dbeb06d1555d8940c88819b7"
    },
    "verdict": "pass"
  },
  {
    "id": "handoff",
    "attempt": 1,
    "revision": "5292bb9219da4b7b86107cfe478bbc5736319ca3 + working tree",
    "digest": "d7a1c69f522f1211b6cae82747137dfd20ed75b7e5f1f2975a8ef428bfe3d21f",
    "observed": "One automatic try_next advanced to generation 2 on candidate-2 and persisted one bounded continuation. Disabled and unclassified cases kept manual recovery.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115/handoff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115/handoff.txt": "a0fb1e9bc083a32b8b3f910d41298877540cecc2eb08bf53766f011e9fd9de95"
    },
    "verdict": "pass"
  }
]
```
