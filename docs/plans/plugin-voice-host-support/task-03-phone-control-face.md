---
id: "03-phone-control-face"
title: "Phone control face"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-CONTROL-SIZING-001
acceptance_criteria:
  - AC-UI-CONTROL-SIZING-001.4
  - AC-UI-CONTROL-SIZING-001.15
system_design:
  - "../../specs/ui/system-design/control-sizing.md"
---

# Task 03: Phone control face

Part of [plan.md](plan.md).

## Acceptance

- In touch context, standard controls keep an active target of at least 44px in
  height, and standalone icon actions keep at least 44px in width (AC ...001.4).
- In touch context, shared standard buttons, single-line fields, select triggers
  and input groups paint a 32px face centered in the 44px target. Standalone icon
  actions paint a 32px square. Desktop sizing is unchanged (AC ...001.15).

The face keeps Tailwind's shadow utilities. The unlayered rule lists their
variables, so `shadow-*` classes still apply on touch-sized controls.

## Verification

```bash
cd apps/web && pnpm exec vitest run lib/ui/control-sizing.test.tsx components/config-chat/config-chat-panel-shell.test.tsx
```

## Results

- Result pending the run recorded in the change log.

## Files likely touched

- `apps/packages/ui/src/control-sizing.tsx`
- `apps/web/app/globals.css`
- `apps/web/components/kanban/mobile-column-tabs.tsx`
