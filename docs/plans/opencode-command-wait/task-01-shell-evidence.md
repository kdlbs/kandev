---
id: "01-shell-evidence"
specification_version: 1
title: "Qualify shell evidence"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-DW-COMMAND-001
acceptance_criteria:
  - AC-DW-COMMAND-001.1
  - AC-DW-COMMAND-001.3
system_design:
  - ../../specs/disambiguate-waiting/system-design/command-wait.md
---

# Task 01: Qualify shell evidence

## Summary

The managed binary proves creation, continuing activity, exit and the matching notice consumed by a root execution for each launch mode.

## In scope

Extend the existing packaged fake-model fixture to reproduce a foreground
timeout with a short explicit budget and an explicit background launch.
Inspect ACP 1 frames and require ACP 2 to reject shell evidence. Record sanitized
version, artifact digest and event ordering. Add negotiated claim, live,
terminal and wake facts with bounded buffering through the existing plugin,
decoder and journal. Rebuild the embedded artifact.

## Out of scope

UI, workflow changes and automatic transcript delivery.

## Acceptance

1. The managed binary proves creation, continuing activity, exit and the
   matching notice consumed by a root execution for each launch mode.
2. Missing capability, wrong session, child, text-only output and stale or
   conflicting IDs cannot grant a wait. Existing legacy outcomes still work.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery_test.go",
    "apps/backend/internal/agentctl/types/streams/background_work_contract.go",
    "apps/packages/opencode-plugin/README.md",
    "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
    "apps/packages/opencode-plugin/src/behaviors/registry.ts",
    "apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts",
    "apps/packages/opencode-plugin/src/behaviors/shell-outcomes.ts",
    "apps/packages/opencode-plugin/src/behaviors/types.ts",
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/packages/opencode-plugin/test/core.test.mjs",
    "apps/packages/opencode-plugin/test/helpers/command-wait.mjs",
    "apps/packages/opencode-plugin/test/registry.test.mjs",
    "apps/packages/opencode-plugin/test/shell-outcomes.test.mjs"
  ],
  "scenarios": [
    {
      "id": "managed-shell",
      "ac": [
        "AC-DW-COMMAND-001.1",
        "AC-DW-COMMAND-001.3"
      ],
      "owner": "01-shell-evidence",
      "setup": "Managed 2.6.7 CLI, private plugin and local model with two shells",
      "action": "Time out one command, detach another, finish in reverse order and interleave an unrelated root prompt",
      "expected": "Both claims have current live evidence and distinct terminal and consumed notice identities. Unrelated execution consumes neither.",
      "check": "Inspect sanitized conformance trace and package digest. Require managed command wait case executed without skip. Stop on missing attribution.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "unsupported",
      "ac": [
        "AC-DW-COMMAND-001.1"
      ],
      "owner": "01-shell-evidence",
      "setup": "Legacy and disabled peers, foreign ACP, both adapters",
      "action": "Replay malformed, stale, child, banner-only and mismatched frames and a valid control",
      "expected": "Only the qualified control grants evidence. Existing outcome-only behavior survives.",
      "check": "Check plugin and TestOpenCodeCommandWait event counts and redaction on both paths.",
      "surfaces": [],
      "cadence": "focused",
      "risk": "standard"
    }
  ]
}
```

## Verification

Run the early scenario first. Retain private logs and sanitized assertions
for each scenario, including failing controls and actual executed test names.
Expand inputs to include all changed dependencies before collecting proof.

```bash
(cd apps && KANDEV_OPENCODE_CONFORMANCE=1 pnpm --filter @kandev/opencode-plugin test:conformance)
(cd apps && pnpm --filter @kandev/opencode-plugin test)
(cd apps/backend && go test -v -trimpath -tags fts5 -run "TestOpenCode(CommandWait|Plugin)" ./internal/agentctl/server/adapter/transport/{acp,acpv2} ./internal/agentctl/server/{process,opencodeplugin})
```

For the existing negative controls and artifact integrity, run the following
checks. Require TestOpenCodeCommandWaitTimeout, TestOpenCodeCommandWaitLease and TestOpenCodeCommandWaitUnsupported in verbose output.

```bash
(cd apps && pnpm --filter @kandev/opencode-plugin typecheck && pnpm --filter @kandev/opencode-plugin check:artifact)
(cd apps/backend && go test -v -trimpath -tags fts5 -run 'TestOpenCode(Background|Legacy|Launch|ACPv2ScheduledBinding|PluginClaim)|Test.*ShellOutcome|Test.*Artifact' ./internal/agentctl/server/adapter/transport/{acp,acpv2} ./internal/agentctl/server/opencodeplugin)
```

## Files likely touched

See the scenario input list for source, fixture and test paths.

## Dependencies

None. The packaged CLI and local model fixture are required for qualification.

## Risks

A shell exit can precede its claim. Force that ordering and require a single terminal fact without false liveness.

## Parallelism

Sequential.

## Inputs

[Command wait requirements](../../specs/disambiguate-waiting/requirements/command-wait.md)
and [design](../../specs/disambiguate-waiting/system-design/command-wait.md).

## Results

Attempt 1 (historical)

The foreground-budget and early-deletion regressions initially returned zero
outcomes instead of one. Repeated exits also changed the first result and
a refresh delivered a terminal to two generations. All now pass in the
plugin suite. Live creation facts survive the 600-second fake clock advance
within count and byte limits. Exit expiry, eviction, stale claim and
ambiguous identity controls are covered.

The first packaged run encountered cold-start timeouts. Disabling unrelated
model downloads, file watching and indexing in the isolated fixture allowed
all four packaged checks to run without skips. The provider probe offers
ACP 2 and observes ACP 1. Its local model requests one command with a 300 ms
foreground budget and one explicit detach. The probe builds claims from
structured results and feeds them to the embedded plugin directly. This
tests provider behavior and plugin outcomes only. Production foreground
timeout recognition is still gated.

For each exit the observed order was shell exit, synthetic enqueue,
root start, matching inbox delivery and root completion. The idle hook
reported two shells, then one, then none. Enqueue links shell and job
to inbox. Delivery carries only session and inbox. Start carries only
session. The [provider schema](https://github.com/anomalyco/opencode/blob/v2.6.7/packages/schema/src/session-event.ts#L208-L248)
and probe show no explicit execution link. Durable sequence orders events
within a session. The probe also found both shell results in a later
unrelated manual context without either notice being delivered again.
Using context presence or the nearest preceding start would change the
attribution contract. Keep qualification open. The passing protocol
inspection is distinct from the blocked managed-shell scenario.


Attempt 2 uses exact consumption under the serialized runner contract.
The managed test asserts one delivery for each inbox item inside an active
execution, including both deliveries in a single manual execution. The
adapter test replays the structured timeout through the production claim,
admission and retirement path. ACP 2 rejects the same behavior.

Attempt 3 covers the final asset and the lease watchdog. The host tracks
one lease across all claimed live shells. Config requests renew it while
native subscription coverage remains intact. A stale timer cannot withdraw
a newer confirmation. A lost shell can still report its terminal result.
The journal replay controls also check original submission ownership.


The review regression filled the cache while a claimed shell ran. Its
missing confirmation reproduced the eviction problem. A single config poll
after expiry cannot reinstate Running. The host now accepts the distinct
coverage observation from the original uninterrupted subscription, while
a new plugin must establish its own native snapshot. Unsupported peers
release candidates during configuration sync. The adapter publishes an
old-generation reset before discarding the claim.


The Kanban correction changes workflow ownership only. The packaged
probe was repeated against the verified embedded artifact. The native
idle snapshot still precedes ACP completion, so the browser fixture now
holds the first prompt open until the running job is persisted.

```json
[
  {
    "id": "managed-shell",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "e79846df3680220d587edd58cbbe949b662a79c82ef21fa4e437d29dbc14827f",
    "observed": "Managed 2.6.7 returned two distinct terminal and inbox identities but no explicit consumer link. Both executionLinked diagnostics were false. The early stop applies.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/packaged.log",
      "~/.cache/kdev-control/runs/6032/test.log",
      "~/.cache/kdev-control/runs/6032/red.log",
      "~/.cache/kdev-control/runs/6032/red-duplicates.log",
      "~/.cache/kdev-control/runs/6032/red-generation.log",
      "~/.cache/kdev-control/runs/6032/check:artifact.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/packaged.log": "97aa56fd6198ce584ab1f844f0c893c6e597a94a7470d5eb24b0acbb0b81cc3e",
      "~/.cache/kdev-control/runs/6032/test.log": "23381a7dd2e4dd420f1d87071c835777a8e917448de222c2c1c8177b08cd9e23",
      "~/.cache/kdev-control/runs/6032/red.log": "c10f4b6fac1f81ff1bf4206545b6f850eef2afec111c5b36732e67f52c5297e3",
      "~/.cache/kdev-control/runs/6032/red-duplicates.log": "27b179c60ee1ea426964b1f20a4d8f25cc829327047f221dcda920645e384fa1",
      "~/.cache/kdev-control/runs/6032/red-generation.log": "8ac0f6053637990e9d87018957749d65909efe8c9005be3224bbe52e11dd8ca0",
      "~/.cache/kdev-control/runs/6032/check:artifact.log": "ffac88b5d81a175a7d20fc5f30035c2b72fdc7b9614e2414635e3c5dc365f3e1"
    },
    "verdict": "blocked"
  },
  {
    "id": "unsupported",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "e79846df3680220d587edd58cbbe949b662a79c82ef21fa4e437d29dbc14827f",
    "observed": "Existing fallback, rejection and claim checks passed. Positive qualified adapter controls cannot run until the managed-shell prerequisite is met.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/adapter.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/adapter.log": "6998662798645bd54e5191de183003d8337cdf4969386ec976351d822368e04f"
    },
    "verdict": "blocked"
  },
  {
    "id": "managed-shell",
    "attempt": 2,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "dba2c8c760282ccbf2fee184923a4a64967c302c889979abd9a5e33e0a0262e7",
    "observed": "Both launch modes produced live, exit and consumed through the shipped plugin, separately and within one manual execution. All five packaged cases passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/packaged.log",
      "~/.cache/kdev-control/runs/6032/attempt2/red-plugin",
      "~/.cache/kdev-control/runs/6032/attempt2/artifact",
      "~/.cache/kdev-control/runs/6032/attempt2/types"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/packaged.log": "d16a5adccfcbce90a9d57e09ea9e51655ebba815d222b438954153fd76190521",
      "~/.cache/kdev-control/runs/6032/attempt2/red-plugin": "8c9d16a67fa35ba95a2484d3a66cd955164371044fe4259d04b589553900fb38",
      "~/.cache/kdev-control/runs/6032/attempt2/artifact": "4735ad6fad585183a9401e5b05a8252d3ddb2babf87677e623e4614b9e1edf80",
      "~/.cache/kdev-control/runs/6032/attempt2/types": "16a9cef6c470fc2f142e0a47201c912e0d7ac4aecd543757545074b8a9931e0b"
    },
    "verdict": "pass",
    "resolution": "Verified serialized promotion and exact inbox delivery. Added qualified lifecycle claims on ACP 1 with an ACP 2 rejection control."
  },
  {
    "id": "unsupported",
    "attempt": 2,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "dba2c8c760282ccbf2fee184923a4a64967c302c889979abd9a5e33e0a0262e7",
    "observed": "91 plugin checks passed. Go timeout claim survived live and exit until consumption. ACP 2 denied admission.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/red-go",
      "~/.cache/kdev-control/runs/6032/attempt2/green-go",
      "~/.cache/kdev-control/runs/6032/attempt2/unit"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/red-go": "9597b36cfa62673d33eea39bf04dc78ea3c21754f7b24692778c4d949ca20a59",
      "~/.cache/kdev-control/runs/6032/attempt2/green-go": "baab46b6b1e4f6c48d9ba30b3f4c61e9a9bb20ff521a077cbbebb3a3469256c3",
      "~/.cache/kdev-control/runs/6032/attempt2/unit": "515c10ad5ba664ac4686e0d94a97e7f8e7930ef410a9a8f22f2b2c9ad876399c"
    },
    "verdict": "pass",
    "resolution": "Verified serialized promotion and exact inbox delivery. Added qualified lifecycle claims on ACP 1 with an ACP 2 rejection control."
  },
  {
    "id": "managed-shell",
    "attempt": 3,
    "resolution": "Reran after adding provider confirmation timestamps, exact source checks and expiry of the shared plugin lease.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "382bb4918ee5b4c2d9104026de7c0ddde5d4d6cdf2ab00461779d59836802b2e",
    "observed": "Both managed cases delivered each exact notice once. All five packaged tests ran with no skips. The artifact integrity check and typecheck passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/stable/packaged.log",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/artifact",
      "~/.cache/kdev-control/runs/6032/attempt2/build3"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/stable/packaged.log": "d108a3c0868edb6b77a024bbf1c5042fcc25127ef845991eec6e0f128b1dde1e",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/artifact": "caa1b1ed42b767edc8dce7eccf141bff4f1e73d983cf8e4f7069b81d597937b3",
      "~/.cache/kdev-control/runs/6032/attempt2/build3": "294d0b4c9398038dff594f49c04c436b98407e4499e5085496a439ae58f4468e"
    },
    "verdict": "pass"
  },
  {
    "id": "unsupported",
    "attempt": 3,
    "resolution": "Reran after adding provider confirmation timestamps, exact source checks and expiry of the shared plugin lease.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "382bb4918ee5b4c2d9104026de7c0ddde5d4d6cdf2ab00461779d59836802b2e",
    "observed": "All 91 plugin checks passed. The timeout claim survived live and exit. Stale lease callbacks and ACP 2 admission were rejected. A valid late exit after lease expiry was accepted.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/stable/agent",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/unit",
      "~/.cache/kdev-control/runs/6032/attempt2/red-lease"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/stable/agent": "40f8483fc005fad82acd130df79d4bce1c45658e3f07aa5dfe3270f60f912335",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/unit": "fd02f6a82e477cd68722d45b7867c98a0e3a62df5a75e020b3810a8a05f8c9c1",
      "~/.cache/kdev-control/runs/6032/attempt2/red-lease": "27ce98a9f9c2832ee82d51b099b474e1c7a1bac9196fac21715662d8ea6b7a04"
    },
    "verdict": "pass"
  },
  {
    "id": "managed-shell",
    "attempt": 4,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "02eb2f9781f3efe5635c996fb98ab4cdbcddecee4837521857574bb8bfb9fef4",
    "observed": "All five packaged cases ran without skips on the rebuilt artifact. Managed 2.6.7 still selected ACP 1 and delivered each exact inbox item in automatic and shared turns.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/review/packaged",
      "~/.cache/kdev-control/runs/6032/attempt2/review/artifact",
      "~/.cache/kdev-control/runs/6032/attempt2/review/ts",
      "~/.cache/kdev-control/runs/6032/attempt2/review/build"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/review/packaged": "0aafef1fd77928f69a0c7c1614f94531e910bb6b58240f8cdc25dbce796ccc7b",
      "~/.cache/kdev-control/runs/6032/attempt2/review/artifact": "e3361720b35d0c178682746ba1357d90a6a2fef05f4d833f1a4854943117b62d",
      "~/.cache/kdev-control/runs/6032/attempt2/review/ts": "16a9cef6c470fc2f142e0a47201c912e0d7ac4aecd543757545074b8a9931e0b",
      "~/.cache/kdev-control/runs/6032/attempt2/review/build": "b9bae6e907f4e75d9935e7462bafc7b1b1197d4bb3eca059898dd67c3f234060"
    },
    "verdict": "pass",
    "resolution": "Restricted negotiation to the proven pin and a registered hook. Prioritized owned live facts. Added typed reconfirmation on the existing configuration loop, reset events and unsupported candidate release."
  },
  {
    "id": "unsupported",
    "attempt": 4,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "02eb2f9781f3efe5635c996fb98ab4cdbcddecee4837521857574bb8bfb9fef4",
    "observed": "All 91 plugin checks passed. The host accepted fresh coverage after lease loss. Unsupported candidates were removed without displacing an explicit launch. Native reset emitted a scoped retirement. ACP 2 rejected command claims.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/review/red-plugin",
      "~/.cache/kdev-control/runs/6032/attempt2/review/red-agent",
      "~/.cache/kdev-control/runs/6032/attempt2/review/agent3",
      "~/.cache/kdev-control/runs/6032/attempt2/review/unit"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/review/red-plugin": "7955e6476c7ba60d0b50dd640acb7f508d6fb17ec0102ee345c912118080dfe2",
      "~/.cache/kdev-control/runs/6032/attempt2/review/red-agent": "8a8d0f5f79781609a88e4faab52cdd0ce6441335f206c1a1249f7680b5efcbbc",
      "~/.cache/kdev-control/runs/6032/attempt2/review/agent3": "cb8add79877f143207785ace6f9051082dffe2cc15ca5962bb341b3aa48c5258",
      "~/.cache/kdev-control/runs/6032/attempt2/review/unit": "75a42b60e671683b5026d96d5afefc1955b461390dde54d1fd6ef8812ee78a75"
    },
    "verdict": "pass",
    "resolution": "Restricted negotiation to the proven pin and a registered hook. Prioritized owned live facts. Added typed reconfirmation on the existing configuration loop, reset events and unsupported candidate release."
  },
  {
    "id": "managed-shell",
    "attempt": 5,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "11f4b3ee37f359b0fc77bb561c4c83ed06d17f895de2273031ae2eb595757426",
    "observed": "All five packaged tests ran with no skips. Both automatic and shared delivery matched the exact notices on managed 2.6.7.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/packaged",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/artifact",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/ts"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/packaged": "a41ced44093a118c1ce29e77fccd7b0bb6569ef301a9bacf3153f65554b8f620",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/artifact": "e3361720b35d0c178682746ba1357d90a6a2fef05f4d833f1a4854943117b62d",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/ts": "16a9cef6c470fc2f142e0a47201c912e0d7ac4aecd543757545074b8a9931e0b"
    },
    "verdict": "pass",
    "resolution": "Reran qualification with the clarified cross-entry contract. The provider and embedded artifact are unchanged."
  },
  {
    "id": "unsupported",
    "attempt": 5,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "11f4b3ee37f359b0fc77bb561c4c83ed06d17f895de2273031ae2eb595757426",
    "observed": "The plugin suite, ACP 1 claim, ACP 2 negative control, lease recovery and unsupported candidate release passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/unit",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/agent"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/unit": "28fd3186f81ea4ef739d167027d56d5065823c2a08aba5496abce16fa9290732",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/agent": "7f0305e47a50a0a66c70a60765d7b156dab84d94e9894878b646f2df46b1f5a3"
    },
    "verdict": "pass",
    "resolution": "Reran qualification with the clarified cross-entry contract. The provider and embedded artifact are unchanged."
  },
  {
    "id": "managed-shell",
    "attempt": 6,
    "revision": "5b72bca698a21fc03da1ecfd929da716a231f11a with workspace changes",
    "digest": "4e85f91a12b210c89902c317f31288af0a595d860fa8851892e894197b3aa082",
    "observed": "All five managed packaged cases passed with the embedded artifact, including automatic and shared exact notice delivery.",
    "resolution": "Rechecked provider qualification after adopting the shared background job list.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/ui/packaged",
      "~/.cache/kdev-control/runs/6032/ui/artifact"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/ui/packaged": "0f4f66cbeb7373f932b738852df62f48f3b00059f79a0eeaab1bfc400218adae",
      "~/.cache/kdev-control/runs/6032/ui/artifact": "3919fe478e08695761b15de2fb3a14c6311bbfc64986a00857e2027c2fc35bdd"
    },
    "verdict": "pass"
  },
  {
    "id": "unsupported",
    "attempt": 6,
    "revision": "5b72bca698a21fc03da1ecfd929da716a231f11a with workspace changes",
    "digest": "4e85f91a12b210c89902c317f31288af0a595d860fa8851892e894197b3aa082",
    "observed": "Plugin unit checks and the ACP 2 negative control passed. A foreground timeout carries its optional description, and a candidate without description has no title from command arguments.",
    "resolution": "Preserved the OpenCode description from the initial ACP shell frame.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/ui/plugin-unit",
      "~/.cache/kdev-control/runs/6032/ui/backend",
      "~/.cache/kdev-control/runs/6032/ui/adapter",
      "~/.cache/kdev-control/runs/6032/ui/backend-final"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/ui/plugin-unit": "bd3a2bdaedeab93c91fabebc0d13cbc7bcc98b6f19c961a2851b1a7ae7d62318",
      "~/.cache/kdev-control/runs/6032/ui/backend": "eb6a4538e931a68b12ee3b068606fe692fe10cbd523a33584aa043f35ff14424",
      "~/.cache/kdev-control/runs/6032/ui/adapter": "45fe5c2279cf1d640a6e5bb26156e6fff9a98bf0bdedcee43b986efdb580f2c4",
      "~/.cache/kdev-control/runs/6032/ui/backend-final": "573427298a02afa5f56ec97d67e374a8f73bb30170231cb6077bb3fd6f22359c"
    },
    "verdict": "pass"
  }
]
```
