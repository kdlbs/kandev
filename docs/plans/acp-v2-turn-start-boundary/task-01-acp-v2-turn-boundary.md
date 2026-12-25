---
id: "01-acp-v2-turn-boundary"
specification_version: 1
title: "Record ACP v2 prompt boundaries"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-ACP-V2-002
acceptance_criteria:
  - AC-AGENTS-ACP-V2-002.5
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Record ACP v2 prompt boundaries

## Summary

Make ACP v2 publish the same per-turn boundary and probe baseline as the v1
adapter so background parking attestation cannot outlive its turn.

## In scope

- Record a fresh per-episode turn start immediately before ACP v2 provider
  prompt dispatch and emit one ordered `turn_started` event carrying the
  session ID.
- Return the recorded turn start from `RecordedTurnStart`, clear it on a
  native session change, and preserve the provider-MCP resume fallback.
- Keep aborted admission and unsolicited root-state continuation free of
  fabricated boundaries; update adapter fixtures and add regression tests.
- Update the ACP v2 requirement and system design with the boundary contract.

## Out of scope

- Changes to orchestrator parking policy, probe process selection, timers,
  protocol wire fields, or frontend status rendering.
- A new turn boundary for provider-initiated continuations that do not
  dispatch a prompt.

## Acceptance

1. A dispatched ACP v2 prompt records a new turn baseline and emits one
   `turn_started` event before the provider request; each later prompt
   advances the baseline while the session attach time remains unchanged.
2. Aborted admission and unsolicited wake transitions do not establish or
   advance the prompt boundary; a native session change clears it and MCP
   resume keeps its existing fallback.
3. The full adapter suite and existing orchestrator turn-boundary/parking
   consumers remain green.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6184.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/configuration_command_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/provider_replacement.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn_boundary_test.go"
  ],
  "scenarios": [
    {
      "id": "prompt-boundary",
      "ac": ["AC-AGENTS-ACP-V2-002.5"],
      "owner": "01-acp-v2-turn-boundary",
      "setup": "Attach a fresh ACP v2 session and dispatch prompts, an aborted admission, and an unsolicited provider wake.",
      "action": "Observe turn_started and RecordedTurnStart before and after each transition, including a second prompt and provider-MCP resume.",
      "expected": "Each dispatched prompt emits a session-scoped turn_started and advances its own baseline from a non-session-attach value; aborted admission and unsolicited wake emit nothing and leave the prior baseline; MCP resume keeps its fallback baseline.",
      "check": "(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -run '^(TestPromptRecordsPerTurnBoundaryAndEmitsTurnStarted|TestAbortedPromptAdmissionDoesNotStartTurnBoundary|TestUnsolicitedProviderWakeDoesNotAdvanceRecordedTurnStart|TestNativeSessionChangeClearsRecordedTurnStart|TestProviderReplacementV2)$' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "adapter-regression",
      "ac": ["AC-AGENTS-ACP-V2-002.5"],
      "owner": "01-acp-v2-turn-boundary",
      "setup": "Run the complete ACP v2 adapter package, including background projection, scheduled prompt admission, provider replacement, and error/notification recovery.",
      "action": "Exercise all adapter wire and lifecycle tests with the new turn_started event in the ordered stream.",
      "expected": "All existing ACP v2 event ordering, fixture, background-work, and prompt tests remain green.",
      "check": "(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -count=1)",
      "surfaces": []
    },
    {
      "id": "consumer-clearing",
      "ac": ["AC-AGENTS-ACP-V2-002.5"],
      "owner": "01-acp-v2-turn-boundary",
      "setup": "Run orchestrator tests for turn_started clearing attestation and parked projection, plus probe/no-attestation controls.",
      "action": "Verify the existing ordered stream consumer clears background attestation at turn_started and the parked projection follows live/settled/unknown probe outcomes.",
      "expected": "turn_started clears observed detached state without needing a separate session-state change; no-attestation and settled-probe paths stay unparked while live attested outcomes park.",
      "check": "(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestHandleAgentStreamEvent_TurnStartedClearsObservedDetachedLaunch|TestHandleAgentStreamEvent_TurnStartedClearsParkedProjectionWithoutStateChange|TestSettleParkedProjectionSync_NoAttestation_NeverProbes|TestSettleParkedProjectionSync_AttestedButSettled_NotParked)$' -count=1 -v)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -run '^(TestPromptRecordsPerTurnBoundaryAndEmitsTurnStarted|TestAbortedPromptAdmissionDoesNotStartTurnBoundary|TestUnsolicitedProviderWakeDoesNotAdvanceRecordedTurnStart|TestNativeSessionChangeClearsRecordedTurnStart|TestProviderReplacementV2)$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestHandleAgentStreamEvent_TurnStartedClearsObservedDetachedLaunch|TestHandleAgentStreamEvent_TurnStartedClearsParkedProjectionWithoutStateChange|TestSettleParkedProjectionSync_NoAttestation_NeverProbes|TestSettleParkedProjectionSync_AttestedButSettled_NotParked)$' -count=1 -v)
(cd apps/backend && go vet ./internal/agentctl/server/adapter/transport/acpv2 ./internal/orchestrator)
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
PYTHONPATH=../.tools/pydeps python3 scripts/plan.py validate docs/plans/acp-v2-turn-start-boundary
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/configuration_command_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/provider_replacement.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn_boundary_test.go`
- `.changelog/pr-6184.json`
- This plan and work order plus the ACP v2 requirement/system design.

## Dependencies

None.

## Risks

No prompt-boundary advance occurs for a provider-initiated continuation that
does not dispatch a prompt, preserving the documented conservative probe
bias. The per-turn baseline removes older long-lived services from the probe
window, which is required to clear false parking after background completion.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "prompt-boundary",
    "attempt": 1,
    "observed": "Focused adapter tests pass. A fresh session has no baseline until prompt dispatch; each dispatched prompt emits turn_started and advances its own timestamp beyond session attach; an aborted admission and an unsolicited provider wake do not advance the baseline; a native session replacement clears it; MCP resume keeps its fallback baseline.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-boundary-tests.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-boundary-tests.txt": "0e7034a31b04925e518586135b8389e1490cb02a64687621f96e6b1cca52bac3"
    },
    "digest": "90e3160c121a2ee90e08c78272f1a55753368943c5d56bb85f47bd05a00386f6",
    "verdict": "pass",
    "revision": "e8678b666 dirty worktree inputs"
  },
  {
    "id": "adapter-regression",
    "attempt": 1,
    "observed": "The complete ACP v2 adapter package passes after updating fixtures to consume the new ordered turn_started event, and the same package passes under the race detector.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-acpv2-package-tests.txt",
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-acpv2-race.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-acpv2-package-tests.txt": "94b784399147ccc309e612ac6b1e789de922a1508975d351194332684df5c3bc",
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-acpv2-race.txt": "cb9d6189dc60b2d83bac14b2aed7b25e2cd3615fcc6cad4e64e4081d92577f81"
    },
    "digest": "90e3160c121a2ee90e08c78272f1a55753368943c5d56bb85f47bd05a00386f6",
    "verdict": "pass",
    "revision": "e8678b666 dirty worktree inputs"
  },
  {
    "id": "consumer-clearing",
    "attempt": 1,
    "observed": "Orchestrator turn_started clears observed detached attestation and parked projection without a session-state change; no-attestation never probes and an attested settled probe does not park.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-parking-consumer-tests.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-v2-turn-start-boundary/backend-parking-consumer-tests.txt": "ff67c92967fb3267d2ed904fbd46e305f5bd47e198633f363849596114e7bd71"
    },
    "digest": "90e3160c121a2ee90e08c78272f1a55753368943c5d56bb85f47bd05a00386f6",
    "verdict": "pass",
    "revision": "e8678b666 dirty worktree inputs"
  }
]
```
