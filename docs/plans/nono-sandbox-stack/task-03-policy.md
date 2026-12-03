---
id: "03-policy"
title: "Persist policy revisions and enforce operator authority"
status: done
wave: 3
depends_on:
  - "02-provider"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-002
acceptance_criteria:
  - AC-AGENTS-SANDBOX-002.2
  - AC-AGENTS-SANDBOX-002.3
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Persist policy revisions and enforce operator authority

## Scope

Carry the durable policy store, policy validation, inheritance, and revisions
from the combined draft. Keep production launch and workflow wiring for the
managed execution layer. The policy package's handlers use the same validated
store boundary as its internal calls.

## Verification

Run the policy package and common policy tests with the race detector. Run the
SQLite and PostgreSQL policy cases with owned test databases. Confirm the
policy changes keep existing wrapper tests green.

## Results

The policy and common policy race suites passed with isolated SQLite and
PostgreSQL 18.6 databases. The generic wrapper suite also passed on Linux.
Production activation and managed execution remain in subsequent layers.
