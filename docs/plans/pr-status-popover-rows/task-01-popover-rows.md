---
id: "01-popover-rows"
title: "Popover rows and PR actions"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.2
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.9
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.10
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.11
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.2
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-002.3
system_design:
  - ../../specs/integrations/system-design/github-pr-status-disclosure.md
  - ../../specs/integrations/system-design/github-multi-pr-status-presentation.md
---

# Popover Rows and PR Actions

## Scope

GitHub PR popover and phone drawer: header, tabs, check rows, approval row, and
the actions and context menus. Behavior is defined by the requirements listed in
the plan.

## Verification

From `apps/web`:

```bash
pnpm run typecheck
pnpm exec vitest run components/github
pnpm e2e:run --host -- tests/pr/pr-multi-popover.spec.ts tests/pr/pr-topbar-popover.spec.ts tests/pr/pr-status-popover-stability.spec.ts tests/pr/pr-status-badge.spec.ts
pnpm e2e:run --host -- --project=mobile-chrome tests/pr/mobile-pr-ci-chip.spec.ts tests/pr/mobile-pr-ci-bubble.spec.ts tests/pr/mobile-ci-automation-options.spec.ts
```
