---
id: "01-restore-booleans"
specification_version: 1
title: Restore typed booleans after context reset
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
acceptance_criteria:
  - AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12
system_design:
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
---

# Restore typed booleans after context reset

## Summary

Reset forwards legacy strings directly to a strict boolean setter. Convert
only eligible outgoing values in the shared restore loop.

## In scope

Start with the existing ReappliesSessionRuntimeConfig test. Save ultracode
as off and advertise it as boolean in the fresh catalog. Observe the failing
request assertion before changing production code. Extend the existing
restart fallback fixture with the opposite value.

After model and mode restore, resolve the replacement catalog once for
filtering and typing. Check session and effective model when consulting
newer client evidence via GetSessionModelEvidence. Extract the unique ID
lookup from startupOptionValue and reuse startupBooleanValue for booleans.
Ignore its match flag during reset. Keep the sorted setter loop and first error.

## Out of scope

No new startup policy, Codex speed translation, provider exceptions, storage
updates, validator changes, prompt scheduling, concurrency or ownership changes.
Pause and resume use existing startup coverage. No UI or session repair.

## Acceptance

1. Reset and restart send the captured boolean meaning even when fresh defaults differ or already match.
2. Selects keep their tokens. Missing, stale or duplicate type evidence cannot authorize conversion. Captured values stay immutable.
3. Rejections still prevent readiness and automatic dispatch. Startup behavior stays intact.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_reset_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go"
  ],
  "scenarios": [
    {
      "id": "reset-types",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12"],
      "owner": "01-restore-booleans",
      "risk": "high",
      "cadence": "early",
      "setup": "Save off and on with a mixed replacement catalog and conflicting old types.",
      "action": "Reset context with model and mode restoration.",
      "expected": "Only unique current booleans convert. Model and mode precede sorted option writes and readiness.",
      "check": "TestManager_ResetAgentContext_ReappliesSessionRuntimeConfig checks exact WebSocket payloads, unchanged inputs and ready state.",
      "surfaces": []
    },
    {
      "id": "fallback-and-errors",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12"],
      "owner": "01-restore-booleans",
      "cadence": "focused",
      "setup": "Force process fallback with a saved on value. Separately reject a setter on each restore path.",
      "action": "Reset through fallback and run rejection controls.",
      "expected": "Replacement receives true. Rejections surface restoration errors without readiness or a prompt.",
      "check": "Inspect fallback and FailsClosedOnRuntimeConfigRestore WebSocket traces and status assertions in the focused Go run.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the first command for the initial failure and focused pass. Then run the
combined checks. Include canonical true/false, another boolean ID, literal off,
invalid tokens, missing and duplicate IDs, and a stale boolean replaced by a
select. The highest risk is silently changing a valid selection. Inspect the
recorded values and action order, including no prompt on error. Keep test
output and the observed payload assertions with each result.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run '^TestManager_ResetAgentContext_ReappliesSessionRuntimeConfig$')
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run '^(TestManager_(ResetAgentContext|RestartAgentProcess)_(ReappliesSessionRuntimeConfig|FallbackReusesCapturedRuntimeConfig|FailsClosedOnRuntimeConfigRestore)|TestInitializeAndPromptWithLayersBooleanReplay|TestRestoreRuntimeConfigOptionValueRequiresUniqueBooleanType|TestRestoreSessionRuntimeConfigCatalogUsesCurrentSessionAndModelEvidence|TestStartupOptionValueCodexSpeed)$')
gofmt -l apps/backend/internal/agent/runtime/lifecycle/{manager_interaction,session_model_options,manager_interaction_runtime_config_reset_test}.go
git diff --check
```

## Files likely touched

Under apps/backend/internal/agent/runtime/lifecycle/ change manager_interaction.go,
session_model_options.go and manager_interaction_runtime_config_reset_test.go.
Reuse the mock in manager_interaction_test.go.

## Dependencies

None.

## Risks

Buffered updates can leave old option types in the execution cache. Verify the
fresh session and model before converting. Avoid startup write suppression.

## Parallelism

Sequential.

## Inputs

Use the linked design's context reset section and existing startup boolean tests.

## Results

```json
[
  {
    "id": "reset-types",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24 with the regression assertion before the production fix",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "The reset WebSocket assertion failed as expected: ultracode was expected to be false but the outgoing payload still contained off.",
    "evidence": ["~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt"],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt": "1a8c3c1b51ab8a66090d8e1752df3ea831d0f22da1b3674667b598122fef6250"
    },
    "verdict": "fail",
    "resolution": "The outgoing restore path was using captured strings without converting a unique current boolean option."
  },
  {
    "id": "reset-types",
    "attempt": 2,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24 with dirty implementation and test inputs",
    "digest": "8ecec917c054727704c65305078aee8a6a718f2af0bf225d3b0a6316a16c6b2a",
    "observed": "Reset writes were sorted and contained alpha=enabled, canonical=true, choice=off, ultracode=false, and zeta=max. The fresh boolean type overrode the conflicting old type; values changed after capture did not replace the saved snapshot. The execution reached ready.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/focused-go.log",
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/focused-go.log": "90dfd6b591ca7de546b673a81cbfd1cb5fc88baab081ec9a2ce046d910d2f3c8",
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt": "1a8c3c1b51ab8a66090d8e1752df3ea831d0f22da1b3674667b598122fef6250"
    },
    "verdict": "pass",
    "resolution": "Converted only exact legacy boolean aliases after resolving the replacement catalog for the effective model."
  },
  {
    "id": "fallback-and-errors",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24 with dirty implementation and test inputs",
    "digest": "8ecec917c054727704c65305078aee8a6a718f2af0bf225d3b0a6316a16c6b2a",
    "observed": "The process restart fallback sent captured on as true. Setter rejection still failed reset and restart before readiness; the reset trace ended on the rejected option write without a prompt or ready event.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/focused-go.log",
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/focused-go.log": "90dfd6b591ca7de546b673a81cbfd1cb5fc88baab081ec9a2ce046d910d2f3c8",
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt": "1a8c3c1b51ab8a66090d8e1752df3ea831d0f22da1b3674667b598122fef6250"
    },
    "verdict": "pass"
  }
]
```

## Resume

```json
{
  "progress": "Implemented typed boolean restoration and completed the focused lifecycle verification.",
  "files": "manager_interaction.go, session_model_options.go, manager_interaction_runtime_config_reset_test.go",
  "evidence": "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/focused-go.log and payload-observations.txt",
  "remaining": "Independent review and hosted CI remain with their assigned owners.",
  "next": "Review the current local candidate and the focused reset/restart wire assertions."
}
```
