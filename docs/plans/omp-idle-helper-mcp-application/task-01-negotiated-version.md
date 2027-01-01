---
id: "01-negotiated-version"
specification_version: 1
title: "Keep the negotiated ACP version"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.7
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Task 01: Keep the negotiated ACP version

## Summary

A replacement provider starts with the ACP version that its predecessor negotiated. A v1 agent that launched with
v2 preferred can then accept an MCP package change.

## In scope

- The v2 preference that `configureProviderForReplacement` passes on.
- A regression test for v1 and v2 peers.

## Out of scope

- Initial launch negotiation and its fallback.
- OMP helper recognition.

## Acceptance

- A v1 successor initializes without a v2 offer, in exactly the generation that the scope names.
- A v2 successor still negotiates v2.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/process/provider_environment.go","apps/backend/internal/agentctl/server/process/acp_preview.go","apps/backend/internal/agentctl/server/process/acp_preview_test.go","apps/backend/internal/agentctl/server/process/provider_activation.go","apps/backend/internal/agentctl/server/api/provider_activation.go"],"scenarios":[{"id":"negotiated-version","ac":["AC-AGENTS-MCP-APPLY-001.7"],"owner":"01-negotiated-version","setup":"Start v1 and v2 fixture peers with v2 preferred and complete the initial negotiation","action":"Retire each provider, activate its successor and initialize the adapter directly","expected":"The v1 successor receives only a v1 initialize, the v2 successor receives v2, and each generation advances by one","check":"TestProviderReplacementKeepsNegotiatedACPVersion reads the peer launch log and process generation","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

The most likely failure is a second process start during activation, which breaks the scope generation. The launch
log shows it. Without the correction the v1 case fails with `LegacyPeerError`.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run 'TestProviderReplacementKeepsNegotiatedACPVersion|TestLegacyRestart|TestMCPProviderReplacement|TestProviderReplacementActivation' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/api -run 'TestProviderReplacement' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/provider_environment.go`
- `apps/backend/internal/agentctl/server/process/acp_preview_test.go`

## Dependencies

None.

## Risks

- `m.adapterCfg` can be nil before a first start. Treat nil as no v2 preference.

## Parallelism

`sequential`

## Inputs

- [Provider replacement protocol](../../specs/agents/system-design/task-mcp-application.md#provider-replacement-protocol)
- `process/provider_environment.go`: `configureProviderForReplacement`, the only line to correct.
- `process/acp_preview.go`: `restartACPWithV1` sets `adapterCfg.ACPProtocolVersion` to 1 after the fallback.
- `process/acp_preview_test.go`: `runACPPreviewNegotiation` and `TestACPPreviewProcessPeer`, the peer to reuse.
- `process/provider_activation_test.go`: `TestProviderReplacementActivationPreservesOwnerAndAdvancesOnlyProvider`,
  the retire and activate sequence.

## Results

```json
[
  {
    "id": "negotiated-version",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "2c6d47cdeea797b43593377c3f801aadd4e117ac56cb5c0056be073635404873",
    "observed": "The v1_selection subtest failed at successor Initialize with peer selected ACP v1; the v2 subtest passed.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/negotiated-version.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/negotiated-version.txt": "102ad53ed70603f2c19c077c0b2d86e81c01aaa12644d2be3aa1a262aeb84a11"},
    "verdict": "fail",
    "resolution": "The v2 offer on replacement now follows the retired provider's negotiated ACP version."
  },
  {
    "id": "negotiated-version",
    "attempt": 2,
    "revision": "a26fdb844b+dirty",
    "digest": "2c6d47cdeea797b43593377c3f801aadd4e117ac56cb5c0056be073635404873",
    "observed": "The v1 successor initialized with v1 and the v2 successor initialized with v2. Both replacement cases advanced exactly one process generation; the focused process suite passed.",
    "resolution": "The v2 offer on replacement now follows the retired provider's negotiated ACP version.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/negotiated-version.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/negotiated-version.txt": "102ad53ed70603f2c19c077c0b2d86e81c01aaa12644d2be3aa1a262aeb84a11"},
    "verdict": "pass"
  },
  {
    "id": "negotiated-version",
    "attempt": 3,
    "revision": "a26fdb844b+dirty",
    "digest": "4effc9a114f174e113e64e418ca4a25fa6559d8919f5729305facb8e07b3011e",
    "observed": "The focused ACP replacement cases passed again after the linked specification update. V1 and v2 successors initialized with the negotiated version, and each replacement advanced exactly one provider generation.",
    "resolution": "The v2 offer on replacement now follows the retired provider's negotiated ACP version.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/negotiated-version.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/negotiated-version.txt": "3cd370dfd3e8b18fb219399941e772983b0060e74b1d17ede718b85722d38ee7"},
    "verdict": "pass"
  },
  {
    "id": "negotiated-version",
    "attempt": 4,
    "revision": "7f0d6efb3120f79aa925b79ac58f4113536364aa",
    "digest": "34b166db117983682249cd654fea092fa790da0f294b70a7af8d8a0be37b6bc9",
    "observed": "The focused process and API provider replacement suites passed at the current inputs. V1 and v2 successors used their negotiated ACP versions, and each replacement advanced one process generation.",
    "resolution": "The focused replacement tests were rerun with the work order's -trimpath commands.",
    "evidence": ["/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-01-process.txt", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-01-api.txt"],
    "sha256": {"/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-01-process.txt": "816451dd1be3f9a0b73051c08e6690ac0298181f9c9941089f4f2eafa14a84bb", "/home/worker/.kandev/tasks/https-github-com-kdl_f50dexvy/.kandev-artifacts/runs/omp-idle-helper-mcp-application/delivery-fixup-2026-12-31/task-01-api.txt": "4316c272c773044f84c9389672cbffc80241dd8a9ff5ef8ca6fc000dd272a59d"},
    "verdict": "pass"
  }
]
```
