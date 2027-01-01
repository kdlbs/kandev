# Implementation evidence

Candidate base: `a26fdb844b` with the work-order changes in the working tree.

## bare-name

- Before the implementation edit, `python3 scripts/plan.test.py
  PlanTest.test_context_accepts_bare_folder_name_and_reports_expected_path`
  failed because `context example` returned `Select one initiative directly
  under docs/plans`.
- After the implementation edit, the same focused test passed. It checks that
  `context example` matches `context docs/plans/example`, that an unknown name
  gives the expected path form, and that nested and symlinked folders remain
  rejected.
- On this package, `python3 scripts/plan.py context
  workflow-step-approval-guidance --json` and the same command with
  `docs/plans/workflow-step-approval-guidance` returned identical output.
- `python3 scripts/plan.test.py`: 44 tests passed.
- `python3 scripts/lint-spec-files.test.py` and
  `python3 scripts/lint-spec-files.py --all`: 36 tests passed; all specification
  files passed.
- `python3 .github/scripts/lint-harness-files.test.py` and
  `python3 .github/scripts/lint-harness-files.py --all`: 28 tests passed; all
  231 harness files passed.

## stated-approval

The edited guidance states:

- Spec-driven development: “The assigned workflow step prompt explicitly
  states that the user approved this task's existing design package, and the
  package and current work order exist.”
- Feature workflow: “The prompt-precedence gate in spec-driven-development
  owns implementation authorization; step labels and plan status alone do not
  grant it.”
- Root guidance: “Use the prompt-precedence gate in
  `.agents/skills/spec-driven-development/SKILL.md` to determine whether the
  current request authorizes implementation.”
- Implementation guidance: “Continue every ready authorized order in this
  turn” and “End the turn only after the phase handoff check passes, while
  waiting for a reply or registered event, or on a named blocker.”

The guidance inspection matched the acceptance case: explicit approval of an
existing package authorizes implementation; a generic phase label or missing
package does not. The repo-wide harness validation passed.
