---
created: 2026-12-15
status: done
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-011
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-012
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
legacy_specs: []
---

# Verification handoffs

## Overview

Make incomplete evidence visible before each repository handoff. Extend the existing [requirements](../../specs/platform/requirements/verification-workflows.md) and [design](../../specs/platform/system-design/verification-workflows.md).

## Scope

Repository skills, instructions, command-line validators and focused tests only. Leave Kandev workflow prompts, transitions, product UI, backend and historical plans unchanged. Do not enable automatic task creation or publication.

## Technical approach

Start with the plan reader. Reuse its implementation result in the reviewer command. A successful exit describes the checked scope and grants no workflow authority. Failure identifies the affected order, scenario or path and the next corrective action. Keep legacy inspection available and explain missing proof on strict paths.

## Tests

- AC-PLATFORM-VERIFICATION-WORKFLOWS-011.1 → `scripts/plan.test.py` / `test_planning_handoff`.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-011.2 → `scripts/plan.test.py` / `test_implementation_handoff`.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-012.1 → `scripts/review-handoff.test.py` / `test_review_handoff`.
- AC-PLATFORM-VERIFICATION-WORKFLOWS-012.2 → `scripts/review-handoff.test.py` / `test_layout_handoff`.

## E2E tests

No rendered changes. Exercise command boundaries with temporary Git repositories and synthetic evidence. Replay the pilot's clipped phone and keyboard cases as report data. A later live pilot measures agent behavior separately.

## Work orders

- [x] [Validate planning and implementation handoffs](task-01-package-checks.md)
- [x] [Check independent review and visual evidence](task-02-independent-review.md)

## Verification results

The following checks passed from the repository root. See the work orders for first failures and rechecks. No live agent or product run was part of this package.

- `python3 scripts/plan.test.py` passed 18 tests and `python3 scripts/review-handoff.test.py` passed 3.
- `python3 scripts/lint-harness-files.test.py` passed 23 tests and `python3 .github/scripts/lint-harness-files.py --all` passed.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed. `python3 scripts/lint-spec-files.test.py` passed 36 tests.
- `python3 scripts/plan.py next docs/plans/verification-handoffs --json` returned complete with no evidence gaps.
- `python3 scripts/plan.py handoff docs/plans/verification-handoffs --phase implement --base origin/main --json` returned complete.
- `git diff --check` passed.

## Risks

The checks depend on accurate inputs, reported observations and agents invoking them. They cannot establish actual human perception or enforce Kandev transitions. Record skipped checks and reasons explicitly.

## Open questions

None. Repository checks remain local.
