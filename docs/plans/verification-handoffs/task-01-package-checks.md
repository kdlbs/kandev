---
id: "01-package-checks"
specification_version: 1
title: "Validate planning and implementation handoffs"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-011
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-011.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-011.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Validate planning and implementation handoffs

## Summary

Add `python3 scripts/plan.py handoff <folder> --phase plan --json` and `--phase implement --base <ref>`. Reuse inspection and return a stable input identity for review. Require these checks in repository guidance before handing off. Load guidance directly before work. Preserve open discussion and require a semantic comparison of the requested journey with its linked criteria.

## In scope

Implement the two scenarios below. Extend existing coverage first and record failing and passing command results with exact inputs.

## Out of scope

Product and workflow changes, executing untrusted Markdown, external reporting and live task creation.

## Acceptance

- Only the ready package succeeds. A normal discussion requires no files. Manually trace the skill entry conditions.
- Only complete covered work succeeds. Changing a declared helper invalidates evidence. Preserve existing next and validate semantics.

## Scenarios

```json
{"version":1,"inputs":["scripts/plan.py","scripts/plan.test.py","scripts/handoff_fixture.py","AGENTS.md",".agents/skills/plan/SKILL.md",".agents/skills/planner-orchestration/SKILL.md",".agents/skills/feature-workflow/references/analysis.md",".agents/skills/feature-workflow/references/implementation.md",".agents/skills/feature-workflow/references/evidence-handoff.md"],"scenarios":[{"id":"planning","ac":["AC-PLATFORM-VERIFICATION-WORKFLOWS-011.1"],"owner":"01-package-checks","setup":"Create a temporary package with one pending order and future source files","action":"Compare a valid package with a missing manifest, malformed frontmatter, missing links, unmapped criteria, empty verification and blocked start","expected":"Only the ready package succeeds. A normal discussion requires no files. Manually trace the skill entry conditions.","check":"python3 scripts/plan.test.py (case test_planning_handoff)","surfaces":[]},{"id":"implementation","ac":["AC-PLATFORM-VERIFICATION-WORKFLOWS-011.2"],"owner":"01-package-checks","setup":"Use a temporary Git repository with valid rendered proof and a separate test helper","action":"Check incomplete, invalid completed status, stale, undeclared helper and valid done cases against the base","expected":"Only complete covered work succeeds. Changing a declared helper invalidates evidence. Preserve existing next and validate semantics.","check":"python3 scripts/plan.test.py (case test_implementation_handoff)","surfaces":[]}]}
```

## Verification

Run the following from the repository root. Inspect stdout, exit status and side effects in temporary fixtures. Keep raw logs private. Publish only a sanitized check summary. No viewport capture is required for these CLI changes.

```bash
python3 scripts/plan.test.py
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/plan.py next docs/plans/verification-handoffs --json
git diff --check
```

## Files likely touched

- `scripts/plan.py`
- `scripts/plan.test.py`
- `scripts/handoff_fixture.py`
- `AGENTS.md`
- `.agents/skills/plan/SKILL.md`
- `.agents/skills/planner-orchestration/SKILL.md`
- `.agents/skills/feature-workflow/references/analysis.md`
- `.agents/skills/feature-workflow/references/implementation.md`
- `.agents/skills/feature-workflow/references/evidence-handoff.md`

## Dependencies

None.

## Risks

A blanket path exclusion can hide a changed helper. Include tracked, staged, unstaged, untracked, renamed and deleted cases. Block unknown base or unrelated changes with a path-specific explanation. Do not silently include unrelated work.

## Parallelism

Sequential.

## Inputs

[Platform design](../../specs/platform/system-design/verification-workflows.md) and the existing plan reader. Update scenario inputs for any additional changed files before recording proof.

## Results

```json
[
  {
    "id": "planning",
    "attempt": 1,
    "observed": "The plan command accepted future inputs and blocked missing or invalid package records. Discussion alone has no planning trigger.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/01-package-checks.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/01-package-checks.txt": "76a02eb693182f962727a910da59fa0ac96cde07c4822007af190a5c535cfeb1"
    },
    "digest": "85c3a7fb81d78e90311afb4aa7335f643ed67af7a72e833fab928f9d48978a93",
    "verdict": "pass",
    "revision": "337bbf63f0ec-dirty"
  },
  {
    "id": "implementation",
    "attempt": 1,
    "observed": "Incomplete work, undeclared helper changes, partial staging and stale evidence blocked. The declared rename and deletion passed.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/01-package-checks.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/01-package-checks.txt": "76a02eb693182f962727a910da59fa0ac96cde07c4822007af190a5c535cfeb1"
    },
    "digest": "85c3a7fb81d78e90311afb4aa7335f643ed67af7a72e833fab928f9d48978a93",
    "verdict": "pass",
    "revision": "337bbf63f0ec-dirty"
  },
  {
    "id": "planning",
    "attempt": 2,
    "observed": "The plan command accepted future inputs and blocked missing or invalid package records. Discussion alone has no planning trigger.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/01-package-checks-2.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/01-package-checks-2.txt": "ce321eb531c2e91a3cb7db803b8b8fd02ec0980bb0dd52865e494345f5b3eed3"
    },
    "digest": "055f9f5f18551cf0b53bb721a996c4f2f95bf917b38b1687094b3639ef24d056",
    "verdict": "pass",
    "revision": "4ae54a319c1e-dirty",
    "resolution": "Included referenced prior attempts and executable permissions. Reran the package tests."
  },
  {
    "id": "implementation",
    "attempt": 2,
    "observed": "Incomplete work, undeclared helper changes, partial staging and stale evidence blocked. The declared rename and deletion passed.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/01-package-checks-2.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/01-package-checks-2.txt": "ce321eb531c2e91a3cb7db803b8b8fd02ec0980bb0dd52865e494345f5b3eed3"
    },
    "digest": "055f9f5f18551cf0b53bb721a996c4f2f95bf917b38b1687094b3639ef24d056",
    "verdict": "pass",
    "revision": "4ae54a319c1e-dirty",
    "resolution": "Included referenced prior attempts and executable permissions. Reran the package tests."
  },
  {
    "id": "planning",
    "attempt": 3,
    "observed": "The plan command accepted future inputs and blocked missing or invalid package records. Discussion alone has no planning trigger.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/01-package-checks-3.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/01-package-checks-3.txt": "a827962b34827207babb178bc106d2274abdb65a8cdc3fa0d3f9d760b14172a0"
    },
    "digest": "50219847be876bb5412ae96ab77f85ae8ebfe8bb0f04f7932ce82b15359982eb",
    "verdict": "pass",
    "revision": "bac7a126935c-dirty",
    "resolution": "Isolated fixture subprocesses, resolved the temporary root and retained all recorded implementation hashes."
  },
  {
    "id": "implementation",
    "attempt": 3,
    "observed": "Incomplete work, undeclared helper changes, partial staging and stale evidence blocked. The declared rename and deletion passed.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/01-package-checks-3.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/01-package-checks-3.txt": "a827962b34827207babb178bc106d2274abdb65a8cdc3fa0d3f9d760b14172a0"
    },
    "digest": "50219847be876bb5412ae96ab77f85ae8ebfe8bb0f04f7932ce82b15359982eb",
    "verdict": "pass",
    "revision": "bac7a126935c-dirty",
    "resolution": "Isolated fixture subprocesses, resolved the temporary root and retained all recorded implementation hashes."
  }
]
```
