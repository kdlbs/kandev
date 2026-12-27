---
id: 02-codex-rich-output
specification_version: 1
title: Preserve Codex update-first rich output
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-AGENT-RICH-OUTPUT-001
acceptance_criteria:
  - AC-AGENTS-AGENT-RICH-OUTPUT-001.1
  - AC-AGENTS-AGENT-RICH-OUTPUT-001.13
system_design:
  - ../../specs/agents/system-design/agent-rich-output.md
---

# Task 02: Preserve Codex update-first rich output

## Summary

Restore the existing rich-output contract for Codex calls whose opening event
is tool_call_update rather than tool_call. Keep MCP identity and arguments
through the output-only completion.

## In scope

ACP opening-update normalization, correlated completion, synthetic regression
fixtures, persisted replay and desktop/phone rendering evidence.

## Out of scope

Automatic native images (Task 01), historical database repair, new schema,
changed rich-output authoring, title-based trust, and unrelated provider behavior.

## Acceptance

- Exact observed two-frame lifecycle produces a canonical MCP tool with retained composition.
- Markerless, malformed, foreign-server, duplicate and failed-result controls retain correct identity/status without cross-session reuse.
- Completed FilePreview renders once outside work details and survives reload on desktop and phone.

## Evidence and implementation approach

The opening ACP update carries marked MCP arguments. The output-only completion
was persisted as an empty shell command. The regression fixture uses synthetic data.

Existing TestCodexMCPExecuteFrameNormalizesAsGenericToolCall exercises an opening
tool_call. Add TestCodexMCPUpdateFirstRichOutput through the real notification
handler, exposing where an untracked update falls into execute normalization.
Reuse parseCodexMCPToolCall and the validated dialect path for this opening shape.
Do not weaken the explicit marker/envelope check. Retain state for output-only
completion, preserve actual errors, and avoid resurrecting retired calls.

## ASCII UI preview

UI-03: Existing rich-output composition, shared desktop and phone hierarchy.

```text
Before: [Terminal: show_rich_output_kandev >]
After:  Disk usage banner mockups
        [ Image FilePreview               ]
```

[Full preview](plan.md#rich-output-regression). Preserve image-preview preference,
phone width containment, touch viewer controls and the transcript scroll owner.
Missing file uses the existing unavailable card. AC .1 and .13 apply.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/codex_mcp_tool_test.go",
    "apps/web/components/task/chat/types.ts",
    "apps/web/components/task/chat/messages/kandev-tool-message-rich-output.test.tsx",
    "apps/web/e2e/tests/chat/builtin-rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-builtin-rich-output.spec.ts",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/codex_mcp_update_first_test.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
    "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts",
    "apps/web/e2e/tests/chat/codex-rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-codex-rich-output.spec.ts"
  ],
  "scenarios": [
    {
      "id": "codex-update-first",
      "ac": [
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.1",
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.13"
      ],
      "owner": "02-codex-rich-output",
      "setup": "Synthetic two-frame Codex update-first MCP FilePreview response, no opening tool_call",
      "action": "Decode through real ACP update handler, normalize opening and completion",
      "expected": "MCP provenance, canonical server/tool identity, original arguments and successful result retained; no shell payload",
      "check": "go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'TestCodexMCP|TestCodexExecuteWithoutMCPMarkerRemainsShellExecution' -count=1",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "explicit-preview",
      "ac": [
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.1",
        "AC-AGENTS-AGENT-RICH-OUTPUT-001.13"
      ],
      "owner": "02-codex-rich-output",
      "setup": "Mock Codex update-first rich-output call and local synthetic PNG, image previews enabled",
      "action": "Subscribe before triggering from chat, assert the live preview, then reload and open the viewer. Check a failed result before and after reload.",
      "expected": "One standalone rich-output composition live and after reload; the failed call shows the error disclosure without an extra preview; the missing image has an unavailable card.",
      "check": "Managed codex-rich-output desktop and phone E2E plus existing renderer tests and visual capture review",
      "surfaces": [
        "desktop/preview",
        "phone/preview",
        "desktop/unavailable",
        "phone/unavailable"
      ]
    }
  ]
}
```

## Verification

The highest risk is a test that calls only convertToolCallUpdate and misses the
actual update-first dispatch. Run the new real-handler case failing before the
fix. Include late metadata, duplicates, malformed envelope, foreign server,
ordinary execute, failed MCP response and session-isolation controls. Add only
distinct cases after the /tdd test-value gate. Extend the existing rich-output
mock fixture and browser specs; do not bypass the adapter by seeding metadata.
Expand scenario inputs with all changed fixture and wiring files before receipts.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -run 'TestCodexMCP|TestCodexExecuteWithoutMCPMarkerRemainsShellExecution' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/kandev-tool-message-rich-output.test.tsx)
(cd apps/web && pnpm e2e:run --project=chromium e2e/tests/chat/codex-rich-output.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome e2e/tests/chat/mobile-codex-rich-output.spec.ts)
```

Use /e2e managed builds, including rebuilt mock agent. Capture and inspect all
four declared surfaces under /qa. Run changed-file checks and verify affected
helper wiring builds once. No external model call is required for these checks.

To regenerate the local proof on a clean checkout, run the focused commands
above. Each browser spec writes `codex-preview.png` and
`codex-unavailable.png` under its Playwright output directory. Save the two
captures and command log after each run, before the next browser run clears
that output directory. Record hashes for the new artifacts in a new receipt.
The existing receipts describe the original runs. Their raw logs and captures
are stored outside Git, so a clean checkout must regenerate them to verify a
local implementation handoff.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/codex_mcp_tool_test.go`
- `apps/web/components/task/chat/types.ts`
- `apps/web/components/task/chat/messages/kandev-tool-message-rich-output.test.tsx`
- `apps/web/e2e/tests/chat/builtin-rich-output.spec.ts`
- `apps/web/e2e/tests/chat/mobile-builtin-rich-output.spec.ts`

Mock-agent scenario and shared E2E fixture wiring as needed; inspect scoped guidance.

## Dependencies

None. This repair can ship without Task 01.

## Risks

Unknown-update fallback, retired-call handling and stored shell classification
can defeat a conversion-only fix. Inspect and test the full live delivery path.
Historical messages that lost arguments remain unchanged.

## Parallelism

sequential

## Inputs

Active rich-output requirements and provider-identity section of the paired design.

## Results

Verification receipts were carried forward when the completed work order moved
into this standalone plan. Code and test inputs are identical.

```json
[
  {
    "id": "codex-update-first",
    "attempt": 1,
    "revision": "661c9e0d3f25cbe8e2146ce1753c77e11a7fe781+dirty",
    "digest": "7669524c63f9cb10cf936dd5f650c216c31f6b30787009914ba3352b41b55104",
    "observed": "Exact update-first JSON normalizes as MCP and retains input at completion; validation, foreign identity, duplicate, error and retired-update controls pass.",
    "evidence": [
      "apps/web/.pr-assets/native-tool-images/codex-tests.log",
      "apps/web/.pr-assets/native-tool-images/verification.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/native-tool-images/codex-tests.log": "1cc964a3ebdac26eae22c7d1a9ffe44a9bf821d2e214f5a39afe2d1a09130e1a",
      "apps/web/.pr-assets/native-tool-images/verification.txt": "0e5e611b965933a7ad5f7363e1b861d6c752c135e47b4b6b3d0e3c16293bdcf1"
    },
    "verdict": "pass"
  },
  {
    "id": "explicit-preview",
    "attempt": 1,
    "revision": "661c9e0d3f25cbe8e2146ce1753c77e11a7fe781+dirty",
    "digest": "7669524c63f9cb10cf936dd5f650c216c31f6b30787009914ba3352b41b55104",
    "observed": "15 renderer tests and desktop/phone real mock-provider E2E pass, including refresh, unavailable sibling and viewer interaction.",
    "evidence": [
      "apps/web/.pr-assets/native-tool-images/renderer-tests.log",
      "apps/web/.pr-assets/native-tool-images/desktop-pass.log",
      "apps/web/.pr-assets/native-tool-images/phone-pass.log",
      "apps/web/.pr-assets/native-tool-images/verification.txt",
      "apps/web/.pr-assets/native-tool-images/desktop.png",
      "apps/web/.pr-assets/native-tool-images/desktop-unavailable.png",
      "apps/web/.pr-assets/native-tool-images/phone.png",
      "apps/web/.pr-assets/native-tool-images/phone-unavailable.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/native-tool-images/renderer-tests.log": "2bafc16af0a4eac47a435e84f71de2a57b91f72981deeb2ccf5a506c81d21ca6",
      "apps/web/.pr-assets/native-tool-images/desktop-pass.log": "f060144f1b6d311402d7749d7ed2bc3037be649363917d1b288665482aca8432",
      "apps/web/.pr-assets/native-tool-images/phone-pass.log": "02e30946485fee55f2e5a0ebc3dd524a38867356703a573b32a17a8e009a7300",
      "apps/web/.pr-assets/native-tool-images/verification.txt": "0e5e611b965933a7ad5f7363e1b861d6c752c135e47b4b6b3d0e3c16293bdcf1",
      "apps/web/.pr-assets/native-tool-images/desktop.png": "b1b4e430af8d09aff991a82cc36e9941b14c8b689c1be8cdd5723b1186652681",
      "apps/web/.pr-assets/native-tool-images/desktop-unavailable.png": "20f1a42442e7784f891bd28031705908731815d1408f87722c21723ecbfb9919",
      "apps/web/.pr-assets/native-tool-images/phone.png": "a00beff639987b593d56cfa444844584fef8740f82e1928e2447345a600d0853",
      "apps/web/.pr-assets/native-tool-images/phone-unavailable.png": "5b986c07710258319bd41965e2d78ad0432318c3686118f6b2cfb8f49b027522"
    },
    "verdict": "pass",
    "review": {
      "desktop/preview": {
        "capture": "apps/web/.pr-assets/native-tool-images/desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      },
      "desktop/unavailable": {
        "capture": "apps/web/.pr-assets/native-tool-images/desktop-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      },
      "phone/preview": {
        "capture": "apps/web/.pr-assets/native-tool-images/phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      },
      "phone/unavailable": {
        "capture": "apps/web/.pr-assets/native-tool-images/phone-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      }
    }
  },
  {
    "id": "codex-update-first",
    "attempt": 2,
    "resolution": "PR review identified verification gaps. Added the missing checks and reran the affected scenarios.",
    "revision": "7c107f06b68b77d113dd6846ddcdb785cbaecc56+dirty",
    "digest": "fe11e78091da763ae9499215644826e22862946171091b736c1b41a3f1350e0e",
    "observed": "Focused Go tests passed, including independent sessions reusing a wire ID and ordinary execute without the MCP marker.",
    "evidence": [
      "apps/web/.pr-assets/native-tool-images/fixup/verification.txt"
    ],
    "sha256": {
      "apps/web/.pr-assets/native-tool-images/fixup/verification.txt": "8b9a389fafec733a5ab78e14ab9d124df6c62d563ff86ee1a0968eeb974df4dc"
    },
    "verdict": "pass"
  },
  {
    "id": "explicit-preview",
    "attempt": 2,
    "resolution": "PR review identified verification gaps. Added the missing checks and reran the affected scenarios.",
    "revision": "7c107f06b68b77d113dd6846ddcdb785cbaecc56+dirty",
    "digest": "fe11e78091da763ae9499215644826e22862946171091b736c1b41a3f1350e0e",
    "observed": "Both managed browser tests passed. The preview arrived after subscribing and before reload. A failed result showed its error control and no extra preview, including after reload.",
    "evidence": [
      "apps/web/.pr-assets/native-tool-images/fixup/verification.txt",
      "apps/web/.pr-assets/native-tool-images/fixup/desktop.log",
      "apps/web/.pr-assets/native-tool-images/fixup/phone.log",
      "apps/web/.pr-assets/native-tool-images/renderer-tests.log",
      "apps/web/.pr-assets/native-tool-images/fixup/desktop-preview.png",
      "apps/web/.pr-assets/native-tool-images/fixup/desktop-unavailable.png",
      "apps/web/.pr-assets/native-tool-images/fixup/phone-preview.png",
      "apps/web/.pr-assets/native-tool-images/fixup/phone-unavailable.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/native-tool-images/fixup/verification.txt": "8b9a389fafec733a5ab78e14ab9d124df6c62d563ff86ee1a0968eeb974df4dc",
      "apps/web/.pr-assets/native-tool-images/fixup/desktop.log": "da8c416f1291b3614f9974a9f9e8c9551da820a43c16882d6ae69d624d474cd4",
      "apps/web/.pr-assets/native-tool-images/fixup/phone.log": "511407bc0956aa6bf3caa69a86b4642f90d767aac133dff53780b9b0f0f07c53",
      "apps/web/.pr-assets/native-tool-images/renderer-tests.log": "2bafc16af0a4eac47a435e84f71de2a57b91f72981deeb2ccf5a506c81d21ca6",
      "apps/web/.pr-assets/native-tool-images/fixup/desktop-preview.png": "d77a6c1863f64ea4db899d7d925cecade1f1f8058cff84ca8b740b9597c760de",
      "apps/web/.pr-assets/native-tool-images/fixup/desktop-unavailable.png": "3ad93a19d0f748c6ab6c61e40e93868ff10f42ab31b81c22562bfda3d12ebc78",
      "apps/web/.pr-assets/native-tool-images/fixup/phone-preview.png": "2daef720cb1e582227d1619f19ebda2f7442dd82f442e07d81661087f3c024e7",
      "apps/web/.pr-assets/native-tool-images/fixup/phone-unavailable.png": "9de5171f5230f56f2e61880616075f58bcdbc07fe462d7f0c036933dfb76ab0b"
    },
    "verdict": "pass",
    "review": {
      "desktop/preview": {
        "capture": "apps/web/.pr-assets/native-tool-images/fixup/desktop-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      },
      "desktop/unavailable": {
        "capture": "apps/web/.pr-assets/native-tool-images/fixup/desktop-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      },
      "phone/preview": {
        "capture": "apps/web/.pr-assets/native-tool-images/fixup/phone-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      },
      "phone/unavailable": {
        "capture": "apps/web/.pr-assets/native-tool-images/fixup/phone-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "Preview is inline without opening tool details; one image control opens the viewer.",
        "visual_verdict": "pass",
        "visual": "Image and unavailable card stay within transcript width; labels and controls remain readable."
      }
    }
  }
]
```

The red regression failed before the adapter correction (nil normalized payload
on the opening update). Two browser fixture assertion failures are retained in
private evidence; corrected control naming and desktop/phone sizing checks
then passed. No live instance or historical transcript was modified.
