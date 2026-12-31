---
id: "03-back-closes-overlays"
specification_version: 1
title: "Back closes the open phone overlay"
status: completed
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-NAVIGATION-002
acceptance_criteria:
  - AC-UI-MOBILE-TASK-NAVIGATION-002.1
  - AC-UI-MOBILE-TASK-NAVIGATION-002.2
system_design:
  - ../../specs/ui/system-design/phone-task-feedback.md
---

# Task 03: Back closes the open phone overlay

## Summary

A shared history-backed dismissal hook covers the context drawer, task switcher, navigation menu and creation dialog.

## In scope

- The hook and its four callers.

## Out of scope

- Desktop dialogs and other drawers.

## Acceptance

- Back closes the top overlay and keeps the route.
- No stale history entry after close or in-overlay navigation.

## UI mocks

View `ui-04` in `mocks.html`: Back returns to the underlying page with the overlay closed (AC 002.1).

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/hooks/use-back-dismiss.ts", "apps/web/hooks/use-back-dismiss.test.ts", "apps/web/components/task/mobile/phone-task-navigation.tsx", "apps/web/components/task-create-dialog.tsx", "apps/web/components/task/mobile/session-mobile-top-bar.tsx", "apps/web/components/kanban/mobile-menu-sheet.tsx", "apps/web/e2e/tests/task/mobile-back-dismiss.spec.ts"], "scenarios": [{"id": "back-closes", "ac": ["AC-UI-MOBILE-TASK-NAVIGATION-002.1", "AC-UI-MOBILE-TASK-NAVIGATION-002.2"], "setup": "task page reached from the board", "action": "open each overlay and go back; close with X and go back; switch task from the switcher and go back", "expected": "overlay closes on the same route, and later Back goes one page", "check": "mobile-back-dismiss.spec.ts", "surfaces": ["phone/drawer", "phone/dialog"], "risk": "high", "cadence": "early", "owner": "03-back-closes-overlays"}]}
```

## Verification

- back-closes (AC-UI-MOBILE-TASK-NAVIGATION-002.1, AC-UI-MOBILE-TASK-NAVIGATION-002.2): task page reached from the board; open each overlay and go back; close with X and go back; switch task from the switcher and go back; expect overlay closes on the same route, and later Back goes one page. Check: mobile-back-dismiss.spec.ts.

```bash
(cd apps/web && pnpm test -- hooks/use-back-dismiss.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps && pnpm install --frozen-lockfile)
make build-backend build-web
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-back-dismiss.spec.ts)
```

## Files likely touched

- `apps/web/hooks/use-back-dismiss.ts`
- `apps/web/hooks/use-back-dismiss.test.ts`
- `apps/web/components/task/mobile/phone-task-navigation.tsx`
- `apps/web/components/task-create-dialog.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.tsx`
- `apps/web/components/kanban/mobile-menu-sheet.tsx`
- `apps/web/e2e/tests/task/mobile-back-dismiss.spec.ts`

## Dependencies

None.

## Risks

- History traversal is asynchronous and `navigation-guard.ts` wraps `pushState`. Prove the drawer-handoff and navigate-from-overlay cases first.
- Which component owns the navigation menu open state on each route must be confirmed; adjust the file list if it differs.

## Parallelism

`sequential`

## Inputs

- `apps/web/components/settings/editable-card.tsx`: precedent.
- `apps/web/lib/routing/navigation-guard.ts`.

## Results

Completed. The hook and navigation-guard unit tests passed in the focused Vitest run. The three mobile Back E2E cases passed, covering context and navigation dismissal, task-creation dismissal, and switching tasks from the context drawer. The inline task list no longer registers a hidden dismissible overlay. `pnpm run typecheck` passed.
