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

1. One correlated terminal event and returned failure keep the stable generic
   foreground text. The projection retains provider, model when configured,
   RPC code and allowed error kind. RoutingInput and Classify produce hard
   quota with fallback and reset.
2. Missing errors retain the old message and nil diagnostic. A duplicate cannot
   replace evidence or affect a successor. Local failures cannot inherit it.
3. Eligible synthetic events preserve identity and settle once. Enabled routing
   advances once with bounded continuation. Disabled and unknown cases stay manual.
4. A retained ACP foreground failure keeps the generic text used to pair a
   recognized Codex policy notice, while its typed provider diagnostic remains
   available to routing.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6118.json","apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn_test.go","apps/backend/internal/agentctl/types/streams/provider_error_routing.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings_catalog_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/state_provider_error_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_stderr.go","apps/backend/internal/agentctl/types/streams/provider_error.go","apps/backend/internal/agent/runtime/routingerr/routingerr.go","apps/backend/internal/agent/runtime/routingerr/rules.go","apps/backend/internal/orchestrator/event_handlers_transient_messages.go","apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go","apps/backend/internal/orchestrator/dynamic_midturn_failover.go","apps/backend/internal/orchestrator/event_handlers_turn_failure.go","apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go"],"scenarios":[
{"id":"quota","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Claude v2 wire fixture","action":"Send the reported idle error before and after acknowledgement, then repeat with a competing idle before acknowledgement","expected":"First accepted error wins once with quota_limited and 03:50 UTC","check":"TestClaudeLimitInAcceptedTurnReachesRouting","surfaces":[]},
{"id":"fallback","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Running prompt","action":"Omit idle error or mismatch acknowledgement after a quota idle","expected":"Generic or correlation error without provider evidence","check":"TestWireProviderErrorIsolation","surfaces":[]},
{"id":"notification","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Live and reattached root with activity","action":"Fail notification and repeat idle, then exercise successor ownership","expected":"One synthetic diagnostic with zero generation, successor keeps its own generation","check":"TestWireUnsolicitedNotification error cases","surfaces":[]},
{"id":"handoff","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Two candidates after output","action":"Deliver classified Claude quota with failover enabled and compare disabled and unclassified controls","expected":"Only eligible failure triggers one automatic try_next to candidate-2 with one saved continuation","check":"TestMidTurnFailover selected cases","surfaces":[]},
{"id":"codex-warning","owner":"01-provider-errors","ac":["AC-AGENTS-ACP-V2-002.3"],"setup":"Retained ACP foreground failure with a valid provider diagnostic","action":"Derive retained failure text from generic event text and a distinct provider diagnostic","expected":"The retained message keeps the stable generic text used to pair a recognized Codex policy notice, while the provider diagnostic remains available to routing","check":"TestRetainedACPForegroundFailureKeepsCodexWarningPairingText","surfaces":[]}
]}
```

## Verification

Run the first command before correction and record the generic error and nil
diagnostic. Repeat after correction. The principal risk is a correct message
with missing routing evidence. Record the actual classification, UTC clock,
route generation, action count and persisted continuation from the assertions.
For notification tests expect the stable generic text in Error while checking
that ProviderError retains the supplied diagnostic. Keep duplicate and
successor checks. Record focused Go output for each scenario. All checks are
local and nonvisual.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^TestClaudeLimitInAcceptedTurnReachesRouting$' ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && go test -trimpath -count=1 -run '^(TestWireProviderErrorIsolation|TestWireUnsolicitedNotification.*Error.*)$' ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && go test -trimpath -count=1 -run '^TestMidTurnFailover_(EnabledHandsOffOnceWithContinuation|DisabledProfileKeepsManualRecovery|IneligibleFailuresKeepManualRecovery|DuplicateDeliveryHandsOffOnce)$' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -count=1 -run '^TestRetainedACPForegroundFailureKeepsCodexWarningPairingText$' ./internal/orchestrator)
(cd apps/backend && go test -race -trimpath -count=1 -run '^(TestClaudeLimitInAcceptedTurnReachesRouting|TestWireProviderErrorIsolation|TestWireUnsolicitedNotification.*Error.*)$' ./internal/agentctl/server/adapter/transport/acpv2)
make -C apps/backend build-agentctl
mapfile -t gofiles < <(git diff --name-only -- '*.go') && bash scripts/lint-go-changed "${gofiles[@]}"
gofmt -l apps/backend/internal/agentctl/server/adapter/transport/acpv2/{prompt,updates,turn_test,state_provider_error_test,notification_recovery_test}.go apps/backend/internal/agentctl/types/streams/provider_error.go apps/backend/internal/orchestrator/{dynamic_midturn_failover_test,event_handlers_turn_failure,event_handlers_turn_failure_test}.go
git diff --check
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `.changelog/pr-6118.json`

Under apps/backend/internal/agentctl/server/adapter/transport/acpv2/ edit
prompt.go, updates.go, turn_test.go and notification_recovery_test.go and add
state_provider_error_test.go. Extend apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go,
event_handlers_turn_failure.go and event_handlers_turn_failure_test.go. Add
the stable message constant in streams/provider_error.go.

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

For the PR fixup, the retained-text test failed before the production
adjustment because `retainedTurnFailureMessage` returned `provider policy
failure` instead of the stable generic foreground text. The focused wire,
fallback, live/resumed notification, routing handoff, retained-text and ACP v2
race commands above passed after the adjustment. `build-agentctl`, changed-file
Go lint (`0 issues`), gofmt, `git diff --check`, docs validation (`519`
decisions and `2416` specifications) and full spec lint passed. Evidence is in
`~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/`; current scenario receipts
replace the earlier digest-bound attempts.

The prior Backend Tests CI job failed in
`TestManagerWorkspaceRestartCleanup/repeated_cycles` at the fresh-status read
with `git status details unavailable`; the exact focused test passed locally
with `-count=1`. The preview deployment job exhausted three bundle upload
attempts with HTTP 502. Both need fresh current-head CI evidence after push.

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
    "observed": "Missing error object kept the generic failure. Mismatched acknowledgement carried no provider error.",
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
  },
  {
    "id": "quota",
    "attempt": 2,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "d6548878c94ad4f33c0d8561727b6b9f970c44db6606de634591380cc56ab85d",
    "observed": "Accepted terminal failures keep the stable generic foreground text. ProviderError still classifies as hard quota_limited with fallback and the 03:50 UTC reset hint.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt": "5eef5e0fe4327672ba608f27821724b114158b0767638ef11b13a8bfcf326999"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was bound to the pre-fix inputs; these reruns use the updated provider-error text and retention contract."
  },
  {
    "id": "fallback",
    "attempt": 2,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "d6548878c94ad4f33c0d8561727b6b9f970c44db6606de634591380cc56ab85d",
    "observed": "Missing error object and acknowledgement mismatch preserve their generic or correlation failure without provider evidence.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt": "1cbf9066484c97fb19fa97e2eb7f353dd293bd93ad65391f27f9668e56fb5794"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was bound to the pre-fix inputs; these reruns use the updated provider-error text and retention contract."
  },
  {
    "id": "notification",
    "attempt": 2,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "d6548878c94ad4f33c0d8561727b6b9f970c44db6606de634591380cc56ab85d",
    "observed": "Live and resumed notification failures publish stable generic text alongside the supplied ProviderError diagnostic; duplicate and successor ownership checks pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt": "1cbf9066484c97fb19fa97e2eb7f353dd293bd93ad65391f27f9668e56fb5794"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was bound to the pre-fix inputs; these reruns use the updated provider-error text and retention contract."
  },
  {
    "id": "handoff",
    "attempt": 2,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "d6548878c94ad4f33c0d8561727b6b9f970c44db6606de634591380cc56ab85d",
    "observed": "The enabled eligible quota case performs one try_next to candidate-2 with one continuation; disabled, ineligible and duplicate controls remain manual or single-shot.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/handoff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/handoff.txt": "d762e122ce218ee82ada6a0001e82a55d4deb0a8ac0cd63a454bba482bfe7400"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was bound to the pre-fix inputs; these reruns use the updated provider-error text and retention contract."
  },
  {
    "id": "codex-warning",
    "attempt": 1,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "d6548878c94ad4f33c0d8561727b6b9f970c44db6606de634591380cc56ab85d",
    "observed": "Retained ACP foreground failure text remains the exact generic string used by Codex policy-warning pairing, while the wire regression retains typed quota metadata for routing.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/codex-warning.txt",
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/codex-warning.txt": "18a232998055d378db343def4193fb7da5b0cc7e39a74162aa7b8ed4a4b901ec",
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt": "5eef5e0fe4327672ba608f27821724b114158b0767638ef11b13a8bfcf326999"
    },
    "verdict": "pass"
  },
  {
    "id": "quota",
    "attempt": 3,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "2a0c0d7552315500fe5ac5f46a934158c9a9368582685498a53af1f824a76ea7",
    "observed": "The corrected Claude rate_limit_error and five-hour classifier rule are preserved through accepted-turn routing; hard quota, fallback, and the 03:50 UTC reset pass.",
    "resolution": "Added routingerr.go to the fingerprint and corrected the provider fixture to the Claude error-kind contract; all three wire orders passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt": "b2db7777fd592bf72c8e1050e6124267b41f2ced00ca10aed152a293361db9de"
    },
    "verdict": "pass"
  },
  {
    "id": "fallback",
    "attempt": 3,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "2a0c0d7552315500fe5ac5f46a934158c9a9368582685498a53af1f824a76ea7",
    "observed": "A missing error object keeps the generic failure, and a mismatched acknowledgement keeps its correlation error without provider evidence.",
    "resolution": "Re-ran missing-error and acknowledgement-mismatch cases on the current worktree; both fallback paths passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt": "c7f5e2813b3270593f0f0df3b1e30a53d0c2eb9f51f751fc1759a27beec9edbd"
    },
    "verdict": "pass"
  },
  {
    "id": "notification",
    "attempt": 3,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "2a0c0d7552315500fe5ac5f46a934158c9a9368582685498a53af1f824a76ea7",
    "observed": "Live and resumed synthetic notification failures retain the stable generic text and provider diagnostic; duplicates and successors keep their ownership.",
    "resolution": "Re-ran notification settlement and ownership cases after refreshing the scenario fingerprint; all passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt": "c7f5e2813b3270593f0f0df3b1e30a53d0c2eb9f51f751fc1759a27beec9edbd"
    },
    "verdict": "pass"
  },
  {
    "id": "handoff",
    "attempt": 3,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "2a0c0d7552315500fe5ac5f46a934158c9a9368582685498a53af1f824a76ea7",
    "observed": "Claude quota classification selects the five-hour quota rule and hands off once; disabled and ineligible controls keep manual recovery.",
    "resolution": "Corrected the Claude error kind and asserted the deciding classifier rule; enabled and manual-recovery cases passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/handoff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/handoff.txt": "f65d21e5230dab5e975010aefb1911f0a85a89704393fe99ec07d323512fcc27"
    },
    "verdict": "pass"
  },
  {
    "id": "codex-warning",
    "attempt": 2,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "2a0c0d7552315500fe5ac5f46a934158c9a9368582685498a53af1f824a76ea7",
    "observed": "Retained failure text keeps the stable Codex warning pairing token while the provider diagnostic remains available to routing.",
    "resolution": "Re-ran the retained foreground text regression on the current worktree; generic pairing text and typed diagnostic remain distinct.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/codex-warning.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/codex-warning.txt": "49e5bedc036fd75b2af8588652b9eea48eaaf6a55f2dc9aac6ddddaaf2d46d65"
    },
    "verdict": "pass"
  },
  {
    "id": "quota",
    "attempt": 4,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "0d0150f343a5790b26e1c6a95c2077dc925df5513a5671351931f8aaad84e667",
    "observed": "The corrected Claude rate_limit_error and five-hour classifier rule are preserved through accepted-turn routing; hard quota, fallback, and the 03:50 UTC reset pass.",
    "resolution": "The release highlight was added to the package fingerprint; all three wire orders were rerun with the corrected Claude provider fixture.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/quota.txt": "c6f0008edd85d677b082cbf48e1086a83383146d0a438438a9bfd39766b05c25"
    },
    "verdict": "pass"
  },
  {
    "id": "fallback",
    "attempt": 4,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "0d0150f343a5790b26e1c6a95c2077dc925df5513a5671351931f8aaad84e667",
    "observed": "A missing error object keeps the generic failure, and a mismatched acknowledgement keeps its correlation error without provider evidence.",
    "resolution": "Re-ran missing-error and acknowledgement-mismatch cases against the current worktree and release artifact.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt": "58c254787088374041585198e01f133383e37ab42a2474f84bbaf42b4a08bba8"
    },
    "verdict": "pass"
  },
  {
    "id": "notification",
    "attempt": 4,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "0d0150f343a5790b26e1c6a95c2077dc925df5513a5671351931f8aaad84e667",
    "observed": "Live and resumed synthetic notification failures retain the stable generic text and provider diagnostic; duplicates and successors keep their ownership.",
    "resolution": "Re-ran notification settlement and ownership cases after the final package inputs were in place.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/isolation-notification.txt": "58c254787088374041585198e01f133383e37ab42a2474f84bbaf42b4a08bba8"
    },
    "verdict": "pass"
  },
  {
    "id": "handoff",
    "attempt": 4,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "0d0150f343a5790b26e1c6a95c2077dc925df5513a5671351931f8aaad84e667",
    "observed": "Claude quota classification selects the five-hour quota rule and hands off once; disabled and ineligible controls keep manual recovery.",
    "resolution": "Re-ran enabled and manual-recovery cases after correcting the Claude error kind and classifier assertion.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/handoff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/handoff.txt": "2ec5476f1aa61cf3c4e3cdbc7a18413fc31d68698c1182ed91f3cbcd5d7de373"
    },
    "verdict": "pass"
  },
  {
    "id": "codex-warning",
    "attempt": 3,
    "revision": "6360b7161cf00dfb7f01181a2236d26a284ae35c + working tree",
    "digest": "0d0150f343a5790b26e1c6a95c2077dc925df5513a5671351931f8aaad84e667",
    "observed": "Retained failure text keeps the stable Codex warning pairing token while the provider diagnostic remains available to routing.",
    "resolution": "Re-ran the retained foreground text regression on the final worktree and release artifact.",
    "evidence": [
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/codex-warning.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acpv2-6115-pr-fixup/codex-warning.txt": "4601f7e0d7688813a8979c44e9682bdaab538cfc944664dcdf7b891eb90d26e9"
    },
    "verdict": "pass"
  }
]
```
