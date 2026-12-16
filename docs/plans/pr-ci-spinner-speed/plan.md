---
created: 2026-12-15
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
legacy_specs: []
---

# Slow the CI progress rings

## Overview

Reduce visual distraction when several pull requests run checks at once.

## Scope

Change the shared progress ring in PR badges and the mixed composer mark. Leave the separate composer loader, global animations and CI updates alone.

## Technical approach

Set the duration locally on `CIProgressRing` per the [design](../../specs/integrations/system-design/github-pr-ci-bubble.md). Keep the existing motion preference guard and linear easing.

## ASCII UI preview

### UI-01 Desktop and phone PR status

```text
[PR o]  Running           amber
[PR o]  Failed + running  red
```

The open arc at the upper right completes one turn every 1.39 seconds. With reduced motion it stays still. Labels describe existing states. Geometry and colors stay fixed under AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.22.

## Tests

Reuse the glyph and task icon tests for motion preferences and status composition.

## E2E tests

Extend the existing desktop and phone CI badge checks to verify computed duration and reduced motion.

## Work orders

- [01 Slow the shared rings](task-01-slow-rings.md) (done, wave 1)

## Verification results

Verified 1.39s rotation and stationary reduced motion in desktop Chromium and mobile Chrome. See the [work order](task-01-slow-rings.md#results) for results.

## Risks

The CSS spin shorthand can override duration. Check computed styles in the built app.
