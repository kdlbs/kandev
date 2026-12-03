---
id: "14-acceptance"
title: "Deliver sandbox acceptance tooling and operator guidance"
status: complete
wave: 14
depends_on:
  - "13-execution-review"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-006
  - REQ-AGENTS-SANDBOX-012
acceptance_criteria:
  - AC-AGENTS-SANDBOX-006.3
  - AC-AGENTS-SANDBOX-006.4
  - AC-AGENTS-SANDBOX-012.1
  - AC-AGENTS-SANDBOX-012.3
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Deliver sandbox acceptance tooling and operator guidance

## Scope

Carry the pinned Nono conformance runner and the managed host acceptance
runner. Require an explicit run on a task-owned fixture for managed checks.
Document supported operations, setup, runtime evidence, and audit limits.

## Verification

Run the fixture ownership checks, the pinned runtime tests, the socket fixture
race tests, and public documentation validation. Compare the complete stack
with its source draft. Keep real conformance results separate from the
managed Pi gate, which requires an authorized test identity and an explicitly
selected isolated backend.

Pinned runtime conformance, fixture ownership tests, the socket fixture race
test, and public docs validation passed. The combined source comparison
confirmed that the sandbox stack and independent recovery carry the same
queue identity once. The managed Pi gate remains pending its isolated seed
and authorized test login. This work order delivers and verifies the tooling.
