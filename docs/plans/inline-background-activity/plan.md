---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
system_design:
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Implementation plan for inline background activity

## Overview

Make running work easy to inspect while keeping the conversation and input available. The [desktop and phone requirements](../../specs/agents/requirements/background-work.md#req-agents-background-work-005-desktop-and-phone-experience) own this change.

## Scope

### In scope

Replace the running jobs chip and its popover or inset drawer with a quiet pill and inline summary in the existing composer. Keep job inspection and overview available on desktop and phone. Localize the summary and preserve Monitor identity.

### Out of scope

Workload admission, provider data, output storage, stop semantics, job tabs, history filtering and foreground chat activity stay unchanged.

## Technical approach

Keep one subscription to running work. Coordinate the trigger and full-width panel through ChatStatusBar. Retain the current desktop dock entry and phone inspection surface. Separate inspection lifetime from panel visibility. Derive time only from the current run. See the [composer design](../../specs/agents/system-design/background-work.md#composer-and-independent-entry).

## ASCII UI preview

### UI-01: Desktop and phone composer

```text
Before     ( * 2 Background Jobs )   [popover or drawer]
Collapsed  ( Background  2 )                     [actions]
           [ Continue working on the task...             ]

Expanded                                         [actions]
           +---------------------------------------------+
           | Background activity             View all  x |
           | :: Build all Go targets              2m 14s |
           | :: Run the integration tests            48s |
           +---------------------------------------------+
           [ Continue working on the task...             ]
```

On phone, use the same order with 44px targets and truncate long titles before time. Keep Close, View all and the input reachable with the keyboard open. The pill replaces the panel on dismissal. Both disappear at zero. Inspecting a finished job keeps its detail available. Check both themes and reduced motion.

## Tests

The following numbers refer to AC-AGENTS-BACKGROUND-WORK-005.

- 005.1, 005.5 and 005.7 use “renders a running-only chip and opens the running summary” in background-work.test.tsx and “uses a localized kind label when the reported title is blank” in presentation.test.ts.
- 005.2 and 005.8 use “leaves typing focus alone when the last running job finishes” and “keeps disclosure local to a session and timing local to the current run” in background-work.test.tsx.
- 005.3 and 005.4 use “keeps the phone overview open when a missing job returns” in background-work-clear-window.test.tsx and the inspection checks below.

## E2E tests

- Chromium runs background-work-viewer.spec.ts for summary membership, tabs and command inspection (005.1, 005.3, 005.7). Background-work-narrow-toolbar.spec.ts covers translated controls and overflow (005.4, 005.5, 005.7).
- Mobile Chrome runs mobile-background-work-viewer.spec.ts for inline opening, drafts, monitor labels, landscape, touch, Back and focus at completion (005.1 through 005.5, 005.7, 005.8).
- Chromium and mobile Chrome run their respective OpenCode and process-end suites for lifecycle and count changes (005.1, 005.8). Chromium runs Claude monitor and terminal-exit cases for the same criteria.

## Work orders

- [x] [Task 01: Inline background activity](task-01-inline-background-activity.md)

## Verification results

The commands in Task 01 passed. The focused Vitest run covered 81 tests including the clear-window suite. Locale generation, i18n checks, Oxlint and type checking passed. The desktop viewer and narrow toolbar passed 13 browser cases, the phone viewer passed 6, Claude and OpenCode passed 9 and process replacement passed 4.

### Completion checks

- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed. `git status --short` was reviewed for scope. Local preview images are excluded.
- Documentation coverage was reviewed in the agent, workflow and session guides. `node --test scripts/validate-public-docs.test.mjs` and `node scripts/validate-public-docs.mjs` passed.

## Risks

The final job can finish with focus in an inspected detail. Complete it while reading output, then navigate Back. Keep the output accessible and the draft unchanged. A replacement run with missing start time must lose the old timer.
