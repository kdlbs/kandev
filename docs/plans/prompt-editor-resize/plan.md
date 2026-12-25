---
created: 2026-12-25
status: implemented
requirements:
  - REQ-UI-PROMPT-EDITOR-RESIZE-001
system_design:
  - ../../specs/ui/system-design/prompt-editor-resize.md
legacy_specs: []
---

# Implementation Plan: Resizable step instructions editor

## Overview

One frontend slice: content-fitted height plus a resize handle for workflow step
instructions. See the
[requirements](../../specs/ui/requirements/prompt-editor-resize.md).

## Scope

### In scope

- Auto-fit, manual resize, and reset for step instructions on desktop and phone.
- The fix for the editor being pinned at 100 px.

### Out of scope

- Other prompt editors and persisted heights.
- Publication is deferred to the assigned PR step.

## ASCII UI preview

UI-01: Step panel, desktop, auto-fitted (100 to 400 px)

```text
Instructions                 Templates [Plan] [Code Review] [Security Audit]
+---------------------------------------------------------------------------+
| Implement the approved scope using repository guidance. ...               |
|                                                                           |
| 1. Write regressions with the changes. Check high-risk assumptions ...    |
| 2. Before handoff, verify the affected build or runnable path once. ...   |
|---------------------------------------------------------------------------|
| Type {{ for available placeholders or @ for saved prompts.                |
|--------------------------------  =====  ----------------------------------|
+---------------------------------------------------------------------------+
When [the agent signals completion] move to [Open PR]
```

UI-02: Step panel, phone

```text
Instructions        Templates v
+-----------------------------+
| Implement the approved      |
| scope using repository      |  auto-fit; scrolls past 400 px
| guidance. ...               |
|-----------------------------|
| Type {{ for placeholders... |
|-----------  ====  ----------|  44 px touch target; drag only resizes
+-----------------------------+
```

The handle position and both limits are requirements. Spacing is illustrative.
The page is the outer scroll owner; the editor scrolls only past its height.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1, 001.3 to 001.7 | `apps/web/components/settings/prompt-editor-resize.test.tsx` |

## E2E tests

| Criteria | File | Project |
| --- | --- | --- |
| 001.1, 001.3, 001.4, 001.7 | `apps/web/e2e/tests/workflow/workflow-settings.spec.ts` | chromium |
| 001.3, 001.5 | `apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts` | mobile-chrome |

## Work orders

- [x] [Task 01: Resizable step instructions editor](task-01-resizable-step-editor.md)

## Verification results

- Settings unit tests: 2677 passed in 361 files.
- Typecheck, lint, and i18n check: passed.
- `workflow-settings.spec.ts` (chromium): 24 passed.
- `mobile-workflow-settings.spec.ts` (mobile-chrome): 12 passed.
- Documentation gates: `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
  `git status --short` showed no untracked file under this plan directory.
- A first desktop run failed two workflow prompt tests because `ScriptEditor`
  overrode `automaticLayout` to `false`. Both passed without the change. The
  override was removed and the full spec then passed.

## Risks

- Height feedback between Monaco content size and layout could oscillate near
  the scrollbar threshold.
- A touch drag on the handle must not scroll the page.
