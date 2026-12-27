---
created: 2026-10-20
status: done
requirements:
  - REQ-OFFICE-WORKSPACE-OVERVIEW-001
  - REQ-OFFICE-WORKSPACE-OVERVIEW-002
acceptance_criteria:
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.1
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.2
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.3
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.4
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.5
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.6
  - AC-OFFICE-WORKSPACE-OVERVIEW-002.1
  - AC-OFFICE-WORKSPACE-OVERVIEW-002.2
system_design:
  - ../../specs/office/system-design/workspace-overview.md
legacy_specs: []
---

# Office workspace aggregate plan

Ship the read-only Office multi-workspace aggregate API with a route guard,
batched repository reads, and tests.

## Work orders

- [x] [Task 01: Office workspace aggregate API](task-01-office-workspace-aggregate-api.md)
- [x] [Task 04: Workspace recent activity](task-04-workspace-recent-activity.md)

## Workspace overview follow-up

The [Workspace overview counts plan](../workspace-overview-counts/plan.md)
records the core task count read for the picker in #5682.

## Verification strategy

- Backend: `go test ./internal/office/dashboard ./internal/office/repository/sqlite` and the `TestOfficeScope*`/`TestOfficeRoute*` cases in `./internal/backendapp`.
- Docs: `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `validateCoverage` from `.github/scripts/pr-docs.cjs`.
