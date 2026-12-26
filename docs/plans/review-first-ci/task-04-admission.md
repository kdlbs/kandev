---
id: "04-admission"
specification_version: 1
title: "Separate quick and requested verification"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-001]
acceptance_criteria: [AC-CI-VERIFY-001.1, AC-CI-VERIFY-001.2]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---


# Task 04: Separate quick and requested verification

## Summary

Introduce one PR full-set entry and preserve existing automatic behavior
until `KANDEV_REVIEW_FIRST_CI` is explicitly enabled. Test both modes.

## In scope

Extract reusable suites and quick checks, keep path and impact decisions,
preserve main and synthetic jobs. Keep the precise terminal names without
colliding skipped checks. Document fork instructions in `CONTRIBUTING.md`.

## Out of scope

No ruleset changes, additional paid capacity or automatic label approval.

## Acceptance

- One authorized label event admits one set. Persistent labels, duplicate requests and unrelated labels cannot enqueue another heavy matrix.
- Quick lint, types, format and focused tests run on updates. Preserve build, platform, integration and shard coverage on request.
- A held fork remains held; manual, push and merge-group routing stays independent.
- Run attribution is unique in direct and empty-association fallback paths, matching immutable source repository/head identity and the current base repository/ref/SHA.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/full-ci.yml",
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/full-ci-review-signal.yml",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/workflows/lint-action-pinning.yml",
    ".github/scripts/lint-action-pinning.py",
    ".github/scripts/lint-action-pinning_test.py",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/ci-impact.py",
    ".github/scripts/ci-impact_test.py",
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    ".github/scripts/frontend-tests-workflow-contract_test.py",
    ".github/scripts/external-runner-workflow-contract_test.py",
    "scripts/check-workflows.py",
    "scripts/check-workflows.test.py",
    "CONTRIBUTING.md"
  ],
  "scenarios": [
    {
      "id": "request-matrix",
      "owner": "04-admission",
      "ac": [
        "AC-CI-VERIFY-001.1",
        "AC-CI-VERIFY-001.2"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Both rollout modes, same-repo and fork PRs, approved and held, application and test-only diffs",
      "action": "Replay open, synchronize, mislabeled, duplicate, stale and authorized events plus main and merge group",
      "expected": "Only the selected event admits heavy work once; attribution rejects ambiguous PR associations; quick checks preserve all promised verdicts; full suites retain their trusted terminal inventory; no privilege increase and clear maintainer instructions",
      "check": "Compare event-to-job matrix, quick and full verdicts, token permissions, artifact names and terminal job names in workflow contracts; exercise exact admission history with full-ci-admission.test.cjs",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
python3 scripts/check-workflows.py .github/workflows/{full-ci,backend-tests,frontend-tests,e2e-tests,sso-account-lifecycle-validation}.yml
python3 .github/scripts/ci-gates_test.py
node --test .github/scripts/full-ci-admission.test.cjs
python3 .github/scripts/ci-impact_test.py
python3 .github/scripts/external-runner-workflow-contract_test.py
python3 .github/scripts/e2e-tests-workflow-contract_test.py
python3 .github/scripts/frontend-tests-workflow-contract_test.py
python3 scripts/check-workflows.test.py
```

## Files likely touched

Listed workflows and contracts, contributor instructions, admission helper and focused tests.

## Dependencies

None. Coordinate SSO workflow edits with 08.

## Risks

Nested calls can change names and cause artifact collisions. Confirm reusable
workflow limits, effective permissions and fork approval before enabling.

## Parallelism

Sequential.

## Inputs

Admission and delivery; existing suite selectors and `ci-gates_test.py`.

## Results
```json
[
  {
    "id": "request-matrix",
    "attempt": 1,
    "observed": "Admission and routing contracts pass for the requested and automatic modes, same-repository and fork holds, duplicate and unrelated labels, main and merge-group events. Workflow checks pass for all nine changed workflows. The local zizmor compatibility scan found no new findings versus HEAD.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/04-admission-validation.md"
    ],
    "verdict": "pass",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "7f89764efd0f1ebef5a3aa4ac9173e9c9e5c578b8796e3ec02635ea948ecbaf1",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation.md": "de704b32b555aaa955b2393925acbc9ff80598f91f287bf88d3532d2d45ba092"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 2,
    "observed": "Admission queries use immutable PR head and event filters, validate source repository, PR, branch, and base, resolve empty fork associations, and ignore refreshed association head values. The 29 admission tests and CI gate, impact, external-runner, E2E, and frontend workflow contracts pass; all nine affected workflows pass the actual workflow checker.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation.md"],
    "verdict": "pass",
    "resolution": "Replaced whole-history and mutable-association matching, and repaired the quick/full contract fixtures to validate both verdict paths.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "a92a4b4a061b2b44d3f2400a6fc2939ee1cb9e83a4f8e94f1fe0ec6153df5266",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation.md": "f216091faddac0b4eeace5122b613bcd17167e4ab1dbc4978faa4fc1d323c945"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 3,
    "observed": "Final local revalidation passed 31 admission tests, 34 backend, 16 frontend and 30 E2E workflow-contract tests, 8 CI gate tests, 3 CI impact tests, 8 external-runner tests and 2 workflow-checker tests. Pinning passed across 35 workflows and the changed-workflow checker passed.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current candidate-revision, quick-check inventory and workflow validation evidence.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "da5e76536b3c53984b0e48d797d020beccb3b46350d40cd2e4cffe76cc848917",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation.md": "1a1984af175c3c8b2afa93f56ef84173b7353eb87dd0721229479857ee9b798a"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 4,
    "observed": "Admission and suite contracts pass with the strict unique source/base association rule. Admission tests pass 33, backend 34, frontend 16, E2E 30, CI gate 8, external-runner 8, and workflow checker compatibility 2; all nine affected workflows pass the actual checker and pinning passes all 35.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation.md"],
    "verdict": "pass",
    "resolution": "Reconciled direct and empty-fallback multi-PR attribution across admission, gate, and collector; refreshed actual workflow validation receipts.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "43494f50977ad3213e2082255c27430d12734bebe4a49ad32bac630c208bdeca",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation.md": "84451d521377a65cfb85f374a06e8070076caa4a9a2c2d86d7f87c49a77f9ebd"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 5,
    "observed": "Independent-review SSO selection regressions pass: renamed paths include both old and new names, incomplete rename metadata and changed-file count mismatches force SSO. Admission passes 39, CI gates 8, CI impact 3, external-runner 8, frontend 16, E2E 30, and workflow-checker compatibility 2. The actual workflow checker passes for the five admission and reusable-suite workflows.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation.md"],
    "verdict": "pass",
    "resolution": "Matched fetched file metadata against the PR changed-file count and failed closed to SSO on renames or incomplete impact evidence.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "740fbfb0d780d9ee871b3483d67aeece4a06c09b034a485158a67528ed740de0",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation.md": "22fabdc734883b858d44c6f610879883dd47a95e6607e363f3874e0e26e0de8c"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 6,
    "observed": "After adding root workflow-definition SHA proof to full-ci.yml, the admission history, SSO impact, quick/full routing and fork contracts still pass: admission 39, CI gates 8, impact 3, external-runner 8, frontend 16, E2E 30 and workflow-checker compatibility 2. The actual checker passes for all five admission and suite workflows, and action refs pass all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-06.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission and workflow contract evidence after the shared Full CI workflow gained explicit root definition revision proof.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "4d1e630c50d4ff2075661d2f34e6c89a43c69dd1c5ddc44f5fd894ae1a084714",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-06.md": "acf8d852413493c954432ed798dd72f9f5e345d83daa80944d4c46440bbfcf49"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 7,
    "observed": "The CI-gate contract fixture now checks repository-qualified workflow paths. Admission passes 39 tests, CI gate contracts pass 8, the changed Full CI workflows pass the actual checker, pinning covers all 35 workflows, and focused zizmor has no findings. The unchanged admission/suite workflow validations from attempt 6 remain applicable.",
    "evidence": [
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-07.md",
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-06.md"
    ],
    "verdict": "pass",
    "resolution": "Refreshed the admission-order receipt after updating its shared CI gate contract assertion for repository-qualified paths.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "e54fd0733f4be68c82e8353974fb49e0ada329175200f379837b3c09f63d5662",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-07.md": "d81cc870c76065330fbf4cc2c501821c22084ed9a77a7dd00c4719c5a8551bf4",
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-06.md": "acf8d852413493c954432ed798dd72f9f5e345d83daa80944d4c46440bbfcf49"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 8,
    "observed": "Backfilled the omitted attempt-8 result from retained evidence. Admission and CI-gate tests, impact and reusable-workflow contracts, changed-workflow checks, pin-linter tests, and all 35 workflow pin checks passed.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-08.md"],
    "verdict": "pass",
    "resolution": "Restored the sequential receipt entry from the preserved attempt-8 verification record.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "8bd6ed7f51ec986c1b1f4aa4d72d724426e29f477a58455363119728e2ec4a3b",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-08.md": "2cc3f90d6d5bde8bd43e8c3cbe6da758ec9dbcc99d46bc755b181315deb83521"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 9,
    "observed": "The final admission matrix passes: the changed-workflow checker covers Full CI, the publisher, and all four reusable suites; admission passes 39 tests; CI gates 8; impact 3; external-runner contract 8; E2E contract 30; frontend contract 16; workflow-checker compatibility 4; pin-linter tests 10; and all 35 workflow files pass pinning.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-09.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification for canonical self-repository workflow calls and the shared checker/pinning-linter compatibility.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "8bd6ed7f51ec986c1b1f4aa4d72d724426e29f477a58455363119728e2ec4a3b",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-09.md": "eb99c8d9495392bae6ec7240ee4cf2c4d3a6efbac9333c3661553aa0ee02dc5b"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 10,
    "observed": "Admission and workflow contracts pass on current inputs: admission 39, impact 3, external runner 8, frontend 16, E2E 30, backend 34, checker compatibility 6, and pinning 11 with all 35 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-10.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification after the checker began requiring direct reusable-workflow targets.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "01727ddafb65fb805493da826aaec20ccef96d4ff620c1dbebdee486c47bff0b",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-10.md": "e0b1ff45b7e8e93f3e6f6b614ee9f338a297332b721476991016645eacf7ce53"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 11,
    "observed": "Admission and reusable-suite checks pass on the current workflow inputs: changed-workflow checks pass, admission passes 39 tests, suite and impact contracts pass, workflow-checker tests pass, and all 36 workflows pass the action-pinning linter.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-11.md"],
    "verdict": "pass",
    "resolution": "Refreshed the current-input receipt after adding the fork-safe review signal workflow and updating shared workflow validation.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "f0dc89ea358f5c13ad2286073ee538689ab7c51752a9e134dce08de59fb29a56",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-11.md": "56888974b7bc37c554df69daa08d1dfe539482cb637a28cc09ad72e910e2ac27"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 12,
    "observed": "Admission, routing, suite, impact, workflow-checker, and pinning checks pass on the current inputs: admission 39, CI gates 8, impact 3, external runner 8, E2E 30, frontend 16, backend 34, workflow checker 6, pinning tests 11, and all 36 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-12.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification after the fork-safe review signal and gate changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "620606527904b42ba2a34d77147423b50b4fb66aa433ec36a01714e82ebe2bd1",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-12.md": "9f808b64f97268c69ee69afca2bab9ee0f4b10536f016022a16aca922c89d06f"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 13,
    "observed": "Admission, routing, suite, impact, workflow-checker and pinning checks pass: admission 39, CI gates 8, impact 3, external runner 8, E2E 30, frontend 16, backend 34, workflow checker 6, pinning tests 11, and all 36 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-13.md"],
    "verdict": "pass",
    "resolution": "Refreshed the stale admission receipt against current gate, review-signal and shared workflow-checker inputs.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "d1eaf1519c2c043abe2edd060cb2b64bbfdd631fa5ca40591dc5e57c2e20f687",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-13.md": "ac9839fe6d97632ea0dd0c6f28d2428733b76abd965deb71af9aea250743f90c"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 14,
    "observed": "Admission, routing, suite, impact, workflow-checker and pinning checks pass: admission 39, CI gates 8, impact 3, external runner 8, E2E 30, frontend 16, backend 34, workflow checker 6, pinning tests 11, and all 36 workflow files.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-14.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification after the shared review-signal identity and status-queue design changes.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "b262e08d26b4c26533efda561ad7cbbb5b99052f137571ac3979c46003ef0311",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-14.md": "45a22524470b3e2f1a69a7f02d933afc8ed491ce78e84f3a49b5701dea200f17"
    }
  }
  ,{
    "id": "request-matrix",
    "attempt": 15,
    "observed": "Admission and suite checks pass after the shared review-signal failure-path change: gate contracts 8, admission 39, impact 3, external runner 8, E2E 30, frontend 16, workflow-checker tests 6, and current workflow checks pass.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-15.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification on the latest linked design and trusted gate workflow.",
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24+dirty",
    "digest": "dee4a30255a36f15422521602c11459667d344926853f52ef722cd0f69ae2434",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-15.md": "1e6aaba0e7fc5b11f9838a9f8de1c9981bff53508208f60fbb2376a01bdd6ec4"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 16,
    "observed": "Expanded SSO coverage and the one-shot label policy pass the merged workflow contracts.",
    "resolution": "Matched upstream selectors, gave skipped requests independent names and used native local calls.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "785cdf59cd80206b8c2d551617f15a295114d887962b5a6ff34ed110b19de834",
    "evidence": ["docs/plans/review-first-ci/evidence/rebase-53e9dcc.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/rebase-53e9dcc.md": "15830f6a83caf5bf37720e31302a144a8fdcc7dcd41cefb9bb2ec0b21aaab408"}
  },
  {
    "id": "request-matrix",
    "attempt": 17,
    "observed": "Admission, routing, suite, impact, workflow-checker, and SSO selector checks pass: CI gates 8, admission 39, impact 3, external runner 8, E2E contract 30, frontend contract 16, checker tests 6, and SSO result tests 42.",
    "resolution": "Refreshed admission and selector evidence against the rebased CI candidate and preserved the upstream SSO matrix.",
    "verdict": "pass",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "7783c431414d85644e7fccbfa9d0377bfa2c2902541d101b8f8a07a2ad46aab9",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-17.md"],
    "sha256": {"docs/plans/review-first-ci/evidence/04-admission-validation-attempt-17.md": "08847da9d813f44eeb2387584ae283f6944011c2971cbb5aca421dcfb8d418ef"}
  },
  {
    "id": "request-matrix",
    "attempt": 18,
    "observed": "Admission passes 39 tests; CI gates 8; impact 3; external-runner 8; E2E 30; frontend 16; workflow-checker compatibility 3. All five admission and suite workflows pass the actual checker.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-18.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification after restoring canonical local reusable-workflow references for the pinned scanner.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "c0d4a04a77cf890b5d3aab4423bb73bb601053ff3b86cf85aa4cd6b97a5cc45f",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-18.md": "761d20d9bf9ab1494eaf49f85fcc7f37a52e9c9b036606208e8d267151110df0"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 19,
    "observed": "Admission passes 39 tests; CI gates 8; impact 3; external runner 8; E2E 30; frontend 16; workflow-checker tests 3. The actual checker passes Full CI and all four reusable suites; action pinning passes all 36 workflows.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-19.md"],
    "verdict": "pass",
    "resolution": "Refreshed the admission matrix receipt against the latest Full CI and gate inputs.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "2ae53ce6f3c35e41de5b355e67f16e7ac2b083dd5c61972fc95e4fb821b28b9d",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-19.md": "b027b69db83b1a61c587bda32fbbbf526a25656a56e37095f99b60bb29d37039"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 20,
    "observed": "Admission passes 39; CI gates 8; impact 3; external runner 8; E2E 30; frontend 16; workflow-checker tests 3. The actual checker passes all seven related workflows; action pinning passes all 36.",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-20.md"],
    "verdict": "pass",
    "resolution": "Refreshed admission verification for the final native all-skipped aggregate correction.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "b4b762cb979748497ebf295f27e287bf2da36612614dfd1ef3e9889c5689c9e0",
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-20.md": "cccd9c68dcd7d516fb1278ceb0ad59f4a7eb6501d1a8a5370ce91c108d1a2d42"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 21,
    "observed": "On the refreshed main base, admission passes 39, CI gates 8, impact 3, external-runner 8, E2E 30, frontend 16, and SSO result tests 42. Changed-workflow and checker tests pass; action pinning passes for all 36 workflows.",
    "resolution": "Reran admission, selector, and reusable-suite contracts on the rebased CI-only candidate.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "b4b762cb979748497ebf295f27e287bf2da36612614dfd1ef3e9889c5689c9e0",
    "evidence": ["docs/plans/review-first-ci/evidence/04-admission-validation-attempt-21.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-21.md": "2c95073cc0519082ef0caf432555cf315bad387510a9a39524f65b056b516f57"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 22,
    "observed": "After removing the extra trailing blank line from the admission test input, the full admission suite passes 39. All other Task 04 inputs and checks remain covered by attempt 21.",
    "resolution": "Refreshed the Task 04 receipt after the staged whitespace check found the test file's extra blank line.",
    "verdict": "pass",
    "revision": "c2ba645cc3d9e7be4bc458e01aaec1d8170aec2f+dirty",
    "digest": "5ddead7a75cb37767184e089fa998d89c1dd9ed1d8586403ecb3a9eeece29443",
    "evidence": [
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-22.md",
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-21.md"
    ],
    "sha256": {
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-22.md": "949032ada2890d0c15214ff43689f573d89c3fb2e2292b4d2c1c1174817706a3",
      "docs/plans/review-first-ci/evidence/04-admission-validation-attempt-21.md": "2c95073cc0519082ef0caf432555cf315bad387510a9a39524f65b056b516f57"
    }
  },
  {
    "id": "request-matrix",
    "attempt": 23,
    "observed": "Sparse retries retain prior admission evidence. The browser job matches SSO selection and its verdict, and all four suite callers enable full-suite mode.",
    "resolution": "Reran admission, workflow contract, parser, and pinning checks.",
    "verdict": "pass",
    "revision": "8d86bb49de51566c96a6439a59fc5d1cc4a4b3ba+dirty",
    "digest": "b157624b714eb1ee112acf7c538b3f1b301f1282622428340a90886394436769",
    "evidence": ["docs/plans/review-first-ci/evidence/pr-6239-fixup.md"],
    "sha256": {
      "docs/plans/review-first-ci/evidence/pr-6239-fixup.md": "de4db1f53385e467c38e111079a273b20e03fde9f1e031264d408223b0477d76"
    }
  }
]
```
