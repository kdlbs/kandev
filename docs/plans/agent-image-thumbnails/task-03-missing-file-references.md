---
id: "03-missing-file-references"
specification_version: 1
title: "Report missing rich-output files"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
acceptance_criteria:
  - AC-AGENTS-RICH-OUTPUT-FILES-001.1
  - AC-AGENTS-RICH-OUTPUT-FILES-001.2
  - AC-AGENTS-RICH-OUTPUT-FILES-001.3
  - AC-AGENTS-RICH-OUTPUT-FILES-001.4
  - AC-AGENTS-RICH-OUTPUT-FILES-001.5
  - AC-AGENTS-RICH-OUTPUT-FILES-001.6
system_design:
  - ../../specs/agents/system-design/rich-output-file-references.md
---

# Task 03: Report missing rich-output files

## Summary

Warn the agent when a rich-output file preview points to a file that does not
exist, explain `repo` in the tool guidance, and show the cause in the card.

## In scope

- The existence check, the warning, and the list of repository names.
- The `repo` description, generated guidance, and public documentation.
- The missing-file reason, the card message, and its translations.

## Out of scope

- Selecting a repository automatically, existing cards, CSV sources, and links.

## Acceptance

- The reported case, a valid path without `repo` in a workspace with two
  repositories, returns success with a warning that lists both names.
- A stored card and a presentation with valid files are unchanged.
- The card distinguishes a missing file from every other failure.

## UI mocks

UI-04 in the [mock source](mocks.html), described in
[the plan](plan.md#ui-mocks). AC-AGENTS-RICH-OUTPUT-FILES-001.1 to 001.6.

- The message replaces the preview area. The header and its actions do not change.
- The same card is used on phones.
- The warning is visible only to the agent.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/agents/requirements/rich-output-publication.md",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/backend/internal/agent/handlers/workspace_file_handlers_missing_reason_test.go",
    "apps/backend/internal/agentctl/server/process/manager_rich_output_files.go",
    "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go",
    "apps/backend/internal/mcp/server/rich_output.go",
    "apps/backend/internal/mcp/server/rich_output_test.go",
    "apps/backend/internal/mcp/server/sysprompt_sync_test.go",
    "apps/backend/internal/mcp/server/rich_output_files.go",
    "apps/backend/internal/mcp/server/rich_output_files_test.go",
    "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt",
    "apps/backend/internal/mcp/server/rich_output_catalog_v1.schema.json",
    "apps/web/lib/rich-output/catalog.ts",
    "apps/web/lib/rich-output/guidance.ts",
    "apps/web/lib/rich-output/guidance.test.ts",
    "apps/web/scripts/generate-rich-output-catalog.test.ts",
    "apps/web/hooks/domains/session/use-workspace-file-preview.ts",
    "apps/web/hooks/domains/session/use-workspace-file-preview.test.ts",
    "apps/web/components/task/chat/messages/kandev/rich-output/file-preview-block.tsx",
    "apps/web/components/task/chat/messages/kandev/rich-output/file-preview-block.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/tests/chat/rich-output-helpers.ts",
    "apps/web/e2e/tests/chat/rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts",
    "docs/public/automation-and-mcp.md"
  ],
  "scenarios": [
    {
      "id": "agent-warning",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-FILES-001.1",
        "AC-AGENTS-RICH-OUTPUT-FILES-001.2",
        "AC-AGENTS-RICH-OUTPUT-FILES-001.3",
        "AC-AGENTS-RICH-OUTPUT-FILES-001.4"
      ],
      "owner": "03-missing-file-references",
      "setup": "Workspaces with one and two repositories; valid, missing and unreadable files; unknown repository; publication and legacy modes; a CSV chart beside a missing file",
      "action": "Call the tool handler and read the result and the published card",
      "expected": "Success in each case; a warning only for missing files, with repository names only for several repositories; no warning or host path in the card",
      "check": "Focused Go TestRichOutputFiles tests in process and mcp/server",
      "surfaces": []
    },
    {
      "id": "guidance",
      "ac": ["AC-AGENTS-RICH-OUTPUT-FILES-001.5"],
      "owner": "03-missing-file-references",
      "setup": "Regenerated catalog",
      "action": "Read the advertised schema and description",
      "expected": "Both explain repo, and the description stays within 650 characters",
      "check": "Vitest catalog generation test and rich-output:check",
      "surfaces": []
    },
    {
      "id": "missing-file-card",
      "ac": ["AC-AGENTS-RICH-OUTPUT-FILES-001.6"],
      "owner": "03-missing-file-references",
      "setup": "Published card for a file that does not exist",
      "action": "Expand the card, create the file, collapse and expand again",
      "expected": "The missing-file message, then the file content; other failures keep the general message",
      "check": "Vitest hook and card tests, then managed Playwright rich-output specs plus UI review",
      "surfaces": ["desktop/missing-file", "phone/missing-file"]
    }
  ]
}
```

## Verification

The most likely failure is a warning that leaks into the stored card or breaks CSV
snapshot parsing in legacy mode. Test both modes with a CSV chart.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath ./internal/mcp/server ./internal/agentctl/server/process ./internal/agent/handlers -run 'RichOutput|FileContent' -count=1)
(cd apps/web && pnpm exec vitest run scripts/generate-rich-output-catalog.test.ts hooks/domains/session/use-workspace-file-preview.test.ts components/task/chat/messages/kandev/rich-output/file-preview-block.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/chat/rich-output.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-rich-output.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- Agents can ignore a warning. The card message still explains the problem.

## Parallelism

`sequential`

Task 02 also changes the locale files.

## Inputs

- The [file reference design](../../specs/agents/system-design/rich-output-file-references.md).
- `readRichOutputCSV` as the existing `repo` and path handling in the tool.

## Results

```json
[
 {
  "id": "agent-warning",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "2f7ec1de233e63a3907ecf6a5b07efaa020e78d6be7922369a9909d210afcf2f",
  "observed": "Missing files add a warning to the agent result only; repository names and omit-repo advice are correct; equivalent repo spellings are found",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/go"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/go": "507c8653526ffc66d70ae9402cc290d7857516884e4c6cd2cee69a44cf96958c"
  },
  "verdict": "pass"
 },
 {
  "id": "guidance",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "2f7ec1de233e63a3907ecf6a5b07efaa020e78d6be7922369a9909d210afcf2f",
  "observed": "Schema and description explain repo and the description stays within 650 characters",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/ro",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/ro": "c91c10552572f2e455da15aa157220252640210a6b0e767da3bb1c8a3c63a70f",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest": "9af95d363c0a7d923f0c78c5dbc728e68af2c9e4be009f9ca1394568be34dc85"
  },
  "verdict": "pass"
 },
 {
  "id": "missing-file-card",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "2f7ec1de233e63a3907ecf6a5b07efaa020e78d6be7922369a9909d210afcf2f",
  "observed": "Missing-file message, then content after the file is created; other failures keep the general message",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop.log",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest": "9af95d363c0a7d923f0c78c5dbc728e68af2c9e4be009f9ca1394568be34dc85",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop.log": "acd624f6d2e70bba569811c6a94acef97d59bb96f785b225331fdcff448136de",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile.log": "28bf811277dae0ee40fd19de971bb628e9e07b68d7793b83769387ca77999534",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/rich-output-reopens-the-rich-output-preview-with-current-workspace-contents--desktop-missing-file.png": "df8ac59cabd86ead28ac6885f1539622060e10516c3d18167b1309c9331ad067",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-rich-output-reopens-the-rich-output-preview-with-current-workspace-contents--phone-missing-file.png": "d1d90c316bb71774d2277c9b055c444d8a03f9d97e6c3f41b21de3be25f5e7c4"
  },
  "verdict": "pass",
  "review": {
   "desktop/missing-file": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/rich-output-reopens-the-rich-output-preview-with-current-workspace-contents--desktop-missing-file.png",
    "simplicity_verdict": "pass",
    "simplicity": "The cause is stated in one line",
    "visual_verdict": "pass",
    "visual": "Icon and text align with the card header"
   },
   "phone/missing-file": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-rich-output-reopens-the-rich-output-preview-with-current-workspace-contents--phone-missing-file.png",
    "simplicity_verdict": "pass",
    "simplicity": "The cause is stated in one line",
    "visual_verdict": "pass",
    "visual": "Message fits without wrapping or overflow"
   }
  }
 }
]
```
