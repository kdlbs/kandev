---
created: 2026-12-03
status: in-progress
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

# Integrated control overview plan

Render the control reads of `docs/plans/control-wait-reasons/plan.md` in the
integrated control screen: a summary with an attention list, a ranked task
board, and a recorded 24-hour history backed by one new read-only projection.

## Work order

1. [Task 01: Overview, task board and history](task-01-overview-board-history.md)

## Verification strategy

- Backend: `go test ./internal/office/dashboard ./internal/office/repository/sqlite -run Control`.
- Web: `pnpm run typecheck`; vitest for `components/integrated-control` and `lib/control-ui`.
- Docs: `python3 scripts/lint-spec-files.py --all`.
