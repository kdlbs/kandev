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
    "apps/web/scripts/lib/e2e-sleep-wiring.test.ts",
    "apps/backend/internal/orchestrator/silent_cancellation_settlement_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_shell_snapshot_test.go",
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

### Delivery repairs for Full CI run 52152501449

The frontend wiring test must check that the sleep ratchet uses the same
resolved merge base as the producer. Run its Vitest file and the frontend
workflow contracts together. Two backend shards also failed on this run.
Reproduce the Send Now guard check with the race detector and join the
worker before checking settlement. Reproduce the blocked shell snapshot
flush and verify that shutdown releases the sender while preserving the
OpenCode buffered tail. Keep these checks in the producer input recheck
and require independent review of the expanded diff.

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
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-origin.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-origin.log": "2497ca9cc2e8ad44107e813e1a6b05f541c521c4d8a24725ff55f658e642bdfa"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5+dirty",
    "digest": "c196f4e49ba36ace6e2eba6fa8ea1518a5feb7fdae1d780c163154ba442fe4ee",
    "observed": "python3 .github/scripts/full-ci-gate_test.py -v passed. The history fixtures reject a later unsuccessful distinct run, preserve the effective job attempt, and reject incomplete or changing history during readback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-latest-job.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-latest-job.log": "6aaee5d47f62a5628af0b85821f08e57a4ae4068036008f740492d900384818f"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5+dirty",
    "digest": "c196f4e49ba36ace6e2eba6fa8ea1518a5feb7fdae1d780c163154ba442fe4ee",
    "observed": "Backend, frontend and external-runner workflow contracts passed; the Node admission and baseline tests passed; scripts/check-workflows.py accepted all three workflows. actionlint was unavailable, so the repository checker validated YAML and supported embedded scripts. The first backend contract attempt inherited a mismatched GOROOT and failed three Go checks; rerunning with GOROOT unset passed all 35 tests. git diff --check passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-inputs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-01-20261227/quick-producer-inputs.log": "bddd00b13b9284b6af6eb075feaf9740895ed649638e994f6a4518c46c9ca11e"
    },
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
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-final-20261227/full-ci-gate.log": "3819e44ad08ea3bf70534a5090c0921c5e53a95e18edb1d766548cc696361a54"
    },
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
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/task-02-current-policy-20261227/full-ci-gate.log": "d464cfaad2656bfe2f3da94eb6d43b3042685b5f9b9401fd58ba91b675dbe2e4"
    },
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
  },
  {
    "id": "quick-producer-origin",
    "attempt": 4,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "42457bed2926440fde0c006cedd0ddd0165d52869c181cb72cfb71dd157e138a",
    "resolution": "Earlier results remain in history; the revised producer design adds child-side current-request and producer revalidation. Re-ran against the candidate containing the resolved #6310 merge and the review fixes.",
    "observed": "The Full CI gate suite passed 167 tests; backend and frontend workflow contracts passed 35 and 17. Producer identity, current labels and candidates, child-side stale-producer fallback, fork identity and failed producer controls are covered.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log": "036085aee7cd875e8c8f764d78042da3a768ec58fb0203385a7b50ddaf97f930",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log": "f265895914fa49e9517003af3071c248ec9b35fd66163565a34c91234ed00ecb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log": "fe719bc3c301bde2c27be375427b4c489c882545b59da59d20d0c4a5ef9d9bf2"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 4,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "42457bed2926440fde0c006cedd0ddd0165d52869c181cb72cfb71dd157e138a",
    "resolution": "Earlier results remain in history; the revised producer design adds child-side current-request and producer revalidation. Re-ran against the candidate containing the resolved #6310 merge and the review fixes.",
    "observed": "The Full CI gate suite passed 167 tests. It rejects newer failed, cancelled, held, skipped and stale producers while preserving the original successful leaf attempt on partial retry; it also checks a producer superseded before child scheduling.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/full-ci-gate.log": "036085aee7cd875e8c8f764d78042da3a768ec58fb0203385a7b50ddaf97f930"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 4,
    "revision": "5c6739f9159d24ac04364b731f7c811e9c835a2f+merge-0bb63db7a6f59b5f7313f8f6fec50817f723a770+dirty",
    "digest": "42457bed2926440fde0c006cedd0ddd0165d52869c181cb72cfb71dd157e138a",
    "resolution": "Earlier results remain in history; the revised producer design adds child-side current-request and producer revalidation. Re-ran against the candidate containing the resolved #6310 merge and the review fixes.",
    "observed": "Backend, frontend and external-runner workflow contracts passed 35, 17 and 8 tests; Node admission and backend-lint contracts passed 46; workflow checks accepted the five targeted workflows; action pinning passed 11 tests. actionlint was unavailable. git diff --check passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/external-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/admission-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/backend-contract.log": "f265895914fa49e9517003af3071c248ec9b35fd66163565a34c91234ed00ecb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/frontend-contract.log": "fe719bc3c301bde2c27be375427b4c489c882545b59da59d20d0c4a5ef9d9bf2",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/external-contract.log": "97d8bd2d5eb03630817d52f03ed8b5128f14fa3312fd66fb3cd114452ec64c39",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/admission-contract.log": "ce0e886ed21551e0287c70004769e9997064b6c5d65a6533b15006e3cb56ca22",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/action-pinning.log": "216eb3bb2dc681f146547679d1b686dc4f7b9ae5d80fc4389dd76f8be1417c82",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/workflows.log": "bf1210e38aa36648ece6252b4d4504f268eb909a53867f53d0fee33db27bc106",
      "/root/.cache/kdev-control/runs/quick-check-reuse/pr-fix-20261227/diff-check.log": "3c696c094e2a1323fa00cf0974a861af0cd6824b1672248c1d12791a70a61e4e"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 5,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "d14b530a3c2d5563428d9336e50c58ca841044797d1f5a05c28faded2b8cebee",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence.",
    "observed": "The Full CI gate suite passed 171 tests; backend and frontend workflow contracts passed 35 and 17. Producer identity, admission, marker, and current-candidate checks remain covered with the new attempt fence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log": "95757cddcf0458d2e26100e75d6a5ce71c20167193f9c0dcd6c6f8704096db9c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log": "42b7a4d26433cd0467aa94489c3aa5e3e6ef313806eb64211b8c6226c8c52785",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log": "9eb929715e09dab33093165c3270151a1a39b215b1f2fde18923d4ace385fd8d"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 5,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "d14b530a3c2d5563428d9336e50c58ca841044797d1f5a05c28faded2b8cebee",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence.",
    "observed": "The Full CI gate suite passed 171 tests. Four focused mid-read regressions and the reviewer fixture passed: a newer failed producer or a retry advancing the selected run during the job read now prevents stale evidence from authorizing reuse.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/attempt-freshness-regressions.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/reviewer-fixture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/full-ci-gate.log": "95757cddcf0458d2e26100e75d6a5ce71c20167193f9c0dcd6c6f8704096db9c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/attempt-freshness-regressions.log": "68f8c2ede9fdbe406dfb5257862f9c0f0e2c1bf507b9da8233a54b85244601e6",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/reviewer-fixture.log": "65ded736e6b7d97e7f0ae78bd9014e5bee09c53e47fa5399842032bd1dd1a129"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 5,
    "revision": "60ad3393f70cf66d1bcff1758f9ef8bbb998b73e",
    "digest": "d14b530a3c2d5563428d9336e50c58ca841044797d1f5a05c28faded2b8cebee",
    "resolution": "Earlier attempts remain as history. Refreshed the implementation receipts against 60ad3393f70cf66d1bcff1758f9ef8bbb998b73e after adding the post-job-history producer attempt fence.",
    "observed": "Backend, frontend, and external-runner contract suites passed 35, 17, and 8 tests; Node admission/backend lint passed; scripts/check-workflows.py accepted the six selected workflows. actionlint was unavailable, so the repository checker covered YAML and supported embedded scripts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/external-runner-contract.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/workflows.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/backend-contract-goroot-unset.log": "42b7a4d26433cd0467aa94489c3aa5e3e6ef313806eb64211b8c6226c8c52785",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/frontend-contract.log": "9eb929715e09dab33093165c3270151a1a39b215b1f2fde18923d4ace385fd8d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/external-runner-contract.log": "fdb64f76ee3faf48d76ab43bbb2a2d0a9d4cc51971bf0df9590990e31971669c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/admission-backend-lint.log": "82241c8d5fbcfa0811cb1c0aa0e76b94201eae5821f261ea1be995b0cceed7f4",
      "/root/.cache/kdev-control/runs/quick-check-reuse/review-fence-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 6,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "4eb73d0c2a78541a48353ffb36c16fefb3e56834533d5961f7b6e4330c51dca5",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "Admission and origin checks passed including held forks, candidate identity and workflow marker validation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log": "ee3dbb2706b7f6b5b86ff7569dbfb8f4db1b3613bfc7843ae91cd4d7c90fe96a",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 6,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "4eb73d0c2a78541a48353ffb36c16fefb3e56834533d5961f7b6e4330c51dca5",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "The latest effective job controls passed including producer replacement and same-run retry during job reads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/gate.log": "ee3dbb2706b7f6b5b86ff7569dbfb8f4db1b3613bfc7843ae91cd4d7c90fe96a"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 6,
    "revision": "462e07ff054e55aa54d10efcda4b63737e1b79c8 plus Delivery repairs in the working tree",
    "digest": "4eb73d0c2a78541a48353ffb36c16fefb3e56834533d5961f7b6e4330c51dca5",
    "resolution": "Rechecked after Full CI run 52152501449 exposed a stale sleep wiring assertion, premature Send Now teardown and an ACP shutdown deadlock.",
    "observed": "Three Go fixture subprocesses exceeded 60 seconds during shared builds and passed separately with GOMAXPROCS=2 and GOFLAGS=-trimpath -p=1. The sleep ratchet checks the resolved baseline (9 web tests and 17 frontend contracts). The Send Now tests joined their workers and passed 20 race repetitions. Shell shutdown timed out before the fix and passed 100 race repetitions after it. OpenCode and backpressure checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/web.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/external.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/send.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/adjacent.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/green-acp.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/red-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/web.log": "91b668363bc6e47b3450826fe87a25286a66b0c56a2c517ad62c4f599a68e2fb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/external.log": "c57e833f026773c218c965cc8726b7bfb3b9b889adb427cb6bf285f303c799de",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log": "21507bbbd907ff57b078e37f41da60216358f231136208bb1b62d901ab7a5281",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/send.log": "99198f6b2ce850a7ac31d63a2c8a3a41224703ebd49d61e2c9f119c0d2d03651",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/adjacent.log": "91b5492f048df52e5efe9be5d2c1a167c76e8ca92cab31e357c3bcb9ba06a990",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/green-acp.log": "b25301ee36688fb17deb38e9c9555ab6954cfa6fd860ad09721a66c7b37b7556",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/red-acp.log": "694214aebece97053b7bac7afd4395d3f948b54a29ab9cbf4d16a17decdc0a9f"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 7,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "f3fa3579737b222cbadc3f53944cd7b1d2084a17ad87d04b00ae84ba66f0537a",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "Admission and origin checks passed including held forks, candidate identity and workflow marker validation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log": "697b3b59dcaf9ffec499b368b5fdcbd6b5fcf2e1523c4781532cb87a279fa854",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 7,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "f3fa3579737b222cbadc3f53944cd7b1d2084a17ad87d04b00ae84ba66f0537a",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "The latest effective job controls passed including producer replacement and same-run retry during job reads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/gate.log": "697b3b59dcaf9ffec499b368b5fdcbd6b5fcf2e1523c4781532cb87a279fa854"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 7,
    "revision": "c67d6d4b2689f631e84e1857fb0c4245bc23b952 plus Delivery repairs in the working tree",
    "digest": "f3fa3579737b222cbadc3f53944cd7b1d2084a17ad87d04b00ae84ba66f0537a",
    "resolution": "Rechecked the gates and affected cancellation fixture after independent review found a missing workflow step during restored claim delivery. Reused unaffected checks from the preceding attempt.",
    "observed": "Three Go fixture subprocesses exceeded 60 seconds during shared builds and passed separately with GOMAXPROCS=2 and GOFLAGS=-trimpath -p=1. The sleep ratchet checks the resolved baseline (9 web tests and 17 frontend contracts). The forced cancellation revision change reproduced the missing prompt without the workflow step and passed with the step. Both tests checked exactly one replacement, an empty queue and zero guard references after settlement across 100 race repetitions. Shell shutdown timed out before the fix and passed 100 race repetitions after it. OpenCode and backpressure checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/web.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/external.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/send.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/orchestrator-diagnostic.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/early-snapshot.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/force-red.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/green.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/adjacent.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/green-acp.log",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/red-acp.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/frontend.log": "7a5ebb8aee2e8b1a07161d07e214188ea03e67a8ff103df7dbd7c496b9b2ec6c",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/web.log": "91b668363bc6e47b3450826fe87a25286a66b0c56a2c517ad62c4f599a68e2fb",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/backend.log": "1ccea73415c17add4df899fefdb7c5fb720ba7973feb7fb4383c213a581c857d",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/fixtures.log": "c68d658dc10c78473ddbc785ec5b7c4c4ed3eacf72dc645abe64004c7980cfda",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/external.log": "c57e833f026773c218c965cc8726b7bfb3b9b889adb427cb6bf285f303c799de",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/node.log": "21507bbbd907ff57b078e37f41da60216358f231136208bb1b62d901ab7a5281",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/send.log": "049a630727be3181ff842478835426454616557e9aada18d949b51fbd2861829",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/orchestrator-diagnostic.log": "33ef8c77bc0b3c1986460b28658a2b303b0057c37d8ff49d78cd98e00ddca992",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/early-snapshot.log": "412dff5b36e5b40dc90614c9a86ed4d3b66d9e66a4e18ebc9204f267ca0977dc",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/force-red.log": "5ca7b5a679e99b40fc5d22f3aedc450533126f22961daafe139bae6a3eb0c625",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313-r2/green.log": "ce0788ad8b4c8e23a522ffd68fcc37b90902b525ea980a81d5e2424c51cfdb89",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/adjacent.log": "91b5492f048df52e5efe9be5d2c1a167c76e8ca92cab31e357c3bcb9ba06a990",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/green-acp.log": "b25301ee36688fb17deb38e9c9555ab6954cfa6fd860ad09721a66c7b37b7556",
      "/root/.cache/kdev-control/runs/quick-check-reuse/delivery-6313/red-acp.log": "694214aebece97053b7bac7afd4395d3f948b54a29ab9cbf4d16a17decdc0a9f"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 8,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "8b379d446e912c6414de8fc81bb4c737d9910e88d50e0be1a726f41303a4d1c0",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Producer and candidate identity fixtures passed against the rebased tree. The cleanup definition blob regression matches the merged candidate backend workflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log": "86c6f807e07517c5d62cc1e173cabb133061b35cdda292d0b10b0239398a17a1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log": "c7dc8cfa0c24a5eee45c073861229df582c912f8252a01470fa5a3bbaace4c5e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log": "837075977bcb1b6c115c621296c75d898d5a9d4c21f4316b80fa8af2bbe05dae"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 8,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "8b379d446e912c6414de8fc81bb4c737d9910e88d50e0be1a726f41303a4d1c0",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Producer freshness tests passed, including superseding runs and retries while jobs are read. Consumer revalidation passed the mid-read failure cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/full-ci-gate.log": "86c6f807e07517c5d62cc1e173cabb133061b35cdda292d0b10b0239398a17a1"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 8,
    "revision": "ade3c25009e34bf236ac50fa62e8ac99644401e4",
    "digest": "8b379d446e912c6414de8fc81bb4c737d9910e88d50e0be1a726f41303a4d1c0",
    "resolution": "Rebased onto current main after #6330. Restored quick reuse admission and consumer freshness fences omitted with the prior merge commit, and refreshed the cleanup workflow pin to the combined backend workflow blob. Re-ran focused checks on the rebased candidate.",
    "observed": "Workflow contracts, frontend baseline ratchet, ACP shutdown with buffered OpenCode output, and Send Now cancellation settlement passed. ACP and orchestrator race cases passed 50 repetitions each.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/external-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/web-ratchet.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/acp.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/orchestrator.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/workflows.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/backend-contract.log": "c7dc8cfa0c24a5eee45c073861229df582c912f8252a01470fa5a3bbaace4c5e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-contract.log": "837075977bcb1b6c115c621296c75d898d5a9d4c21f4316b80fa8af2bbe05dae",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/external-contract.log": "2e7e95d82618f1ea08b0a24d61f374c3b161fb04ee47113d6baab1ebd15ac0a2",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/admission-backend-lint.log": "a27553beda4f089ee6f3ac67cf1aa879e9e34ab6bdf9dc5a92f5f3cbf65196b4",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/frontend-timings.log": "a22e9299ce6afe1ba39bd311a34a885fab1df372bbe9a1ec97a49ed0759424fe",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/web-ratchet.log": "7da08748cfb3ea1c68517a3bb45406a4f0bb6fcb2e2e0c40d5abae93dd6aa56b",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/acp.log": "7eea8036ab437d48ff63f2ccbeb8eb013b9692ad2eff92c455d76efde7629f37",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/orchestrator.log": "385229ab58d38251742efa895e8003bbb3bc0170a16a999d67951a4ddc708f09",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 9,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "d173340a62f9c866675b50a37a1d318cc22c89bed9a17e4e59dbd60ce8c11f77",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "The workflow-shaped consumer CLI passed with GitHub token/API context for backend and frontend, under full_suite false and true. The full gate passed 172 tests; backend/frontend workflow contracts passed 35/17. The cleanup blob pin and repository workflow checker passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log": "edb85d980a07d38f7c18e5016ea0de6f3857d497353b3dbc748693304ed25f42",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log": "a13a5ec05ae4a0f5af503e3371959beaf65f3d35de3c134e394aedf89291168f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log": "cf7f6c19fe59e1f0028639c3e15c2f923e9f4f5dbbdbea8232e2cd4992ab1da9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log": "1c03ea9262089ca1e8412a05335197526d21f077f789bde0157b1763660bed91",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 9,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "d173340a62f9c866675b50a37a1d318cc22c89bed9a17e4e59dbd60ce8c11f77",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "The full gate passed 172 tests. Mid-read regressions prove a newer failed producer run and a failed retry during history reads force fresh consumer execution and withhold publisher success.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/full-ci-gate.log": "edb85d980a07d38f7c18e5016ea0de6f3857d497353b3dbc748693304ed25f42"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 9,
    "revision": "21c7f23d9e3e0b6577212efb1eea6e3d75f612f5",
    "digest": "d173340a62f9c866675b50a37a1d318cc22c89bed9a17e4e59dbd60ce8c11f77",
    "resolution": "Rebased onto current main after #6330. Restored workflow consumer token/API context and read permissions lost during the rebase, restored contract assertions, added workflow-shaped backend/frontend CLI coverage, and recalculated the backend cleanup workflow blob pin.",
    "observed": "Restored workflow read scopes and step-local token/API bindings passed both suite contracts and the external-runner contract. The frontend timing, admission backend lint, workflow checker and action-pinning tests passed. Reused unchanged web ratchet, ACP shutdown and orchestrator settlement proofs from the preceding candidate; their source and test paths were not changed. Normal pre-commit and commit-message hooks passed with bypass disabled.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/external-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/admission-backend-lint.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-timings.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/commit-hooks.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/web-ratchet.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/acp.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/orchestrator.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log": "a13a5ec05ae4a0f5af503e3371959beaf65f3d35de3c134e394aedf89291168f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log": "cf7f6c19fe59e1f0028639c3e15c2f923e9f4f5dbbdbea8232e2cd4992ab1da9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/external-contract.log": "9c6fac0eeb84b78e9e5d5ffbfa38384158dd95cb4efda05be238771243073e46",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/admission-backend-lint.log": "336abc6f16851263670ed678b9a2aab5c714b33a154a17f3dae7ebfd6b61966f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-timings.log": "4bf2c408cb299f4f7e609307c841e3584cef40e6f1e2ea9685dfde61e2baa1f9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log": "1c03ea9262089ca1e8412a05335197526d21f077f789bde0157b1763660bed91",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/commit-hooks.log": "836359bab31aee97564036decb1fa36766633661ad2072b2fb76c42aacb5c6e1",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/web-ratchet.log": "7da08748cfb3ea1c68517a3bb45406a4f0bb6fcb2e2e0c40d5abae93dd6aa56b",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/acp.log": "7eea8036ab437d48ff63f2ccbeb8eb013b9692ad2eff92c455d76efde7629f37",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-20261227/orchestrator.log": "385229ab58d38251742efa895e8003bbb3bc0170a16a999d67951a4ddc708f09"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 10,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "6eb8a5d41381e6a55331cbb791f3005247b8654ace3566c143fb20bb548e2e2f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "The full CI gate suite passed 172 tests, including exact producer identity and admission evidence cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 10,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "6eb8a5d41381e6a55331cbb791f3005247b8654ace3566c143fb20bb548e2e2f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "The full CI gate suite passed 172 tests, including newer-run supersession and retry-during-read freshness checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 10,
    "revision": "56fb73be177e048b7e1798fbc201b0f493e2b029+dirty",
    "digest": "6eb8a5d41381e6a55331cbb791f3005247b8654ace3566c143fb20bb548e2e2f",
    "resolution": "Restored the wrapped Contents API readback regression and the reviewed design requirements for child revalidation, bounded lookup, fresh fallback and rollback. Reuse implementation and workflow files are unchanged.",
    "observed": "The collector passed 31 tests, including the restored wrapped Contents API readback regression. Existing backend/frontend/external workflow contracts, pinning and workflow validation receipts remain valid for unchanged files; docs and specification validation passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/external-contract.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/docs-validate.log",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/spec-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/full-ci-gate.log": "6d1a6c4b95a99ddd12448422f218897320e9dec84b3c49b4b2d7f5bd4ba19951",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/ci-evidence.log": "85a840b6447c539822ff5b202b84e27b74af5d439bb5b03ff9f59723b6076854",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/backend-contract.log": "a13a5ec05ae4a0f5af503e3371959beaf65f3d35de3c134e394aedf89291168f",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/frontend-contract.log": "cf7f6c19fe59e1f0028639c3e15c2f923e9f4f5dbbdbea8232e2cd4992ab1da9",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/external-contract.log": "9c6fac0eeb84b78e9e5d5ffbfa38384158dd95cb4efda05be238771243073e46",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/action-pinning.log": "1c03ea9262089ca1e8412a05335197526d21f077f789bde0157b1763660bed91",
      "/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/workflows.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/docs-validate.log": "68a2ce484bcb09ac01871a91b64aed498fe73c745e5dadfe963e540272934f59",
      "/root/.cache/kdev-control/runs/quick-reuse-review-repair-20261227/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-origin",
    "attempt": 11,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "f5e47532213e0db0b5a90e4cd7d5eea518cd791346321e5ea59ace7e349ba831",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "The full CI gate suite passed 172 tests. Producer identity, admission proof, and workflow-shaped token/API consumer cases remain green on the current main candidate.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log": "eb44b27b9bec1f714dc36cc19b332676c0ae25f49ccaac05779557743d717503",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log": "166f7694d618f5e9a0c932b96472c2ea1e435786e179ddfb9b9c577c9b045f44"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-latest-job",
    "attempt": 11,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "f5e47532213e0db0b5a90e4cd7d5eea518cd791346321e5ea59ace7e349ba831",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "The full CI gate suite passed 172 tests, including newer-run supersession and retry-during-read freshness checks; stale producer evidence does not authorize reuse.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/full-ci-gate-current.log": "15c2fe74cba632ddcf72cd29b1c6b31c87390ad2c71ef14aceec9bc31fd34652"
    },
    "verdict": "pass"
  },
  {
    "id": "quick-producer-inputs",
    "attempt": 11,
    "revision": "1e8d79b7952b25e94c2a69dc7a4d69dc46fc3f70",
    "digest": "f5e47532213e0db0b5a90e4cd7d5eea518cd791346321e5ea59ace7e349ba831",
    "resolution": "Refreshed against origin/main 783459cd4b526f365343ab0788e9a5434c1b4da6. Since the preceding CI proof, main changed only the ACP adapter; the current candidate restores the reviewed wrapped Contents API regression and design requirements, and the focused current-candidate checks below pass.",
    "observed": "Backend/frontend/external workflow contracts passed 35/17/8 tests, frontend timing passed 9, action pinning passed 11, workflow validation passed, and the ACP transport race batch passed with -count=20 after the main adapter change.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/external-contract-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-timings-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/action-pinning-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/workflows-current.log",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/acp-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/backend-contract-current.log": "eb44b27b9bec1f714dc36cc19b332676c0ae25f49ccaac05779557743d717503",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-contract-current.log": "166f7694d618f5e9a0c932b96472c2ea1e435786e179ddfb9b9c577c9b045f44",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/external-contract-current.log": "38d3f57e973717f5c9d1b77fab6e19f6f7c56bbbb6ae5c79b6910f4c382180d3",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/frontend-timings-current.log": "0b24f7bf5a358ff058576785c327ea8884ec1a7418183fc2f79a06df8dfb84ba",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/action-pinning-current.log": "587b5eb779cdd52c3adadbfa72305e3c0d6c0f1132e9750d5226467fe3aa1708",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/workflows-current.log": "907af58bddce536750afb0d06060b7f8ee89505c1ac28241c4f6c19132d6fd7e",
      "/root/.cache/kdev-control/runs/quick-reuse-followup-20261227/acp-race.log": "53d9bf4c5b9ac394703dc1e671c0d216a2b2e0133629f1864ce885b60c29d303"
    },
    "verdict": "pass"
  }
]
```
