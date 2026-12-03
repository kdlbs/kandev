---
id: "07-reports"
title: "Persist denial reports and explicit policy learning"
status: done
wave: 7
depends_on:
  - "06-approvals"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-004
  - REQ-AGENTS-SANDBOX-010
acceptance_criteria:
  - AC-AGENTS-SANDBOX-004.1
  - AC-AGENTS-SANDBOX-004.3
  - AC-AGENTS-SANDBOX-010.1
  - AC-AGENTS-SANDBOX-010.2
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Persist denial reports and explicit policy learning

## Scope

Carry stored legacy and typed reports, safe projections, report history, and
the explicit preview and publication flow for learning. Keep final audit
verification and runtime collection separate. Production route activation
and operator views remain in later layers.

## Verification

Run the lineage, report, and learning race suites against isolated SQLite and
PostgreSQL databases. Cover stale source revisions, partial reports,
operator authority, and explicit publication.

## Results

The report, learning, and existing policy race suites passed with isolated
SQLite and PostgreSQL 18.6. Tests bind report and learning results to the
captured attempt and preserve separate publication authority.
