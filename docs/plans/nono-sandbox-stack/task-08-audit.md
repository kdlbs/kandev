---
id: "08-audit"
title: "Bind audit verification to stored artifacts and trust"
status: done
wave: 8
depends_on:
  - "07-reports"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-010
acceptance_criteria:
  - AC-AGENTS-SANDBOX-010.3
  - AC-AGENTS-SANDBOX-010.4
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Bind audit verification to stored artifacts and trust

## Scope

Carry private archive and retained-artifact boundaries, operator trust
revisions, and storage and HTTP admission for explicit verification requests.
Keep the runtime verifier worker and operator UI in later layers.

## Verification

Run the archive, trust, and verification storage race suites against
isolated SQLite and PostgreSQL. Cover invalid artifacts, changed trust,
bounded requests, and persisted outcomes.

## Results

The archive, audit trust, and verification storage race suites passed with
isolated SQLite and PostgreSQL 18.6. Tests cover bounded artifact reads,
retained input integrity, trust revocation, and persisted outcomes.
