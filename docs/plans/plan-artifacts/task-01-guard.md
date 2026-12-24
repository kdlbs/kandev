---
id: 01-guard
specification_version: 1
title: Enforce plan artifact limits
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-PLAN-ARTIFACTS-001
acceptance_criteria:
  - AC-PLATFORM-PLAN-ARTIFACTS-001.1
  - AC-PLATFORM-PLAN-ARTIFACTS-001.2
  - AC-PLATFORM-PLAN-ARTIFACTS-001.3
system_design:
  - ../../specs/platform/system-design/plan-artifacts.md
---

# Enforce plan artifact limits

## Scope and acceptance

Implement the shared validator and tests, then pre-commit, required CI,
ignore patterns and guidance in the inputs below. Use `git_fixture_env()`
for isolation. No app, public asset, historical file or remote changes.

1. Both entry points reject prohibited candidates and accept bounded text.
2. Only relevant snapshot changes count. Missing comparisons fail clearly.
3. Ignore rules and instructions steer evidence away from plan directories.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/lint-plan-artifacts.py",
    "scripts/lint-plan-artifacts.test.py",
    "scripts/git_fixture.py",
    ".gitignore",
    ".pre-commit-config.yaml",
    ".github/workflows/lint-harness-files.yml",
    "docs/specs/guide/plans-and-work-orders.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/feature-workflow/references/evidence-handoff.md",
    ".agents/skills/qa/SKILL.md"
  ],
  "scenarios": [
    {
      "id": "snapshot",
      "owner": "01-guard",
      "ac": ["AC-PLATFORM-PLAN-ARTIFACTS-001.1", "AC-PLATFORM-PLAN-ARTIFACTS-001.2"],
      "setup": "Disposable Git fixture with tracked legacy media and clean public assets.",
      "action": "Force-stage mixed-case media, SVG, archives, disguised binaries and 1048576/1048577-byte text. Replace working copies after staging. Exercise add, modify, rename, deletion, unusual paths, missing base and multi-commit comparisons.",
      "expected": "Only prohibited staged or final blobs block with escaped paths and reasons. Invalid bases fail. Removing violations restores success without touching legacy or public assets.",
      "check": "python3 scripts/lint-plan-artifacts.test.py",
      "surfaces": []
    },
    {
      "id": "entry-points",
      "owner": "01-guard",
      "ac": ["AC-PLATFORM-PLAN-ARTIFACTS-001.3", "AC-PLATFORM-PLAN-ARTIFACTS-001.1"],
      "setup": "Disposable checkout with proposed hook and ignore patterns, plus required workflow configuration.",
      "action": "Check ordinary versus forced staging, run the hook on bad then corrected contents, and verify PR and queue base selection including a violation introduced before the last queue commit. Inspect evidence guidance.",
      "expected": "Nested captures are ignored, forced additions fail the hook, the required job covers both events and guidance names ignored capture storage and native attachments.",
      "check": "Run the verification block and inspect shared guidance and workflow event wiring.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/lint-plan-artifacts.test.py
python3 scripts/check-workflows.py .github/workflows/lint-harness-files.yml
pre-commit validate-config
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/lint-spec-files.test.py
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "snapshot",
    "attempt": 1,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "854b85d52a1cb2748d739e919c68b74c65ac2e411eae8c30a6271e98dfcf4bf3",
    "verdict": "pass",
    "observed": "Before implementation the CLI was missing and staging included media. All three Git fixture tests now pass, including staged versus unstaged contents and the exact size boundary.",
    "evidence": ["docs/plans/plan-artifacts/evidence/verification.txt"],
    "sha256": {"docs/plans/plan-artifacts/evidence/verification.txt": "d807c01199ed3c4421d823fac5f5057fb3642f01c2657913494f07d6f4353bc8"}
  },
  {
    "id": "entry-points",
    "attempt": 1,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "854b85d52a1cb2748d739e919c68b74c65ac2e411eae8c30a6271e98dfcf4bf3",
    "verdict": "pass",
    "observed": "The real hook and workflow shell blocked forced media locally. A shallow queue compared the entire batch, then passed after removal. Guidance and config checks passed.",
    "evidence": ["docs/plans/plan-artifacts/evidence/verification.txt"],
    "sha256": {"docs/plans/plan-artifacts/evidence/verification.txt": "d807c01199ed3c4421d823fac5f5057fb3642f01c2657913494f07d6f4353bc8"}
  }
]
```
