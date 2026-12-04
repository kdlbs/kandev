---
created: 2026-12-02
status: in-progress
requirements:
  - REQ-OFFICE-CONTROL-WAIT-001
acceptance_criteria:
  - AC-OFFICE-CONTROL-WAIT-001.1
  - AC-OFFICE-CONTROL-WAIT-001.2
  - AC-OFFICE-CONTROL-WAIT-001.3
  - AC-OFFICE-CONTROL-WAIT-001.4
  - AC-OFFICE-CONTROL-WAIT-001.5
system_design:
  - ../../specs/office/system-design/control-wait-reasons.md
legacy_specs: []
---

# Control wait reasons plan

Extend the control dashboard read from the integrated control aggregate plan
(`docs/plans/integrated-control-office-aggregate/plan.md`) with a WIP waiting
count and an opt-in per-task list that names each waiting task's recorded
reason. Backend only; read only.

## Work order

1. [Task 01: Recorded wait reason and WIP waiting count](task-01-recorded-wait-reason.md)

## Verification strategy

- Backend: `go test ./internal/office/dashboard ./internal/office/repository/sqlite`.
- Docs: `python3 scripts/lint-spec-files.py --all`.
