---
id: 01-batch
title: Batch local checks and review corrections
specification_version: 1
status: done
wave: 1
plan: plan.md
depends_on: []
finishes_after: []
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
  - REQ-PLATFORM-GO-PRE-COMMIT-LINT-001
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
  - ../../specs/platform/system-design/go-pre-commit-lint.md
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.5
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.6
  - AC-PLATFORM-GO-PRE-COMMIT-LINT-001.10
---

# Batch local checks and review corrections

Own the pre-commit configuration, manual package lint wrapper, verification
selector, work-order scheduling, regression tests and contributor guidance.
Exclude product behavior, CI runner policy, host limits and workflow settings.

## Implementation acceptance

- Keep gofmt on ordinary commits and use a bounded manual lint stage for diagnosis.
- Continue independent coding while retaining every required check and blocker.
- Verify affected builds before opening ready, combine nonblocking corrections
  and keep publication authority separate from reviewer approval.

## Risks

A wrongly skipped job leaves a lint gap. Check the actual job on the PR head.
A queue snapshot can be stale. Never use it to start duplicate work.
Publication can trigger external reviews. Preserve draft and permission limits.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/commit/SKILL.md",
    ".agents/skills/feature-workflow/SKILL.md",
    ".agents/skills/feature-workflow/references/ci.md",
    ".agents/skills/feature-workflow/references/delivery.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/feature-workflow/references/review.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/planner-orchestration/SKILL.md",
    ".agents/skills/pr-fixup/SKILL.md",
    ".agents/skills/pr-fixup/references/merge-conflicts.md",
    ".agents/skills/pr-fixup/references/waiting.md",
    ".agents/skills/pr/SKILL.md",
    ".agents/skills/push/SKILL.md",
    ".agents/skills/spec-driven-development/SKILL.md",
    ".agents/skills/tdd/SKILL.md",
    ".agents/skills/verify/references/hook-evidence.md",
    ".agents/skills/verify/references/impact-matrix.md",
    ".github/workflows/backend-tests.yml",
    ".pre-commit-config.yaml",
    "AGENTS.md",
    "CONTRIBUTING.md",
    "VERIFICATION.md",
    "apps/backend/AGENTS.md",
    "docs/public/contributing.md",
    "docs/public/testing.md",
    "docs/specs/guide/plans-and-work-orders.md",
    "scripts/handoff_fixture.py",
    "scripts/lint-go-changed",
    "scripts/lint-go-changed.test.py",
    "scripts/plan.py",
    "scripts/plan.test.py",
    "scripts/pr-await",
    "scripts/pr-await.test.sh",
    "scripts/resolve-go-lint-base",
    "scripts/resolve-go-lint-base.test.sh",
    "scripts/review-handoff.test.py",
    "scripts/verification-tools.test.py",
    "scripts/verify.py"
  ],
  "scenarios": [
    {
      "id": "batch",
      "owner": "01-batch",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.5",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.6",
        "AC-PLATFORM-GO-PRE-COMMIT-LINT-001.10"
      ],
      "setup": "Disposable Git fixtures, offline PR states and synthetic lock records.",
      "action": "Exercise normal and manual hooks, coding checkpoints, independent selection, failed evidence, live review capture and delayed feedback.",
      "expected": "Commits keep formatting without package lint. Pending checks remain required and a changed head needs current evidence.",
      "check": "Run Verification and inspect guidance for early publication, build blockers, late feedback, drafts and held fork runs.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root with pre-commit, actionlint, Go formatting tools and PyYAML
available. On a fresh checkout run `make install-web` for Chromium and web dependencies.

```bash
python3 scripts/lint-go-changed.test.py
bash scripts/resolve-go-lint-base.test.sh
python3 scripts/plan.test.py
KDEV_REVIEW_BROWSER=1 python3 scripts/review-handoff.test.py
python3 scripts/verification-tools.test.py
bash scripts/pr-await.test.sh
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Results

```json
[
  {
    "id": "batch",
    "attempt": 1,
    "verdict": "pass",
    "revision": "47c8dda5bf8ca0749ac5d41b8def92aff701c479",
    "digest": "0f04b3b151688a5ee349aca65d6274a53db7520ef2be778fc2e33270cf2995f9",
    "observed": "Hook selection, pending verification, live Chromium review tests, lock diagnostics, waiter fixtures and documentation checks passed. No product UI or workflow engine change.",
    "evidence": [
      "docs/plans/batched-feature-verification/evidence/local.txt"
    ],
    "sha256": {
      "docs/plans/batched-feature-verification/evidence/local.txt": "1308a3b94983b0578de47f0e8a34b5dbad5ce359d435663084b35fe2582f94d9"
    }
  }
]
```
