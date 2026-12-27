---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-003
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
legacy_specs: []
---

# Inline checks in agent profiles

## Overview

Show what the editor is checking without making saved values look unavailable.
Agents owns [profile refresh behavior](../../specs/agents/requirements/profile-capability-discovery.md#req-agents-profile-discovery-003-profile-editor-refresh-behavior).
One web work order covers the profile fields and adjacent permission warning.

## Scope

Change the full profile editor only. Preserve discovery, draft validation,
permission semantics, and exact-model policy. Exclude Fusion, connector
notices, onboarding, workflow, fallback and live chat selectors.

## Technical approach

Follow [inline selector feedback](../../specs/agents/system-design/profile-capability-discovery.md#inline-selector-loading-feedback).
`ProfileCapabilitiesSection` knows when discovery is loading. Show that state
in `ModelAndModePickers` without treating an option-only request as discovery.
Keep the shared selector API unchanged. Move provider help to its field.
Retain the compact refresh action and specific recovery panels. Put the
available commands button in the Model settings header.
Change only the presentation of the full editor's auto-approval row.

## ASCII UI preview

UI-01: Profile settings, desktop. Alternative states, AC 003.2-003.7.
Today the dimmed identifiers and separate checking paragraph look disconnected.
Keep the field text readable; `o` represents the spinner, `#` a skeleton.

```text
Start model                       Start mode
[Sonnet 5.6 / High  Checking... o] [Accept edits   Checking... o] [Refresh]
[########           Checking... o] [######         Checking... o] [Refresh]
[Sonnet 5.6 / High             v] [Accept edits               v] [Refresh]
 Enter a model ID to switch.       Automatically accepts file edits.
[Sonnet 5.6 / High             !] [Accept edits               !] [Refresh]
 Couldn't check options. Showing saved settings.                  [Retry]
```

UI-02: Phone, same criteria. Model and refresh share a row; each hint
wraps with its own field. Use the existing mobile profile configuration
picker and page scroller, not a new sheet. Keep touch targets at least 44px.

```text
Start model
[Sonnet 5.6 / High  Checking... o] [Refresh]
Start mode
[Accept edits        Checking... o]

Start model
[Sonnet 5.6 / High              v] [Refresh]
 Enter a model ID to switch.
Start mode
[Accept edits                   v]
 Automatically accepts file edits.
```

UI-03: Both sizes, AC 003.8. Keep the warning visible without a red panel.
Show the badge only when enabled. Labels, values and spacing are illustrative.

```text
! Auto-approve all permissions   [High risk]   (on)
  Use only in trusted workspaces.
```

## Tests

Extend `profile-model-options.test.tsx` for deferred discovery, missing
values, option-only loading and failure recovery. Exercise the checked risk
badge and command placement in the shared browser fixture.
Keep existing missing-model, provider bypass and compact control regressions.

## E2E tests

Extend `profile-capability-discovery.spec.ts` (chromium) and
`mobile-profile-capability-discovery.spec.ts` (mobile-chrome) for UI-01
through UI-03. Hold the probe response, not a timer. Check both the failure
and the successful retry, then confirm that edits survive.

## Work orders

- [x] [01: Render inline profile checks](task-01-inline-checks.md)

## Decisions

2026-12-23: The user preferred field-level progress to a distant header spinner
and accepted the revised mock. For 003.6-003.7, `profile-states` replaces
the header indicator with inline checking and no visible success copy.

## Risks

The combined loading flag includes model-specific resolution. Using it for
both fields would falsely mark mode busy. Friendly labels may not be known
on cold start; retain real identifiers instead of guessing from profile names.

## Verification results

The [work order](task-01-inline-checks.md#results) records the passing profile
regressions and desktop and phone journeys, including Fusion compatibility.
