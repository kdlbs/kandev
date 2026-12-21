---
id: 01-checks
title: Verify focused checks and safe reuse
specification_version: 1
status: done
wave: 1
plan: plan.md
depends_on: []
finishes_after: []
requirements: [REQ-PLATFORM-VERIFICATION-WORKFLOWS-016]
system_design: [../../specs/platform/system-design/verification-workflows.md]
acceptance_criteria: [AC-PLATFORM-VERIFICATION-WORKFLOWS-016.5, AC-PLATFORM-VERIFICATION-WORKFLOWS-016.6, AC-PLATFORM-VERIFICATION-WORKFLOWS-016.7]
---

# Verify focused checks and safe reuse

Review contributor and agent instructions together. Keep the existing
candidate identity and fork approval gates. Exercise failures offline.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/e2e/SKILL.md",
    ".agents/skills/feature-workflow/references/ci.md",
    ".agents/skills/feature-workflow/references/evidence-handoff.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/feature-workflow/references/review.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/pr/SKILL.md",
    ".agents/skills/push/SKILL.md",
    ".agents/skills/qa/SKILL.md",
    ".agents/skills/spec-driven-development/SKILL.md",
    ".agents/skills/tdd/SKILL.md",
    ".github/pull_request_template.md",
    "AGENTS.md",
    "CONTRIBUTING.md",
    "VERIFICATION.md",
    "apps/web/.gitignore",
    "apps/web/e2e/README.md",
    "apps/web/e2e/scripts/resource-guard.test.ts",
    "apps/web/e2e/scripts/run-e2e.sh",
    "apps/web/e2e/scripts/run-e2e.test.ts",
    "docs/specs/guide/plans-and-work-orders.md",
    "scripts/handoff_fixture.py",
    "scripts/plan.py",
    "scripts/plan.test.py",
    "scripts/review-handoff.test.py",
    "scripts/verification-tools.test.py",
    "scripts/verify.py"
  ],
  "scenarios": [
    {
      "id": "reuse",
      "owner": "01-checks",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.5",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.6",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-016.7"
      ],
      "setup": "Disposable Git and runner fixtures plus local Chromium.",
      "action": "Resume a failing command, vary private and shared inputs, rotate captures and obstruct the archive.",
      "expected": "One invocation retains the exit code. Only independent proof remains fresh. Captures stay separate and survive an archive failure.",
      "check": "Run the focused checks below and inspect the contributor policy and selector.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/verify.py select --json
python3 scripts/verification-tools.test.py
python3 scripts/plan.test.py
KDEV_REVIEW_BROWSER=1 python3 scripts/review-handoff.test.py
(cd apps/web && pnpm exec vitest run e2e/scripts/run-e2e.test.ts e2e/scripts/resource-guard.test.ts)
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Results

```json
[
  {
    "id": "reuse",
    "attempt": 1,
    "verdict": "pass",
    "revision": "6a5fd747a5b240392200da3aa22158edbd5404c3",
    "digest": "3830346acbbc14d38edc8efe3b14b3a08c063d533f24c14279ebf04cdfb2fb6a",
    "observed": "Focused checks passed, including live Chromium capture validation and failure-path fixtures. No product UI changed.",
    "evidence": [
      "docs/plans/lean-verification/evidence/checks.txt"
    ],
    "sha256": {
      "docs/plans/lean-verification/evidence/checks.txt": "b1f6373599e6e41c49dbfa2f93ba87040d2e09e579d9171b6819cdb52644b707"
    }
  }
]
```
