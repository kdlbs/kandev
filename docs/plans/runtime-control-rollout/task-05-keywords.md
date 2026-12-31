---
id: "05-keywords"
specification_version: 1
title: "Fold keyword context into routing"
status: in_progress
wave: 5
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-ROLLOUT-005
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-005.1
  - AC-PLATFORM-ROLLOUT-005.2
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Fold keyword context into routing

## Summary

Retire features.providerKeywordContext and KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT. Leave dynamic routing opt-in. Preserve the classifier and narrow its use to verified dynamic attempts under the parent setting.

## Scope and exclusions

Replace the child config and resolver setter with parent-derived admission. Trace launch, streamed failure, utility, history and fixed continuation consumers from the design. Keep the existing known-signature order and safe-action constraints. Update provider-error-signatures AC-AGENTS-PROVIDER-ERROR-SIGNATURES-002.1 and its design at cutover. Add the manifest upgrade note to public configuration and operations. Keep explicit old false inert under parent true.

No routing promotion, fixed-profile keyword enrollment, new classifier vocabulary or change to shared backoff.

## Acceptance

- AC-PLATFORM-ROLLOUT-005.1 Same classification and allowed action as prior child-on for eligible inputs. Known precedence preserved. No new automatic action from ambiguous or unsafe evidence
- AC-PLATFORM-ROLLOUT-005.2 Only the parent remains. Child PATCH rejected. Fixed classification, retry and metadata reads match child-off. Parent off never enriches. Parent on still honors fixed circuit admission

## ASCII UI preview

### UI-05 — Fold keyword context into routing

AC-PLATFORM-ROLLOUT-005.1 and AC-PLATFORM-ROLLOUT-005.2. Desktop and phone use one scrolling column. Preserve wrapping, keyboard focus and touch actions. Removed cards have no placeholder. Labels illustrate the required state order.

```text
Feature Toggles > Dynamic agent routing  [Off]
Routing on > Eligible failure > Recovery action
Ambiguous evidence > Manual recovery
```

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/profiles/profiles_test.go",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/common/config/catalog.go",
    "apps/backend/internal/common/config/catalog_test.go",
    "apps/backend/internal/common/config/config_test.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/registry_test.go",
    "apps/backend/internal/runtimeflags/config_test.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/lib/state/slices/features/features-contract.test.ts",
    "apps/backend/internal/orchestrator/provider_keyword_context.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/dynamic_launch_failure.go",
    "apps/backend/internal/orchestrator/provider_interruption_continuation.go",
    "apps/backend/internal/orchestrator/event_handlers_transient.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/dynamic_unclassified_fallback_test.go",
    "apps/backend/internal/agent/runtime/dynamic_resolver.go",
    "apps/backend/internal/agent/runtime/dynamic_resolver_test.go",
    "apps/backend/internal/agent/runtime/dynamic/conductor_test.go",
    "apps/backend/internal/agent/runtime/keyword_context.go",
    "apps/backend/internal/agent/runtime/dynamic/keyword_context.go",
    "apps/backend/internal/agent/runtime/routingerr/classify_test.go",
    "apps/backend/internal/agent/runtime/fixed_profile_circuit_test.go",
    "apps/web/e2e/helpers/dynamic-unclassified-fallback.ts",
    "apps/web/e2e/tests/session/dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/settings/dynamic-agent-single-flag.spec.ts",
    "apps/web/e2e/tests/session/mobile-dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/settings/mobile-dynamic-agent-single-flag.spec.ts",
    "apps/backend/cmd/mock-agent/unclassified_fallback.go",
    "apps/backend/cmd/mock-agent/dynamic_unclassified_fallback_test.go",
    "apps/backend/internal/orchestrator/steer_test.go"
  ],
  "scenarios": [
    {
      "id": "dynamic-keyword",
      "ac": [
        "AC-PLATFORM-ROLLOUT-005.1"
      ],
      "owner": "05-keywords",
      "setup": "Two dynamic candidates, parent on, retired child false in saved settings and environment",
      "action": "Inject a bounded unmatched diagnostic from the structural status fixtures at launch and before first output. Repeat with a known rule, tie, quoted example and post-output failure",
      "expected": "Same classification and allowed action as prior child-on for eligible inputs. Known precedence preserved. No new automatic action from ambiguous or unsafe evidence",
      "check": "Extend TestClassifyKeywordDisabledAndKnownPriority and TestNamedProviderFailureExactConsumerBoundary. Extend dynamic-unclassified-fallback desktop and phone with a keyword-only fixture asserting route reason and dispatch count, separate from generic unknown failures.",
      "surfaces": [
        "desktop/eligible",
        "desktop/manual",
        "phone/eligible",
        "phone/manual"
      ]
    },
    {
      "id": "fixed-baseline",
      "ac": [
        "AC-PLATFORM-ROLLOUT-005.2"
      ],
      "owner": "05-keywords",
      "setup": "Fixed task with valid diagnostic, equivalent dynamic fixture and prior child overrides in both directions",
      "action": "Toggle parent across restarts. Replay the same failure on fixed, missing-owner, continuation and utility paths. Inspect parent card, boot API and stale PATCH",
      "expected": "Only the parent remains. Child PATCH rejected. Fixed classification, retry and metadata reads match child-off. Parent off never enriches. Parent on still honors fixed circuit admission",
      "check": "Extend TestFixedProfileCircuitUsesDynamicRoutingFlag, TestNamedProviderFailureExactConsumerBoundary and both dynamic-agent-single-flag specs. Compare retry, binding reads, history size and stale override responses.",
      "surfaces": [
        "desktop/parent-off",
        "desktop/parent-on",
        "phone/parent-off",
        "phone/parent-on"
      ]
    }
  ]
}
```

## Verification

A global substitution changes fixed-profile recovery. Require matched fixed and dynamic traces before accepting the fold. Capture a complete opt-in pilot and independent release evidence before considering graduation. Run from root after manifest setup. Use the existing registry collision and completeness tests and check all three profiles, former true and false overrides, direct API writes and desktop and phone discovery. Record before and after results, scenario captures and release notes in Results. Update the scenario inputs for any new fixtures before recording evidence.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/runtimeflags ./internal/common/config ./internal/profiles)
(cd apps/backend && go test -trimpath ./internal/agent/runtime ./internal/agent/runtime/dynamic ./internal/agent/runtime/routingerr ./internal/orchestrator ./internal/utility/service -run 'Keyword|NamedProviderFailure|FixedProfileCircuit|Dynamic|Continuation|Transient')
(cd apps && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts lib/ui/parked-projection-no-flag.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/session/dynamic-unclassified-fallback.spec.ts tests/settings/dynamic-agent-single-flag.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-dynamic-unclassified-fallback.spec.ts tests/settings/mobile-dynamic-agent-single-flag.spec.ts)
git diff --check
```

## Files likely touched

See scenario inputs and the [upgrade notes](plan.md#upgrade-notes-for-orders-02-05-and-06). Update affected localizations and public guides.

## Dependencies

None within this package. Serialize shared registry and profile edits.

## Risks

A global substitution changes fixed-profile recovery. Require matched fixed and dynamic traces before accepting the fold. Capture a complete opt-in pilot and independent release evidence before considering graduation.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md) and [design](../../specs/platform/system-design/runtime-control-rollout.md).

## Resume

```json
{
  "progress": "Completed the keyword-context fold into dynamic routing, removed the child flag, added keyword-only mock/E2E coverage, and updated guidance/contracts. Linked browser specs now pass locally; release evidence is still open.",
  "files": "Parent-derived keyword admission, endpoint/runtime flag removal, routing tests, keyword-only mock/E2E fixtures, updated specs and public guides recorded in Scenarios inputs.",
  "evidence": "Focused Go and web checks passed. Rebased onto origin/main 4efa800ddc; local browser runs on 2026-12-30, repeated after the rebase: dynamic-unclassified-fallback and dynamic-agent-single-flag specs passed in chromium and mobile-chrome. No surface captures, production-profile pilot or version 1 receipt is recorded, and these runs do not prove every scenario variant.",
  "remaining": "Production-profile opt-in keyword pilot; a reviewed capture for every surface; version 1 receipts.",
  "next": "Run the disposable production-profile pilot, map each scenario surface to a reviewed capture, retain proof files in an allowed location, then write version 1 Results receipts.",
  "code_complete": true
}
```

## Results

Retired `features.providerKeywordContext` / `KANDEV_FEATURES_PROVIDER_KEYWORD_CONTEXT`. Contextual classification now derives from the enabled dynamic-routing resolver and verified dynamic attempts only; fixed, continuation, utility and non-route paths use baseline classification. Preserved known precedence, safety fences and credential-account scope. Updated provider-error-signature docs and public guides; focused runtime/orchestrator tests and contracts passed.
