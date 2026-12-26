---
id: "01-wait"
specification_version: 1
title: "Separate quick feedback from full verification"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-001]
acceptance_criteria: [AC-CI-VERIFY-001.2, AC-CI-VERIFY-001.3]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Wait for six quick checks

Use an explicit waiter mode for review-first PRs. Keep admission and
delivery decisions separate from the quick verdict. Preserve known failures,
review findings, approval holds and the existing default waiter.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/pr-state",
    "scripts/pr-state.test.sh",
    "scripts/pr-await",
    "scripts/pr-await.test.sh",
    ".github/scripts/full-ci-gate.py",
    ".agents/skills/feature-workflow/references/ci.md",
    ".agents/skills/feature-workflow/references/delivery.md",
    ".agents/skills/pr-fixup/SKILL.md",
    ".agents/skills/pr-fixup/references/waiting.md"
  ],
  "scenarios": [{
    "id": "pre-admission",
    "owner": "01-wait",
    "ac": ["AC-CI-VERIFY-001.2", "AC-CI-VERIFY-001.3"],
    "setup": "Use mocked GitHub responses with the full gate pending.",
    "action": "Check the pinned gate publisher, compare quick and default modes, vary job identity and status, then simulate admission and fork approval holds.",
    "expected": "Only six matching successes permit clean quick feedback. Missing jobs wait, failures surface, and delivery still requires broad verification.",
    "check": "bash scripts/pr-state.test.sh && bash scripts/pr-await.test.sh",
    "surfaces": []
  }]
}
```

## Verification

```bash
bash scripts/pr-state.test.sh
bash scripts/pr-await.test.sh
python3 .github/scripts/lint-harness-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "pre-admission",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Fixture suites passed for scoped waits, approval holds and pinned publisher checks. Default delivery wait retained missing full contexts.",
    "revision": "a69fe5a15c1598410ad30de541acda3a5de99d56+dirty",
    "digest": "0d073d74c9772e8089762b00fe51f040eb09e48d6cdcfd17538b6179f6e0e1b3",
    "evidence": [
      "docs/plans/quick-check-wait/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/quick-check-wait/evidence/verification.md": "797905036a08b3a388003b75241f814522e4da2d4cc81fc031df292511779895"
    }
  }
]
```
