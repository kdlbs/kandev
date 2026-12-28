---
id: "01-provider-popovers"
title: "Shared popover anatomy"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITLAB-MR-STATUS-CHIP-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITLAB-MR-STATUS-CHIP-001.3
  - AC-INTEGRATIONS-GITLAB-MR-STATUS-CHIP-001.7
system_design:
  - ../../specs/integrations/system-design/gitlab-mr-status-chip-01.md
---

# Shared Popover Anatomy

## Scope

Move the header, check rows, pills, and link menus into
`components/integrations` and use them from the GitHub, GitLab, and plugin
popovers. GitLab lists passed stages so that job links stay reachable. Every
popover stays open while one of its menus has focus.

## Verification

From `apps/web`:

```bash
pnpm run typecheck
pnpm run i18n:check
pnpm exec vitest run components/github components/gitlab components/integrations
pnpm e2e:run --host -- tests/gitlab/mr-topbar-popover.spec.ts tests/gitlab/mr-status-chip.spec.ts tests/gitlab/mr-automation-options.spec.ts tests/gitlab/gitlab-parity.spec.ts tests/pr/pr-multi-popover.spec.ts
pnpm e2e:run --host -- --project=mobile-chrome tests/gitlab/mobile-mr-status-chip.spec.ts tests/gitlab/mobile-mr-topbar-popover.spec.ts tests/gitlab/mobile-mr-automation-options.spec.ts tests/gitlab/mobile-gitlab-parity.spec.ts
```
