---
id: "03-review"
specification_version: 1
title: "Handle superseded fork review"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-003]
acceptance_criteria: [AC-CI-VERIFY-003.2]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---


# Task 03: Handle superseded fork review

## Summary

Distinguish moved heads from input failures. Keep authorization and
same-repository first-review behavior intact.

## In scope

Recheck before preparation, after mismatches and before posting. Expose a
fresh authorized review route and keep the shared input helper fail-closed.

## Out of scope

Provider changes and automatic per-push review.

## Acceptance

- A proven obsolete input posts no review and is reported as superseded.
- A same-head mismatch, missing permission or unavailable head never becomes a successful review.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/claude-code-review.yml",
    ".github/workflows/lint-action-pinning.yml",
    ".github/scripts/lint-action-pinning.py",
    ".github/scripts/lint-action-pinning_test.py",
    ".github/scripts/prepare-pr-review.sh",
    ".github/scripts/claude-post-pr-review.py",
    ".github/scripts/claude-post-pr-review_test.py",
    ".github/scripts/automatic-review-inputs_test.py",
    ".github/scripts/claude-code-review-workflow-contract_test.py",
    ".github/scripts/claude-initial-review.test.cjs",
    ".github/scripts/pr-walkthrough-history.sh",
    ".agents/skills/pr-walkthrough/scripts/pr-walkthrough-context",
    "docs/specs/ci/system-design/privileged-workflow-inputs.md",
    "scripts/check-workflows.py"
  ],
  "scenarios": [
    {
      "id": "fork-move",
      "owner": "03-review",
      "ac": [
        "AC-CI-VERIFY-003.2"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Approved fork at A and an unchanged control",
      "action": "Mock movement to B during fetch or before posting, a failed lookup, and the fresh-review route",
      "expected": "No post after confirmed movement, genuine errors visible, and the authorized fresh-review route remains available",
      "check": "Mock fetch and posting boundaries in automatic-review-inputs_test.py and workflow contracts",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/check-workflows.py .github/workflows/claude-code-review.yml
python3 .github/scripts/automatic-review-inputs_test.py
python3 .github/scripts/claude-code-review-workflow-contract_test.py
python3 .github/scripts/claude-post-pr-review_test.py
python3 .github/scripts/lint-action-pinning.py
node --test .github/scripts/claude-initial-review.test.cjs
```

## Files likely touched

`claude-code-review.yml`, `prepare-pr-review.sh` and listed contracts.

## Dependencies

None.

## Risks

Shared preparation also serves other callers; preserve their failures.

## Parallelism

Sequential.

## Inputs

Independent feedback and Claude initial review design.

## Results
```json
[
  {
    "id": "fork-move",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "0c8ce23d7e4734a07d6f51aa6173643f2dccafc799a0dc1f4531ffd66451e245",
    "observed": "The Claude fork input step checks the live PR head before preparation, after a failed history fetch, and after preparation. Confirmed movement skips review with a superseded notice and a fresh authorized review route; API failures and same-head fetch mismatches remain failures. The Claude prompt checks the head before posting while preserving the existing comment tools and fork authorization.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/03-review-validation.md"
    ],
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation.md": "24d013f101a191acc616668eb0aa8060da5a4a38bebea6b982261f527c3e81ae"
    },
    "verdict": "pass"
  },
  {
    "id": "fork-move",
    "attempt": 2,
    "observed": "Rechecked stale-fork review handling with the workflow checker bound as an input. Confirmed movement is superseded, same-head mismatches and lookup failures remain errors, and the unchanged-head control stays eligible. The clean test run passed after removing injected BASH_ENV and GitHub token variables from the fixture environment.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/03-review-validation.md"
    ],
    "verdict": "pass",
    "resolution": "Refreshed the receipt after adding scripts/check-workflows.py to the scenario inputs; the current evidence includes the environment-cleaned rerun.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "f51d53e3ea60c5419df6689f961d7f48b9d55e9f51a565c681f312b55b3917b6",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation.md": "071eedec0050b57d4fc34d707ae81f51ae2d16e938b1a4fd8c802a4b1f0e3e4e"
    }
  },
  {
    "id": "fork-move",
    "attempt": 3,
    "observed": "Fork review posting now uses a trusted adapter that validates the payload and rechecks the live PR head immediately before one review POST pinned to the event head. Movement after preparation returns superseded without posting. Adapter (4), workflow contract (14), automatic input (11), and same-repository admission (48) tests pass; the actual checker and pinning check pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation.md"],
    "verdict": "pass",
    "resolution": "Moved the last head check from Claude prompt text into the constrained posting adapter and removed direct fork review tools.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "6450b01af1c200329e512f5a38fd12f6ee64b789141b56ac3090ccb2e18007d6",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation.md": "21a689b9695ba47a7f1386d7639c41f9d66288a98056a93b45159d386a631ee3"
    }
  },
  {
    "id": "fork-move",
    "attempt": 4,
    "observed": "Revalidated the current candidate-revision workflow metadata and pinning path. Automatic review inputs pass 11 tests with the fixture environment isolated; the review adapter passes 4, the Claude workflow contract 14, the same-repository admission suite 48, and the actual pinning and workflow checks pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed the workflow contract after the reviewed candidate-revision step was added to the action-pinning workflow.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "51eaad53fca5a6c7df4a0fed3246a5fa1aaa56448b6a9c189c5fe383beb83a37",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation.md": "0000000000000000000000000000000000000000000000000000000000000000"
    }
  },
  {
    "id": "fork-move",
    "attempt": 5,
    "observed": "The final local revalidation passed 11 automatic input tests, 4 posting-adapter tests, 14 Claude workflow-contract tests, and 48 same-repository admission tests. The workflow checker passed for changed workflows and the pinning linter passed all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed candidate-revision and pinning evidence after the independent CI findings were corrected.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "51eaad53fca5a6c7df4a0fed3246a5fa1aaa56448b6a9c189c5fe383beb83a37",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation.md": "1bfb82e24705eff5a356e8caf9b7f07b6205aac5d8a53fb4564b58604f1dd034"
    }
  }
  ,{
    "id": "fork-move",
    "attempt": 6,
    "observed": "After the shared CI design contract changed, the fork review still has an enforced current-head posting boundary. Automatic input tests pass 11, adapter tests 4, Claude workflow contract 14, same-repository admission 48, and pinning tests 9; the actual workflow checker passes.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed the receipt after shared system-design changes; fork-movement and posting-boundary checks remain green.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a2394d14bfa4a7e2f0b7385675d1239d6bc37459e191d91bcff9f61729f9d866",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation.md": "24f83338e4c2240cc19f0d4e71717d2a95c1f8ebfcb0c7fe233878da3b4f0095"
    }
  }
  ,{
    "id": "fork-move",
    "attempt": 7,
    "observed": "Backfilled the omitted attempt-7 result from retained evidence. Automatic-review input, posting-adapter, workflow-contract, initial-review, pinning and changed-workflow checks passed with the inherited fixture environment isolated.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-07.md"],
    "verdict": "pass",
    "resolution": "Restored the sequential receipt entry from the preserved attempt-7 verification record.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "1abe9652ef1d666b1933e45ed82130b048030fc45ef6e0f2e2d425baa7227a61",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-07.md": "9f0b15210dc4423cb768f88032c4dbb908551e5084595dda0b7c6ffbdd0af7ea"
    }
  }
  ,{
    "id": "fork-move",
    "attempt": 8,
    "observed": "Fork review input, posting-boundary, workflow, and pinning checks pass: 11 automatic-input tests, 14 workflow-contract tests, 4 posting-adapter tests, 48 initial-review tests, 10 pin-linter tests, and all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-08.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after adding self-repository workflow compatibility to the shared checker and pin linter.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "1abe9652ef1d666b1933e45ed82130b048030fc45ef6e0f2e2d425baa7227a61",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-08.md": "25fc64eca46af5ca4b3c6d4b34e14246c4b9c82619f7feaafb64983461faa208"
    }
  }
  ,{
    "id": "fork-move",
    "attempt": 9,
    "observed": "The current-head review workflow checks pass: automatic input 11, workflow contract 14, posting adapter 4, initial review 48, checker compatibility 6, and pinning 11 with all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-09.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after requiring direct reusable-workflow targets in the shared checker.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "0e5f05fc3530131ce432e707c7d2038a6a0b50067216cb76a7efd44ce647cd9d",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-09.md": "b1811c611fd602cac931e182a6a2175fc90f9ea28a3033739a98b0100418b454"
    }
  },
  {
    "id": "fork-move",
    "attempt": 10,
    "observed": "Current fork review checks pass: the changed-workflow checker, automatic-input suite, workflow contract, posting adapter, initial-review suite, and action-pinning checks all pass, with inherited credential overrides removed for the GitHub CLI fixture.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-10.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after the fork-safe CI review signal was added to the shared workflow set.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "8dafc6320b9657e822ec3c2ddbde0c9a86d24e4f00a55d31e2fd291b1fa02675",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-10.md": "d9b79cd0bd7b8c7761b1f9ab20d6ea0baed18be88efb2f85882d677c6b429a59"
    }
  },
  {
    "id": "fork-move",
    "attempt": 11,
    "observed": "Current fork-review checks pass: the workflow checker, automatic-input tests (11), workflow contract (14), posting adapter (4), initial-review tests (48), pinning tests (11), and all 36 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-11.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after the linked CI design and workflow-checker changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "903279a72cebc145cee74a34de9ede419ce264e7768335e962132ec94a1b9a59",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-11.md": "67fffee7629067a54ac959cc25c03062ee726d428876d7d4ddbaa320809ba9f2"
    }
  },
  {
    "id": "fork-move",
    "attempt": 12,
    "observed": "Current fork-review checks pass: workflow checker, automatic-input tests (11), workflow contract (14), posting adapter (4), initial-review tests (48), pinning tests (11), and all 36 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-12.md"],
    "verdict": "pass",
    "resolution": "Refreshed the stale fork-review receipt against current workflow-checker and linked CI inputs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "7cfdf7de32dd0c23ab7947be27e7f66169ef42de0be1489de72c3c2f10c50beb",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-12.md": "ee834e281d5ca95c71e53982bb722e0c6bf22c1fed20041a94ab1600d6fbbeff"
    }
  },
  {
    "id": "fork-move",
    "attempt": 13,
    "observed": "Current fork-review checks pass: workflow checker, automatic-input tests (11), workflow contract (14), posting adapter (4), initial-review tests (48), pinning tests (11), and all 36 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-13.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after the shared review-signal identity and status-queue design changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "b32b0b2f23d3bb8d04d4387556ab255ec1c8451beaf06086cfd81df6392dece8",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-13.md": "df41e047f080a533d873e01640aaf1fe3f248f5d0369ec1313bb40b0d9f5f072"
    }
  }
  ,{
    "id": "fork-move",
    "attempt": 14,
    "observed": "Fork-review checks pass on the refreshed linked design: automatic-input 11, workflow contract 14, posting adapter 4, initial-review 48, all 36 workflow pins, and the changed-workflow checker.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-14.md"],
    "verdict": "pass",
    "resolution": "Revalidated fork-review behavior after clarifying that missing review-signal artifacts cannot use a mutable PR association as event-time identity.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "84bd417d7140db2e9160d486132c298962e38bebcd2a82a42fe3445102760b00",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-14.md": "7b59164b22802e2c2050d8ce30a1d0ad430f6670466b79f5cf28bcf5a7396166"
    }
  },
  {
    "id": "fork-move",
    "attempt": 15,
    "observed": "Review preparation, admission and guarded posting fixtures passed.",
    "resolution": "Rechecked obsolete-head and lookup failure behavior on the new base.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "7a78c3cd8373a724bd59c458c47e48818a73686576e5c6b6b1d3337405cfe75f",
    "evidence": ["docs/plans/review-first-ci/evidence/rebase-53e9dcc.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/rebase-53e9dcc.md": "15830f6a83caf5bf37720e31302a144a8fdcc7dcd41cefb9bb2ec0b21aaab408"}
  },
  {
    "id": "fork-move",
    "attempt": 16,
    "observed": "The automatic-review suite failed six cases because the test process inherited the managed GitHub CLI environment and the CLI rejected its target URL before preparing review inputs.",
    "resolution": "Isolated the failure as inherited GitHub CLI environment contamination; retained this failed attempt and reran the fixtures with injected variables removed in attempt 17.",
    "verdict": "fail",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "d7ec2244daf34e8751ebeb65b067f649a3fbe176be2b8dc28552eacbb1a07c7c",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-16-17.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/03-review-validation-attempt-16-17.md": "c83a1ba7784a9fe192707180cc917bda2f3a6bc183810d902c55d15656a305e2"}
  },
  {
    "id": "fork-move",
    "attempt": 17,
    "observed": "With BASH_ENV and injected credential variables removed, the changed-workflow checker, automatic-input tests (11), workflow contract (14), posting adapter (4), pinning checks across 36 workflows, and initial-review tests (48) pass.",
    "resolution": "Reran the contaminated fixture environment with its injected variables removed; the same behavior checks pass on the current candidate.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "d7ec2244daf34e8751ebeb65b067f649a3fbe176be2b8dc28552eacbb1a07c7c",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-16-17.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/03-review-validation-attempt-16-17.md": "c83a1ba7784a9fe192707180cc917bda2f3a6bc183810d902c55d15656a305e2"}
  },
  {
    "id": "fork-move",
    "attempt": 18,
    "observed": "The automatic-review test run failed six cases because the fixture shell inherited BASH_ENV and managed GitHub CLI shims; the remaining independent review contracts passed.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-18.md"],
    "verdict": "fail",
    "resolution": "Reran the fixture suite with BASH_ENV and injected GitHub/Claude credentials removed in attempt 19.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "fd47bd9b9dbacca08868836d613457c538893d34d7f5e258b674ea6b3f4fc855",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-18.md": "86ed5ef69a7df7fcf0df24ece5aa4013b5430aafcd6d7cbb38d7667e7d7e451f"
    }
  },
  {
    "id": "fork-move",
    "attempt": 19,
    "observed": "The clean-environment automatic-review fixtures pass: 11 automatic-input tests, 14 workflow-contract tests, 4 posting-adapter tests, and 48 initial-review tests; all 36 workflow pins and the changed-workflow checker pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-19.md"],
    "verdict": "pass",
    "resolution": "Confirmed the previous failures were caused by inherited test-shell hooks, not candidate behavior.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "fd47bd9b9dbacca08868836d613457c538893d34d7f5e258b674ea6b3f4fc855",
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-19.md": "a07d2149233953aca39e988ee1d892bb6e4b7df7845e206a9bc626d45438335d"
    }
  },
  {
    "id": "fork-move",
    "attempt": 20,
    "observed": "On the refreshed main base, the clean-environment automatic input suite passes 11, workflow contract 14, guarded posting adapter 4, and initial-review suite 48. The changed-workflow checker passes and all 36 workflow files pass action pinning.",
    "resolution": "Reran fork-movement and guarded-posting contracts on the rebased CI-only candidate.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "fd47bd9b9dbacca08868836d613457c538893d34d7f5e258b674ea6b3f4fc855",
    "evidence": ["docs/plans/review-first-ci/evidence/03-review-validation-attempt-20.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/03-review-validation-attempt-20.md": "566cf95cc56dccf423105dcbb823101e467ef06de8fce65c4b8f67223b692cc7"
    }
  },
  {
    "id": "fork-move",
    "attempt": 21,
    "observed": "The input fixture preserves history and live-head lookup errors together; confirmed movement still supersedes. Input, posting, workflow, and initial-review tests passed.",
    "resolution": "Reran the fork review boundaries and corrected the local scope of the scenario.",
    "verdict": "pass",
    "revision": "8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba+dirty",
    "digest": "28eb47357583a796bafaf4aeabc5d75e887be96a23c315261beb1a76cde3d0f6",
    "evidence": ["docs/plans/review-first-ci/evidence/pr-6239-fixup.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/pr-6239-fixup.md": "de4db1f53385e467c38e111079a273b20e03fde9f1e031264d408223b0477d76"
    }
  }
]
```
