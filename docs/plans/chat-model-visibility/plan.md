---
created: 2026-12-23
status: implemented
requirements:
  - REQ-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001
system_design:
  - ../../specs/ui/system-design/acp-model-configuration-summary.md
legacy_specs: []
---

# Implementation Plan: Chat model visibility

## Overview

Deliver the display change and its regression coverage together in one work order.

## Scope

### In scope

Replace the chat-only changed summary with model and optional muted effort. Shorten OpenCode display names only in the button. Preserve picker and tooltip fidelity.

### Out of scope

Backend, stored values, profile summaries, session titles, message attribution and picker redesign.

## Technical approach

In task/model-selector.tsx pass resolved agent identity and request chat presentation. In model-config-selector.tsx derive model and effort separately from current options. Reuse the model lookup, option names and full triggerDetails. Format only the display name for OpenCode. Preserve shared defaults and configuration callbacks. No schema changes.

## ASCII UI preview

### UI-01: Task composer, desktop and phone

```text
Before   [icon  GPT-6.3 Astra / medium / 1.1M / Allow All  v]
After    [icon  GPT-6.3 Astra  medium  v]
Phone    [icon  DeepSeek V4.1...  Max  v]
Unknown effort   [icon  Gemini Helium  v]
```

For AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.4, AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.5, AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.6, keep one button and equal typography. Use muted effort after the model. Names and spacing are illustrative. Truncate within the phone button and keep neighboring actions visible. Activate to see the full name and settings. Verify the closed row and open controls at 1280 and 390 CSS pixels.

## Tests

- AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.4 and AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.5 in model-config-selector-chat.test.tsx, “tracks only a single categorized thinking level as options change”. Rerender with missing and duplicate categories and restore the original.
- AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.6 in model-config-selector-chat.test.tsx, “shortens only OpenCode display names and preserves connector identity”. Include hidden icon and raw fallback.

## E2E tests

For 001.4 and 001.5 use chromium chat/model-selector-error.spec.ts and workflow/workflow-step-proceed.spec.ts for selection and reload, plus mobile-chrome chat/mobile-model-selector.spec.ts for touch. For 001.6 use the rendered OpenCode fixture on both widths. Save closed and expanded evidence.

## Work orders

- [x] [Task 01: Chat model trigger](task-01-chat-trigger.md)

## Verification results

All 122 focused selector tests, 14 desktop browser tests and 4 mobile Chrome tests passed. Web type checking and changed-file lint passed. Controlled OpenCode options verified the display and selection on desktop and emulated phone.

### Completion checks

- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed. `git status --short` was reviewed for scope. Local preview images are excluded.
- Documentation coverage was reviewed in the agent, workflow and session guides. `node --test scripts/validate-public-docs.test.mjs` and `node scripts/validate-public-docs.mjs` passed.

## Risks

Two connectors can look identical when collapsed. Switch between matching names and assert the emitted ID and full picker name. Missing categories should produce a model alone. Check narrow widths for clipped effort and displaced actions.
