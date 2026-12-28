---
id: "04-catalog"
specification_version: 1
title: "Share agent discovery across concurrent readers"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.4
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
---

# Task 04: Share agent discovery across concurrent readers

## Summary

Join Registry.Detect sweeps by registry generation and preserve local policy admission. Allow bounded stale display only in the catalog. Separate installation, CLI, tool detection and model timings. Keep cold discovery and launch validation authoritative.

## In scope

Burst both endpoints, cancel the leader, expire a warm entry, invalidate during refresh, fail cold discovery, then retry and shut down.

## Out of scope

Live instance mutations, log suppression and changes to other work orders' contracts.

## Acceptance

- One sweep per generation serves eligible concurrent readers. Warm display returns before the blocked sweep ends. Explicit invalidation fences old data, denied requests see no cache and cold retry recovers.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/discovery/discovery.go",
    "apps/backend/internal/agent/discovery/discovery_test.go",
    "apps/backend/internal/agent/settings/controller/agent_discovery.go",
    "apps/backend/internal/agent/settings/controller/agent_discovery_test.go",
    "apps/backend/internal/agent/settings/handlers/handlers.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/agent/settings/controller/controller_test.go",
    "apps/backend/internal/agent/discovery/host_cli_sweep_budget_test.go"
  ],
  "scenarios": [
    {
      "id": "catalog-under-load",
      "ac": [
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.4"
      ],
      "owner": "04-catalog",
      "setup": "Use counted fake binaries, two HTTP consumers, a controllable clock, a denied caller and a blocked sweep.",
      "action": "Burst both endpoints, cancel the leader, expire a warm entry, invalidate during refresh, fail cold discovery, then retry and shut down.",
      "expected": "One sweep per generation serves eligible concurrent readers. Warm display returns before the blocked sweep ends. Explicit invalidation fences old data, denied requests see no cache and cold retry recovers.",
      "check": "TestCatalogSweepLifetime via Verification commands. An expired result may overwrite a fresh install. Retain invocation counts, response order, generation changes and evidence of cancellation cleanup.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

For AC-PLATFORM-RUNTIME-EFFICIENCY-001.4, use the scenario above. An expired result may overwrite a fresh install. Retain invocation counts, response order, generation changes and evidence of cancellation cleanup. Run the new regression against the unoptimized path first. Confirm the named test actually runs in each affected package and retain failing and passing evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestCatalogSweepLifetime|RegistryDetect|RegistryInvalidate|ListAvailableAgents|InitialProfilesSkip|AgentCatalogsRemain|AvailableAgent|HostCLI|DetectAll' ./internal/agent/discovery ./internal/agent/settings/controller)
```

## Files likely touched

- `apps/backend/internal/agent/discovery/discovery.go`
- `apps/backend/internal/agent/discovery/discovery_test.go`
- `apps/backend/internal/agent/settings/controller/agent_discovery.go`
- `apps/backend/internal/agent/settings/controller/agent_discovery_test.go`
- `apps/backend/internal/agent/settings/handlers/handlers.go`

## Dependencies

None.

## Risks

An expired result may overwrite a fresh install. Retain invocation counts, response order, generation changes and evidence of cancellation cleanup.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/runtime-efficiency.md) and [design](../../specs/platform/system-design/runtime-efficiency.md). Use the manifest's baseline and expand scenario inputs for any additional changed dependencies.

## Results

Focused checks from Verification ran in combined package groups with verbose output. Earlier red runs and fixture corrections are included in the evidence.

```json
[
  {
    "id": "catalog-under-load",
    "attempt": 1,
    "revision": "8999931fd77f + working tree",
    "digest": "c577fc12b833b5937e9ad33759046fb8b34bc6869ecc8511d61f7da63569361e",
    "observed": "Canceling a leader originally returned partial success. Both controller and registry tests now deliver a single successful probe to the next reader. Warm display, invalidation fencing, denied-host, version and mutation isolation tests passed. Initial profile creation uses current discovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g4final",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red24",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g4"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g4final": "43dd3753fc4335e3248a3e1d1d86067027251461b95c88426ef8ea328ec05c22",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red24": "43555363eb6ca90dbb21dc27e685c9eecc07b38a2e7fea8121b00f482e891190",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g4": "48571d4c7f6aead1b65d3e1308cfff8594298a38c2569dfd57e2f955ee3c3749"
    },
    "verdict": "pass"
  }
]
```
