---
id: "02-sentinel"
specification_version: 1
title: "Match ACP server discovery frames"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GROK-003
acceptance_criteria:
  - AC-AGENTS-GROK-003.1
system_design:
  - ../../specs/agents/system-design/unified-grok.md
---

# Match ACP server discovery frames

## Summary

The live HTTP probe records initialization and tools/list with correct advertisement. Rejected and silent probes never claim tool discovery.

## In scope

Keep ops_v2.go unchanged unless a regression demands it. CI uses scripted wire fixtures. The live command requires the local authenticated CLI and loopback access. Verify HTTP and SSE advertisement independently of observed tools/list.

Send headers, parse capability and version fields, and test accepted, rejected and silent sentinels. Use the linked design and expand scenario inputs for any additional touched files before collecting proof.

## Out of scope

Automatic upgrades, copying secrets and unrelated provider behavior.

## Acceptance

- The live HTTP probe records initialization and tools/list with correct advertisement. Rejected and silent probes never claim tool discovery.
- Exercise the failure and recovery case described under Risks.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6282.json",
    "apps/backend/internal/agent/acpdbg/ops.go",
    "apps/backend/internal/agent/acpdbg/ops_mcp_grok_test.go",
    "apps/backend/internal/agent/acpdbg/ops_test.go",
    "apps/backend/internal/agent/acpdbg/ops_v2.go",
    "apps/backend/internal/agent/acpdbg/registry.go",
    "apps/backend/internal/agent/agents/grok_acp.go",
    "apps/backend/internal/agent/agents/grok_update_check.go",
    "apps/backend/internal/agentctl/acpcompat/grok.go"
  ],
  "scenarios": [
    {
      "id": "sentinel",
      "ac": [
        "AC-AGENTS-GROK-003.1"
      ],
      "owner": "02-sentinel",
      "setup": "Use strict v1 fixtures, legacy capabilities, v2 fixtures and the authenticated local Grok CLI.",
      "action": "Send headers, parse capability and version fields, and test accepted, rejected and silent sentinels. Keep ops_v2.go unchanged unless a regression demands it. CI uses scripted wire fixtures. The live command requires the local authenticated CLI and loopback access. Verify HTTP and SSE advertisement independently of observed tools/list.",
      "expected": "The live HTTP probe records initialization and tools/list with correct advertisement. Rejected and silent probes never claim tool discovery.",
      "check": "(cd apps/backend && go test -trimpath -run 'MCP|Probe' ./internal/agent/acpdbg)\nmake -C apps/backend build-acpdbg\napps/backend/bin/acpdbg mcp-probe --out \"$(mktemp -d)\" grok-acp Retain assertion output at the nonvisual Go boundary.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Use strict v1 fixtures, legacy capabilities, v2 fixtures and the authenticated local Grok CLI. Send headers, parse capability and version fields, and test accepted, rejected and silent sentinels. The live HTTP probe records initialization and tools/list with correct advertisement. Rejected and silent probes never claim tool discovery. Preserve evidence of both outcomes including the failure described below.

```bash
(cd apps/backend && go test -trimpath -run 'MCP|Probe' ./internal/agent/acpdbg)
make -C apps/backend build-acpdbg
apps/backend/bin/acpdbg mcp-probe --out "$(mktemp -d)" grok-acp
```

The Open PR step adds the release highlight as a separate documentation input. Validate the numbered entry with `node scripts/release/pr-changelog.mjs validate 6282 <verified-pr-base> HEAD`.

## Files likely touched

- `apps/backend/internal/agent/acpdbg/ops.go`
- `apps/backend/internal/agent/acpdbg/ops_test.go`

## Dependencies

None

## Risks

A server may advertise support without connecting. Inspect event flags independently and retain only sanitized summaries.

## Parallelism

sequential

## Inputs

Use the linked design, the scenario fixtures and existing adjacent tests.

## Results

The focused MCP and probe tests passed, including strict v1 headers, independent HTTP/SSE advertisement, silent delivery, rejected session and Grok version fallback. `make -C apps/backend build-acpdbg` passed. A live Grok 2.0.25 probe reported HTTP and SSE advertised, sentinel delivered, initialization observed and tools/list observed with one tool.

```json
[
  {
    "id": "sentinel",
    "attempt": 1,
    "revision": "e26a97c8b120 with working tree inputs",
    "digest": "8b912cf9437e5e3014cd6e4f420c5a8bd71d706ef0ed344c7cb6ab3d8ddda3b4",
    "observed": "The scripted peer required empty HTTP headers and contacted the sentinel. Rejected and silent peers did not report tools/list. Legacy and v2 capabilities remained readable. The rebuilt acpdbg and live Grok 2.0.25 reported HTTP and SSE advertisement, delivery, MCP initialization and tools/list with one tool.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok.MmIAlG/focused.log",
      "/root/.cache/kdev-control/runs/unified-grok.MmIAlG/build-acpdbg.log",
      "/root/.cache/kdev-control/runs/unified-grok.MmIAlG/live-sentinel.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok.MmIAlG/focused.log": "f056dea9477d6a4ec124426a5181a5814efbf24c54a466cebd77eb974e10b66c",
      "/root/.cache/kdev-control/runs/unified-grok.MmIAlG/build-acpdbg.log": "0b642c2b3420d3eb17934deb83ebde85257665b160d7cd1066cdcc2c7d79b52b",
      "/root/.cache/kdev-control/runs/unified-grok.MmIAlG/live-sentinel.log": "0c11ee52acb5aad1251372c168062934658c659ed8600917ce25c2cc877942af"
    }
  },
  {
    "id": "sentinel",
    "attempt": 2,
    "revision": "e26a97c8b120 with working tree inputs",
    "digest": "2a2396169ff129904f0b72de55e49f1c92764e9d22370f71f2f1154494e43752",
    "resolution": "Reran the focused suite and live probe after the launch identity changes.",
    "observed": "Scripted absent, rejected and connecting peers passed. Rebuilt acpdbg and live unified Grok 2.0.25 reported HTTP and SSE advertisement, delivery, initialize and tools/list with one tool.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/debugger-build.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/debugger-live.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log": "05b0b6e67b9b8c3dfae4b34bde6b87663c5239e1fd240d9b9f3d44b9a4e0c606",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/debugger-build.log": "fc5934f1710bc6300da4c09c3ba1427d927f721cff9372c2d12fc5c80d1de06c",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/debugger-live.log": "0c11ee52acb5aad1251372c168062934658c659ed8600917ce25c2cc877942af"
    }
  },
  {
    "id": "sentinel",
    "attempt": 3,
    "revision": "fe7d1e01ede8 plus the release evidence declaration",
    "digest": "dd3a015886a04be655004fd014801c8fd31ca6f9b1e11b4b569309bf0e3635fe",
    "observed": "Focused debugger tests and build passed. Live Grok 2.0.25 again reached MCP initialization and tools/list. The numbered release highlight passed schema and base-diff validation.",
    "verdict": "pass",
    "resolution": "Bound the Open PR release highlight and reran the independent debugger work order. Product implementation inputs stayed the same.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-sentinel-tests.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-sentinel-build.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-sentinel-live.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-highlight.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-sentinel-tests.log": "5d152b4fcc8fb9e0f03627d08d3d96fed5ef3d7903389fb494620787830df6ad",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-sentinel-build.log": "f1537c19f44b68cfce41c2344bed56e5d7144ae295352873c2f256bdcb7fbd3e",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-sentinel-live.log": "0c11ee52acb5aad1251372c168062934658c659ed8600917ce25c2cc877942af",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/pr-6282-highlight.log": "90dbc90c9057ed6064e6883fca8e324d64e8d7faa8cd4d08b0e9b93806164a7a"
    }
  },
  {
    "id": "sentinel",
    "attempt": 4,
    "revision": "97e2816cd455",
    "digest": "a3071b92db1f86521b3f7cf08c498b14cfedf9b1231624990d07bc41e55963c5",
    "observed": "Focused debugger tests and build passed. Live Grok 2.0.25 reported HTTP and SSE advertisement, delivery, MCP initialization and tools/list with one tool.",
    "verdict": "pass",
    "resolution": "Rechecked after the PR 6282 review fixes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/sentinel-tests.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/sentinel-build.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/sentinel-live.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/sentinel-tests.log": "94f692f087417c2cf4713180ac07a45c686efc9a5ba77824f32900d5d2486329",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/sentinel-build.log": "c19e20bd16a4ac113391a3e78a6b60c57a10a65e4a3081145b4c95f4e52f9856",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/sentinel-live.log": "153d6e9a9f8ffd72eec1f2155e3c4c545b55b0a012fd0e78da0e449d2921cde4"
    }
  }
]
```
