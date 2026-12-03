---
id: "06-approvals"
title: "Authenticate filesystem approval decisions"
status: done
wave: 6
depends_on:
  - "05-attempt-state"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-003
acceptance_criteria:
  - AC-AGENTS-SANDBOX-003.3
  - AC-AGENTS-SANDBOX-003.4
  - AC-AGENTS-SANDBOX-003.5
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Authenticate filesystem approval decisions

## Scope

Carry the filesystem approval store, HTTP and Unix transports, protected
callback admission, and operator decision checks. Connect this package to
managed launch in a later layer. Keep the Nono-specific decoding in the
provider repository.

## Verification

Run the approval and policy race suites on SQLite and PostgreSQL. Verify the
authenticated Unix callback and the existing private HTTP compatibility
path. Cover timeout, stale evidence, revoked policy, and ineligible requests.

## Results

Approval and policy race suites passed with isolated SQLite and PostgreSQL
18.6. Tests cover private Unix callback admission, the private HTTP path,
operator decisions, stale evidence, and denied or ineligible requests.
