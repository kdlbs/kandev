---
created: 2026-12-31
status: implemented
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-002
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-010
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
legacy_specs: []
---

# Implementation Plan: Workflow step approval guidance

## Overview

Let an implementation agent start from a workflow step that states the user's
approval, and keep it working until the step is done.

Evidence: an implementer received "Implement the approved plan", read the draft
package, and asked the planner whether it was approved. It also ran
`plan.py context` with a bare folder name, which failed. After the answer it ended
two turns with work outstanding and no blocker.

## Scope

### In scope

- The authorization rule in the skills and root `AGENTS.md`.
- The end-of-turn rule in the implementation reference.
- Bare folder names in `scripts/plan.py`.

### Out of scope

- Step prompts of user-owned workflows, which are workspace data.
- Automatic continuation, owned by [early stop continuation](../workflow-early-stop-continuation/plan.md).

Publication is deferred to the assigned PR step.

## Technical approach

Change the gate once, in `spec-driven-development/SKILL.md`, and point the two
stricter statements at it. Resolve the folder name in `main`, so `inspect` keeps
its safety checks. No new command or option is needed.

## Tests

- `002.3`: new cases in `scripts/plan.test.py`, `PlanTest`.
- `010.3`, `010.4`: inspection of the four guidance files against the scenario.

## Work orders

- [x] [Task 01: Accept stated approval and bare plan names](task-01-approval-and-plan-names.md)

## Verification results

- `python3 scripts/plan.test.py`: 44 tests passed.
- `python3 scripts/lint-spec-files.test.py` and
  `python3 scripts/lint-spec-files.py --all`: 36 tests passed; all specification
  files passed.
- `python3 .github/scripts/lint-harness-files.test.py` and
  `python3 .github/scripts/lint-harness-files.py --all`: 28 tests passed; all
  231 harness files passed.
- `git diff --check`: passed.

## Risks

- A loose rule could let generic prompts skip planning. The gate requires both a
  stated user approval and an existing package.
- Guidance reduces early stops but cannot prevent them.
