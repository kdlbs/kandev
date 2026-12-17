---
id: "01-startup"
specification_version: 1
title: Restore ZCode provider discovery and check readiness
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-ZCODE-001
  - REQ-AGENTS-ZCODE-002
system_design:
  - ../../specs/agents/system-design/zcode-acp-agent.md
acceptance_criteria:
  - AC-AGENTS-ZCODE-001.1
  - AC-AGENTS-ZCODE-001.2
  - AC-AGENTS-ZCODE-002.1
  - AC-AGENTS-ZCODE-002.3
  - AC-AGENTS-ZCODE-002.4
---

# Restore ZCode provider discovery and check readiness

## Summary

Prevent a placeholder catalog from masking missing ZCode account setup.
Keep launch and capability discovery on the same CLI.

## In scope

Resolve simple Node launchers. Check bridge readiness and document recovery.

## Out of scope

Login, provider files, paid prompts, profile migration, rendered changes,
native resume and changes to fallback policy.

## Acceptance

- Resolve the installed wrapper without running shell code or bypassing overrides.
- Reject missing credentials before accepting the fallback catalog or binding
  the session. Preserve the typed authentication failure.
- Keep ready, unadvertised and unrelated peer paths working.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/zcode_acp.go",
    "apps/backend/internal/agent/agents/zcode_acp_test.go",
    "apps/backend/internal/agentctl/acpcompat/zcode.go",
    "apps/backend/internal/agentctl/server/acp/authmethod.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/zcode_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor.go",
    "apps/backend/internal/agentctl/server/utility/zcode_test.go",
    "docs/public/agents-and-profiles.md",
    "apps/backend/internal/agent/agents/ACP_BRIDGE_VERSIONS.md"
  ],
  "scenarios": [
    {
      "id": "catalog",
      "ac": [
        "AC-AGENTS-ZCODE-001.1",
        "AC-AGENTS-ZCODE-001.2"
      ],
      "owner": "01-startup",
      "setup": "A local ZCode Node wrapper and a real CLI entry",
      "action": "Resolve the task and probe environments",
      "expected": "Both use the same CLI and respect explicit overrides and opaque wrappers",
      "check": "TestZCodeCatalogEntry and TestZCodeWrapper",
      "surfaces": []
    },
    {
      "id": "readiness",
      "ac": [
        "AC-AGENTS-ZCODE-002.1",
        "AC-AGENTS-ZCODE-002.3",
        "AC-AGENTS-ZCODE-002.4"
      ],
      "owner": "01-startup",
      "setup": "An ACP peer with the bridge credential method",
      "action": "Probe and start while signed out, then retry after setup",
      "expected": "Typed auth failure precedes session binding and any prompt. Ready, local and mixed catalogs proceed.",
      "check": "TestZCode in ACP transport and utility packages, sessionmodel suite",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the named cases first. With bridge 0.118.1 and CLI 0.18.4 in a disposable
home, compare an empty account with a synthetic BigModel setup. Check that
the latter can switch from the advertised default to full GLM-5.3 without
a prompt. A successful session/new alone can hide a rejected model.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agent/agents ./internal/agentctl/acpcompat ./internal/agentctl/server/acp ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/utility ./internal/agentctl/sessionmodel)
bash scripts/lint-go-changed apps/backend/internal/agent/agents/zcode_acp.go apps/backend/internal/agent/agents/zcode_acp_test.go apps/backend/internal/agentctl/acpcompat/zcode.go apps/backend/internal/agentctl/server/acp/authmethod.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go apps/backend/internal/agentctl/server/adapter/transport/acp/zcode_test.go apps/backend/internal/agentctl/server/utility/acp_executor.go apps/backend/internal/agentctl/server/utility/zcode_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

See the scenario inputs and linked design.

## Dependencies

None.

## Risks

Never execute arbitrary wrapper logic during catalog resolution. Check only
the advertised agent method for ZCode. A new provider ID requires reselection.

## Parallelism

Sequential.

## Inputs

Existing ZCode descriptor, ACP handshake fixtures and model selection design.

## Results

The focused run used `go test -trimpath -count=1 -run TestZCode` on
the descriptor, live ACP transport and utility packages. After the fixes,
all six packages under Verification passed with the race detector. The Go
lint check passed after correcting close handling and a boolean expression.
All listed documentation and diff checks passed, including PR coverage.
The disposable adapter run exercised model readback without inference.
There are no rendered changes, persisted writes or lifecycle ownership changes.

```json
[
  {
    "id": "catalog",
    "attempt": 1,
    "revision": "fe030c1216 plus regression tests before the corresponding correction",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "TestZCodeWrapper failed. Runtime and probe environments lacked the entry and Node paths.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/zcode-75be3219/red.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/zcode-75be3219/red.log": "c9bd45880cabd5635e108af147034d81877e4abdd436b2329107f910f1422266"
    }
  },
  {
    "id": "catalog",
    "attempt": 2,
    "revision": "fe030c1216 with working tree inputs",
    "digest": "34906dfe5a1ecb5d1c8a758b54f2ecdca88b461cad3505470f4aa3b23100c9d7",
    "observed": "Both paths resolved the launcher and preserved overrides. The installed bridge with a synthetic plan selected full GLM-5.3 from GLM-5.4.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/zcode-75be3219/verified.log",
      "~/.cache/kdev-control/runs/zcode-75be3219/live-bridge.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/zcode-75be3219/verified.log": "9b8ef36d05cc43eff5e1016a754812d6ca79f830aa9ad889c3a81ecd5d8341f6",
      "~/.cache/kdev-control/runs/zcode-75be3219/live-bridge.log": "926f9e8dbd63463d5fc2864d59dee37e89b01e0ec11d655546e98594b9108c0e"
    },
    "resolution": "Resolve the complete simple launcher and leave other scripts alone."
  },
  {
    "id": "readiness",
    "attempt": 1,
    "revision": "fe030c1216 plus regression tests before the corresponding correction",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "TestZCodeSessionReadiness accepted the fallback without credentials. Probe and inference skipped authentication. A later keyless local case exposed an overly broad check.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/zcode-75be3219/red.log",
      "~/.cache/kdev-control/runs/zcode-75be3219/local-red.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/zcode-75be3219/red.log": "c9bd45880cabd5635e108af147034d81877e4abdd436b2329107f910f1422266",
      "~/.cache/kdev-control/runs/zcode-75be3219/local-red.log": "94bce133d38b5753026f2e21c12b0b2629e2ab1b6869e1d4a900a4607f2baf94"
    }
  },
  {
    "id": "readiness",
    "attempt": 2,
    "revision": "fe030c1216 with working tree inputs",
    "digest": "34906dfe5a1ecb5d1c8a758b54f2ecdca88b461cad3505470f4aa3b23100c9d7",
    "observed": "Missing setup produced authentication_required before binding or prompting. Retry, local, mixed, unrelated and unsupported-method paths passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/zcode-75be3219/verified.log",
      "~/.cache/kdev-control/runs/zcode-75be3219/live-bridge.log",
      "~/.cache/kdev-control/runs/zcode-75be3219/lint-clean.log",
      "~/.cache/kdev-control/runs/zcode-75be3219/docs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/zcode-75be3219/verified.log": "9b8ef36d05cc43eff5e1016a754812d6ca79f830aa9ad889c3a81ecd5d8341f6",
      "~/.cache/kdev-control/runs/zcode-75be3219/live-bridge.log": "926f9e8dbd63463d5fc2864d59dee37e89b01e0ec11d655546e98594b9108c0e",
      "~/.cache/kdev-control/runs/zcode-75be3219/lint-clean.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/zcode-75be3219/docs.log": "8213a34d03717cf3cb6cef6c5f12b21933339654fad42f8494b47f2b850d33d7"
    },
    "resolution": "Check the negotiated method only for the provisional single-choice BigModel catalog."
  }
]
```
