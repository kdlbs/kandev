---
id: "06-delivery"
specification_version: 1
title: "Batch review fixes and recover failed jobs"
status: done
wave: 2
depends_on: []
finishes_after: [04-admission]
plan: "plan.md"
requirements: [REQ-CI-VERIFY-001, REQ-CI-VERIFY-002]
acceptance_criteria: [AC-CI-VERIFY-001.3, AC-CI-VERIFY-002.2]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---


# Task 06: Batch review fixes and recover failed jobs

## Summary

Align pre-review publication, correction, approval renewal and final wait
with explicit verification. Support both legacy and requested runs.

## In scope

Update skill references, PR wait fixtures and exact CI evidence lookup.
Supply operator instructions for the configured Feature steps including
maintainer handoff when the agent lacks label rights. Preserve one waiter.

## Out of scope

No live workflow edits, force pushes or unconditional retries.

## Acceptance

- Two review findings produce one corrected push and a request only after renewed approval. A hold is actionable, not success.
- One authorized transient recovery targets failed jobs plus dependents; exhausted, stale or incomplete evidence blocks.
- Each selected CI evidence job proves its tested revision with the collector's named step in the actual workflow YAML; a successful sibling job and its original valid artifact remain usable across a retry only for the same candidate.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/feature-workflow/references/ci.md",
    ".agents/skills/feature-workflow/references/review.md",
    ".agents/skills/feature-workflow/references/delivery.md",
    ".agents/skills/pr-fixup/references/waiting.md",
    "scripts/ci_evidence.py",
    "scripts/ci_evidence_test.py",
    "docs/plans/threads-new-task-sort/task-01-sort-new-tasks.md",
    "docs/plans/verification-delivery-recovery/task-01-handoffs.md",
    ".github/workflows/full-ci.yml",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "scripts/plan.test.py",
    "scripts/review-handoff.test.py",
    "scripts/plan.py",
    "scripts/pr-state",
    "scripts/pr-state.test.sh",
    "scripts/pr-await",
    "scripts/pr-await.test.sh",
    "GITHUB-OPERATIONS.md"
  ],
  "scenarios": [
    {
      "id": "batched-review",
      "owner": "06-delivery",
      "ac": [
        "AC-CI-VERIFY-001.3"
      ],
      "setup": "Ready PR, two findings, pending unrequested gate and held fork variant",
      "action": "Walk prompts through one correction push, renewed approval, request and late change",
      "expected": "No pre-request deadlock, one request per candidate, maintainer hold and renewed review after changes",
      "check": "Inspect command transcript against skill steps and mocked pr-await fixtures",
      "surfaces": []
    },
    {
      "id": "retry-lineage",
      "owner": "06-delivery",
      "ac": [
        "AC-CI-VERIFY-002.2"
      ],
      "setup": "One failed shard with valid siblings, then a changed SHA or expired artifact",
      "action": "Replay failed-job rerun, second failure and stale results",
      "expected": "Reuse only complete same-run unchanged evidence, no blanket or repeated retry",
      "check": "plan.test.py and pr-state.test.sh attempt fixtures",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/plan.test.py
python3 scripts/ci_evidence_test.py
bash scripts/pr-state.test.sh
bash scripts/pr-await.test.sh
git diff --check
```

## Files likely touched

Listed skill references, `GITHUB-OPERATIONS.md`, PR helpers and CI evidence tests.

## Dependencies

Start on wait fixtures now. Finish against 04-admission's actual parent and child job identity.

## Risks

An existing prompt may still wait on all CI before review. Compare exported
step text with the runbook before adoption. Do not infer permission to edit.

## Parallelism

Sequential.

## Inputs

Admission and delivery; Evidence and recovery; existing fork hold contract.

## Results
```json
[
  {
    "id": "batched-review",
    "attempt": 1,
    "observed": "Delivery guidance and wait fixtures preserve batched correction, renewed review, explicit one-shot request and actionable maintainer handoff for a held fork.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md"
    ],
    "verdict": "pass",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "1200f488a8ac4b05204493c5ae8d2b1f27139796e85566647b68426cb5c79500",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "ccefc47635c703b85c0ec8ca76992be51a28632cfa647f015db9e6ce42feb1ba"
    }
  },
  {
    "id": "batched-review",
    "attempt": 2,
    "observed": "The batched review and maintainer handoff fixtures remain valid. Current plan tests (43), PR state fixtures, and PR wait fixtures pass after the evidence collector changes.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation.md"],
    "verdict": "pass",
    "resolution": "Revalidated delivery guidance and fixtures with the current plan; the only new review blocker was in exact CI evidence lineage, recorded separately below.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "c6fbcfda3c70d513ab6aecade8532184775f7bd7677720a411a4d00b5b196da6",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "321fa58a9fc73cb3da0b653a6df1000e04cf0fa80feeacd23698e5c6ef13e846"
    }
  },
  {
    "id": "batched-review",
    "attempt": 3,
    "observed": "The plan suite passes 43 tests. The fork review adapter and posting contract continue to use an enforced current-head check, and PR state and wait fixtures pass with the isolated environment.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed delivery and wait evidence after the candidate-revision changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "6168e885b3802776d8b94dcbe106c3fc666bf11c5d8b7c8adf53201a710b5870",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "6111d1a1816d49e69468480e6cc5599973202e8b34fa74afb02e1a69abe4738a"
    }
  },
  {
    "id": "batched-review",
    "attempt": 4,
    "observed": "Delivery, review, and branch-refresh instructions preserve one request after all six current quick checks. Plan tests pass 43, PR state and wait fixtures pass, and E2E workflow contract passes 30.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed delivery evidence after tying current candidate identity to source and base revisions.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a86e6b7aa671c742ca1dde9bb8a3105dea1f7c8d1c5f85f718c4273b01268d90",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "d72d35e87debc5f7546af44c9658df7143bfdf7ada2740fb4bbba3fd974c75f0"
    }
  },
  {
    "id": "batched-review",
    "attempt": 5,
    "observed": "The instructions preserve batched correction, renewed exact-head approval, six fresh quick checks before Full CI, and actionable maintainer handoff. Current plan tests (43), PR-state fixtures, and all 110 PR-wait fixtures pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-05.md"],
    "verdict": "pass",
    "resolution": "Replayed the delivery guidance and wait fixtures against current inputs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "b12dfd33b775720917d8c2c2d53738dbce1da2b78c2e87a376c23920a37e952e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-05.md": "279bf80fdd7b40d13489dbf87d9a58ac777cc876ffa872aba5a3e7882bd0300e"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 1,
    "observed": "Retry fixtures reuse only complete same-run evidence for unchanged inputs and target failed jobs plus dependents. Changed-head, expired, exhausted and incomplete evidence remain blocked; the waiter does not issue blanket or repeated retries.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md"
    ],
    "verdict": "pass",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "1200f488a8ac4b05204493c5ae8d2b1f27139796e85566647b68426cb5c79500",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "ccefc47635c703b85c0ec8ca76992be51a28632cfa647f015db9e6ce42feb1ba"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 2,
    "observed": "CI evidence resolves parent Full CI qualified jobs, reads every run attempt, and preserves a successful sibling job with its original artifact when another sibling is rerun. Changed candidate artifacts and stale merge revisions are rejected. The 8 evidence tests pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation.md"],
    "verdict": "pass",
    "resolution": "Mapped delivery evidence to the parent workflow and selected the latest attempt containing each requested job instead of requiring a fresh artifact for the whole run.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "c6fbcfda3c70d513ab6aecade8532184775f7bd7677720a411a4d00b5b196da6",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "321fa58a9fc73cb3da0b653a6df1000e04cf0fa80feeacd23698e5c6ef13e846"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 3,
    "observed": "The evidence collector passes 10 tests and plan tests pass 43. REST job head_sha matches the immutable source head while a separate successful step verifies the candidate revision; parent admission must carry the same candidate SHA, and valid sibling artifacts survive an attempt retry.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed retry-lineage evidence for source and candidate revision separation and mixed-attempt artifact reuse.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "6168e885b3802776d8b94dcbe106c3fc666bf11c5d8b7c8adf53201a710b5870",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "6111d1a1816d49e69468480e6cc5599973202e8b34fa74afb02e1a69abe4738a"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 4,
    "observed": "CI evidence uses parent qualified jobs and the latest successful attempt per selected job. Fifteen tests pass, including actual YAML selectors, E2E Build revision step ordering, container safe-directory ordering, mixed-attempt artifact reuse, changed candidates, and direct and empty-fallback ambiguity.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation.md"],
    "verdict": "pass",
    "resolution": "Added actual-workflow contract coverage for every current CI evidence selector and refreshed candidate identity and retry receipts.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a86e6b7aa671c742ca1dde9bb8a3105dea1f7c8d1c5f85f718c4273b01268d90",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation.md": "d72d35e87debc5f7546af44c9658df7143bfdf7ada2740fb4bbba3fd974c75f0"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 5,
    "observed": "The CI evidence collector passes 21 tests covering actual workflow selectors, tested-revision steps, mixed-attempt sibling artifacts, changed candidates, and stale merge revisions. Plan tests pass 43; PR-state and all 110 PR-wait fixtures pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-05.md"],
    "verdict": "pass",
    "resolution": "Replayed the collector, receipt, and waiter checks against current inputs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "b12dfd33b775720917d8c2c2d53738dbce1da2b78c2e87a376c23920a37e952e",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-05.md": "279bf80fdd7b40d13489dbf87d9a58ac777cc876ffa872aba5a3e7882bd0300e"
    }
  }
  ,{
    "id": "batched-review",
    "attempt": 6,
    "observed": "Current delivery checks pass: the plan suite has 43 tests, evidence collector 21, PR-state fixtures pass, PR-await fixtures pass including bounded-read and cancellation cases, and git diff --check is clean.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-06.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after the reusable-workflow and evidence-collector re-review changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "41a4f3f31a0a33be4a123432e803cb2d50f77a5f2a3901bae2bb2ea605e4f713",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-06.md": "8282c400f99ec4aa3683d26bb2dbc7434f311b73305a918ae64ded792d444fcd"
    }
  }
  ,{
    "id": "retry-lineage",
    "attempt": 6,
    "observed": "The CI evidence collector passes 21 current-input tests, including aggregate-run failures, candidate-revision proofs, and same-candidate sibling recovery. Plan tests pass 43; PR-state and PR-await fixtures and git diff --check pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-06.md"],
    "verdict": "pass",
    "resolution": "Revalidated retry-lineage behavior after the latest gate review corrections.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "41a4f3f31a0a33be4a123432e803cb2d50f77a5f2a3901bae2bb2ea605e4f713",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-06.md": "8282c400f99ec4aa3683d26bb2dbc7434f311b73305a918ae64ded792d444fcd"
    }
  },
  {
    "id": "batched-review",
    "attempt": 7,
    "observed": "Delivery fixtures pass: plan tests 43, evidence collector 21, PR-state fixtures, and all 110 PR-await fixtures. The waiter suite passed through its supported shell fallback after GNU timeout hit the host process-group restriction.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-07.md"],
    "verdict": "pass",
    "resolution": "Raised strict-deadline fixture windows to ten seconds and reran the full waiter suite using its shell fallback after the host denied GNU timeout's setpgid call.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "cfa271ff24e80985e116cb8a60a37467c0bbbe918b2a5a141187b98aa750b449",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-07.md": "9ddcc26555483b3ddb8b234703713b2fda5d509b90aac08b3f16e8d406ee2961"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 7,
    "observed": "The CI evidence collector passes 21 tests and plan tests pass 43; PR-state and all 110 PR-await fixtures pass. Same-run sibling evidence and targeted retry cases remain covered.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-07.md"],
    "verdict": "pass",
    "resolution": "Refreshed retry-lineage evidence on current inputs, recording the supported shell-fallback rerun after the host blocked GNU timeout's process-group setup.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "cfa271ff24e80985e116cb8a60a37467c0bbbe918b2a5a141187b98aa750b449",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-07.md": "9ddcc26555483b3ddb8b234703713b2fda5d509b90aac08b3f16e8d406ee2961"
    }
  }
  ,{
    "id": "batched-review",
    "attempt": 8,
    "observed": "Plan tests pass 43, CI evidence tests 21, PR-state fixtures 57, and PR-await fixtures 98. The waiter suite passes through its supported shell fallback.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-08.md"],
    "verdict": "pass",
    "resolution": "Refreshed delivery evidence on current workflow inputs after correcting the waiter fixture count.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "c7124017d1fa03ef7fcc5a33a08b403a94b5cf93b38d5015d7221314368ea1aa",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-08.md": "98ec9f417e972a0f2f70d39ecb7fe780be618d11398614ffaf7fc911f2fe59ac"
    }
  }
  ,{
    "id": "retry-lineage",
    "attempt": 8,
    "observed": "The collector passes 21 retry-lineage tests and plan tests pass 43. PR-state fixtures 57 and PR-await fixtures 98 pass; same-run sibling recovery remains covered.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-08.md"],
    "verdict": "pass",
    "resolution": "Revalidated exact candidate identity and same-run sibling reuse against the latest linked gate design.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "c7124017d1fa03ef7fcc5a33a08b403a94b5cf93b38d5015d7221314368ea1aa",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-08.md": "98ec9f417e972a0f2f70d39ecb7fe780be618d11398614ffaf7fc911f2fe59ac"
    }
  }
  ,{
    "id": "batched-review",
    "attempt": 9,
    "observed": "Plan tests pass 43, CI evidence 21, PR-state fixtures 57, and PR-await fixtures 98 after the latest shared design change.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-09.md"],
    "verdict": "pass",
    "resolution": "Refreshed delivery evidence after making missing review-signal artifacts require manual reconciliation.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "69416afb3d6cc997411a50856d25681152c666bb5b1a4378018bdee92eff8c36",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-09.md": "424c2ae6214db073f75cafca31a60ae78c4f4d0137f84dcdbcadf72a434be8b5"
    }
  }
  ,{
    "id": "retry-lineage",
    "attempt": 9,
    "observed": "The CI evidence collector passes 21 tests and plan tests pass 43; PR-state and waiter suites pass 57 and 98 fixtures respectively.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-09.md"],
    "verdict": "pass",
    "resolution": "Rechecked candidate identity and same-run sibling recovery against current linked design inputs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "69416afb3d6cc997411a50856d25681152c666bb5b1a4378018bdee92eff8c36",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-09.md": "424c2ae6214db073f75cafca31a60ae78c4f4d0137f84dcdbcadf72a434be8b5"
    }
  },
  {
    "id": "batched-review",
    "attempt": 10,
    "observed": "The PR state and wait fixtures pass. The review instructions batch fixes before requesting the new candidate.",
    "resolution": "Rechecked the local review and operator handoff on current main.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "174c41627b952e72e0933d528376506225cd4cd2f96ba4324818849184492233",
    "evidence": ["docs/plans/review-first-ci/evidence/rebase-53e9dcc.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/rebase-53e9dcc.md": "15830f6a83caf5bf37720e31302a144a8fdcc7dcd41cefb9bb2ec0b21aaab408"}
  },
  {
    "id": "retry-lineage",
    "attempt": 10,
    "observed": "21 collector tests and 43 plan tests passed, including targeted recovery and sibling artifact checks.",
    "resolution": "Verified the qualified parent and child selectors after the workflow rebase.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "174c41627b952e72e0933d528376506225cd4cd2f96ba4324818849184492233",
    "evidence": ["docs/plans/review-first-ci/evidence/rebase-53e9dcc.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/rebase-53e9dcc.md": "15830f6a83caf5bf37720e31302a144a8fdcc7dcd41cefb9bb2ec0b21aaab408"}
  },
  {
    "id": "batched-review",
    "attempt": 11,
    "observed": "Plan tests pass 43, CI evidence tests 21, PR-state fixtures pass, PR-await fixtures pass including the strict-deadline finding case, and the candidate diff check is clean.",
    "resolution": "Revalidated delivery and waiter behavior after the handoff checker began including verified Markdown receipts in its declared scope.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "facd375f904b17377c2ab2d19c11c907a58b4e902742817f252cbc1b976a49a2",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-11.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-11.md": "2c721d5bd4b68c5f922c738bf11cf03f8937d8fed62fdf89fa75aa9d66f1baf5"}
  },
  {
    "id": "retry-lineage",
    "attempt": 11,
    "observed": "CI evidence tests pass 21 and plan tests pass 43; PR-state and PR-await fixtures pass, including the strict-deadline finding case.",
    "resolution": "Revalidated exact candidate identity and same-run sibling recovery after the handoff-scope correction.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "facd375f904b17377c2ab2d19c11c907a58b4e902742817f252cbc1b976a49a2",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-11.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-11.md": "2c721d5bd4b68c5f922c738bf11cf03f8937d8fed62fdf89fa75aa9d66f1baf5"}
  }
  ,{
    "id": "batched-review",
    "attempt": 12,
    "observed": "The strict-deadline waiter test returned exit 2 instead of reporting terminal findings with exit 1 in the inherited shell-hook environment.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-12.md"],
    "verdict": "fail",
    "resolution": "Rerun the waiter fixtures with BASH_ENV and injected GitHub/Claude credentials removed in attempt 13.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "11ca7f0b80b5d89a5a3222f1925a14ac1fd69475d0a4e9a3a2b5dac5d5ec9081",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-12.md": "82431894a21bec54ea70f974d30165829ce0867747b6e860313d594186619004"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 12,
    "observed": "Plan tests pass 43, CI evidence tests 23, and the PR-state fixtures pass; the wait-suite failure is isolated to the separate batched-review scenario.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-12.md"],
    "verdict": "pass",
    "resolution": "Kept retry-lineage evidence distinct from the waiter environment failure.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "11ca7f0b80b5d89a5a3222f1925a14ac1fd69475d0a4e9a3a2b5dac5d5ec9081",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-12.md": "82431894a21bec54ea70f974d30165829ce0867747b6e860313d594186619004"
    }
  }
  ,{
    "id": "batched-review",
    "attempt": 13,
    "observed": "With injected BASH_ENV and GitHub/Claude credentials removed, the PR-await suite passes all 110 tests, including strict-deadline finding reporting. The PR-state suite passes 70 tests.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-13.md"],
    "verdict": "pass",
    "resolution": "Reran the clean-shell waiter suite after attempt 12's inherited hook environment caused a false deadline result.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "e1fd52f4483a494b3d5f8ecd5cf77ce3dd3f626eaa0719a6dd8ec8c29e9b8ee3",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-13.md": "97493998aed1514c4ad58c93de7f68bd85b647b918cd3caf22f298caac0d93c9"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 13,
    "observed": "The CI evidence suite passes 24 tests, including failed-admission blocking and valid retry lineage; plan tests pass 43.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-13.md"],
    "verdict": "pass",
    "resolution": "Refreshed retry-lineage proof on current inputs after the new failed-admission regression.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "e1fd52f4483a494b3d5f8ecd5cf77ce3dd3f626eaa0719a6dd8ec8c29e9b8ee3",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-13.md": "97493998aed1514c4ad58c93de7f68bd85b647b918cd3caf22f298caac0d93c9"
    }
  },
  {
    "id": "batched-review",
    "attempt": 14,
    "observed": "Plan tests pass 43, CI evidence tests 25, PR-state fixtures 70, and PR-await fixtures 110. Diff checks pass after updating the current receipts.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-14.md"],
    "verdict": "pass",
    "resolution": "Refreshed delivery evidence after updating the evidence collector's native unrelated-label no-op handling.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "a5b25c6f47d3e05ef36a9f260ba90081cd10e42dd86971604bffa8b482c7dfde",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-14.md": "9ee3ef90116c0cf6490baa619cdb192de5fef8b9ba97b164a2cfb3eb4854fe73"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 14,
    "observed": "The CI evidence collector passes 25 tests, plan tests 43, PR-state fixtures 70, and PR-await fixtures 110, including failed/cancelled admission and native no-op cases.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-14.md"],
    "verdict": "pass",
    "resolution": "Revalidated retry lineage and failed-admission handling on the latest evidence collector.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "a5b25c6f47d3e05ef36a9f260ba90081cd10e42dd86971604bffa8b482c7dfde",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-14.md": "9ee3ef90116c0cf6490baa619cdb192de5fef8b9ba97b164a2cfb3eb4854fe73"
    }
  },
  {
    "id": "batched-review",
    "attempt": 15,
    "observed": "The evidence collector passes 26 tests; plan tests and current receipt checks pass. The unchanged PR-state 70 and PR-wait 110 fixtures remain valid from attempt 14.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-15.md"],
    "verdict": "pass",
    "resolution": "Refreshed delivery receipts after accepting GitHub's completed/skipped aggregate for strict all-jobs-skipped no-ops.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "86bc11dde926bf1ceef97ed207d30d3096a43d89dbb2a93cdf7e71b8c43f0e7a",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-15.md": "c527f7e89b095afdc78b9bcae655eb16d9734d11843b66b70c662a69c3a48d19"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 15,
    "observed": "The evidence collector passes 26 tests with both benign aggregate conclusions and cancelled no-op rejection. Plan tests pass; PR-state and PR-wait suites are reused from attempt 14 because their inputs are unchanged.",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-15.md"],
    "verdict": "pass",
    "resolution": "Revalidated exact admission and retry-lineage semantics after the aggregate conclusion correction.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "86bc11dde926bf1ceef97ed207d30d3096a43d89dbb2a93cdf7e71b8c43f0e7a",
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-15.md": "c527f7e89b095afdc78b9bcae655eb16d9734d11843b66b70c662a69c3a48d19"
    }
  },
  {
    "id": "batched-review",
    "attempt": 16,
    "observed": "On the refreshed main base, plan tests pass 43, evidence collection passes 26, PR-state fixtures pass 70, and PR-await fixtures pass 110. Documentation and specification validation pass.",
    "resolution": "Reran the delivery and waiter checks on the rebased CI-only candidate.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "86bc11dde926bf1ceef97ed207d30d3096a43d89dbb2a93cdf7e71b8c43f0e7a",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-16.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-16.md": "9108024e2bbf267ef0a9810743323f3fe0bc41152014498ea97c5b03f23f4d6e"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 16,
    "observed": "On the refreshed main base, the evidence collector passes 26, plan tests pass 43, PR-state fixtures pass 70, and PR-await fixtures pass 110. Diff and specification checks pass.",
    "resolution": "Revalidated failed-admission handling and same-candidate retry lineage on the rebased CI-only candidate.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "86bc11dde926bf1ceef97ed207d30d3096a43d89dbb2a93cdf7e71b8c43f0e7a",
    "evidence": ["docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-16.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/06-delivery-validation-attempt-16.md": "9108024e2bbf267ef0a9810743323f3fe0bc41152014498ea97c5b03f23f4d6e"
    }
  },
  {
    "id": "batched-review",
    "attempt": 17,
    "observed": "The CI fixture that failed Harness lint now proves delivery against realistic PR and attempt-job data. Negative controls still reject stale, held, and skipped evidence.",
    "resolution": "Reran plan, review handoff, and collector suites; waiter scripts are unchanged.",
    "verdict": "pass",
    "revision": "8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba+dirty",
    "digest": "e4990dfd11c35c4f0fe3c8837ec599d4b275edc02431d9b54ed92ba95a5a3915",
    "evidence": ["docs/plans/review-first-ci/evidence/pr-6239-fixup.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/pr-6239-fixup.md": "de4db1f53385e467c38e111079a273b20e03fde9f1e031264d408223b0477d76"
    }
  },
  {
    "id": "retry-lineage",
    "attempt": 17,
    "observed": "Standalone-only evidence avoids Full CI lookup. A mixed request containing a Full CI obligation still rejects held or failed admissions.",
    "resolution": "Reran the exact-attempt evidence collector with standalone and mixed obligations.",
    "verdict": "pass",
    "revision": "8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba+dirty",
    "digest": "e4990dfd11c35c4f0fe3c8837ec599d4b275edc02431d9b54ed92ba95a5a3915",
    "evidence": ["docs/plans/review-first-ci/evidence/pr-6239-fixup.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/pr-6239-fixup.md": "de4db1f53385e467c38e111079a273b20e03fde9f1e031264d408223b0477d76"
    }
  }
]
```
