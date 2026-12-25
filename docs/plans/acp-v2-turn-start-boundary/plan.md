---
created: 2026-12-25
status: implemented
requirements:
  - REQ-AGENTS-ACP-V2-002
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Record per-turn boundaries in ACP v2

## Overview

ACP v2 reported the session attach timestamp as its recorded turn start and
never emitted `turn_started`. The orchestrator therefore kept background
parking attestation across later turns, and the liveness probe compared
processes against the whole session lifetime. A long-lived dev server started
earlier in the session could keep a task parked after every background job
had already ended and an automatic wake turn had reached `WAITING_FOR_INPUT`.

## Scope

Record a fresh turn-start baseline at every ACP v2 prompt dispatch and emit
the existing `turn_started` event through the ordered projection gate before
the provider request. Preserve the provider-MCP resume baseline fallback and
the existing deliberate behavior for a provider-initiated continuation with
no prompt dispatch. Keep a separate provider-generation baseline for
task-MCP replacement safety so restored sessions remain eligible before their
first prompt and older provider-owned work still blocks retirement. No
orchestrator or frontend behavior changes.

## Technical approach

Keep `sessionStarted` for provider-MCP replacement readiness and add a
separate per-turn timestamp in the ACP v2 adapter. Record it immediately
before `client.Prompt` in `admittedPrompt.run` and add a session-only
`turn_started` event in the same ordered batch. Do not record or emit for an
admitted-but-aborted prompt or an unsolicited root-state transition.

Return the per-turn baseline from `RecordedTurnStart`. Clear it on a native
session change; provider-MCP resume seeds a fallback only when no baseline is
present, matching the v1 adapter. Keep `RecordedProviderSettlementStart`
returning the provider-generation attach time and have agentctl replacement
settlement prefer that accessor while retaining the old fallback for other
adapters. Update the adapter fixtures to consume the new event explicitly and
add focused boundary tests.

## Tests

- `TestPromptRecordsPerTurnBoundaryAndEmitsTurnStarted` verifies the event,
  a fresh baseline after each prompt, and that the baseline is not the
  session attach timestamp.
- `TestAbortedPromptAdmissionDoesNotStartTurnBoundary` verifies an aborted
  admission leaves no baseline and emits nothing.
- `TestUnsolicitedProviderWakeDoesNotAdvanceRecordedTurnStart` verifies an
  unsolicited root-state wake keeps the prior boundary.
- `TestNativeSessionChangeClearsRecordedTurnStart` verifies a replacement
  native session clears both the old and new prompt baselines.
- `TestUnsolicitedProviderWakePreservesRecordedTurnStart` proves a populated
  baseline survives an unsolicited wake and no extra `turn_started` is emitted.
- `TestProviderReplacementSettlementUsesGenerationBaseline` proves the
  generation baseline exists before the first prompt and does not move when a
  prompt establishes the liveness baseline.
- Provider-replacement API tests exercise the separate settlement accessor
  while existing Codex/ACP replacement tests cover the fallback path.
- The full ACP v2 adapter package plus orchestrator turn-start/parking
  consumers guard event ordering, background work, provider replacement,
  and the attestation-clearing path.

## Work orders

- [x] [Task 01: Record ACP v2 prompt boundaries](task-01-acp-v2-turn-boundary.md)

## Verification results

- Focused boundary tests and the full ACP v2 adapter package pass.
- Orchestrator turn-start clearing and parking projection tests pass.
- Go vet, spec lint, documentation validation, plan validation, and diff
  checks pass.
- Release highlight `.changelog/pr-6184.json` records the user-visible fix.

## Risks

The boundary is deliberately prompt-dispatch-based. A provider-initiated
continuation with no prompt dispatch does not advance the baseline and keeps
the existing conservative bias toward `live`; older processes started before
the dispatched prompt are now excluded from that probe window.
