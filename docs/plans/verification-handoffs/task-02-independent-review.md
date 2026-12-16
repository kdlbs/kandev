---
id: "02-independent-review"
specification_version: 1
title: "Check independent review and visual evidence"
status: done
wave: 2
depends_on: ["01-package-checks"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-VERIFICATION-WORKFLOWS-012
acceptance_criteria:
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-012.1
  - AC-PLATFORM-VERIFICATION-WORKFLOWS-012.2
system_design:
  - ../../specs/platform/system-design/verification-workflows.md
---

# Check independent review and visual evidence

## Summary

Add `python3 scripts/review-handoff.py <folder> --base <ref> --report <path> --json` using the previous check. Document a private versioned example, exact scope and proof requirements. Keep implementation Results read-only. Require reviewers to run feasible checks before stopping, preserve blocked outcomes and repeat failed and adjacent cases after a correction. Require delivery to revalidate the report when independent review is assigned.

## In scope

Implement the two scenarios below. Extend existing coverage first and record failing and passing command results with exact inputs.

## Out of scope

Product and workflow changes, executing untrusted Markdown, external reporting and live task creation.

## Acceptance

- Reject incomplete, duplicated or stale evidence. A valid report passes. Trace a missing physical device while available desktop checks continue.
- Block conflicting passes and missing required states. Require separate supported simplicity and visual verdicts. Accept the corrected report and a nonvisual case.

## Scenarios

```json
{"version":1,"inputs":["scripts/review-handoff.py","scripts/review-handoff.test.py",".agents/skills/feature-workflow/references/review-report.md","scripts/handoff_fixture.py","scripts/plan.py",".agents/skills/feature-workflow/references/review.md",".agents/skills/feature-workflow/references/delivery.md",".agents/skills/qa/SKILL.md",".agents/skills/qa/references/ui-review.md",".agents/skills/code-review/SKILL.md"],"scenarios":[{"id":"review","ac":["AC-PLATFORM-VERIFICATION-WORKFLOWS-012.1"],"owner":"02-independent-review","setup":"Use a complete order and separate reviewer report with an independent Escape probe","action":"Remove each judgment, replay implementation evidence without a probe, alter the checkout, then supply fresh observations","expected":"Reject incomplete, duplicated or stale evidence. A valid report passes. Trace a missing physical device while available desktop checks continue.","check":"python3 scripts/review-handoff.test.py (case test_review_handoff)","surfaces":[]},{"id":"layouts","ac":["AC-PLATFORM-VERIFICATION-WORKFLOWS-012.2"],"owner":"02-independent-review","setup":"Use synthetic desktop, phone, keyboard overlay and resized-layout observations with hashed captures","action":"Place Cancel bottom at 565px with a 544px overlay boundary while resized layout passes. Test missing phone proof, then record a corrected independent recheck","expected":"Block conflicting passes and missing required states. Require separate supported simplicity and visual verdicts. Accept the corrected report and a nonvisual case.","check":"python3 scripts/review-handoff.test.py (case test_layout_handoff)","surfaces":[]}]}
```

## Verification

Run the following from the repository root. Inspect stdout, exit status and side effects in temporary fixtures. Keep raw logs private. Publish only a sanitized check summary. No viewport capture is required for these CLI changes.

```bash
python3 scripts/plan.test.py
python3 scripts/review-handoff.test.py
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/plan.py next docs/plans/verification-handoffs --json
git diff --check
```

## Files likely touched

- `scripts/review-handoff.py`
- `scripts/review-handoff.test.py`
- `.agents/skills/feature-workflow/references/review-report.md`
- `.agents/skills/feature-workflow/references/review.md`
- `.agents/skills/feature-workflow/references/delivery.md`
- `.agents/skills/qa/SKILL.md`
- `.agents/skills/qa/references/ui-review.md`
- `.agents/skills/code-review/SKILL.md`

## Dependencies

01-package-checks supplies the checked implementation identity.

## Risks

A passing screenshot can mask a blocked state. Enumerate required states in the plan before testing, require matching evidence, and exercise an input change between approval and delivery. Keep nonvisual work and documented TDD exemptions supported.

## Parallelism

Sequential.

## Inputs

[Platform design](../../specs/platform/system-design/verification-workflows.md) and the existing plan reader. Update scenario inputs for any additional changed files before recording proof.

## Results

```json
[
  {
    "id": "review",
    "attempt": 1,
    "observed": "Rejected missing judgments, duplicate fields, mismatched scope, stale identity and reused proof. Independent Escape probe passed with separate evidence.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/02-independent-review.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/02-independent-review.txt": "2eb09f52a898a3b604b47a7dcc0e60463e3465a55a60a0c79207d6cf8b7bd4a7"
    },
    "digest": "99b3bd1d7b3961f86f1cb19b89d0d2f4b9e271c845c840ddfeac2dc1ab544cdb",
    "verdict": "pass",
    "revision": "337bbf63f0ec-dirty"
  },
  {
    "id": "layouts",
    "attempt": 1,
    "observed": "Blocked missing layout and 565px control below 544px boundary despite resized success. Accepted a corrected recheck and a nonvisual case.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/02-independent-review.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/02-independent-review.txt": "2eb09f52a898a3b604b47a7dcc0e60463e3465a55a60a0c79207d6cf8b7bd4a7"
    },
    "digest": "99b3bd1d7b3961f86f1cb19b89d0d2f4b9e271c845c840ddfeac2dc1ab544cdb",
    "verdict": "pass",
    "revision": "337bbf63f0ec-dirty"
  },
  {
    "id": "review",
    "attempt": 2,
    "observed": "Rejected missing judgments, duplicate fields, mismatched scope, stale identity and reused proof. Independent Escape probe passed with separate evidence.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/02-independent-review-2.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/02-independent-review-2.txt": "925477fef11d250d6a91e08ceec15bc27b266555120345682651166a85a4e07c"
    },
    "digest": "a23ff70ee73be7ddc7d8a2bb211a6d01302c1f49395b553ce2f2f3639185ef3f",
    "verdict": "pass",
    "revision": "4ae54a319c1e-dirty",
    "resolution": "Rechecked the identity changes and added a diagnostic for unknown probe targets."
  },
  {
    "id": "layouts",
    "attempt": 2,
    "observed": "Blocked missing layout and 565px control below 544px boundary despite resized success. Accepted a corrected recheck and a nonvisual case.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/02-independent-review-2.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/02-independent-review-2.txt": "925477fef11d250d6a91e08ceec15bc27b266555120345682651166a85a4e07c"
    },
    "digest": "a23ff70ee73be7ddc7d8a2bb211a6d01302c1f49395b553ce2f2f3639185ef3f",
    "verdict": "pass",
    "revision": "4ae54a319c1e-dirty",
    "resolution": "Rechecked the identity changes and added a diagnostic for unknown probe targets."
  },
  {
    "id": "review",
    "attempt": 3,
    "observed": "Rejected missing judgments, duplicate fields, mismatched scope, stale identity and reused proof. Independent Escape probe passed with separate evidence.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/02-independent-review-3.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/02-independent-review-3.txt": "f15bfb849c7738736ceeb36f03ca06fdd329240f046347f9ffa251c33083079b"
    },
    "digest": "0817c1513cd4d2fe736c150a5da775a7cf5912e94808e11a2ab65eb46488b47f",
    "verdict": "pass",
    "revision": "bac7a126935c-dirty",
    "resolution": "Reran against all previous implementation hashes and checked alternative observations, inputs and explicit blocked verdicts."
  },
  {
    "id": "layouts",
    "attempt": 3,
    "observed": "Blocked missing layout and 565px control below 544px boundary despite resized success. Accepted a corrected recheck and a nonvisual case.",
    "evidence": [
      "docs/plans/verification-handoffs/evidence/02-independent-review-3.txt"
    ],
    "sha256": {
      "docs/plans/verification-handoffs/evidence/02-independent-review-3.txt": "f15bfb849c7738736ceeb36f03ca06fdd329240f046347f9ffa251c33083079b"
    },
    "digest": "0817c1513cd4d2fe736c150a5da775a7cf5912e94808e11a2ab65eb46488b47f",
    "verdict": "pass",
    "revision": "bac7a126935c-dirty",
    "resolution": "Reran against all previous implementation hashes and checked alternative observations, inputs and explicit blocked verdicts."
  }
]
```
