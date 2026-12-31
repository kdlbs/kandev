---
id: "06-tap-targets"
specification_version: 1
title: "Widen tiny phone tap areas"
status: completed
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-NAVIGATION-004
acceptance_criteria:
  - AC-UI-MOBILE-TASK-NAVIGATION-004.3
system_design:
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 06: Widen tiny phone tap areas

## Summary

The setup log controls and task overview button get 44px invisible hit areas. Nothing looks bigger.

## In scope

- Hit areas only.

## Out of scope

- Visual size and the composer resize handle.

## Acceptance

- Each named control hit-tests at 44px or more on phone.

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/session/prepare-progress.tsx", "apps/web/components/task/chat/transcript-nav-group.tsx", "apps/web/e2e/tests/session/mobile-session-context.spec.ts"], "scenarios": [{"id": "targets", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-004.3"], "setup": "a phone task with a setup log warning", "action": "measure the hit area of each control", "expected": "at least 44px in both axes", "check": "extend mobile-session-context.spec.ts", "surfaces": ["phone/session"], "owner": "06-tap-targets"}]}
```

## Verification

- targets (AC-UI-MOBILE-TASK-NAVIGATION-004.3): a phone task with a setup log warning; measure the hit area of each control; expect at least 44px in both axes. Check: extend mobile-session-context.spec.ts.

```bash
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-session-context.spec.ts)
```

## Files likely touched

- `apps/web/components/session/prepare-progress.tsx`
- `apps/web/components/task/chat/transcript-nav-group.tsx`
- `apps/web/e2e/tests/session/mobile-session-context.spec.ts`

## Dependencies

None.

## Risks

- The owner of the 24px "Task overview" button must be confirmed by its accessible name.

## Parallelism

`sequential`

## Inputs

- `.agents/skills/mobile-parity/references/control-sizing.md`.

## Results

Completed. The phone setup and Task overview E2E case measured 44px hit areas and unchanged painted faces at phone widths. The test passed in light and dark captures.
