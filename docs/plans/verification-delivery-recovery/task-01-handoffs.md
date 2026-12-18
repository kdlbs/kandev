---
id: 01-handoffs
specification_version: 1
title: Validate review and delivery handoffs
status: done
wave: 1
plan: plan.md
depends_on: []
finishes_after: []
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-012
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-015
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-012.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-012.2
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-015.3
---

# Validate review and delivery handoffs

Check formatting before collecting evidence. Reuse unchanged results only
within their input scope. Keep independent browser proof separate, preserve
failures, and send grouped corrections to the assigned session. Confirm the
mobile smoke selection still exercises sending with the keyboard open.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/control-kandev/references/features/inventory.txt",
    ".agents/skills/feature-workflow/SKILL.md",
    ".agents/skills/feature-workflow/references/delivery.md",
    ".agents/skills/feature-workflow/references/evidence-handoff.md",
    ".agents/skills/feature-workflow/references/implementation.md",
    ".agents/skills/feature-workflow/references/renewal.md",
    ".agents/skills/feature-workflow/references/review-report.md",
    ".agents/skills/feature-workflow/references/review.md",
    "scripts/kdev-control.mjs",
    "scripts/kdev-control.test.mjs",
    "scripts/plan.py",
    "scripts/plan.test.py",
    "scripts/review-capture.mjs",
    "scripts/review-handoff.py",
    "scripts/review-handoff.test.py",
    "scripts/verification_format.py"
  ],
  "scenarios": [
    {
      "id": "handoffs",
      "owner": "01-handoffs",
      "ac": [
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-012.1",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-012.2",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.2",
        "AC-PLATFORM-VERIFICATION-WORKFLOWS-015.3"
      ],
      "setup": "Temporary Git checkouts and independent Chromium launches",
      "action": "Validate compact handoffs, stale and renewed approvals, and matching browser captures.",
      "expected": "Only current proofs pass. Independent captures can match pixels with separate receipts. Delivery requires the complete approved report.",
      "check": "Run the verification commands and check that all regression cases pass.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/plan.test.py
KDEV_REVIEW_BROWSER=1 python3 scripts/review-handoff.test.py
node --test scripts/kdev-control.test.mjs
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
```

## Results

```json
[
  {
    "id": "handoffs",
    "attempt": 1,
    "verdict": "pass",
    "revision": "646780c2ebfc1aee72c57e29e9b9678f1246d198",
    "digest": "737ff9b758e8c22f14e21bf5adfc58530c735302763d5f4e0eea59e6ce61030e",
    "observed": "Plan, browser-enabled review, control and harness tests passed, including rejected stale evidence, grouped findings and two independent Chromium captures.",
    "evidence": [
      "docs/plans/verification-delivery-recovery/evidence/checks.txt"
    ],
    "sha256": {
      "docs/plans/verification-delivery-recovery/evidence/checks.txt": "14f1edde8f9746f6f9c38eda25b8b73f8d81b67b4539184320380530759eb4f1"
    }
  }
]
```
