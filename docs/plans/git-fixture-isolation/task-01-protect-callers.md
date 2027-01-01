---
id: "01-protect-callers"
specification_version: 1
title: "Protect caller repositories"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GIT-FIXTURE-ISOLATION-001
system_design:
  - ../../specs/platform/system-design/git-fixture-isolation.md
acceptance_criteria:
  - AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.1
  - AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.2
  - AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.3
---

# Task 01: Protect caller repositories

## Summary

Keep Git operations inside temporary test repositories. Show agents how to
run candidate merge checks without exporting live repository paths to tests.

## In scope

Add one shared Python environment builder. Pass its output through fixture
setup, staging, configuration and CLI invocations in the three suites.
Include the separate architecture CI invocation. Document the procedure in
Tooling guidance and link it from the PR conflict reference. Respect Kandev
workspace placement and registration when using a linked worktree.

## Out of scope

Automatic Git repairs, new workflows, application code and changes to real
hook inputs.

## Acceptance

- AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.1 All three suites select the intended fixture under inherited settings.
- AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.2 Caller state survives cleanup on both outcomes.
- AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.3 The guidance covers isolated execution, fallback and readback.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/git_fixture.py",
    "scripts/lint-harness-files.test.py",
    "scripts/lint-spec-files.test.py",
    "scripts/lint-architecture.test.py",
    "scripts/architecture_lint_tests/support.py",
    "scripts/architecture_lint_tests/test_cli.py",
    "TOOLING-GUIDANCE.md",
    ".agents/skills/pr-fixup/references/merge-conflicts.md",
    ".github/scripts/lint-harness-files.py",
    "scripts/lint-spec-files.py",
    "scripts/lint-architecture.py"
  ],
  "scenarios": [
    {
      "id": "fixture-selection",
      "ac": [
        "AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.1"
      ],
      "owner": "01-protect-callers",
      "setup": "Give each suite a disposable outer Git directory, temporary work tree, separate index and injected config.",
      "action": "Run tracked-file cases and CLI checks.",
      "expected": "Each CLI sees only fixture paths and returns the expected status.",
      "check": "Run python3 scripts/lint-harness-files.test.py and inspect the nested case results.",
      "surfaces": []
    },
    {
      "id": "caller-integrity",
      "ac": [
        "AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.2"
      ],
      "owner": "01-protect-callers",
      "setup": "Seed an outer repository with staged and unstaged edits and a saved baseline.",
      "action": "Run successful and failing checks and remove temporary work trees.",
      "expected": "Outer configuration, index bytes, refs, files and resolved root match the baseline.",
      "check": "Run python3 scripts/lint-harness-files.test.py and inspect independent post-cleanup comparisons.",
      "surfaces": []
    },
    {
      "id": "merge-guidance",
      "ac": [
        "AC-PLATFORM-GIT-FIXTURE-ISOLATION-001.3"
      ],
      "owner": "01-protect-callers",
      "setup": "Open the synthetic merge check procedure.",
      "action": "Follow the tooling reference and inspect the fallback.",
      "expected": "Both paths avoid passing live Git metadata with a temporary working directory and include caller checks.",
      "check": "Inspect TOOLING-GUIDANCE.md and .agents/skills/pr-fixup/references/merge-conflicts.md together.",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is a passing test that silently rewrites shared Git config.
First demonstrate the failure using only a disposable outer repository.
Launch selected existing test cases by name to avoid recursively launching
the regression test. Start with a clean environment, then inject only
disposable GIT_DIR, GIT_WORK_TREE and GIT_INDEX_FILE paths. Separately
exercise injected config. Include a child returning nonzero and confirm
the expected diagnostic. Read config and index bytes before Git status
can refresh them. Compare refs, staged and unstaged contents and root
from a clean process after cleanup. Record red and green evidence for
fixture-selection and caller-integrity. For merge-guidance record the
reviewed passages and verify the link and before/after checks.

```bash
set -e
python3 scripts/lint-harness-files.test.py
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-architecture.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/git-fixture-isolation
wc -l -w -c TOOLING-GUIDANCE.md .agents/skills/pr-fixup/references/merge-conflicts.md
pre-commit run harness-lint --files TOOLING-GUIDANCE.md .agents/skills/pr-fixup/references/merge-conflicts.md
git diff --check
```

## Files likely touched

- `scripts/git_fixture.py`
- `scripts/lint-harness-files.test.py`
- `scripts/lint-spec-files.test.py`
- `scripts/lint-architecture.test.py`
- `scripts/architecture_lint_tests/support.py`
- `scripts/architecture_lint_tests/test_cli.py`
- `TOOLING-GUIDANCE.md`
- `.agents/skills/pr-fixup/references/merge-conflicts.md`

## Dependencies

None.

## Risks

Resolve paths under symlinked temporary roots. Preserve intentional CI options.
Keep the regression runnable by the existing harness test command.

## Parallelism

sequential

## Inputs

Use the linked design's control flow and the fixture pattern in
`scripts/lint-go-changed.test.py`.

## Results

```json
[
  {
    "id": "fixture-selection",
    "revision": "a56c3eea7457",
    "evidence": [
      "docs/plans/git-fixture-isolation/verification.md"
    ],
    "sha256": {
      "docs/plans/git-fixture-isolation/verification.md": "756c304f2a4830e257e53134536f1a90609ed56b61bf22c2349c251a744366a4"
    },
    "attempt": 1,
    "digest": "9df2939207987debb7b4d9c874a8b91c9b9f7a7abbf7ca44c4c6328c957af281",
    "observed": "Inherited paths redirected fixture commands.",
    "verdict": "fail"
  },
  {
    "id": "fixture-selection",
    "revision": "a56c3eea7457",
    "evidence": [
      "docs/plans/git-fixture-isolation/verification.md"
    ],
    "sha256": {
      "docs/plans/git-fixture-isolation/verification.md": "756c304f2a4830e257e53134536f1a90609ed56b61bf22c2349c251a744366a4"
    },
    "attempt": 2,
    "digest": "e2a0f3f88ebeab4c3fbbd0e35098660fd912be36682b08f095e8e44f56790984",
    "observed": "All three suites passed both environment cases.",
    "resolution": "Used a clean child environment for fixture Git and linter calls.",
    "verdict": "pass"
  },
  {
    "id": "caller-integrity",
    "revision": "a56c3eea7457",
    "evidence": [
      "docs/plans/git-fixture-isolation/verification.md"
    ],
    "sha256": {
      "docs/plans/git-fixture-isolation/verification.md": "756c304f2a4830e257e53134536f1a90609ed56b61bf22c2349c251a744366a4"
    },
    "attempt": 1,
    "digest": "9df2939207987debb7b4d9c874a8b91c9b9f7a7abbf7ca44c4c6328c957af281",
    "observed": "Outer config, index and root changed in all three suites.",
    "verdict": "fail"
  },
  {
    "id": "caller-integrity",
    "revision": "a56c3eea7457",
    "evidence": [
      "docs/plans/git-fixture-isolation/verification.md"
    ],
    "sha256": {
      "docs/plans/git-fixture-isolation/verification.md": "756c304f2a4830e257e53134536f1a90609ed56b61bf22c2349c251a744366a4"
    },
    "attempt": 2,
    "digest": "e2a0f3f88ebeab4c3fbbd0e35098660fd912be36682b08f095e8e44f56790984",
    "observed": "All outer snapshots matched after cleanup.",
    "resolution": "Used a clean child environment for fixture Git and linter calls.",
    "verdict": "pass"
  },
  {
    "id": "merge-guidance",
    "revision": "a56c3eea7457",
    "evidence": [
      "docs/plans/git-fixture-isolation/verification.md"
    ],
    "sha256": {
      "docs/plans/git-fixture-isolation/verification.md": "756c304f2a4830e257e53134536f1a90609ed56b61bf22c2349c251a744366a4"
    },
    "attempt": 1,
    "digest": "e2a0f3f88ebeab4c3fbbd0e35098660fd912be36682b08f095e8e44f56790984",
    "observed": "Verified the merge reference links the isolation and caller checks.",
    "verdict": "pass"
  }
]
```
