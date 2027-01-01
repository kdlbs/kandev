---
id: "01-approval-and-plan-names"
specification_version: 1
title: "Accept stated approval and bare plan names"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-002
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-010
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-002.3
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-010.3
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-010.4
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Task 01: Accept stated approval and bare plan names

## Summary

Make the repository guidance agree with a step prompt that states the user's
approval. Let the plan reader accept a folder name.

## In scope

- One authorization rule, with links to it from the other files.
- The end-of-turn rule and full path examples in the implementation reference.
- Folder name resolution and the error text.

## Out of scope

- Handoff gates, evidence rules, and review authority.

## Acceptance

- A step prompt that states approval of an existing package authorizes it. A
  generic "implement" prompt does not.
- `context <initiative>` and `context docs/plans/<initiative>` give the same result.

## Scenarios

```json
{"version":1,"inputs":["scripts/plan.py","scripts/plan.test.py","AGENTS.md",".agents/skills/spec-driven-development/SKILL.md",".agents/skills/feature-workflow/SKILL.md",".agents/skills/feature-workflow/references/implementation.md"],"scenarios":[{"id":"bare-name","ac":["AC-PLATFORM-VERIFICATION-WORKFLOWS-002.3"],"owner":"01-approval-and-plan-names","setup":"A valid package, an unknown name, a nested path and a symlinked folder","action":"Run context with the folder name and with the full path","expected":"Name and path match; the unknown name fails with the expected path form; nested and symlinked folders stay rejected","check":"scripts/plan.test.py","surfaces":[]},{"id":"stated-approval","ac":["AC-PLATFORM-VERIFICATION-WORKFLOWS-010.3","AC-PLATFORM-VERIFICATION-WORKFLOWS-010.4"],"owner":"01-approval-and-plan-names","setup":"A draft package with pending orders, and three prompts: stated user approval, a generic implement label, stated approval without a package","action":"Read the changed files as an implementer would and apply them to each prompt","expected":"Only the first prompt authorizes work, no file contradicts it, and the end-of-turn rule lists the allowed reasons","check":"Guidance inspection with quoted lines recorded in Results","surfaces":[]}]}
```

## Verification

The most likely failure is a second file that still states the stricter rule.
Search for it after the edit.

```bash
python3 scripts/plan.test.py
python3 scripts/plan.py context workflow-step-approval-guidance --json
grep -rnE "generic implementation|confer no authority|Workflow envelopes" AGENTS.md .agents/skills
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The scenario inputs.

## Dependencies

None.

## Risks

- `CLAUDE.md` is a symlink to `AGENTS.md`. Edit `AGENTS.md`.

## Parallelism

`parallel-safe`

## Inputs

- `scripts/plan.py`: `main` passes `args.folder.absolute()` to `inspect`, `handoff`
  and `ci-evidence`. `inspect` raises "Select one initiative directly under docs/plans".
- `scripts/plan.test.py`: `PlanTest.setUp` builds a package fixture.
- `.agents/skills/spec-driven-development/SKILL.md`: "Prompt-precedence gate".
- `.agents/skills/feature-workflow/SKILL.md`: "Step names, model names and plans confer no authority".
- `AGENTS.md`: "Single-Session Model Workflow", last paragraph.
- `.agents/skills/feature-workflow/references/implementation.md`: the `<package>` commands.

## Results

```json
[
  {
    "id": "bare-name",
    "attempt": 1,
    "revision": "a26fdb844b+dirty-worktree",
    "digest": "ef04d64907cc45af791928c2435e1e2b257811e64f4e5a4b9c7d5ca3c91b31b0",
    "observed": "The focused test first failed with the old bare-name behavior, then passed after the edit. The full plan test suite passed (44 tests). Bare and repository-relative paths returned identical context; unknown, nested and symlinked paths returned the expected guidance.",
    "evidence": ["docs/plans/workflow-step-approval-guidance/evidence/implementation-results.md"],
    "sha256": {"docs/plans/workflow-step-approval-guidance/evidence/implementation-results.md": "94eeec0b4364bf8ed94cc3a5a13368744663d5ed29451b86d52cf63e849ca589"},
    "verdict": "pass"
  },
  {
    "id": "stated-approval",
    "attempt": 1,
    "revision": "a26fdb844b+dirty-worktree",
    "digest": "ef04d64907cc45af791928c2435e1e2b257811e64f4e5a4b9c7d5ca3c91b31b0",
    "observed": "Inspection of the SDD gate, root AGENTS.md, feature-workflow skill and implementation reference confirms that an explicit approval statement for an existing package authorizes implementation, generic labels do not, and the turn continues until phase completion, a reply or event, or a named blocker.",
    "evidence": ["docs/plans/workflow-step-approval-guidance/evidence/implementation-results.md"],
    "sha256": {"docs/plans/workflow-step-approval-guidance/evidence/implementation-results.md": "94eeec0b4364bf8ed94cc3a5a13368744663d5ed29451b86d52cf63e849ca589"},
    "verdict": "pass"
  }
]
```
