---
id: integrated-control-overview-task-01
title: Overview, task board and history
status: in-progress
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001
acceptance_criteria:
  - AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.1
  - AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.2
  - AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.3
  - AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.4
  - AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.5
  - AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.6
system_design:
  - ../../specs/ui/system-design/integrated-control-overview.md
legacy_specs: []
---

# Task 01: Overview, task board and history

## Scope

- Backend: `activity?view=control` history read; display fields on the control task row.
- Web: summary strip, figures and attention list (overview), ranked task board (activity), 24-hour history (history), WIP waiting column in the comparison table, `sidebar` keys in every catalog.

## Boundaries

- Behind `features.integratedControl`, shown only while Office is enabled.
- No schema, write, timer or action.
- Capacity, provider usage and limits, the Needs-you inbox view and per-workspace task lists are later slices.

## Verification

- `go test ./internal/office/dashboard ./internal/office/repository/sqlite -run Control`.
- `pnpm run typecheck`; vitest for the new files.
- `python3 scripts/lint-spec-files.py --all`.
