---
id: "01-complete-bounded-vet"
specification_version: 1
title: "Complete and bounded Vet"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-WINDOWS-VET-001
  - REQ-PLATFORM-WINDOWS-VET-002
  - REQ-PLATFORM-WINDOWS-VET-003
acceptance_criteria:
  - AC-PLATFORM-WINDOWS-VET-001.1
  - AC-PLATFORM-WINDOWS-VET-001.2
  - AC-PLATFORM-WINDOWS-VET-001.3
  - AC-PLATFORM-WINDOWS-VET-002.2
  - AC-PLATFORM-WINDOWS-VET-003.1
  - AC-PLATFORM-WINDOWS-VET-003.2
  - AC-PLATFORM-WINDOWS-VET-003.3
system_design:
  - ../../specs/platform/system-design/windows-static-verification.md
---

# Task 01: Complete and bounded Vet

## Summary

Replace the batched Windows Vet loop with one invocation that uses lighter
compiler settings, and record resource and timing evidence.

## In scope

- The `Vet` step, following the design's invocation and control flow.
- The sampler and timing scripts.
- Replacing the batching contract test with a one-invocation contract test.

## Out of scope

- Test doubles, Go version, other jobs, cache keys, and timeouts.

## Acceptance

- One `go vet` call names `./...` and keeps a failing exit status.
- A diagnostic failure leaves the Vet status unchanged.
- The hosted run analyzes every selected package within 30 minutes.

## Scenarios

```json
{"version":1,"inputs":[".github/workflows/backend-tests.yml",".github/workflows/lint-action-pinning.yml",".github/scripts/backend-tests-workflow-contract_test.py",".github/scripts/ci-windows-vet-sample.ps1",".github/scripts/ci-go-action-timings.py",".github/scripts/ci-go-action-timings_test.py","docs/plans/windows-vet-runtime/evidence.md","docs/plans/windows-vet-runtime/proof/cached-findings.txt","docs/plans/windows-vet-runtime/proof/hosted-shards.txt","docs/plans/windows-vet-runtime/proof/hosted-vet.txt","docs/plans/windows-vet-runtime/proof/orchestrator-package.txt","docs/plans/windows-vet-runtime/proof/repo-double.txt","docs/plans/windows-vet-runtime/proof/timing-summary.txt","docs/plans/windows-vet-runtime/proof/vet-contract.txt"],"scenarios":[{"id":"vet-contract","ac":["AC-PLATFORM-WINDOWS-VET-001.1","AC-PLATFORM-WINDOWS-VET-001.3","AC-PLATFORM-WINDOWS-VET-003.3"],"owner":"01-complete-bounded-vet","setup":"fake go and failing diagnostics","action":"run the extracted step for success, vet error, list error, and no packages","expected":"one whole-module vet call, original exit status, unchanged job and step names","check":"python3 .github/scripts/backend-tests-workflow-contract_test.py","surfaces":[]},{"id":"cached-findings","ac":["AC-PLATFORM-WINDOWS-VET-001.2"],"owner":"01-complete-bounded-vet","risk":"high","cadence":"early","setup":"two-package module with a printf error in the dependency and a cache filled by vetting the dependent","action":"run the step's vet flags over the whole module","expected":"the dependency finding is reported","check":"isolated GOCACHE reproduction recorded in Results","surfaces":[]},{"id":"timing-summary","ac":["AC-PLATFORM-WINDOWS-VET-003.2"],"owner":"01-complete-bounded-vet","setup":"sample action graph, including a truncated and a missing file","action":"run the summary script","expected":"slowest packages, an analyzed count only after success, or a warning with exit zero","check":"python3 .github/scripts/ci-go-action-timings_test.py","surfaces":[]},{"id":"hosted-windows-vet","ac":["AC-PLATFORM-WINDOWS-VET-002.2","AC-PLATFORM-WINDOWS-VET-003.1"],"owner":"01-complete-bounded-vet","verification_kind":"hosted","prerequisites":["open pull request with a Backend Tests run"],"setup":"PR head with this change","action":"inspect the Windows compile job","expected":"Vet passes within 30 minutes, samples and summary are present, analyzed count equals selected count","check":"gh run view of the compile job log","surfaces":[]}]}
```

## Verification

`cached-findings` is the highest risk: a passing Vet that skipped analysis.
Run it before the other checks.

```bash
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/ci-go-action-timings_test.py
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows/backend-tests.yml
git diff --check
```

For `cached-findings`, in a new empty directory with an empty `GOCACHE`, create:

- `go.mod`: `module github.com/kandev/kandev/repro`, `go 1.26`.
- `dep/dep.go`: package `dep` with `func F() { fmt.Printf("%d\n", "x") }`.
- `user/user.go`: package `user` that imports `dep` and calls `dep.F()`.

Then run these in order. The second command misses the finding. The third
reports it.

```sh
go vet -trimpath ./user
go vet -trimpath ./...
GOGC=50 go vet -trimpath -p=2 -gcflags="github.com/kandev/kandev/...=-N -l -dwarf=false" ./...
```

Add the timing test beside the other contract tests in
`.github/workflows/lint-action-pinning.yml` if that workflow lists them one by
one.

## Files likely touched

- `.github/workflows/backend-tests.yml`
- `.github/workflows/lint-action-pinning.yml`
- `.github/scripts/backend-tests-workflow-contract_test.py`
- `.github/scripts/ci-windows-vet-sample.ps1`
- `.github/scripts/ci-go-action-timings.py`
- `.github/scripts/ci-go-action-timings_test.py`

## Dependencies

None.

## Risks

- Memory margin under `-p=2` until task 02 lands.
- Scratch disk use on Windows is not yet measured.

## Parallelism

`sequential`

## Inputs

- System design sections Invocation, Cached results, and Observability.
- Existing test `test_windows_vet_checks_all_packages_in_bounded_batches`.

## Results

All scenarios passed. Review fixes changed the summary script, the sampler, and
the Vet step, so local scenarios were run again as attempt 2. Attempt 1 receipts
name the base revision, but ran on the then uncommitted tree committed as
`bbae69f521c1`.

```json
[
  {
    "id": "vet-contract",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "34 workflow contract tests passed; the new one-invocation test failed on the batched step first.",
    "digest": "c6e9002eb9f4b15830faf01619b12f4c983255f1650fe051b6ddfab73a897bfc",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/vet-contract.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/vet-contract.txt": "6427a413bbf42da8122252c297b49479a621f9ec982f06a138848f68bd45ff7b"
    }
  },
  {
    "id": "cached-findings",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "The previous flags missed a cached dependency finding; the step flags reported it.",
    "digest": "c6e9002eb9f4b15830faf01619b12f4c983255f1650fe051b6ddfab73a897bfc",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/cached-findings.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/cached-findings.txt": "a5ef6723ccdc02fe3b9ea7a6278e20c544f6cbc8dbcf6b67682785be48db989f"
    }
  },
  {
    "id": "timing-summary",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "3 summary tests passed; on a recorded whole-module graph the script counted 476 of 476 packages.",
    "digest": "c6e9002eb9f4b15830faf01619b12f4c983255f1650fe051b6ddfab73a897bfc",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/timing-summary.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/timing-summary.txt": "f3a55d4ceaa2a48474bf6df576b8fc554a02d8f6746501b81120b571b02eaf50"
    }
  },
  {
    "id": "vet-contract",
    "attempt": 2,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "34 workflow contract tests passed.",
    "digest": "07cfe4790a568425e33f7e1e2414aa13ce143d1bbc877c25eb6f374e96ef03df",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/vet-contract.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/vet-contract.txt": "5d790a910c449735d88454a3cf40ef0045ffca2e3c4bb5aef670fdb7243cca4f"
    },
    "resolution": "Rerun or restated after review fixes changed inputs."
  },
  {
    "id": "cached-findings",
    "attempt": 2,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "The previous flags missed a cached dependency finding; the step flags reported it.",
    "digest": "07cfe4790a568425e33f7e1e2414aa13ce143d1bbc877c25eb6f374e96ef03df",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/cached-findings.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/cached-findings.txt": "adf904c7c10d4e9b0605f03f237a1aea04dce3bebd0936de8734e90b1425d2e4"
    },
    "resolution": "Rerun or restated after review fixes changed inputs."
  },
  {
    "id": "timing-summary",
    "attempt": 2,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "4 summary tests passed, including no analyzed count after a failed Vet.",
    "digest": "07cfe4790a568425e33f7e1e2414aa13ce143d1bbc877c25eb6f374e96ef03df",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/timing-summary.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/timing-summary.txt": "8f9d88ede779aec28b904bd5d1601a8e9cc5b3a0e3757eb39348f93cec55d156"
    },
    "resolution": "Rerun or restated after review fixes changed inputs."
  },
  {
    "id": "hosted-windows-vet",
    "attempt": 1,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "Vet passed in 166 s (331 s without a compile cache), analyzed 476 of 476 packages, and logged samples with page file size.",
    "digest": "07cfe4790a568425e33f7e1e2414aa13ce143d1bbc877c25eb6f374e96ef03df",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/hosted-vet.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/hosted-vet.txt": "89a462720fa8f2b84191f01e35ab0cc5463d528448cd1a1875a56a120a339e85"
    },
    "proof_kind": "hosted"
  }
]
```
