---
created: 2026-12-27
status: implemented
requirements:
  - REQ-AGENTS-PROFILE-EXPERIENCE-001
system_design:
  - ../../specs/agents/system-design/profile-creation-experience.md
legacy_specs: []
---

# Agent profile experience

## Overview

Deliver automatic initial discovery and bounded reuse, then compact the concrete profile
form and verify the combined journey. Existing profile discovery owns lower-level safety.

## Scope

Include first creation, saved editing, save-to-duplicate reuse, failure feedback and phone
composition. Exclude dynamic routing editors, provider installation and permission changes.
Publication is deferred to the assigned PR step.

## Decisions and QA findings

Confirmed: user requested automatic first discovery, short reuse, manual Refresh and less
header whitespace. A 30-second reuse window is a routine proposed implementation choice.
Source review confirms saved-only automatic probing in use-profile-capability-discovery.ts,
profile-specific backend cache scopes, and space-y-8 plus Separator in both editor routes.
The provided screenshots show nested creation framing, excessive header gaps and a stale
message on first creation. The unrelated model label is observed in the screenshot; its
precise initialization source still needs a focused regression before correction.

QA verdict: current experience needs improvement. Simplicity fails first-entry discoverability
and redundant grouping; visual quality fails spacing efficiency in the supplied screenshots.
No live browser pass is claimed. Doctor reports no Playwright Chromium, and apps/node_modules
is absent. Browser and automated behavior QA remain implementation gates. No provider or
live database was contacted. Adversarial review: save then duplicate changes profile ID even
with identical launch settings; existing scope prevents cross-profile cache reuse. Tests must
count actual provider executions and separately validate returned context revisions.

Existing first-draft-profile-discovery handles absent parent rows, not automatic first open;
profile-model-options-cache-and-ux handles dependent options, not cross-profile baseline reuse.
Do not change or mark those packages complete. This package owns only the incremental criteria.

## Technical approach

Follow the paired design. Reuse backend cache infrastructure and settings primitives.
Grok/other concrete dynamic providers: automatic initial baseline; static/gateway: bypass;
dynamic routing: unchanged. Invalid contexts retain ordinary failure behavior.

## ASCII UI preview

UI-01 desktop: creation/editing, ready

```text
Grok / New profile                    Enabled
Profile name [                         ]
Model [                    v]  Mode [v] [Refresh]
Permissions [existing warning and switch]
> Fallback settings
> Advanced options
Existing settings actions: Discard / Save
```

UI-02 phone: same route and draft

```text
Grok / New profile
Enabled [switch]
Profile name [             ]
Model [               ] [R]
Mode  [                  v]
Permissions [switch]
> Fallback
> Advanced
Existing Discard / Save
```

UI-03 states: initial `[Loading models...]`; refresh keeps actual selection;
failure shows `[selected model]` with visible Retry/login; stale says Refresh.
The page scrolls; no new fixed region. Structure is required, wording illustrative.

## Tests

Task 01 extends use-profile-capability-discovery.test.tsx and backend profile cache/controller
cases for initial draft, unchanged duplicate, changed secrets/runtime, forced refresh and late
responses. Task 02 extends existing layout and duplication browser journeys.

## E2E tests

Run first-profile-capability-discovery and profile-capability-discovery desktop/phone journeys
for task 01; agent-profile-layout and agent-profile-duplicate desktop/phone for task 02.
Capture ready, initial loading and retry states at desktop 1280x900 and phone project viewport.

## Work orders

- [x] [Task 01: Discovery continuity](task-01-discovery.md)
- [x] [Task 02: Compact profile forms](task-02-layout.md)

## Verification results

Planning handoff returned action=ready. Catalog validation, full specification lint, 36 linter tests and git diff --check passed. Dependencies installed. Frontend discovery/model hooks (23 tests), adjacent editor/duplicate/status tests (19 tests), backend Profile regressions, changed-file frontend lint and i18n checks pass. Production web build passes. Desktop and phone first-creation projects passed (one each). Desktop integrated suite passed 11 tests; phone integrated suite passed 10. After compacting the saved header actions, all 10 phone tests and two affected desktop tests passed. Actual captures were inspected; production web build and focused checks pass. Layout can start independently but finishes after discovery for integrated proof.

## Risks

Cross-profile reuse must preserve secret/runtime authorization and profile-local revision
semantics. Live Grok behavior remains unverified; synthetic evidence is local_simulated.

## Review correction

B1-B3 confirmed by source review and new regressions. B2 and B3 reproduced before
fixes. B1 regression was added after removing the redundant migration effect.
Prior evidence remains historical and does not close this correction. S1-S3 were
addressed with helpers, dead-prop/copy removal and saved-editor geometry tests.
S4: session-owned .cursor MCP files remain untouched and unstaged.

Correction verification: 30 focused frontend tests, race-enabled backend Profile
tests, changed-file Go and frontend lint, localization validation, and all six
desktop/phone layout checks passed. See [review corrections](review-fixes.md).
Reviewer passed B1-B3, S1-S4 and R1. Current receipt attempts reconcile correction
checks with retained unaffected evidence. No commit, push or PR was requested.
