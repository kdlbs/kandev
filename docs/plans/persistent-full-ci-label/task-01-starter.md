---
id: "01-starter"
specification_version: 1
title: Start ready runs from the trusted gate
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-CI-VERIFY-001]
acceptance_criteria: [AC-CI-VERIFY-001.6]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Start ready runs from the trusted gate

## Summary

Find a labeled PR's not-admitted run once its quick checks pass and re-run it.

## In scope

Add the read-only selection and the narrow re-run job. Accept pushed and
reopened events in the JS decision. Replace the helper's request-time cutoff
with current success. Ignore Full CI runs whose jobs were all skipped.

## Out of scope

full-ci.yml triggers, suite retries and any change to merge verdicts.

## Acceptance

- One ready candidate yields one re-run. Every uncertain state yields none.
- Only the re-run job gains actions: write and it never reads PR code.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".github/scripts/full-ci-gate.py", ".github/scripts/full-ci-gate_test.py", ".github/scripts/full-ci-admission.cjs", ".github/scripts/full-ci-admission.test.cjs", ".github/scripts/ci-gates_test.py", ".github/workflows/full-ci-gate.yml"],
  "scenarios": [
    {"id":"start-once","owner":"01-starter","ac":["AC-CI-VERIFY-001.6"],"risk":"high","cadence":"early","setup":"Labeled PR with a not-admitted run, five green checks and one running, on same-repo and fork heads","action":"Finish the last check before, during and after admission, then replay the completion and finish the re-run","expected":"Exactly one start for the live merge, none from the replay or from the re-run's own completion","check":"full-ci-gate_test.py starter ordering table with recorded API writes","surfaces":[]},
    {"id":"never-start","owner":"01-starter","ac":["AC-CI-VERIFY-001.6"],"setup":"Removed label, closed PR, moved head or merge, failed, held or missing check, active, failed or cancelled set, truncated history and an all-skipped run","action":"Evaluate selection and the re-run command for each","expected":"No write. A run already on a later attempt is left alone and API errors are visible","check":"full-ci-gate_test.py denial table and ci-gates_test.py job permission, condition and concurrency assertions","surfaces":[]}
  ]
}
```

## Verification

```bash
python3 .github/scripts/full-ci-gate_test.py
python3 .github/scripts/ci-gates_test.py
node --test .github/scripts/full-ci-admission.test.cjs
actionlint .github/workflows/full-ci-gate.yml
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
git diff --check
```

## Files likely touched

- `.github/scripts/full-ci-gate.py` and `full-ci-gate_test.py`
- `.github/scripts/full-ci-admission.cjs` and its test
- `.github/workflows/full-ci-gate.yml` and `.github/scripts/ci-gates_test.py`

## Dependencies

None.

## Risks

A check finishing during admission can be lost, or a denial can loop. Test
the time rule in both directions.

## Parallelism

sequential

## Inputs

REQ-CI-VERIFY-001, quick prerequisites and checkout design.

## Results

```json
[
  {
    "id": "start-once",
    "attempt": 1,
    "revision": "98caf844e plus the uncommitted order 01 change",
    "digest": "523272b45f15151da5f008566e66e85561f9585db18c3c6d5b357598762d7f41",
    "resolution": "nonvisual",
    "observed": "RED before the change, then 114 gate tests pass. One exact run and attempt is selected for same-repository and fork heads, before, at and after the admission start. A refused re-run selects nothing.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-gate",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-contract",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-admission",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-gate",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-contract",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-gate": "aa54880851fcfddcabca994e571d024e8627ef4ab3c88ecbd02005741d145bfc",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-contract": "39277564d03af1976ed82c6fb32aec81a5aef50c75ae10bb3dc14fd3559e504c",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-admission": "22197acab84bb5e095270b5b540d05b7bbef08677cc4b9a66d890e61619035f5",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-gate": "b9f0080b326d3010db87c3750bcaa698613db9a2d722ff3a1cbf1e85be046cb8",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-contract": "030b63f6c58a53e17e3e8db2bdee03bb46590003885ebb76ead23d160fa7872a",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-admission": "e614234cfe0d06674c0e52090cf3d4c3a17affdfd7ca64d61bed8bc6661793a2"
    },
    "verdict": "pass"
  },
  {
    "id": "never-start",
    "attempt": 1,
    "revision": "98caf844e plus the uncommitted order 01 change",
    "digest": "523272b45f15151da5f008566e66e85561f9585db18c3c6d5b357598762d7f41",
    "resolution": "nonvisual",
    "observed": "RED before the change, then the gate denial table and 17 contract tests pass. The re-run command posts once for the selected attempt, never for a later attempt, and fails visibly on API errors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-gate",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-contract",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-admission",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-gate",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-contract",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-gate": "aa54880851fcfddcabca994e571d024e8627ef4ab3c88ecbd02005741d145bfc",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-contract": "39277564d03af1976ed82c6fb32aec81a5aef50c75ae10bb3dc14fd3559e504c",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/red-admission": "22197acab84bb5e095270b5b540d05b7bbef08677cc4b9a66d890e61619035f5",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-gate": "b9f0080b326d3010db87c3750bcaa698613db9a2d722ff3a1cbf1e85be046cb8",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-contract": "030b63f6c58a53e17e3e8db2bdee03bb46590003885ebb76ead23d160fa7872a",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/green-admission": "e614234cfe0d06674c0e52090cf3d4c3a17affdfd7ca64d61bed8bc6661793a2"
    },
    "verdict": "pass"
  },
  {
    "id": "start-once",
    "attempt": 2,
    "revision": "7f4ae53f6",
    "digest": "76b33b3786f30388611f1bb81b5672c435d12efa84b5dcc96d68782b6e99731a",
    "resolution": "nonvisual",
    "observed": "114 gate tests pass again after a plan wording correction. No code changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-gate",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-contract",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-gate": "ed4d61453957ac147e10c523a507797911e448ebe5bec6832beb42f53c16f66e",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-contract": "a9cc2a0868020a36b82e646be7d52d2e4e22ac4c3f9f414079269f7725c63b56",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-admission": "396e870e2c58473d254a24184c469e660a3714b88eaac49ee88528ba9fad0add"
    },
    "verdict": "pass"
  },
  {
    "id": "never-start",
    "attempt": 2,
    "revision": "7f4ae53f6",
    "digest": "76b33b3786f30388611f1bb81b5672c435d12efa84b5dcc96d68782b6e99731a",
    "resolution": "nonvisual",
    "observed": "The gate denial table, 17 contract tests and the admission tests pass again after a plan wording correction. No code changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-gate",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-contract",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-gate": "ed4d61453957ac147e10c523a507797911e448ebe5bec6832beb42f53c16f66e",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-contract": "a9cc2a0868020a36b82e646be7d52d2e4e22ac4c3f9f414079269f7725c63b56",
      "/root/.cache/kdev-control/runs/full-ci-starter.541hGn/head-admission": "396e870e2c58473d254a24184c469e660a3714b88eaac49ee88528ba9fad0add"
    },
    "verdict": "pass"
  },
  {
    "id": "start-once",
    "attempt": 3,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "52428c16eb6f2440b304df530b378ab080a52d81bd6d971558d5aff3c4ef461b",
    "resolution": "nonvisual",
    "observed": "Rechecked after order 02 changed shared inputs: 115 gate tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2"
    },
    "verdict": "pass"
  },
  {
    "id": "never-start",
    "attempt": 3,
    "revision": "40cc9789b plus the uncommitted order 02 change",
    "digest": "52428c16eb6f2440b304df530b378ab080a52d81bd6d971558d5aff3c4ef461b",
    "resolution": "nonvisual",
    "observed": "Rechecked after order 02: the gate denial table and 20 contract tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/gate": "e4b1a6eaf9d6f275cce724a24eddc6ad87438c5200edd67d374e61af4e133119",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/contract": "cab5e4849940d7156e2fc335c7233eb8be28b8085d6fae4ad51aff3acd0518d1",
      "/root/.cache/kdev-control/runs/full-ci-caller.NJdwJI/admission": "057aab68636b737a29683c61c753e49fa28d154f1a3ab45f60d31293aab345c2"
    },
    "verdict": "pass"
  }
]
```

zizmor exits 14 on main and on this change for the same seven high findings.
A read-only run of the selection against 32 recent live heads raised no error
and selected nothing. No live re-run was made.
