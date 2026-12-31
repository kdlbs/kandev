---
id: "02-running-and-ready"
specification_version: 1
title: "Animate running and label ready sessions on phone"
status: completed
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PERSISTENT-STATUS-MOTION-001
  - REQ-UI-MOBILE-TASK-NAVIGATION-004
acceptance_criteria:
  - AC-UI-PERSISTENT-STATUS-MOTION-001.6
  - AC-UI-MOBILE-TASK-NAVIGATION-004.1
system_design:
  - ../../specs/ui/system-design/persistent-status-motion.md
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 02: Animate running and label ready sessions on phone

## Summary

The phone header and session row show a rotating indicator while generating, and idle rows read "Ready".

## In scope

- `MobileSessionHeaderSummary` and `StateBadge`.
- "Ready" in every supported locale.

## Out of scope

- Desktop tabs, lists and `SESSION_STATE_ICONS`.

## Acceptance

- Generating rotates in header and row; approval and question icons still win.
- A finished turn reads "Ready".

## UI mocks

View `ui-01` in `mocks.html`: rotating icon left of "Running"; "Ready" on the idle row (AC 001.6, 004.1).

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/task/mobile/mobile-sessions-picker.tsx", "apps/web/components/task/mobile/mobile-sessions-section.tsx", "apps/web/components/task/mobile/mobile-sessions-section.test.tsx", "apps/web/e2e/tests/session/mobile-session-context.spec.ts"], "scenarios": [{"id": "spin-then-ready", "ac": ["AC-UI-PERSISTENT-STATUS-MOTION-001.6", "AC-UI-MOBILE-TASK-NAVIGATION-004.1"], "setup": "one phone session running a slow mock prompt", "action": "read header and row, then wait for the turn to end", "expected": "a running animation, then the label Ready", "check": "extend mobile-session-context.spec.ts", "surfaces": ["phone/running", "phone/ready"], "owner": "02-running-and-ready"}]}
```

## Verification

- spin-then-ready (AC-UI-PERSISTENT-STATUS-MOTION-001.6, AC-UI-MOBILE-TASK-NAVIGATION-004.1): one phone session running a slow mock prompt; read header and row, then wait for the turn to end; expect a running animation, then the label Ready. Check: extend mobile-session-context.spec.ts.

```bash
(cd apps/web && pnpm test -- components/task/mobile/mobile-sessions-section.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-session-context.spec.ts)
```

## Files likely touched

- `apps/web/components/task/mobile/mobile-sessions-picker.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.test.tsx`
- `apps/web/e2e/tests/session/mobile-session-context.spec.ts`

## Dependencies

None.

## Risks

- Locale files must stay complete.

## Parallelism

`sequential`

## Inputs

- `apps/web/lib/ui/state-icons.tsx`: `CompositorSpin` usage to follow.
- `apps/web/LOCALIZATION.md`.

## Results

Completed. `mobile-sessions-section.test.tsx` passed in the focused Vitest run. The phone status and running-indicator E2E cases passed in `mobile-session-context.spec.ts`. All locale checks passed with `pnpm run i18n:pseudo && pnpm run i18n:check`, and `pnpm run typecheck` passed.
