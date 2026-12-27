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
      "setup": "Two active #6245 targets and protected runs, with one run or live PR snapshot changing between discovery and the final GET",
      "action": "Replay exact fake HTTP traces including successful active Backend and E2E, source reuse, a changed attempt and failed ownership read",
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
      "setup": "202 and intended terminal cancellation, a 409 completion, an accepted but delayed response, lost response, duplicate delivery, or later attempt after the final GET",
      "action": "Read the exact attempt and PR, clear writer mode and replay queued deliveries under the same PR lock",
      "expected": "Only stable matching terminal state counts as confirmed; conflicts or unknowns send no retry and the next attempt cannot become an intended target",
      "check": "Add CleanupTests.test_cleanup_writer_readback including the observed post-GET race and no retarget or retry",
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
  }
]
```
