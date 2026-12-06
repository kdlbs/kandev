---
id: "01-scope-project-details"
title: "Scope editable project details to the selected project"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-OVERVIEW-001
acceptance_criteria:
  - AC-OFFICE-OVERVIEW-001.7
system_design:
  - ../../specs/office/system-design/overview-01.md
---

# Scope editable project details to the selected project

- In `apps/web/app/office/projects/[id]/page.tsx`, use a fetched project only
  when it matches the route and active workspace. Key the details by project
  identity so local form state resets on navigation.
- In `apps/web/e2e/tests/office/project-details-switch.spec.ts`, seed two
  projects, edit the first, switch through the sidebar, and check the URL,
  breadcrumb, fields and Save action. Returning to the first project restores
  its saved values.
- The existing layout, fields and save action stay in place. The fix requires
  no public documentation update.

## Verification

The Chromium regression reproduced the stale Orchard Survey draft after
navigating to Harbor Survey on the baseline. With the fix, the test passed
in both directions on the built web app against an isolated Kandev backend.
Type checking, web lint and documentation coverage also passed.
