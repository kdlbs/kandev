---
id: "01-no-layout-on-git-refresh"
title: "Read no layout on git refresh"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-BOUNDED-CHANGES-001
acceptance_criteria:
  - AC-UI-BOUNDED-CHANGES-001.6
system_design:
  - ../../specs/ui/system-design/bounded-changes-rendering.md
---

# Task 01: Read No Layout on Git Refresh

## Summary

A git status update must not read layout from the Changes scroll owner while
the listed rows keep their place. Live updates still preserve the visible
anchor (`AC-UI-BOUNDED-CHANGES-001.6`).

## Acceptance

1. Re-rendering the timeline with the same rows, or equal rows in a new array,
   reads neither `scrollTop` nor `scrollHeight` from the scroll element.
2. A membership refresh keeps the working tree's layout key while files are
   listed, and still changes it when nothing is listed.
3. In the browser, a git status update that changes listed files reads no
   `scrollHeight` or `getBoundingClientRect` from the scroll owner.
4. Existing anchor, measurement, and empty-state tests stay green.

## Verification

```bash
cd apps/web
pnpm exec vitest run components/task/changes-timeline-viewport.test.tsx components/task/changes-panel-body-layout-key.test.ts components/task/changes-panel-body-context.test.tsx
pnpm run typecheck
pnpm e2e:run --project chromium tests/git/changes-git-refresh-layout.spec.ts
```

## Files likely touched

- `apps/web/components/task/changes-timeline-viewport.tsx`
- `apps/web/components/task/changes-timeline-viewport.test.tsx`
- `apps/web/components/task/changes-panel-body.tsx`
- `apps/web/components/task/changes-panel-body-layout-key.test.ts`
- `apps/web/e2e/tests/git/changes-git-refresh-layout.spec.ts`

## Dependencies

None.

## Results

Done. The unit rows fail with each fix reverted. The e2e test passes on this
branch and fails on `main`. On a clean local instance with a streaming mock
agent and file edits every 700 ms, WebKit spent 3127 to 3382 ms in forced
layout inside WebSocket handlers per 30 s before, and 402 to 483 ms after.
