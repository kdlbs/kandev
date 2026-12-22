---
id: "01-preserve-mcp"
specification_version: 1
title: "Preserve Antigravity MCP calls"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RICH-OUTPUT-001
  - REQ-AGENTS-AGENT-RICH-OUTPUT-002
acceptance_criteria:
  - AC-AGENTS-AGENT-RICH-OUTPUT-001.1
  - AC-AGENTS-AGENT-RICH-OUTPUT-001.13
  - AC-AGENTS-AGENT-RICH-OUTPUT-001.17
  - AC-AGENTS-AGENT-RICH-OUTPUT-001.18
  - AC-AGENTS-AGENT-RICH-OUTPUT-002.6
  - AC-AGENTS-AGENT-RICH-OUTPUT-002.9
system_design:
  - ../../specs/agents/system-design/agent-rich-output.md
---

# Task 01: Preserve Antigravity MCP calls

## Summary

Restore the existing native transcript path by retaining Antigravity MCP
identity and arguments, backed by host-owned provenance for the exact ACP
session. Verify the adapter and downstream replay path.

## In scope

Start with TestAntigravityMCPRichOutput following dialect_cursor_test.go.
Use synthetic ACP frames with name call_mcp_tool, kind execute, rawInput
ServerName kandev-rich-output, ToolName show_rich_output_kandev and Arguments
containing a v2 Stack with three relative PNG paths. Complete the same ID with
Rich output accepted. Record the initial shell_exec failure before implementation.

Add the dialect parser and gate it on the structured wrapper name at the
adapter call site. Retain the default configuration command. Pass nonempty
server and tool names and object arguments through the canonical MCP path.
Reject ambiguous qualified segments and require backend-confirmed delivery for
canonical Kandev server names. A matching complete terminal wrapper may replace
partial opening arguments. Reuse existing completion handling.

## Out of scope

No historical backfill, browser parser changes or additional provider formats.

## Acceptance

- Both events carry kandev-rich-output/show_rich_output_kandev and intact
  arguments. Partial opening arguments are replaced by matching complete
  terminal arguments. A rejected call keeps error status without a successful
  report.
- Canonical Kandev server identity is accepted only when the exact ACP session
  was sent a backend-injected package with that runtime name.
- Test foreign server, missing Arguments, misleading title, unrelated execute
  and a different agent. No false native identity or shell regression.
- Verify UI-01 through existing downstream browser fixtures.

## ASCII UI preview

UI-01. Completed task chat on desktop and phone, live and after reload
(AC-AGENTS-AGENT-RICH-OUTPUT-001.13, .17, .18 and 002.6).

```text
Before                         After
> MCP Tool                     Remote failure mockups
  Rich output accepted.        [Prepare failure image]
                               [Controller failure image]
                               [Remote failure image]
Assistant reply                Assistant reply
```

One standalone report preserves the supplied order. Titles are illustrative.
Phone cards fit the transcript width and scroll with the chat. Each opens the
existing file viewer. Pending activity and failed calls retain existing states.

See [full plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_mcp_provenance.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity_test.go",
    "apps/web/e2e/tests/chat/builtin-rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-builtin-rich-output.spec.ts",
    "apps/web/e2e/tests/chat/builtin-rich-output-helpers.ts",
    ".changelog/pr-6105.json",
    "docs/plans/antigravity-rich-output/plan.md",
    "docs/specs/agents/system-design/agent-rich-output.md"
  ],
  "scenarios": [
    {
      "id": "wrapper",
      "ac": [
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.1",
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.13",
        "AC-AGENTS-AGENT-RICH-OUTPUT-002.9"
      ],
      "owner": "01-preserve-mcp",
      "setup": "Synthetic Antigravity execute call with three FilePreview children",
      "action": "Replay opening and correlated text completion, failed retry and negative controls",
      "expected": "One canonical MCP identity with intact input and status. Foreign or incomplete calls never select native output. Ordinary commands remain shell events.",
      "inputs": [0, 1, 2, 3, 4, 5, 6],
      "check": "TestAntigravityMCPRichOutput and TestAntigravityBuiltinMCPProvenanceFollowsSessionDelivery",
      "surfaces": []
    },
    {
      "id": "replay",
      "ac": [
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.1",
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.13",
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.17",
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.18",
        "AC-AGENTS-AGENT-RICH-OUTPUT-002.6",
        "AC-AGENTS-AGENT-RICH-OUTPUT-002.9"
      ],
      "owner": "01-preserve-mcp",
      "setup": "Seed the existing built-in package report with image fixtures",
      "action": "Open task chat and reload on both projects",
      "expected": "One inline report retains both images and table in order, within the viewport with usable phone controls",
      "inputs": [7, 8, 9],
      "check": "Managed Playwright built-in rich output specs on chromium and mobile-chrome",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the focused Go test before and after the change. Include the existing
compatibility tests on green. Keep red and green logs and desktop and phone
screenshots live and after reload privately. Inspect grouping, image order,
touch targets and horizontal overflow. Record usability and visual verdicts.
Browser fixtures prove downstream behavior only. No live provider is required.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run '^(TestAntigravityMCPRichOutput|TestAntigravityBuiltinMCPProvenanceFollowsSessionDelivery)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run '^(TestCursorMCP|TestLateMCPInput)' -count=1)
(cd apps && pnpm install --frozen-lockfile)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/builtin-rich-output.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-builtin-rich-output.spec.ts
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_mcp_provenance.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity_test.go`

## Dependencies

None.

## Risks

Do not let completion overwrite the original input or derive authority from
the tool title. Preserve the existing Cursor and Grok update behavior.

## Parallelism

sequential

## Inputs

[Provider identity](../../specs/agents/system-design/agent-rich-output.md#provider-identity),
[requirements](../../specs/agents/requirements/agent-rich-output.md) and
the existing Cursor lifecycle fixtures.

## Results

```json
[
  {
    "id": "wrapper",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721 + initial regression test",
    "digest": "pre-fix 8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "Before production changes TestAntigravityMCPRichOutput saw shell_exec for accepted, rejected and foreign wrappers.",
    "evidence": [
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/red.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/red.txt": "f9c46bc764cca2890f623131c587e20da819bb4d0aa95429b12bd7cfcf121747"
    },
    "verdict": "fail"
  },
  {
    "id": "wrapper",
    "attempt": 2,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721 + working tree",
    "digest": "b9791c6e42a85d6c13e6c1ede2b38abd0c58f181d3e0f294b56b4ea503bd2def",
    "observed": "TestAntigravityMCPRichOutput preserved all three paths and the qualified name on open and terminal events. Error status, raw output and fallback controls passed. CursorMCP and LateMCPInput also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/final.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/compat.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/green.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/final.txt": "85f711654a5f38f11cf9db88c4012d56da66bf36d07ec4b995fd3315e8efdcae",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/compat.txt": "307c64a114aab792a74d07497609e24c79cee8f9593f4c391880336fd5293bf1",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/green.txt": "b93a61ec42654d62fb8f913213100e96277ffcaa7cf89dd251668ebb7223ac9e"
    },
    "verdict": "pass",
    "resolution": "Require the Antigravity wrapper name and parse its complete MCP input before tracking. Rechecked after adding raw result assertions."
  },
  {
    "id": "wrapper",
    "attempt": 3,
    "revision": "2a2a43915167c7ae5ba9b90f20d3c34979b8450e + working tree",
    "digest": "64cabd4f6830f52454f4f3cd88afce04c4f7912c46facf5d4724380fd1b10fec",
    "observed": "Backend-injected MCP provenance followed the exact Antigravity session across new, load and resume. Complete terminal arguments replaced partial opening input; compatibility controls, Go lint, docs validation, spec lint and implementation handoff passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/fixup-go.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/fixup-lint.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/docs-validate.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/spec-lint.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/implementation-handoff.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/fixup-go.txt": "c7f9ebf38ff64acdb6c36613ed151f14e1fecc13f8490c13af988a52817ab3f2",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/fixup-lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/docs-validate.txt": "7d1dc5261b9bf8cdf263303c663e802fa2e074162c2a9b38841d290fb908a791",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/implementation-handoff.txt": "ad12a3fea7d39871db00c626cc8d7546f70d9e38f26dde24eaead817818e349b"
    },
    "verdict": "pass",
    "resolution": "Bind canonical Kandev server names to host-injected package names for the exact ACP session and replace partial arguments only from a matching complete terminal wrapper."
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721 + working tree",
    "digest": "b9791c6e42a85d6c13e6c1ede2b38abd0c58f181d3e0f294b56b4ea503bd2def",
    "observed": "Managed chromium and mobile-chrome built-in rich output specs passed live and after reload. A foreign tool remained separate. Temporary screenshot calls were removed. The browser fixtures use normalized events and a simulated agent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/install.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live-table.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-reload-table.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-reload.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live-table.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-reload-table.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-reload.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop.txt": "1af89ea311f47f45ba978c5149fa12777227f4ea878b5412262cd9f6c7e9597a",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone.txt": "824950d06141e5ab131354a72c53722e6b3b5f59bcd8fd35d18d8be95e9c5030",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/install.txt": "3d6d9b93189adabc3c9c522390e36cc6748dc31a6d75c4cfb6283b3275968bc1",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live-table.png": "9bb0fcbf850bdf6d2ca71b12f9bebb69aa8ca1d276b541f242c516a7828c3822",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live.png": "91a5627cfa3182ce50dde18a2cd526aa5605777ca99e5fbfd2abadaac2c78aa4",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-reload-table.png": "9bb0fcbf850bdf6d2ca71b12f9bebb69aa8ca1d276b541f242c516a7828c3822",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-reload.png": "ae59567ffdd021088ac345adcbb9925ca573e9b767e419aa57561cdbb850df37",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live-table.png": "0892e377ca2a87391e995c9edaa38a7d09caeaaa2efd467ccbf312da158900d7",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live.png": "bf2a1e6d3b05b3016c2595f12da91f7e1fb1c723fa78d50d9651005bae7f6b41",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-reload-table.png": "0892e377ca2a87391e995c9edaa38a7d09caeaaa2efd467ccbf312da158900d7",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-reload.png": "bf2a1e6d3b05b3016c2595f12da91f7e1fb1c723fa78d50d9651005bae7f6b41"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One inline report shows both images without opening tool output and remains available after reload.",
        "visual_verdict": "pass",
        "visual": "Both file headings and actions fit the transcript. Table rows remain aligned above the next tool group."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One inline report shows both images without opening tool output and remains available after reload.",
        "visual_verdict": "pass",
        "visual": "Stacked preview controls and phone table fit the narrow viewport. The touch target and overflow checks passed."
      }
    }
  },
  {
    "id": "replay",
    "attempt": 2,
    "revision": "2a2a43915167c7ae5ba9b90f20d3c34979b8450e + working tree",
    "digest": "64cabd4f6830f52454f4f3cd88afce04c4f7912c46facf5d4724380fd1b10fec",
    "observed": "Fresh managed chromium built the current backend and web app, then passed live and reload rendering. Mobile-chrome passed on the unchanged UI fixtures before this backend-only fixup. These browser specs use normalized events and a simulated agent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-fixup.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone.txt",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-reload.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live.png",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-reload.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-fixup.txt": "8d5951e1540c9fc7ad609bf52f4cb0ac3f68da276db586b73d54c72c4006d8b5",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone.txt": "824950d06141e5ab131354a72c53722e6b3b5f59bcd8fd35d18d8be95e9c5030",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live.png": "91a5627cfa3182ce50dde18a2cd526aa5605777ca99e5fbfd2abadaac2c78aa4",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-reload.png": "ae59567ffdd021088ac345adcbb9925ca573e9b767e419aa57561cdbb850df37",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live.png": "bf2a1e6d3b05b3016c2595f12da91f7e1fb1c723fa78d50d9651005bae7f6b41",
      "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-reload.png": "bf2a1e6d3b05b3016c2595f12da91f7e1fb1c723fa78d50d9651005bae7f6b41"
    },
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One inline report shows both images without opening tool output and remains available after reload.",
        "visual_verdict": "pass",
        "visual": "Both file headings and actions fit the transcript. Table rows remain aligned above the next tool group."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/antigravity-43cf3c2e/phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One inline report shows both images without opening tool output and remains available after reload.",
        "visual_verdict": "pass",
        "visual": "Stacked preview controls and phone table fit the narrow viewport. The touch target and overflow checks passed."
      }
    },
    "verdict": "pass",
    "resolution": "Reused the passing mobile fixture result because the fixup did not change web UI files; ran desktop against the fresh current build."
  }
]
```
