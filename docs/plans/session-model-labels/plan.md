---
created: 2026-12-28
status: implemented
requirements:
  - REQ-UI-SESSION-MODEL-LABELS-001
system_design:
  - ../../specs/ui/system-design/session-model-labels.md
legacy_specs: []
---

# Implementation plan for live session model labels

## Overview

Deliver the [navigation contract](../../specs/ui/requirements/session-model-labels.md)
in one order. Establish the formatter and regression first, connect the views,
then verify agent guidance and the rendered journeys.

## Scope

Include task tabs, preview tabs, phone session navigation, the task session
reopen menu and agent naming guidance. Keep named chat panel titles in sync
and preserve profile labels in unnamed panels. Exclude stored name rewrites,
provider changes and message chip changes.

## Decisions

The user chose model-first labels with descriptive names. UI owns composition.
Only recognize exact catalog labels and the observed Opus 5.6 prefix. Preserve
unknown text when summary metadata lacks a prior model choice. Summary metadata
stores only the current model, so arbitrary historic prefixes cannot be
distinguished safely from user-authored text. Publication is deferred to the
assigned PR step.

## Technical approach

Reuse model lookup in `session-tab-title.ts` with a navigation-specific
formatter. Keep the existing sender selector behavior. Pass saved names to
rename inputs in both tab types. Apply the same formatter to phone rows, the
trigger and reopen menu. Fall back to persisted model metadata for named
sessions when no store entry exists. Amend the spawn name parameter in
`server.go` and the compact prompt in `kandev-context.md`. No schema changes.

## ASCII UI preview

AC-UI-SESSION-MODEL-LABELS-001.1 and AC-UI-SESSION-MODEL-LABELS-001.2

```text
Desktop task and preview tabs
Before switch  [2 Opus 5.6 · Mobile UX alternatives] [1 Astra Medium]
After switch   [2 Sonnet 5.6 · Mobile UX alternatives] [1 Astra Medium]
Rename         [Mobile UX alternatives                 ]

Phone active session and Sessions drawer
[Sonnet 5.6 · Mobile UX... v]
+----------------------------------+
| Sessions                         |
| 1 Astra Medium             Idle  |
| 2 Sonnet 5.6 · Mobile... Running |
+----------------------------------+
```

The example rename shows a purpose-only saved name. Legacy names open verbatim.
Keep model first, status and actions reachable, and the full label accessible.
Spacing and truncation are illustrative. Reuse the shipped mobile sessions
section and its temporary picker, row taps, safe areas and single scrolling
list. No changes to toolbar dimensions or document scrolling.

## Tests

Extend `session-tab-title.test.ts` with metadata-only selection, live model
authority, unknown legacy prefix and unnamed panel cases. Add preview rename
and phone drawer unit assertions for .1 and .2. Extend
`spawn_session_tool_test.go` with `TestSpawnSessionToolDescribesEffectiveAgentProfile` for .3.

## E2E tests

For .1 and .2 use Chromium `session-tab-rename.spec.ts` and
`preview-session-tabs.spec.ts` for unopened session metadata and rename persistence.
Use mobile-chrome `mobile-session-unicode-name.spec.ts` for picker parity.

## Work orders

- [x] [Task 01: Compose session labels](task-01-session-labels.md)

## Verification results

The original work-order commands passed but omitted the prompt-size tests. PR review reproduced both limits (2,859/2,800 template bytes and 5,119/5,064 rendered bytes). The fixup uses the policy-aware hydration projection, shortens spawn naming guidance, and adds both budget tests to the work order. The focused frontend suite (97 tests), typecheck, lint, formatting, Go schema and prompt-budget tests, 10 Chromium journeys and one mobile journey now pass. See the work order for exact fixup evidence.

## Risks

A stale profile might appear as a live model. Verify the empty live state
and subsequent hydration. An unrecognized historical prefix may remain visible.
