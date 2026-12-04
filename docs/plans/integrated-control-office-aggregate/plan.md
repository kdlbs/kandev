---
created: 2026-10-20
status: done
requirements:
  - REQ-OFFICE-WORKSPACE-OVERVIEW-001
acceptance_criteria:
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.1
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.2
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.3
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.4
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.5
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.6
system_design:
  - ../../specs/office/system-design/workspace-overview.md
legacy_specs: []
---

# Office workspace aggregate plan

Ship the read-only Office multi-workspace aggregate API with a route guard,
batched repository reads, and tests.

## Work order

1. [Task 01: Office workspace aggregate API](task-01-office-workspace-aggregate-api.md)

## Workspace overview follow-up

The [Workspace overview counts plan](../workspace-overview-counts/plan.md)
records the core task count read for the picker in #5682.

The [recent activity work order](task-04-workspace-recent-activity.md) adds the optional selected-workspace history.

## Verification strategy

- Backend: `go test ./internal/office/dashboard ./internal/office/repository/sqlite` and the `TestOfficeScope*`/`TestOfficeRoute*` cases in `./internal/backendapp`.
- Docs: `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `validateCoverage` from `.github/scripts/pr-docs.cjs`.
