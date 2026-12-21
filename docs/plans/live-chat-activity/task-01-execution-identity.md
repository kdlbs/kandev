---
id: "01-execution-identity"
specification_version: 1
title: "Resolve paired shell executions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-003
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-003.1
---

# Task 01: Resolve paired shell executions

## Summary

Prove which terminal and execution records are linked. Expose one ordered operation per verified pair while preserving access to its source messages.

## In scope

Add a sanitized transport test and pure projection checks. Validate explicit terminal references and the stored ID shape against the bridge. Index only verified pairs in the same foreground run and keep every original ID.

## Out of scope

No provider behavior changes, historical rewrites or inferred private reasoning. Rendering belongs to Task 02.

## Acceptance

- Verify terminal linkage in both arrival orders before enabling pairing.
- Return stable count, outcome and detail ownership for each operation.
- Preserve unlinked, cross-turn and identical independent calls.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/web/hooks/chat-activity.ts",
    "apps/web/hooks/chat-activity.test.ts",
    "apps/web/hooks/use-processed-messages.ts",
    "apps/web/lib/utils/tool-call-status.ts",
    "apps/web/components/task/chat/types.ts"
  ],
  "scenarios": [
    {
      "id": "paired-executions",
      "owner": "01-execution-identity",
      "ac": ["AC-UI-COMPACT-ACTIVITY-003.1"],
      "setup": "Seed sanitized Codex v2 linked terminal and tool updates plus unrelated identical commands, two sessions, separate parents and standalone terminals.",
      "action": "Replay both arrival orders, partial updates, ambiguous matches, failure then replay and paginated history. Compare bridge output and stored-shaped rows.",
      "expected": "Verified pairs project 16/14/2 records as 8/7/1 operations. Both IDs resolve to the original output. Independent records survive. No duplicate failures.",
      "check": "Compare TestTerminalExecutionIdentity event IDs with pairs only verified executions assertions on count, order, owner ID, exit code and unlinked controls. Save sanitized trace and test logs.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Hiding a distinct execution is worse than showing an ambiguous pair. Include two identical commands with different execution IDs and a conflicting terminal. Keep the mapping unenabled until the early replay passes. Follow each scenario above and retain the listed evidence with revision and input hashes. This checkpoint is nonvisual. Confirm the named Go test actually runs. Run from repository root. Install dependencies once per fresh workspace.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acpv2 -run TestTerminalExecutionIdentity -count=1 -v)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go
(cd apps/web && pnpm exec vitest run hooks/chat-activity.test.ts)
(cd apps/web && pnpm exec oxlint --deny-warnings hooks/chat-activity.ts hooks/chat-activity.test.ts)
git diff --check
```

## Files likely touched

acpv2/tools_test.go, hooks/chat-activity.ts and hooks/chat-activity.test.ts. See scenario inputs for full paths and related tests.

## Dependencies

None

## Risks

Hiding a distinct execution is worse than showing an ambiguous pair. Include two identical commands with different execution IDs and a conflicting terminal. Keep the mapping unenabled until the early replay passes.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/ui/requirements/compact-chat-activity.md) and [design](../../specs/ui/system-design/compact-chat-activity.md). Use synthetic events and the scenario inputs above.

## Results

```json
[
  {
    "id": "paired-executions",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty scenario input SHA-256 0326296c4c73b289799034c1e5baab96a416ae2893d62e967eb94e7e12ab01ab",
    "digest": "1c4888942aaaea7d141fdddd4d8664fd9e482648c64d6d6463bcc18457263c74",
    "observed": "RED: the either-order projection case counted 2 rows instead of 1. GREEN: the bridge replay passed tool-first and terminal-first, retained the same call ID through a partial update, and preserved output and exit 7. Pure projection returned one operation in both orders, kept the first row as the anchor, preserved both messages, and assigned output to the terminal. Same-command independent calls and mismatched command, session, turn, parent, duplicate-ID, and standalone controls stayed separate; terminal failure survived paired tool success.",
    "evidence": [
      "/root/.cache/kdev-control/runs/live-chat-activity-ef69f92b-20261220/task-01-go-test.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "paired-executions",
    "attempt": 2,
    "revision": "e5aa93436967b893ee22ffe796e07b68a0f115b7 + working tree",
    "digest": "14f8a05225f259763c169e06d09cd913b2129f0aeac3363d0cee356953a4d099",
    "resolution": "After rebasing onto current main, reran the bridge replay in both arrival orders and the focused projection suite; the prior receipt was stale against the refreshed inputs.",
    "observed": "The refreshed bridge test passed tool-first and terminal-first. The focused web suite passed 116 tests across 7 files, and changed-source lint and formatting checks passed. The transport replay retained execution identity and terminal outcome in both orders.",
    "evidence": [
      "/root/.cache/kdev-control/runs/live-chat-activity-ef69f92b-20261220/refresh/go-acpv2-test.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "paired-executions",
    "attempt": 3,
    "revision": "ede9348ffdfc6505c4e498c4f6b088969c967036 + working tree",
    "digest": "fcf8ebcd5e7156039666fd818d5bde2e3f282dd5612a60ab222fdc3ea1e9926b",
    "resolution": "Refreshed against the current origin/main tip and reran the paired terminal replay together with the focused web activity suite.",
    "observed": "The transport replay passed tool-first and terminal-first, retained the same execution identity through partial updates, and preserved terminal output and exit 7. The focused web suite passed 54 tests across 5 files on the refreshed candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69/go-acp.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "paired-executions",
    "attempt": 4,
    "revision": "feature commit 11022ee995126ff67c14a864adfbbc096c407a22 on base 443305d47a3163850688179355581d279712b78d; release metadata 3d84f36343238db38b320c673aa638e53991f1fa",
    "digest": "e91861882e1c8c64cd3e1796d22d99d57b5dd63756f1b7a10300a3106f2ffdad",
    "resolution": "Rebased onto the current origin/main tip after ACP v2 updates changed a declared input; reran the bridge replay and integrated desktop/phone scenarios.",
    "observed": "The transport replay passed tool-first and terminal-first, retained execution identity through partial updates, and preserved output and exit 7. Desktop and phone integrated activity suites each passed all six tests; focused Vitest passed 54 tests across 5 files.",
    "evidence": [
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/go-acp.log",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/trace.json",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/summary.txt",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/vitest.log",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/mobile-e2e.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/go-acp.log": "c6f0008edd85d677b082cbf48e1086a83383146d0a438438a9bfd39766b05c25",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/trace.json": "89505ab2d4a9ed384dee388d2b186e898972ff389bc7be3f4791d1751ee8fd42",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/summary.txt": "948c6f1c93f432618002bf493d89d95d51ee0904fb7d09fd27bf7059a4c26353",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/vitest.log": "470c6782a1cbd6aab082e47662eef94fa303d58fc3b8bb5f26aaff42937e2fa0",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/desktop-e2e.log": "89cd1e34d3221c94909a8d5072390308dbdebe171d0283a807faf2c3321e9f6d",
      "/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/proofs/mobile-e2e.log": "2d8413b22269d018c93ba813b0b94d837d6be4c204ab157bc8aa703df39f8873"
    }
  }
]
```
