---
id: "01-codex-evidence-gate"
specification_version: 1
title: "Gate Codex replacement on evidence, not version"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.2
  - AC-AGENTS-MCP-APPLY-001.5
  - AC-AGENTS-MCP-APPLY-001.7
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Task 01: Gate Codex replacement on evidence, not version

## Summary

Remove the Codex release allowlist and make the live evidence strict enough to replace it. Today a missing terminal list decodes to an empty one, so an unknown provider could look idle.

## In scope

- Remove `replacementProviderVersion` and the version test from the support and readiness checks.
- In `FetchAllBackgroundTerminals`, reject any page whose `data` is omitted or null. Accept an explicit `[]`. Apply this to every page.
- Keep the live activity refresh on its existing error path, which leaves the last known terminals in place.
- Delete `TestProviderReplacementSupportRequiresProvenNativeVersion` and `TestManagedCodexDefaultSupportsProviderReplacement`.
- Extend `TestProviderReplacementRequiresSettledNativeHistoryAndFreshCatalog` with an unlisted version and with method-not-found, omitted, null and second-page-null terminal data.
- Extend the preparation tests in `server/api`. Unverifiable terminal evidence must be refused with the same process still running and admission open. `TestProviderReplacementUncertainSourceCatalogKeepsProviderLive` is the pattern and already covers the catalog.
- Add one rule to `apps/backend/internal/agentctl/AGENTS.md`: gate provider features on capabilities or live evidence. Use a minimum version only when no signal exists, and never an exact release list.

## Out of scope

- Other version gates.
- Fixing the flaky native conformance test.

## Acceptance

- An unlisted Codex version can apply task MCP changes only when all evidence is present and valid.
- Omitted or null terminal data on any page never authorizes a stop. The change stays pending with a reason.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/background_work.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/background_work_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go",
  "apps/backend/pkg/codexappserver/types.go",
  "apps/backend/internal/agentctl/server/api/provider_preparation.go",
  "apps/backend/internal/agentctl/server/api/provider_replacement_test.go",
  "apps/backend/internal/agentctl/AGENTS.md"
 ],
 "scenarios": [
  {
   "id": "codex-evidence-gate",
   "ac": [
    "AC-AGENTS-MCP-APPLY-001.2",
    "AC-AGENTS-MCP-APPLY-001.5",
    "AC-AGENTS-MCP-APPLY-001.7"
   ],
   "setup": "Stub app-server with an unlisted version",
   "action": "Check readiness with complete, missing, null and paged terminal data",
   "expected": "Only complete evidence is ready",
   "check": "Go tests in codexappserver",
   "owner": "01-codex-evidence-gate",
   "surfaces": []
  },
  {
   "id": "codex-prepare-refusal",
   "ac": [
    "AC-AGENTS-MCP-APPLY-001.2",
    "AC-AGENTS-MCP-APPLY-001.5",
    "AC-AGENTS-MCP-APPLY-001.7"
   ],
   "setup": "Running provider whose terminal evidence is unverifiable",
   "action": "Prepare a replacement",
   "expected": "Conflict response, same process generation, admission open, change pending",
   "check": "Go tests in server/api",
   "risk": "high",
   "cadence": "early",
   "owner": "01-codex-evidence-gate",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/codexappserver ./pkg/codexappserver)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestProviderReplacement' ./internal/agentctl/server/api)
# Optional native check. Set KANDEV_CODEX_MCP_CONFORMANCE_BIN to a Codex 0.180.0 binary. It is flaky, so compare repeated runs.
(cd apps/backend && go test -trimpath -tags fts5 -timeout 900s -count=10 -v -run '^TestProviderReplacementManagedCodexConformance$' ./internal/agentctl/server/api)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/provider_replacement_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/background_work.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/background_work_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go`
- `apps/backend/pkg/codexappserver/types.go`
- `apps/backend/internal/agentctl/server/api/provider_preparation.go`
- `apps/backend/internal/agentctl/server/api/provider_replacement_test.go`
- `apps/backend/internal/agentctl/AGENTS.md`

## Dependencies

None.

## Risks

- A release could keep a method but change its meaning. The host workload scan and the same-conversation check remain as safeguards.

## Parallelism

`sequential`

## Results

```json
[
 {
  "id": "codex-evidence-gate",
  "attempt": 1,
  "revision": "893ffb5907",
  "digest": "998ceed427eb70410a286eb9306c7d7a6de7f31b65568292d6195256bba6db8d",
  "observed": "codexappserver and pkg/codexappserver tests pass; unlisted version is ready only with complete terminal evidence",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/runtime-pin-repair/codex.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/runtime-pin-repair/codex.log": "ba774d64641991d7eeb83634dba49ca12e09a7e2776c52c448f0cf7fa3132ade"
  },
  "verdict": "pass"
 },
 {
  "id": "codex-prepare-refusal",
  "attempt": 1,
  "revision": "893ffb5907",
  "digest": "998ceed427eb70410a286eb9306c7d7a6de7f31b65568292d6195256bba6db8d",
  "observed": "Replacement preparation tests pass; unverifiable evidence is refused with the provider still live",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/runtime-pin-repair/prepare.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/runtime-pin-repair/prepare.log": "e154f0cbf55f8bd9784c2a8f38e0ee5c63dca9de4c3010bfae2dbb644490d366"
  },
  "verdict": "pass"
 }
]
```

Native conformance with Codex 0.180.0: 3 runs passed and 1 failed at the safe-boundary evidence step, consistent with the flakiness recorded in the plan.
