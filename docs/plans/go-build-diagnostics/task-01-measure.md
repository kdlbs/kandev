---
id: "01-measure"
specification_version: 1
title: "Measure and explain Go costs"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GO-DIAGNOSTICS-001
acceptance_criteria:
  - AC-PLATFORM-GO-DIAGNOSTICS-001.1
  - AC-PLATFORM-GO-DIAGNOSTICS-001.2
  - AC-PLATFORM-GO-DIAGNOSTICS-001.3
  - AC-PLATFORM-GO-DIAGNOSTICS-001.4
system_design:
  - ../../specs/platform/system-design/go-build-diagnostics.md
---

# Task 01 · Measure and explain Go costs

## Summary

Deliver a repeatable local comparison and a short evidence-based ranking. Keep private captures separate from the sanitized baseline.

## In scope

Implement the protocol, document usage and limits, audit both static attempts and inspect compatible main writers. Record revision, selector, edit, output, cache, load and observer details for every trial.

## Out of scope

All optimization and CI policy changes. No concurrent expensive runs with sibling work.

## Acceptance

- Prove safe isolation, bounded cleanup and honest attribution before costly trials.
- Produce comparable rows for each target and scenario with explicit gaps and failed attempts.
- Explain fixture, helper and lint findings and rank B2–B5 with evidence, assumptions and next experiments.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/go-build-diagnostics.py", "scripts/go-build-diagnostics.test.py",
    "scripts/go-cache-variants.py", "scripts/verify.py",
    "TOOLING-GUIDANCE.md",
    "apps/backend/Makefile", "apps/backend/go.mod", "apps/backend/go.sum",
    "apps/backend/internal/agent/runtime/lifecycle/e2e_delivery_record_fixture_test.go",
    "apps/backend/internal/orchestrator/e2e_send_now_not_delivered_fixture_test.go",
    "apps/backend/internal/orchestrator/goleak_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/replay_fixture_evidence_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/activity_test.go",
    "apps/backend/internal/task/repository/sqlite/admitted_grade.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_posted_boundary_test.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/attachment_service_test.go",
    ".github/scripts/ci-efficiency.py", ".github/scripts/ci-dependencies.py",
    ".github/scripts/go-cache-identity.mjs", ".github/actions/cache-go/action.yml",
    ".github/workflows/backend-tests.yml",
    "docs/plans/go-build-diagnostics/baseline.md",
    "docs/plans/go-build-diagnostics/ci-evidence.json"
  ],
  "scenarios": [
    {"id":"isolation","owner":"01-measure","ac":["AC-PLATFORM-GO-DIAGNOSTICS-001.4"],"risk":"high","cadence":"early","setup":"Disposable checkout with dirty sentinel, occupied lock, cache sentinel and fake children","action":"Exercise contention, low disk, failed build, interrupt and clean retry","expected":"No unsafe start or shared mutation, owned children exit before cleanup, partial run stays distinct","check":"python3 scripts/go-build-diagnostics.test.py -k isolation","surfaces":[]},
    {"id":"attribution","owner":"01-measure","ac":["AC-PLATFORM-GO-DIAGNOSTICS-001.1","AC-PLATFORM-GO-DIAGNOSTICS-001.2","AC-PLATFORM-GO-DIAGNOSTICS-001.3"],"setup":"Synthetic overlapping tools, unbuilt consumer, ambiguous waits, missing test and two cache misses","action":"Replay trials and incomplete records","expected":"Intervals merge, unknown waits remain unknown, absent test fails, consumers stay separate and retry implies no hit","check":"python3 scripts/go-build-diagnostics.test.py","surfaces":[]},
    {"id":"go-baseline","owner":"01-measure","ac":["AC-PLATFORM-GO-DIAGNOSTICS-001.1","AC-PLATFORM-GO-DIAGNOSTICS-001.2","AC-PLATFORM-GO-DIAGNOSTICS-001.3","AC-PLATFORM-GO-DIAGNOSTICS-001.4"],"setup":"Pinned revision, verified quiet host, dependencies available and private budget","action":"Run serial matrix and compare hosted attempts","expected":"Twenty package conditions, separate fixtures, timestamp controls, helper inventory and evidence-linked priorities with gaps disclosed","check":"Run the verification block and reconcile the report with traces, test PASS names, cache keys and Actions timestamps","surfaces":[]}
  ]
}
```

## Verification

Run the early isolation test first. Highest risk is attributing queue time or unexecuted downstream work to compilation. Inject an unrelated waiter and a reverse consumer absent from the trace. Verify neither contributes to compile time or rebuild count. Keep sanitized test output, observed intervals, sentinel hashes and exit statuses.

```bash
set -eu
python3 scripts/go-build-diagnostics.test.py -k isolation
python3 scripts/go-build-diagnostics.test.py
python3 scripts/verify.py select --json
python3 scripts/go-build-diagnostics.py --revision HEAD --samples 1 --disk-budget-gib 12
gh api repos/kdlbs/kandev/actions/jobs/156955097278
gh api repos/kdlbs/kandev/actions/jobs/156996693546
```

Run the driver only after checking headroom and peer activity. One complete pass is descriptive. Repeat matched warm and edit trials with distinct edits when resources permit. Record counts and spread. Add selected package source and test paths to inputs before recording proof. Verify TestDeliveryRecordRecoveryFixture and TestSendNowNotDeliveredFixture via binary -test.list. Check the original checkout and cache sentinels after cleanup. Keep failures visible and mandatory missing trials open. For unavailable telemetry record the attempted method and reason.

Inspect both jobs' logs via gh api repos/kdlbs/kandev/actions/jobs/JOB_ID/logs with each numeric ID, privately. Match the attempt, revision and prerequisites before calculating ready delay. Check restore prefixes and eligible preceding main saves. Record missing logs separately. Retain the report, commands, run IDs and private evidence hashes. No new hosted runs or browser checks.

## Files likely touched

- scripts/go-build-diagnostics.py
- scripts/go-build-diagnostics.test.py
- TOOLING-GUIDANCE.md
- docs/plans/go-build-diagnostics/baseline.md

## Dependencies

None. Local prerequisites include the repository Go toolchain, generated inputs and sufficient temporary space.

## Risks

Observer effects, shared load, stale generated files and fixture variants can invalidate comparisons.

## Parallelism

sequential

## Inputs

Use the paired protocol and existing evidence in plan.md. Preserve the measured tree identity separately from later report edits.

## Results

Implemented and verified on 2026-12-22 at `1ee69808a05c3072e8647aee4b598b28f2c19d71` with dirty implementation inputs. The isolation checkpoint passed before the matrix. The serial driver completed one descriptive pass: all 20 package conditions passed, both fixtures built independently cold/warm and listed the intended tests, all six development binaries relinked and changed digest when only `BUILD_TIME` changed, consumer inventory was complete, and hosted static attempts/main writer checks were reconciled. Sibling host load rose after admission, so package, fixture and development trials are labelled contaminated and queue wait remains unknown with reasons; timing is descriptive only. Raw traces, logs, relative patches and partial observations remain private outside Git; only allowlisted metadata and hashes are published in `docs/plans/go-build-diagnostics/baseline.md`. Link-event grouping and development link attribution were re-derived from the retained raw observer traces without rerunning measurements and the measured tree identity is preserved separately.

```json
[
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "1ee69808a05c3072e8647aee4b598b28f2c19d71 + dirty implementation inputs",
    "digest": "5d1ea076feeced6910eb1724cb1bd8822071d041091b39316b8366fa3622c574",
    "observed": "test_isolation passed: disposable snapshot excluded dirty checkout edits, rejected escaping links and missing generated inputs, preserved local replacements; occupied lock, low disk and peer activity refused admission without starting children; mid-build budget exhaustion and disk headroom stopped owned children, retained partial evidence outside scratch and removed only owned scratch; SIGINT cancelled safely; failed run stayed distinct from clean retry; original checkout and sentinels unchanged",
    "evidence": ["docs/plans/go-build-diagnostics/evidence/01-isolation.txt"],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/01-isolation.txt": "fc3f74f9001f140b434fd9167d4b41ae602a1b8ffbcb604be3ec420c5eaff7f4"
    },
    "verdict": "pass",
    "proof_kind": "local"
  },
  {
    "id": "attribution",
    "attempt": 1,
    "revision": "1ee69808a05c3072e8647aee4b598b28f2c19d71 + dirty implementation inputs",
    "digest": "5d1ea076feeced6910eb1724cb1bd8822071d041091b39316b8366fa3622c574",
    "observed": "go-build-diagnostics.test.py passed test_intervals and test_matrix: overlapping compile intervals merged with separate link intervals and summed work; unrelated waiter ignored and host locks not timed; incomplete/missing traces unknown; absent/skipped tests failed; test-only edit kept separate from production fan-out; incomplete reverse graph unknown; retry did not establish cache benefit; synthetic 20-condition matrix, fixtures, timestamp control, CI ready delays and B2-B5 ranking with separate projections and gaps rendered without private paths",
    "evidence": ["docs/plans/go-build-diagnostics/evidence/02-attribution.txt"],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/02-attribution.txt": "ccc0dc256c14acc198818327579758ee8572fbd7ad6a32e0ebf103e0f4bddf8d"
    },
    "verdict": "pass",
    "proof_kind": "local"
  },
  {
    "id": "go-baseline",
    "attempt": 1,
    "revision": "1ee69808a05c3072e8647aee4b598b28f2c19d71 + dirty implementation inputs",
    "digest": "5d1ea076feeced6910eb1724cb1bd8822071d041091b39316b8366fa3622c574",
    "observed": "serial baseline pass on pinned revision with quiet admission: 20 package conditions (cold/warm/unchanged/production_edit/test_edit for four targets) passed with merged compile/link intervals, peak RSS scope and unknown queue-wait reasons; delivery and send-now fixtures passed independent cold/warm builds and -test.list verification; build-dev dry-run projected six helper commands and changed BUILD_TIME alone relinked 6/6 binaries with changed digests; reverse inventory complete with outside-measurement consumers unknown; both static attempts reconciled (ready delay 359s attempt 1, reused prerequisite attempt-local 82s attempt 2, both build/lint cache misses, no eligible preceding main save); contaminated labels, gaps and separate projections retained; original checkout, sentinel and owned scratch integrity passed",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/03-verify-select.txt",
      "docs/plans/go-build-diagnostics/evidence/04-go-baseline.txt",
      "docs/plans/go-build-diagnostics/evidence/05-ci-evidence.txt",
      "docs/plans/go-build-diagnostics/evidence/06-validation.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/03-verify-select.txt": "320ff0fd32b4ba343d35877c8d2031d8270f84e9cb2906112c19ef060b90d0f1",
      "docs/plans/go-build-diagnostics/evidence/04-go-baseline.txt": "cdb3175a795785db37970c9212597914a221a73ae658827d509e93fa948e6635",
      "docs/plans/go-build-diagnostics/evidence/05-ci-evidence.txt": "b877cbf9abd0cbcf825243a5a4c59818648b7747a35a5dd4ffaf854983dc093a",
      "docs/plans/go-build-diagnostics/evidence/06-validation.txt": "7e5f21a7cda2dd10c0a45f61ead5e95e7b376e73f694ffc3f14e5fb2c52e34ad"
    },
    "verdict": "pass",
    "proof_kind": "local"
  }
]
```
