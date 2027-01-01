---
created: 2026-12-18
status: done
requirements:
  - REQ-AGENTS-ACP-FILE-TOOLS-001
system_design:
  - ../../specs/agents/system-design/acp-file-tools.md
legacy_specs: []
---

# Implementation Plan: ACP file and search tools

## Overview

Make consecutive tool calls distinguishable during streaming and after reload.
The reported OpenCode history retained all 40 paths despite generic labels.
The separate write had a path but no body in its patch. Fix both the display
and the evidence available to it. Agents owns the interpretation contract
in the [requirement](../../specs/agents/requirements/acp-file-tools.md)
and [design](../../specs/agents/system-design/acp-file-tools.md).

## Scope

### In scope

Read and search scope, incremental arguments, write and diff fidelity,
multi-file operations, reliable counts, bounded persistence, localized chat
and sanitized regression fixtures for all four providers.

### Out of scope

Provider upgrades, shell parsing, permission changes, raw log publication,
history backfills and new native provider integrations.

## Technical approach

Start with read and search enrichment and file mutations as independently
testable outcomes. Coordinate edits in shared Go files. Integrate both into
one chat journey once their payloads are stable. Reuse agentEnrichers,
FileMutation, the message metadata pipeline and chat disclosure controls.
Add optional per-mutation paths and verified counts without a database migration.
Keep the first file_path compatible with existing readers. See each order for
the exact files and runnable commands.

| ACP v1 probe | Evidence to replay | Expected handling and fallback |
| --- | --- | --- |
| OpenCode 1.18.5, 1.19.6 and reported session | Empty pending input, path or filePath, content, include | Retain late path, write and filter even without a create diff. Unknown prior state stays a write. |
| Antigravity 1.5.15 | Path, StartLine, EndLine, Target, Replacement, Content | Preserve inclusive ranges and completion diffs. A refused shell permission stays failed. |
| Codex ACP 2.14.1 | Locations, initial diff, quoted search, sparse completion | Keep initial facts and parse only unambiguous hints. Absent ranges stay unknown. |
| Claude ACP 0.109.0 and 0.117.1 | file_path, offset, limit, snippet then contextual diff | Prefer confirmed context. Preserve the snippet if no better evidence arrives. |
| Shared ACP v2 projection and other agents | Synthetic supported shapes and unknown keys | Exercise live and replay for available fields. Retain normal generic behavior elsewhere. |

Use minimal hand-written fixtures based on the probe shapes. Both sample files
had verified bytes after each successful run. Antigravity needed a file-only
retry because acpdbg could not answer shell permissions. Multi-file, rename,
delete and malformed examples require synthetic coverage. No live credentials
or temporary capture paths are prerequisites.

## ASCII UI preview

Task chat, desktop, live then expanded (criteria 6 and 7)

```text
  Read src/utils.ts:2-3
  Search "needle_old" in src/ (*.txt)
  Find **/*.test.ts
  Edit ...                         running
  Edit src/utils.ts                +1 -1   [Open]
  Write src/result.txt (1 line)            [Open]
v 2 files
    Rename src/a.ts -> src/b.ts            [Open]
    Delete src/old.ts                      [Diff]
  Edit src/failed.ts               failed
```

Task chat, phone, after reload

```text
  Read src/utils.ts:2-3
  Search "needle_old"
    in src/ (*.txt)
v 2 files
    Rename src/a.ts
      -> src/b.ts       [Open]
    Delete src/old.ts   [Diff]
  Edit src/failed.ts
    failed
  Edit src/large.ts
    Details unavailable
```

The pending Edit becomes the populated row in place. Keep one call header,
wrap long targets and separate file actions from disclosure. Expanded files
show their own available diff or write body below the label. Retain the
existing removal notice. Spacing and icons are illustrative. Verify with the
desktop and phone chat journey below.

## Tests

- Criteria 1–2 use enricher_test.go, TestAgentEnrichment_GoldenFixtures and
  TestCodexTitleHints. Check filters, ranges, selectors and unknown providers.
- Criteria 3–5 use adapter_tools_test.go and acpv2/tools_test.go
  (TestFileToolSequence), tool_display_prepare_test.go (TestFileToolBounds),
  tool_payload_retention_test.go (TestReduceToolPayloadFieldMatrix) and
  message_file_tools_test.go (TestFileToolHistory).
- Criteria 6–7 use tool-edit-message.test.tsx, tool-read-message.test.tsx and
  tool-search-message.test.tsx, each with a structured summary case.

## E2E tests

Task 03 owns the integrated journey for criteria 1–7. Extend
tests/task/chat-tool-file-opening.spec.ts in chromium and
tests/task/mobile-chat-tool-file-opening.spec.ts in mobile-chrome with
the same streaming, expansion, failure and reload assertions. Distinguish
rendered proof from the adapter replay evidence.

## Work orders

- [x] [Task 01: Preserve read ranges and search scope](task-01-read-search.md)
- [x] [Task 02: Merge file changes and retain bounded evidence](task-02-file-changes.md)
- [x] [Task 03: Render actionable tool summaries across chat layouts](task-03-chat.md)

## Verification results

The implementation package passed its focused checks and the PR review correction pass on the working tree:

- ACP focused tests (`task-01`): ok.
- Five-package file-tool/retention tests (`task-02`): acp, acpv2, streams, models and focused sqlite cases all ok; full affected package suites (acp, acpv2, shared, streams, models) also passed. Regressions cover split replacement fields and explicit empties, conflicting read bounds, move endpoint matching, v2 evidence retention through live and replay including explicit clear and conflict invalidation, conflicting alias omission, pathless multi-target omission, totals withholding across merges, trailing-newline diff counts, Codex creation evidence, partial retention cleanup repair, and bounded actionable paths.
- Frontend focused tests: 3 files, 33 tests passed; Prettier check on changed coordinator files, `pnpm run typecheck`, `pnpm run i18n:check`, and `pnpm run lint` exited 0.
- Go lint (`scripts/lint-go-changed`): 0 issues; CI's `goconst` catch on the ACP v2 failed-status switch was resolved by reusing `toolStatusError` and rechecked locally.
- E2E: rebuilt `build:e2e` assets; normal desktop Chromium 3/3 and mobile-chrome 3/3 chat journeys passed without changing evidence hashes; desktop coordinator activity-display passed 2/2 and mobile coordinator activity-display passed 1/1 after targeting the stable chip toggle. Existing captures remain visually valid because the displayed states are unchanged.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` pass after the documentation updates.

Detailed scenario observations, command logs, screenshot hashes, and per-surface visual reviews are in the work-order Results sections below.

## Risks

A later frame can associate a body with the wrong file. Replay two files with
matching basenames and verify their distinct contents after reload. A snippet
can look complete, so show totals only with positive completeness evidence.
