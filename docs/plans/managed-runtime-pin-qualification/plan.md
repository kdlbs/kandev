---
created: 2026-12-28
status: in_progress
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-UI-WORKSPACE-FILE-TRANSFER-005
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/claude-monitor-lifecycle.md
  - ../../specs/ui/system-design/workspace-file-transfer.md
legacy_specs: []
---

# Repair main CI after the runtime pin refresh

## Overview

Keep the pins from #6352. Provider releases move too fast for per-release lists, so decide
from capabilities and live evidence instead. ACP replacement already works this way.

## Root causes

- #6352 moved Codex to 0.180.0 and the Claude bridge to 0.120.1 while tests
  and one production allowlist name exact releases. Three Linux tests fail. Codex 0.180.0 is also outside the provider replacement
  allowlist, so live task MCP changes are not admitted for the default runtime.
- #6340 added tests that create `notes.txt:2-3`. NTFS treats the colon as an
  alternate data stream, so two Windows tests fail. This is inferred from CI logs.

## Evidence so far

Local Linux trials of `TestProviderReplacementManagedCodexConformance`, using a
temporary allowlist edit that was reverted:

| Codex | Pass | Fail |
| --- | --- | --- |
| 0.180.0 | 7 | 7 |
| 0.179.0 (control) | 9 | 4 |

Both versions fail intermittently, so the test is flaky on this host. The trials
do not show a 0.180.0 regression, and do not prove its absence. One 0.180.0
failure reported `provider background work has not settled`.

## Work orders

These work orders are independent and can run in any order.

- [x] [Task 01: Gate Codex replacement on evidence, not version](task-01-codex-evidence-gate.md)
- [x] [Task 02: Decouple Claude tests from the pinned version](task-02-claude-pin-tests.md)
- [ ] [Task 03: Make download tests portable](task-03-windows-tests.md)

## Delivery

One pull request carries this package, its code and one specification edit:
`docs/specs/agents/system-design/task-mcp-application.md`. The
`provider-release-gates` package follows in a
second pull request. Leave that directory and its specification edits out of this
one.

## Risks and exclusions

- The #6352 plan records an unresolved OpenCode proxy qualification. It failed on
  the old 2.6.6 pin too. It stays out of scope and is not fixed by this package.
- Fixing the conformance test flakiness is out of scope.
- Minimum versions stay. A new release passes them without an edit. They cover the
  Claude terminal and Monitor signals, Copilot compaction, OpenCode plugin events,
  the Antigravity CLI and proxy state.
- The 0.120.1 bridge source emits the same null `terminal_exit` for ended background
  commands. This was read from the published package, not captured from a live run.
- Windows results can only be confirmed by Full CI.
