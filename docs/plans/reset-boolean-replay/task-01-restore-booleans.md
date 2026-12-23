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

After model and mode restore, resolve replacement evidence once into separate
filter and type catalogs. Prefer newer client evidence via
GetSessionModelEvidence only for the new session and effective model. A partial
or display-only filter catalog can remove advertised model/mode categories but
cannot remove omitted captured IDs. Only a complete non-display catalog can
confirm an omitted ID is absent. A display-only catalog cannot authorize type
conversion; a matching verified report may. When the provider has no model
selector, allow explicit config-option evidence tagged to the new session even
with an empty model ID, and do not let the pre-reset cached model override it.
Keep this omission policy on the reset capture/replay path; startup and resume
must continue to drop IDs that are not verified by their active catalog. A
cached display-only state supplies filtering categories, not option types.
Extract the unique ID lookup from startupOptionValue and reuse
startupBooleanValue for booleans. Ignore its match flag during reset. Keep the
sorted setter loop and first error.

## Out of scope

No new startup policy, Codex speed translation, provider exceptions, storage
updates, validator changes, prompt scheduling, concurrency or ownership changes.
Pause and resume use existing startup coverage. No UI or session repair.

## Acceptance

1. Reset and restart send the captured boolean meaning even when fresh defaults differ or already match.
2. Selects keep their tokens. Missing, stale or duplicate type evidence cannot authorize conversion. A current-session report can establish types without a model selector. Captured values stay immutable.
3. During reset only, partial or display-only catalogs preserve omitted IDs; complete non-display catalogs still remove them. Known model/mode categories remain filtered. Startup and resume still drop unverified IDs.
4. Rejections still prevent readiness and automatic dispatch. Startup behavior stays intact.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_model_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_reset_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_catalog_reset_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_runtime_layers_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go",
    ".changelog/pr-6151.json"
  ],
  "scenarios": [
    {
      "id": "reset-types",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12"],
      "owner": "01-restore-booleans",
      "risk": "high",
      "cadence": "early",
      "setup": "Save off and on with a mixed replacement catalog, conflicting old types, a model-less current-session report, and partial/display-only catalogs that omit a saved ID.",
      "action": "Reset context with model and mode restoration.",
      "expected": "Only unique current booleans convert. A model-less current-session catalog remains usable and a prior model catalog cannot authorize conversion. During reset, partial/display-only omissions preserve captured IDs; complete catalogs, including settled-empty snapshots, remove absent IDs. Cached display-only state cannot authorize conversion without matching current-session evidence. Model and mode precede sorted option writes and readiness.",
      "check": "TestManager_ResetAgentContext_ReappliesSessionRuntimeConfig, TestManager_CaptureSessionRuntimeConfigOverlaysPersistedStateAfterLiveState, TestRestoreSessionRuntimeConfigCatalogUsesCurrentSessionAndModelEvidence, TestRestoreDisplayOnlyCatalogFiltersCategoriesWithoutAuthorizingTypes, TestRestoreDisplayOnlyCachedFallbackRequiresCurrentSessionTypes, and TestCaptureResetRuntimeConfigPreservesPartialCatalogOmissions check reset behavior.",
      "surfaces": []
    },
    {
      "id": "fallback-and-errors",
      "ac": ["AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12"],
      "owner": "01-restore-booleans",
      "cadence": "focused",
      "setup": "Force process fallback with a saved on value. Separately reject a setter on each restore path.",
      "action": "Reset through fallback and run rejection controls.",
      "expected": "Replacement receives true. Rejections surface restoration errors without readiness or a prompt. Startup/resume continue to drop partial-catalog IDs that are not verified.",
      "check": "Inspect fallback and FailsClosedOnRuntimeConfigRestore WebSocket traces and status assertions in the focused Go run; reset sanitizer regressions check partial, complete, settled-partial, and settled-empty omission policy. TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions checks startup remains strict for a partial catalog.",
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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run '^(TestManager_(ResetAgentContext|RestartAgentProcess)_(ReappliesSessionRuntimeConfig|FallbackReusesCapturedRuntimeConfig|FailsClosedOnRuntimeConfigRestore)|TestManager_CaptureSessionRuntimeConfigOverlaysPersistedStateAfterLiveState|TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions|TestInitializeAndPromptWithLayersBooleanReplay|TestRestoreRuntimeConfigOptionValueRequiresUniqueBooleanType|TestRestoreSessionRuntimeConfigCatalogUsesCurrentSessionAndModelEvidence|TestStartupOptionValueCodexSpeed|TestSanitizeResetRuntimeConfigOptionsPreservesPartialCatalogOmissions|TestSanitizeResetRuntimeConfigOptionsDropsOmissionsFromCompleteCatalog|TestSanitizeResetRuntimeConfigOptionsPreservesSettledPartialCatalogOmissions|TestSanitizeResetRuntimeConfigOptionsDropsOmissionsFromSettledEmptyCatalog|TestRestoreDisplayOnlyCatalogFiltersCategoriesWithoutAuthorizingTypes|TestRestoreDisplayOnlyCachedFallbackRequiresCurrentSessionTypes|TestCaptureResetRuntimeConfigPreservesPartialCatalogOmissions)$')
gofmt -l apps/backend/internal/agent/runtime/lifecycle/{manager_interaction,session_model_options,manager_interaction_runtime_config_reset_test,manager_interaction_runtime_config_catalog_reset_test,session_runtime_layers_test}.go
git diff --check
```

## Files likely touched

Under apps/backend/internal/agent/runtime/lifecycle/ change manager_interaction.go,
session_model_options.go, manager_interaction_runtime_config_reset_test.go,
manager_interaction_runtime_config_catalog_reset_test.go and
session_runtime_layers_test.go. Reuse the mock in manager_interaction_test.go.

## Dependencies

None.

## Risks

Buffered updates can leave old option types in the execution cache. Verify the
fresh session and model before converting. When no model selector exists,
require explicit config-option evidence from the replacement session and do
not fall back to the pre-reset model state. Treat display-only and partial
catalogs as incomplete: they can identify a listed category but cannot prove
that omitted saved options are absent or establish boolean types. Avoid startup
write suppression.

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
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-implement-20261223/payload-observations.txt"
    ],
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
  },
  {
    "id": "reset-types",
    "attempt": 3,
    "revision": "412a0cf92bd329e24442a959eefc32a6132b1290 plus model-less-session evidence correction",
    "digest": "3f6d6125e7693bb56e41f74696894234e5d016f41fde74ab97ffa478d49bbdbc",
    "observed": "The fresh current-session report with an empty model ID supplied ultracode as boolean despite the pre-reset cache advertising select. Reset, restart, and startup assertions passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-review-20261223/focused-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-review-20261223/focused-go.log": "81b111895bf2e9bbd5e3d8d90ff140a94cd85b717ef879d8fc888b04692e2ec9"
    },
    "verdict": "pass",
    "resolution": "Accepted session-tagged config evidence without a model ID and prevented fallback to the pre-reset model catalog."
  },
  {
    "id": "fallback-and-errors",
    "attempt": 2,
    "revision": "412a0cf92bd329e24442a959eefc32a6132b1290 plus model-less-session evidence correction",
    "digest": "3f6d6125e7693bb56e41f74696894234e5d016f41fde74ab97ffa478d49bbdbc",
    "observed": "The process restart fallback sent captured on as true. Setter rejections still failed before readiness or prompting, and the model-less catalog case passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-review-20261223/focused-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-review-20261223/focused-go.log": "81b111895bf2e9bbd5e3d8d90ff140a94cd85b717ef879d8fc888b04692e2ec9"
    },
    "verdict": "pass",
    "resolution": "Preserved restart and fail-closed behavior while accepting current-session evidence without a model selector."
  },
  {
    "id": "reset-types",
    "attempt": 4,
    "revision": "412a0cf92bd329e24442a959eefc32a6132b1290 plus partial/display-only catalog correction",
    "digest": "2420982872bb677bf4421f0845ac08f6328cf1b170b963fec39fd55856cf551e",
    "observed": "Partial, settled-partial, and display-only catalogs preserved omitted captured IDs while listed model categories were filtered. Complete and settled-empty catalogs removed absent IDs. Model-less current-session type evidence, reset, restart, startup boolean replay, stale and ambiguous evidence, and fail-closed restoration passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-review3-20261223/focused-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-review3-20261223/focused-go.log": "6915bc9b0ec4f3ac53b7240332e9a09d94e5f947faf7bdcc53e08be673f1b3c8"
    },
    "verdict": "pass",
    "resolution": "Separated catalog filtering from type conversion; only complete non-display catalogs confirm omitted IDs are absent, and only matching type evidence authorizes boolean conversion."
  },
  {
    "id": "fallback-and-errors",
    "attempt": 3,
    "revision": "412a0cf92bd329e24442a959eefc32a6132b1290 plus partial/display-only catalog correction",
    "digest": "2420982872bb677bf4421f0845ac08f6328cf1b170b963fec39fd55856cf551e",
    "observed": "The restart fallback still sent captured on as true. Setter rejections still failed before readiness or prompting. Partial and settled-partial omission cases preserved captured values; complete and settled-empty catalogs removed absent IDs.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-review3-20261223/focused-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-review3-20261223/focused-go.log": "6915bc9b0ec4f3ac53b7240332e9a09d94e5f947faf7bdcc53e08be673f1b3c8"
    },
    "verdict": "pass",
    "resolution": "Preserved restart and fail-closed behavior while preserving omitted options from partial catalogs."
  },
  {
    "id": "reset-types",
    "attempt": 5,
    "revision": "a65ed5dfdc3a1475c5f3b759286759d91b185b76 plus startup filtering and display-only type-evidence review fixes",
    "digest": "8043d22e3b2190edb107df970bb7e2ecbdcf7c3b2ad1e999e2241d73c54e2974",
    "observed": "Reset partial-catalog preservation and complete/settled-empty removal passed. Cached display-only state did not authorize boolean conversion without matching current-session type evidence, including missing and wrong-session evidence. Persisted capture overlay and current-session catalog controls passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-review4-20261223/focused-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-review4-20261223/focused-go.log": "638a4117bbfb978419aab1e34c1745b881769a4b59d0e9ebc7020f7029d5eba5"
    },
    "verdict": "pass",
    "resolution": "Kept cached display-only categories separate from types; only matching current-session evidence can authorize conversion."
  },
  {
    "id": "fallback-and-errors",
    "attempt": 4,
    "revision": "a65ed5dfdc3a1475c5f3b759286759d91b185b76 plus startup filtering and display-only type-evidence review fixes",
    "digest": "8043d22e3b2190edb107df970bb7e2ecbdcf7c3b2ad1e999e2241d73c54e2974",
    "observed": "Restart fallback still replayed captured on as true and reset/restart setter rejection remained fail-closed. Startup dropped the unverified retired key from a partial catalog; the requested persisted capture overlay regression passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/reset-boolean-replay-review4-20261223/focused-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/reset-boolean-replay-review4-20261223/focused-go.log": "638a4117bbfb978419aab1e34c1745b881769a4b59d0e9ebc7020f7029d5eba5"
    },
    "verdict": "pass",
    "resolution": "Kept partial-catalog omission preservation scoped to reset while startup and resume retain strict verified-ID filtering."
  }
]
```

## Resume

```json
{
  "progress": "Resolved the Review blockers for startup partial-catalog filtering and cached display-only type evidence; reran reset, restart fallback, catalog, and startup regressions.",
  "files": "manager_interaction.go, session_model_options.go, manager_interaction_runtime_config_reset_test.go, manager_interaction_runtime_config_catalog_reset_test.go, session_runtime_layers_test.go, the session-config requirement and design, and the reset-boolean work order",
  "evidence": "~/.cache/kdev-control/runs/reset-boolean-replay-review4-20261223/focused-go.log",
  "remaining": "Independent Review and hosted CI remain open on PR #6151.",
  "next": "Review the updated current-session evidence behavior at the pushed PR head."
}
```
