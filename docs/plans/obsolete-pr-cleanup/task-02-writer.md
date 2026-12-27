---
id: "02-writer"
specification_version: 1
title: Deliver the gated writer and rollback
status: done
wave: 2
depends_on: ["01-select"]
finishes_after: []
plan: plan.md
requirements: [REQ-CI-PR-CLEANUP-001]
acceptance_criteria: [AC-CI-PR-CLEANUP-001.2, AC-CI-PR-CLEANUP-001.3, AC-CI-PR-CLEANUP-001.4]
system_design: [../../specs/ci/system-design/obsolete-pr-cleanup.md]
---

# Task 02. Deliver the gated writer and rollback

## Summary

Ship the exact two-workflow merged-PR scope behind an explicit operator
mode with an isolated workflow. Test normal cancellation and rollback
end to end with a local fake API.

## In scope

- Add `obsolete-pr-cleanup.yml` and a cleanup-only entry point.
  Verify the trusted close trigger, exact mode, pinned checkout,
  job permissions and redundant helper guards. Preserve separate
  observer and legacy jobs.
- Simulate final identity and attempt reads, normal cancellation, exact
  post-request readback, duplicate handling, uncertainty and no-retry
  conflicts with #6245 as mandatory positive fixture.
- Document explicit authorization/readback, publisher and starter
  isolation, queue drain and recovery. Confirm guardrails in integrated
  P0/P1 testing when both changes are available.

## Out of scope

Enabling the writer, changing repository policy or required checks, firing
any live events, mutating GitHub, and extending beyond the first two
workflow paths and final merged heads.

## Acceptance

- The fake writer sends exactly one normal cancel for each of #6245's two
  verified attempt-2 targets. Added ambiguity, scope drift or unknown
  provenance sends none for that target.
- Completion, a changed attempt, recheck failure and conflict stop or skip
  safely. A post-recheck race is visible, and the writer does not retry.
- Off, observer and invalid modes allocate no writer. Rollback isolates
  only expanded cleanup and preserves gate, draft, source and group
  coverage, starter and required resource teardown.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/workflows/obsolete-pr-cleanup.yml",
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/full-ci.yml",
    ".github/workflows/full-ci-review-signal.yml",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/frontend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/workflows/preview-env.yml",
    ".github/actions/plan-external-runners/action.yml",
    ".github/scripts/runner-plan.py",
    ".github/scripts/ci-shadow.py",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/full-ci-admission.cjs",
    ".github/scripts/full-ci-admission.test.cjs",
    "GITHUB-OPERATIONS.md"
  ],
  "scenarios": [
    {
      "id": "cleanup-writer-fence",
      "ac": ["AC-CI-PR-CLEANUP-001.2"],
      "owner": "02-writer",
      "setup": "Two active #6245 targets and protected runs, with an unaudited E2E runner allocator or one attempt changing during a definition-blob GET",
      "action": "Replay exact fake HTTP traces including successful active Backend and E2E, a changed ci-shadow.py blob, provenance-time attempt drift, a changed final identity and failed ownership read",
      "expected": "Only the immutable positive controls reach normal run cancellation with exactly the two expected IDs; uncertain targets never POST",
      "check": "Add CleanupTests.test_cleanup_writer_fence and assert the complete ordered API trace and zero writes for controls",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "cleanup-writer-readback",
      "ac": ["AC-CI-PR-CLEANUP-001.3"],
      "owner": "02-writer",
      "setup": "202 with immediate or delayed terminal cancellation, a 409 completion, lost response, an HTTP error whose body read times out, duplicate delivery, later attempt after the final GET, unavailable source metadata, or transport failure",
      "action": "Read the exact attempt and PR with at most 16 GET-only polls two seconds apart after uncertain HTTP errors, then replay any duplicate under the same PR lock",
      "expected": "Only stable matching terminal state counts as confirmed; pending expiry, drift, unavailable readback or transport uncertainty stops later writes, and no path retries POST",
      "check": "Add regressions for pending-to-terminal confirmation, bounded expiry, provenance-time attempt drift, source 404 exclusions and HTTP-error body read timeouts",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "cleanup-writer-isolation",
      "ac": ["AC-CI-PR-CLEANUP-001.4"],
      "owner": "02-writer",
      "setup": "Mixed close, reopen and synchronize, active draft, persistent request, cancellation during admission, stale-attempt completion, main push, merge group, review hold, preview teardown and release",
      "action": "Replay mode guards and job conditions, verify normal stop conditions and simulate rollback of only the new writer",
      "expected": "The original sync, starter, gate and protected workflows retain their eligibility and authority; state from an obsolete attempt proves no current coverage",
      "check": "Extend GateTests.test_cleanup_permissions and reuse cleanup burst, starter and admission tests. Re-run on the combined candidate when available",
      "surfaces": [],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Inject a newer attempt just before the final GET and require zero cancels.
Inject it just afterward to exercise the residual risk, incident readback
and rollback with no follow-up POST. Preserve terminal receipts and exact
attempt IDs. For known security linter findings compare the same base and
candidate, and require no new findings for the changed boundary.

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
node --test .github/scripts/full-ci-admission.test.cjs
python3 scripts/check-workflows.py .github/workflows/full-ci-gate.yml .github/workflows/obsolete-pr-cleanup.yml
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
git diff --check
```

## Files likely touched

- `.github/workflows/obsolete-pr-cleanup.yml`, new default-disabled workflow
- `.github/scripts/full-ci-gate.py`, cleanup-only write entry point and final checks
- `.github/scripts/full-ci-gate_test.py` and `.github/scripts/ci-gates_test.py`, cleanup contracts
- `GITHUB-OPERATIONS.md`, gated controls and recovery

## Dependencies

Order 01. No P0 landing dependency. Confirm the new path's trusted
event policy and record a separate maintainer decision before activation.
Hosted production actions are outside order completion.

## Risks

Run-ID cancellation is non-atomic. API limits may prevent confirmation,
and hosted teardown provenance may be indeterminate. Preserve an off
default, local positive fixture coverage and an independent rollback.

## Parallelism

Sequential within P1. Coordinate exact overlapping hunks with parent
when preparing combined verification.

## Results

```json
[
  {
    "id": "cleanup-writer-fence",
    "attempt": 1,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "b6e60b1008435dc16e1bbb8e0787f1fdb3e01a6fd2600d105466bec7d9318024",
    "observed": "The #6245 fixture sent one normal cancellation request for Backend run 52096526200 and E2E run 52096525990, both at attempt 2. The ordered API trace and a final PR/provenance drift case prove uncertain targets stop before POST.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "713c954305dabaee73ff9fe27d1df16cd5fe213b13f7316ad6a033e4c5570bc3",
      ".github/scripts/full-ci-gate_test.py": "1a771a13f0788737efdd92a34b231eefd94f6b7cc83fe2acda710cdfde98bfa7",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-writer-readback",
    "attempt": 1,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "b6e60b1008435dc16e1bbb8e0787f1fdb3e01a6fd2600d105466bec7d9318024",
    "observed": "All 18 cleanup regressions pass. Exact attempt readback covers confirmed cancellation, lost and delayed responses, duplicate delivery, conflict and post-recheck attempt drift; no uncertainty causes a retry or retarget.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "713c954305dabaee73ff9fe27d1df16cd5fe213b13f7316ad6a033e4c5570bc3",
      ".github/scripts/full-ci-gate_test.py": "1a771a13f0788737efdd92a34b231eefd94f6b7cc83fe2acda710cdfde98bfa7",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-writer-isolation",
    "attempt": 1,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "b6e60b1008435dc16e1bbb8e0787f1fdb3e01a6fd2600d105466bec7d9318024",
    "observed": "The full gate suite passed 132 tests, ci-gates passed 23, admission passed 43, action pinning passed 11, workflow checks and diff checks passed, and the new workflow had no zizmor findings. Whole-workflow zizmor had the same visible and high findings as base; local actionlint was unavailable. The mode remains off and rollback is scoped to the new workflow.",
    "evidence": [
      ".github/workflows/obsolete-pr-cleanup.yml",
      ".github/scripts/full-ci-gate_test.py",
      ".github/scripts/ci-gates_test.py",
      "GITHUB-OPERATIONS.md",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json"
    ],
    "sha256": {
      ".github/workflows/obsolete-pr-cleanup.yml": "241acb38d1d433dc27ff23d23debe2babff9b68811897d0bf596efb41cfae375",
      ".github/scripts/full-ci-gate_test.py": "1a771a13f0788737efdd92a34b231eefd94f6b7cc83fe2acda710cdfde98bfa7",
      ".github/scripts/ci-gates_test.py": "db9e5f9417b41ac7b184a5ffa6d1d7d9092112ff8649ccc3a55d0e4741443300",
      "GITHUB-OPERATIONS.md": "a66f578307455b772f5b0e5943d983c850797fc7ecf6e281f8f9f09dbacb8547",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591"
    },
    "verdict": "pass"
  },
  {
    "id": "cleanup-writer-fence",
    "attempt": 2,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "23fa1074cfd48bd07ab7eb552528fba15421ec8d1898ba3f4ea6a20bf3ca95de",
    "observed": "The full Full CI Gate test suite and 23 CleanupTests passed. An attempt advance during a provenance blob GET was detected by the final latest-run GET, with no POST; the trace keeps the final attempt GET immediately before the single normal cancel call.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "631a5e806dd992744e705f722d4d445a891f59908b69b880f76cc09ee32cc453",
      ".github/scripts/full-ci-gate_test.py": "f3fdbe45c141da2398749fe25f40228ddbaa5d843d324dec07511ccfa1a6e93d",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b"
    },
    "verdict": "pass",
    "resolution": "Replayed the affected checks after the review correction and refreshed the bound source, test and evidence hashes."
  },
  {
    "id": "cleanup-writer-readback",
    "attempt": 2,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "23fa1074cfd48bd07ab7eb552528fba15421ec8d1898ba3f4ea6a20bf3ca95de",
    "observed": "The 23 CleanupTests passed. Both #6245 attempt-2 targets received one normal POST, each showed one pending readback then terminal cancellation, and both were confirmed before proceeding. Bounded expiry stopped later writes; source repository and branch 404s emitted exclusion receipts; timeout and RemoteDisconnected were converted to GateError.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "631a5e806dd992744e705f722d4d445a891f59908b69b880f76cc09ee32cc453",
      ".github/scripts/full-ci-gate_test.py": "f3fdbe45c141da2398749fe25f40228ddbaa5d843d324dec07511ccfa1a6e93d",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b"
    },
    "verdict": "pass",
    "resolution": "Replayed the affected checks after the review correction and refreshed the bound source, test and evidence hashes."
  },
  {
    "id": "cleanup-writer-isolation",
    "attempt": 2,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "23fa1074cfd48bd07ab7eb552528fba15421ec8d1898ba3f4ea6a20bf3ca95de",
    "observed": "The corrected full gate and focused suites passed, plus ci-gates (23), admission (43), action pinning (11), workflow checks, docs validation and specification lint. The writer remains disabled; actionlint was unavailable locally.",
    "evidence": [
      ".github/workflows/obsolete-pr-cleanup.yml",
      ".github/scripts/full-ci-gate_test.py",
      ".github/scripts/ci-gates_test.py",
      "GITHUB-OPERATIONS.md",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      ".github/scripts/full-ci-gate.py"
    ],
    "sha256": {
      ".github/workflows/obsolete-pr-cleanup.yml": "241acb38d1d433dc27ff23d23debe2babff9b68811897d0bf596efb41cfae375",
      ".github/scripts/full-ci-gate_test.py": "f3fdbe45c141da2398749fe25f40228ddbaa5d843d324dec07511ccfa1a6e93d",
      ".github/scripts/ci-gates_test.py": "db9e5f9417b41ac7b184a5ffa6d1d7d9092112ff8649ccc3a55d0e4741443300",
      "GITHUB-OPERATIONS.md": "a66f578307455b772f5b0e5943d983c850797fc7ecf6e281f8f9f09dbacb8547",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      ".github/scripts/full-ci-gate.py": "631a5e806dd992744e705f722d4d445a891f59908b69b880f76cc09ee32cc453"
    },
    "verdict": "pass",
    "resolution": "Replayed the affected checks after the review correction and refreshed the bound source, test and evidence hashes."
  },
  {
    "id": "cleanup-writer-fence",
    "attempt": 3,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "b5aadc97bcec02f54020f83b87f8ccf79292210058291311661b9a1fb738fd82",
    "observed": "The full Full CI Gate test suite passed (137 tests), and the 23 CleanupTests passed. The exact #6245 ci-shadow.py blob f0d68e116b07f920c2d2256b1045e46c3545d587 is pinned. Attempt 3 during a provenance GET was caught by the final latest-run GET, with no POST.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "f7a7c7c2d125b3868382a03b4c069ac3eac5bdd7bb29f40e104d19c3e8c1b83e",
      ".github/scripts/full-ci-gate_test.py": "db4d53b64b337e97a9e62ea3bdb49b61cfe404b9b10b3aeeb38043385a41c7f0",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c"
    },
    "verdict": "pass",
    "resolution": "Added the audited ci-shadow.py blob to the E2E cleanup boundary, then replayed affected tests and refreshed evidence hashes."
  },
  {
    "id": "cleanup-writer-readback",
    "attempt": 3,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "b5aadc97bcec02f54020f83b87f8ccf79292210058291311661b9a1fb738fd82",
    "observed": "The 23 CleanupTests passed. Both #6245 attempt-2 targets received one normal POST, each showed one pending readback then terminal cancellation, and both were confirmed before proceeding. Bounded expiry stopped later writes; source 404s emitted exclusion receipts; transport errors were normalized; a changed runner allocator blob excluded both targets.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "f7a7c7c2d125b3868382a03b4c069ac3eac5bdd7bb29f40e104d19c3e8c1b83e",
      ".github/scripts/full-ci-gate_test.py": "db4d53b64b337e97a9e62ea3bdb49b61cfe404b9b10b3aeeb38043385a41c7f0",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c"
    },
    "verdict": "pass",
    "resolution": "Added the audited ci-shadow.py blob to the E2E cleanup boundary, then replayed affected tests and refreshed evidence hashes."
  },
  {
    "id": "cleanup-writer-isolation",
    "attempt": 3,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "b5aadc97bcec02f54020f83b87f8ccf79292210058291311661b9a1fb738fd82",
    "observed": "The corrected full gate and focused suites passed, plus ci-gates (23), admission (43), action pinning (11), workflow checks, docs validation and specification lint. The writer remains disabled; actionlint was unavailable locally. The extra ci-shadow.py pin is bound to the exact #6245 test merge.",
    "evidence": [
      ".github/workflows/obsolete-pr-cleanup.yml",
      ".github/scripts/full-ci-gate_test.py",
      ".github/scripts/ci-gates_test.py",
      "GITHUB-OPERATIONS.md",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      ".github/scripts/full-ci-gate.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json"
    ],
    "sha256": {
      ".github/workflows/obsolete-pr-cleanup.yml": "241acb38d1d433dc27ff23d23debe2babff9b68811897d0bf596efb41cfae375",
      ".github/scripts/full-ci-gate_test.py": "db4d53b64b337e97a9e62ea3bdb49b61cfe404b9b10b3aeeb38043385a41c7f0",
      ".github/scripts/ci-gates_test.py": "db9e5f9417b41ac7b184a5ffa6d1d7d9092112ff8649ccc3a55d0e4741443300",
      "GITHUB-OPERATIONS.md": "a66f578307455b772f5b0e5943d983c850797fc7ecf6e281f8f9f09dbacb8547",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      ".github/scripts/full-ci-gate.py": "f7a7c7c2d125b3868382a03b4c069ac3eac5bdd7bb29f40e104d19c3e8c1b83e",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c"
    },
    "verdict": "pass",
    "resolution": "Added the audited ci-shadow.py blob to the E2E cleanup boundary, then replayed affected tests and refreshed evidence hashes."
  },
  {
    "id": "cleanup-writer-fence",
    "attempt": 4,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "86e9b6b28a1b9fcd38f63766d70e65178974d6874b36d5cadc1b605892e7eab6",
    "observed": "The full Full CI Gate test suite passed (138 tests), and the 24 CleanupTests passed. Attempt 3 during a provenance GET was caught by the final latest-run GET, with no POST. The corrected HTTPError body-timeout path still records one request outcome after exact attempt readback.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "af4e94f76627962cf3f1dcbbabaab9e06cb0f373fc1981745efa080bd3dda87e",
      ".github/scripts/full-ci-gate_test.py": "586c712336634c8f36cf50bf98d08dcde69bee094582102fae7caef035549365",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json": "f9624b6b143e869457a2426c060110a4ce4f6244b2614dc873529921e70e069a"
    },
    "verdict": "pass",
    "resolution": "Normalized HTTPError body-read transport failures and replayed the exact-attempt readback regression."
  },
  {
    "id": "cleanup-writer-readback",
    "attempt": 4,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "86e9b6b28a1b9fcd38f63766d70e65178974d6874b36d5cadc1b605892e7eab6",
    "observed": "The 24 CleanupTests passed. Both #6245 attempt-2 targets received one normal POST, each showed one pending readback then terminal cancellation, and both were confirmed before proceeding. The fake 502 body-read timeout made one POST, read back exact attempt-2 jobs and emitted an unknown/conflict receipt with no later write.",
    "evidence": [
      ".github/scripts/full-ci-gate.py",
      ".github/scripts/full-ci-gate_test.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json"
    ],
    "sha256": {
      ".github/scripts/full-ci-gate.py": "af4e94f76627962cf3f1dcbbabaab9e06cb0f373fc1981745efa080bd3dda87e",
      ".github/scripts/full-ci-gate_test.py": "586c712336634c8f36cf50bf98d08dcde69bee094582102fae7caef035549365",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json": "f9624b6b143e869457a2426c060110a4ce4f6244b2614dc873529921e70e069a"
    },
    "verdict": "pass",
    "resolution": "Normalized HTTPError body-read transport failures and replayed the exact-attempt readback regression."
  },
  {
    "id": "cleanup-writer-isolation",
    "attempt": 4,
    "revision": "0a73c8bf962e66c107537f44cb6af7090ceceae5-dirty",
    "digest": "86e9b6b28a1b9fcd38f63766d70e65178974d6874b36d5cadc1b605892e7eab6",
    "observed": "The corrected full gate and focused suites passed (138 and 24 tests). Earlier checks for ci-gates, admission, action pins, docs/spec validation and workflow policy remain current because those inputs did not change. The writer remains disabled; actionlint was unavailable locally.",
    "evidence": [
      ".github/workflows/obsolete-pr-cleanup.yml",
      ".github/scripts/full-ci-gate_test.py",
      ".github/scripts/ci-gates_test.py",
      "GITHUB-OPERATIONS.md",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json",
      ".github/scripts/full-ci-gate.py",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json"
    ],
    "sha256": {
      ".github/workflows/obsolete-pr-cleanup.yml": "241acb38d1d433dc27ff23d23debe2babff9b68811897d0bf596efb41cfae375",
      ".github/scripts/full-ci-gate_test.py": "586c712336634c8f36cf50bf98d08dcde69bee094582102fae7caef035549365",
      ".github/scripts/ci-gates_test.py": "db9e5f9417b41ac7b184a5ffa6d1d7d9092112ff8649ccc3a55d0e4741443300",
      "GITHUB-OPERATIONS.md": "a66f578307455b772f5b0e5943d983c850797fc7ecf6e281f8f9f09dbacb8547",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer.json": "074bbf4e7cf26fb6c8d2de3ecc1b2c3ebf432838686983128260ea30620ba591",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-2.json": "0333fa92374ccc7d7340bdc26b7154078ee3db63096458a5c7cc93b5b667179b",
      ".github/scripts/full-ci-gate.py": "af4e94f76627962cf3f1dcbbabaab9e06cb0f373fc1981745efa080bd3dda87e",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-3.json": "c71aa99d26f83b97cf173209ee08ef0a71c9514116c359f1f429c7f1adc0f63c",
      "~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/task-02-writer-attempt-4.json": "f9624b6b143e869457a2426c060110a4ce4f6244b2614dc873529921e70e069a"
    },
    "verdict": "pass",
    "resolution": "Normalized HTTPError body-read transport failures and replayed the exact-attempt readback regression."
  }
]
```
