---
id: "01-producer-evidence"
specification_version: 1
title: Establish attributable quick evidence
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-CI-QUICK-REUSE-001
acceptance_criteria:
  - AC-CI-QUICK-REUSE-001.1
  - AC-CI-QUICK-REUSE-001.2
system_design:
  - ../../specs/ci/system-design/quick-check-reuse.md
---

# Task 01. Establish attributable quick evidence

## Summary

Have the existing quick jobs record their exact definition and inputs, and
have the trusted admission helper independently decide whether they qualify.
Keep both full leaves scheduled while validating proof production.

## In scope

- The quick leaf and `changes` jobs in both suite definitions, immutable
  image selection for the eligible lane, actual baseline markers and
  trusted read-only candidate/producer selection.
- Bounded positive and negative API fixtures, including PRs with empty
  GitHub run associations and effective jobs from partial reruns.

## Out of scope

Connecting the reuse inputs to allocator skips, publishing new merge
verdicts, unrelated workflow changes and obsolete-run handling.

## Acceptance

- A trusted standalone quick run yields the exact leaf run, job and
  attempt with its image, platform and verified baseline.
- Isolated invalid metadata produces an optional miss for only the
  affected leaf. Existing quick admission failures still admit no suites.
- The evidence path adds no job and leaves Full CI execution in place at
  the end of this order.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/backend-tests-workflow-contract_test.py",
    ".github/scripts/frontend-tests-workflow-contract_test.py",
    ".github/scripts/external-runner-workflow-contract_test.py",
    ".github/scripts/runner-plan.py",
    ".github/workflows/ci-base-image.yml",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/full-ci.yml",
    "apps/web/scripts/lib/git-base.mjs",
    "scripts/backend-lint-workflow.test.mjs",
    "scripts/check-workflows.py"
  ],
  "scenarios": [
    {
      "id": "quick-producer-origin",
      "ac": ["AC-CI-QUICK-REUSE-001.1", "AC-CI-QUICK-REUSE-001.2"],
      "owner": "01-producer-evidence",
      "risk": "high",
      "cadence": "early",
      "verification_kind": "simulated",
      "setup": "Use hosted REST-shaped fixtures with a same-repo PR and a fork PR, each with a current exact merge, a complete quick run, and one successful effective leaf.",
      "action": "Use the same admission path as Full CI. Vary target and source repo, PR association, head, merge parents, workflow ID/path/blob, tested and definition markers, job name, run/job/attempt IDs and evidence completeness individually.",
      "expected": "Return one attributable locator per actual fresh leaf. Identity conflicts, missing or skipped leaves/markers, untrusted definitions and failed or held quick prerequisites yield no skip authority.",
      "check": "full-ci-gate_test.py through report_admission and its existing API fake, plus a marker contract assertion in each backend/frontend workflow-contract suite. Retain the first red and full green output.",
      "surfaces": []
    },
    {
      "id": "quick-producer-latest-job",
      "ac": ["AC-CI-QUICK-REUSE-001.1", "AC-CI-QUICK-REUSE-001.2"],
      "owner": "01-producer-evidence",
      "verification_kind": "simulated",
      "setup": "Set up older green history, a newer unsatisfied direct run, and a separate successful partial rerun with an untouched successful leaf.",
      "action": "Inspect the effective attempt. Retry an older distinct run after a newer failure, hold the newest run, retry the same leaf to failure, mock incomplete pagination and change the observed attempt during the read.",
      "expected": "Only the latest qualifying effective leaf in the applicable run is credited, with its actual attempt. The older distinct rerun and stale history cannot replace the newer failure.",
      "check": "Extend the attempt-history tests in full-ci-gate_test.py. Record the selected numeric IDs or rejection reasons for each case.",
      "surfaces": []
    },
    {
      "id": "quick-producer-inputs",
      "ac": ["AC-CI-QUICK-REUSE-001.1", "AC-CI-QUICK-REUSE-001.2"],
      "owner": "01-producer-evidence",
      "verification_kind": "simulated",
      "setup": "Use a resolved immutable image, the standard hosted x64 lane and a valid first-parent baseline, with legacy and external allocator controls.",
      "action": "Compare the recorded job inputs with the actual container expression and baseline used for formatting/lint and ratchets. Simulate registry failure, image/runner/base drift, skipped change selection and unset new inputs.",
      "expected": "Only known inputs are eligible. Unknown evidence and unsupported contexts still execute with the baseline workflow; neither path adds a job.",
      "check": "Use backend/frontend and external-runner contract tests and the shallow checkout regression. Assert actual proof and fallback configuration rather than only testing marker string parsing.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the new identity regression first. The consequential failure is a green
quick aggregate with no valid leaf or a later failed producer. Run the
complete focused group after the small changes stabilize.

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/frontend-tests-workflow-contract_test.py
python3 .github/scripts/external-runner-workflow-contract_test.py
node --test .github/scripts/full-ci-admission.test.cjs scripts/backend-lint-workflow.test.mjs
python3 scripts/check-workflows.py .github/workflows/{backend-tests,frontend-tests,full-ci}.yml
git diff --check
```

Order 02 owns the integrated security workflow audit. Keep the candidate
workflow proof compatible with the original main base and run it without
secrets, network-dependent fixtures or VM allocation.

## Files likely touched

- `.github/workflows/backend-tests.yml` and `.github/workflows/frontend-tests.yml`
  for leaf markers, image/baseline resolution and input provenance.
- `.github/scripts/full-ci-gate.py` and `.github/scripts/full-ci-gate_test.py`
  for reuse-only matching, readback helpers and optional admission locators.
- `.github/scripts/ci-gates_test.py` and the backend/frontend/external
  runner workflow contract suites only where affected.

## Dependencies

None within this package. The cancellation sibling may edit shared files.
Coordinate disjoint functions and sequence integration with the parent.

## Risks

REST metadata can omit a PR association or represent a partial rerun.
Mutable image tags and moving frontend baselines can produce different
coverage inputs for one source head. An unavailable or incompatible proof
keeps original execution. Keep the fallback observable.

## Parallelism

`sequential`

## Inputs

Quick check reuse design, hosted job metadata and the baseline in the plan.
Follow [focused verification](../../../VERIFICATION.md).

## Results

```json
[
  {
    "id": "quick-producer-origin",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5+dirty",
    "digest": "c196f4e49ba36ace6e2eba6fa8ea1518a5feb7fdae1d780c163154ba442fe4ee",
    "observed": "python3 .github/scripts/full-ci-gate_test.py -v, env -u GOROOT python3 .github/scripts/backend-tests-workflow-contract_test.py, and python3 .github/scripts/frontend-tests-workflow-contract_test.py passed. Fixtures cover exact workflow/run/job/attempt identity, fork association fallback, missing or ambiguous leaf proof, tested and definition markers, optional per-leaf lookup failure, and admission failures. The initial focused test was red before the locator implementation; all focused tests are green now.",
    "evidence": ["/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-origin.log"],
    "sha256": {"/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-origin.log": "2497ca9cc2e8ad44107e813e1a6b05f541c521c4d8a24725ff55f658e642bdfa"},
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5+dirty",
    "digest": "c196f4e49ba36ace6e2eba6fa8ea1518a5feb7fdae1d780c163154ba442fe4ee",
    "observed": "python3 .github/scripts/full-ci-gate_test.py -v passed. The history fixtures reject a later unsuccessful distinct run, preserve the effective job attempt, and reject incomplete or changing history during readback.",
    "evidence": ["/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-latest-job.log"],
    "sha256": {"/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-latest-job.log": "6aaee5d47f62a5628af0b85821f08e57a4ae4068036008f740492d900384818f"},
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5+dirty",
    "digest": "c196f4e49ba36ace6e2eba6fa8ea1518a5feb7fdae1d780c163154ba442fe4ee",
    "observed": "Backend, frontend and external-runner workflow contracts passed; the Node admission and baseline tests passed; scripts/check-workflows.py accepted all three workflows. actionlint was unavailable, so the repository checker validated YAML and supported embedded scripts. The first backend contract attempt inherited a mismatched GOROOT and failed three Go checks; rerunning with GOROOT unset passed all 35 tests. git diff --check passed.",
    "evidence": ["/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-inputs.log"],
    "sha256": {"/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-inputs.log": "bddd00b13b9284b6af6eb075feaf9740895ed649638e994f6a4518c46c9ca11e"},
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "cfc925006ab2693747562d66ea04184a9f5bea1f1fbd2a877490ea8214fcb599",
    "resolution": "Attempt 1 is retained but stale because the implementation and checkout base changed. Re-ran this producer identity scenario on current origin/main.",
    "observed": "python3 .github/scripts/full-ci-gate_test.py passed 141 tests; env -u GOROOT python3 .github/scripts/backend-tests-workflow-contract_test.py passed 35; python3 .github/scripts/frontend-tests-workflow-contract_test.py passed 17. Fixtures validate exact workflow, run, job, attempt, definition and tested-merge identity, fork association fallback, incomplete proof rejection and producer invalidation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log": "3819e44ad08ea3bf70534a5090c0921c5e53a95e18edb1d766548cc696361a54",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/backend-contract.log": "316d5f891df9b8287c1b8d84c448866fdee972205a619aa8e02affaf2ceb8ac9",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-contract.log": "707d17a2ecf45983575cc9d2d20fe00349a2d6d7cf4702da14f6835a9115eaa6"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "cfc925006ab2693747562d66ea04184a9f5bea1f1fbd2a877490ea8214fcb599",
    "resolution": "Attempt 1 is retained but stale because the implementation and checkout base changed. Re-ran effective-attempt history checks on current origin/main.",
    "observed": "python3 .github/scripts/full-ci-gate_test.py passed 141 tests. Attempt-history fixtures reject a later failed producer, retain the actual successful leaf attempt on partial retry, and reject incomplete or changing history during readback.",
    "evidence": ["/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log"],
    "sha256": {"/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log": "3819e44ad08ea3bf70534a5090c0921c5e53a95e18edb1d766548cc696361a54"},
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 2,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "cfc925006ab2693747562d66ea04184a9f5bea1f1fbd2a877490ea8214fcb599",
    "resolution": "Attempt 1 is retained but stale because the implementation and checkout base changed. Re-ran input and fallback contract checks on current origin/main.",
    "observed": "Backend, frontend and external-runner contract suites passed (35, 17 and 8 tests); Node admission and baseline contracts passed 46 tests; scripts/check-workflows.py accepted the four workflows. The workflow checker reported actionlint unavailable and checked YAML plus supported embedded scripts. git diff --check passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/external-runner-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/backend-contract.log": "316d5f891df9b8287c1b8d84c448866fdee972205a619aa8e02affaf2ceb8ac9",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/frontend-contract.log": "707d17a2ecf45983575cc9d2d20fe00349a2d6d7cf4702da14f6835a9115eaa6",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/external-runner-contract.log": "316558a93ba028238bcd514bbec8a07c6b5122f2fa8e4ce8499b5d85bc6111f8",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/admission-backend-lint.log": "7f3d1553738350f9d5a0626faf977d54652f27e1220110146fb74571868e751a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/diff-check.log": "909edd6e679b316fa72f0c611b47e743b08e1200172d7705cef3a6126497b6b1"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 3,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "90695d161c086f120970b9d9f947a912e4bfc8008e01388403ab103b1adc4ba6",
    "resolution": "Attempt 2 is retained but stale after the parent revised current-policy compatibility scope and added the fork/admission regressions. Re-ran producer identity, consumer and contract checks against current main.",
    "observed": "python3 .github/scripts/full-ci-gate_test.py passed 145 tests; env -u GOROOT python3 .github/scripts/backend-tests-workflow-contract_test.py passed 35; python3 .github/scripts/frontend-tests-workflow-contract_test.py passed 17. The current candidate now also exercises cross-repository fork producer identity, held fork admission, cancellation rejection and fresh fallback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/backend-contract.log": "3fd6a998d449e7e927fde22cd72d90fdfbbf3ed48c76bbebba302f398a3f6ddb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-contract.log": "938170522077765b26f6292b200d0dbc0f8d4d0557fa800d07bbf54446c026ff"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 3,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "90695d161c086f120970b9d9f947a912e4bfc8008e01388403ab103b1adc4ba6",
    "resolution": "Attempt 2 is retained but stale after the parent revised current-policy compatibility scope and added producer cancellation and fork regressions. Re-ran effective-attempt checks against current main.",
    "observed": "python3 .github/scripts/full-ci-gate_test.py passed 145 tests. The suite rejects newer failed, cancelled, held, skipped and stale producers while preserving the original successful leaf attempt on partial retry.",
    "evidence": ["/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log"],
    "sha256": {"/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4"},
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 3,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885+dirty",
    "digest": "90695d161c086f120970b9d9f947a912e4bfc8008e01388403ab103b1adc4ba6",
    "resolution": "Attempt 2 is retained but stale after the parent revised current-policy compatibility scope and added cross-repository fork regressions. Re-ran input and fallback contract checks against current main.",
    "observed": "Backend, frontend and external-runner contract suites passed (35, 17 and 8 tests); Node admission and baseline contracts passed 46 tests; scripts/check-workflows.py accepted the four workflows. The workflow checker reported actionlint unavailable and checked YAML plus supported embedded scripts. git diff --check passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/external-runner-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/backend-contract.log": "3fd6a998d449e7e927fde22cd72d90fdfbbf3ed48c76bbebba302f398a3f6ddb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/frontend-contract.log": "938170522077765b26f6292b200d0dbc0f8d4d0557fa800d07bbf54446c026ff",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/external-runner-contract.log": "fdb64f76ee3faf48d76ab43bbb2a2d0a9d4cc51971bf0df9590990e31971669c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/admission-backend-lint.log": "e198f0e736ca3cbd4458f59a7c62ff3494fa7f72b49f5ac30e9ab0c92f11f1fc",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/diff-check.log": "78ea4dc689493226e745f2f65cddde85a6572245de5d2770a068be24c6bcdb62"
    },
    "verdict": "pass"
  }
]
```
