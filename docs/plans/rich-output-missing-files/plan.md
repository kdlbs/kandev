---
created: 2026-12-31
status: implemented
requirements:
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
  - REQ-AGENTS-RICH-OUTPUT-FILES-002
  - REQ-AGENTS-RICH-OUTPUT-FILES-003
system_design:
  - ../../specs/agents/system-design/rich-output-file-references.md
legacy_specs: []
---

# Implementation Plan: Rich output missing files

## Overview

Stop publishing cards whose file does not exist, tell the agent where paths start,
and let previews read the task artifacts folder. Task 01 is useful alone. Task 02
follows because it extends the same error text and owns the browser journey.

Evidence: an agent saved two images in the task root, beside its only checkout, and
previewed `inbox-mockup/desktop.png`. The card was published, then the tool warned
that both files were missing. The agent copied the files into the checkout and
published a second card. The broken first card stayed in the conversation.

## Scope

### In scope

- An error, and no publication, when a previewed file does not exist.
- Error text, tool guidance, agent instructions and public documentation.
- Reading `.kandev-artifacts/` paths in single-repository tasks.

### Out of scope

- Other files beside the checkout, such as the folder in the reported case. The
  error tells the agent where to put them.
- Existing broken cards, Markdown links, and writing to the artifacts folder.
- Publication is deferred to the assigned PR step.

## Decisions

- The user chose all three parts: block, guidance, and artifact previews.
- Blocking replaces the earlier "warning, not error" rule. One missing file rejects
  the whole presentation, so a retry cannot duplicate the valid elements.
- Assumption: artifacts use the reserved path prefix, not a new schema property. It
  already works with several repositories.
- Assumption: artifacts opened from a single-repository task cannot be saved.

## Technical approach

Follow the [design](../../specs/agents/system-design/rich-output-file-references.md).

1. `mcp/server/rich_output.go`: call the check after `RichOutputBinding` and before
   `resolveRichOutputCSV`, and return its text as a tool error. In
   `rich_output_files.go`, change `richOutputMissingFileWarning` to build that error.
   Remove `appendRichOutputWarning` and the CSV snapshot exception.
2. `system/storage/workspaces/marker.go`: add `TaskArtifactsDir`, moved from
   `taskArtifactsDir` in `lifecycle/task_artifacts_env.go`, which keeps its executor
   check and calls it.
3. `agentctl/server/process/workspace_files.go`: add the read fallback in
   `withReadablePath` and the rejection in `ApplyFileDiff`.
   `manager_file_preview.go`: select the artifacts root.
4. `lib/rich-output/catalog.ts`, `guidance.ts`, `sysprompt.go`,
   `builtin_packages.go` and public documentation.

This is the simplest sufficient approach: one shared read function already serves
content, CSV, download and the check, and the web client does not change.

The rendered card does not change, so there are no UI mocks.

## Tests

| Criteria | Evidence |
| --- | --- |
| 002.1 to 002.3, 001.3 | `rich_output_files_test.go`, existing cases changed from warning to error |
| 003.1, 003.3, 003.4 | `workspace_files_test.go`, `workspace_download_test.go`, `manager_rich_output_files_test.go` |
| 003.2 (plugin viewer) | `manager_file_preview_test.go` |
| 003.5 | `workspace_file_save_target_test.go` |
| 001.5, 003.6 | `guidance.test.ts`, `sysprompt_sync_test.go`, `rich-output:check` |
| 001.6 | Existing "reopens the rich-output preview" browser case |

## E2E tests

`e2e/tests/chat/rich-output.spec.ts` (chromium) and `mobile-rich-output.spec.ts`
(mobile-chrome) gain one journey each, in a worktree task: a call with a missing file
publishes no card, then a call with an artifact image publishes one card that shows
the image (002.1, 002.4, 003.1, 003.2). The Codex rich output specs keep covering
a file that is missing after publication.

## Work orders

- [x] [Task 01: Reject missing files before publication](task-01-reject-missing-files.md)
- [x] [Task 02: Preview files from the task artifacts folder](task-02-artifact-previews.md)

## Verification results

Both work orders are implemented. Focused Go checks, generated rich-output
catalog checks, changed-file Go and web lint/format checks, public-doc and spec
validation pass. Desktop and mobile Playwright cases pass for missing-file
rejection, task-artifact preview persistence, and deleted-after-publication. One
first full mobile rich-output run timed out in the historical replay test after
an accidental test-helper edit; removing that unintended edit made the isolated
historical replay pass.

## Risks

- An agent that ignores the error shows nothing. Before, it showed the valid
  elements beside a broken card.
- The Codex mock scenario now publishes two existing files and removes one after publication.
- `ApplyFileDiff` could write into the checkout after a fallback read. Task 02 tests
  this first.
- The generated tool description remains within its 650-character limit.
- An agent sandbox limited to the checkout cannot write to the artifacts folder. It
  can still use the checkout.
