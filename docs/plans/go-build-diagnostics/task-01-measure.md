---
id: "01-measure"
specification_version: 1
title: "Measure and explain Go costs"
status: in_progress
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

Run the driver only after checking headroom and peer activity. The driver command writes to an owned private output file inside its private run directory; after verifying the report, traces and cleanup, publish it through the explicit guarded `--output docs/plans/go-build-diagnostics/baseline.md --overwrite-output` path. One complete pass is descriptive. Repeat matched warm and edit trials with distinct edits when resources permit. Record counts and spread. Add selected package source and test paths to inputs before recording proof. Verify TestDeliveryRecordRecoveryFixture and TestSendNowNotDeliveredFixture via binary -test.list. Check the original checkout and cache sentinels after cleanup. Keep failures visible and mandatory missing trials open. For unavailable telemetry record the attempted method and reason.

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

## Resume

```json
{
  "progress": "Applied focused reporting correction: max individual process RSS is 6.52 GiB (6,839,052 KiB; monitor 6,834,520 KiB also 6.52 GiB), distinct from cgroup peak 6.84 GiB, in baseline/plan/task/PR body. Original evidence 21-24 and historical caveat preserved; fresh isolation, full 10-test suite and validation pass.",
  "files": "docs/plans/go-build-diagnostics/baseline.md, task-01-measure.md, plan.md, evidence/25-27, PR #6095 body.",
  "evidence": "docs/plans/go-build-diagnostics/evidence/21-remote-sprite-pilot.txt through 27-validation-r6.txt; original private raw evidence under /root/.cache/kandev/go-build-diagnostics/remote-sprite-6095/.",
  "remaining": "Corrected full-matrix baseline remains unresolved: the 16 GB Sprite orchestrator pilot stopped safely at unsafe memory pressure during cold build before completion (MemAvailable 402 MiB, cgroup peak 6.84 GiB, max individual process RSS 6.52 GiB / 6,839,052 KiB, no OOM/swap; owned scratch removed). Full matrix was not started; historical baseline limitations remain preserved without relabelling; dedicated Sprite was released. Hosted checks for the reporting-correction push are pending.",
  "next": "Report the corrected reporting evidence and memory-pressure blocker to reviewer/parent; do not retry blindly, bypass safeguards, provision more resources, or start heavy shared-host work. If authorized with a memory-safe configuration or different resource, run the corrected private-output command and verify all required warm/fixture/variant/timestamp evidence before publication."
}
```

## Results

Original implementation attempt and review correction attempts are preserved below; correction pass 6 is appended. This focused reporting correction states the remote pilot max individual process RSS as 6.52 GiB (6,839,052 KiB; monitor 6,834,520 KiB also rounds to 6.52 GiB), distinct from the cgroup peak of 6.84 GiB, across baseline.md, plan.md, task Resume/Results and the live PR body. Original evidence files 21-24 and the historical timing caveat are preserved unchanged. The corrected full-matrix baseline remains blocked by the recorded remote Sprite unsafe-memory stop and requires a memory-safe configuration or different authorized resource; no blind retry or further provisioning was done. Fresh isolation and full 10-test suite pass; repository validation evidence is in `evidence/27-validation-r6.txt`.

```json
[
  {
    "id": "isolation",
    "attempt": 1,
    "revision": "1ee69808a05c3072e8647aee4b598b28f2c19d71 + dirty implementation inputs",
    "digest": "5d1ea076feeced6910eb1724cb1bd8822071d041091b39316b8366fa3622c574",
    "observed": "test_isolation passed: disposable snapshot excluded dirty checkout edits, rejected escaping links and missing generated inputs, preserved local replacements; occupied lock, low disk and peer activity refused admission without starting children; mid-build budget exhaustion and disk headroom stopped owned children, retained partial evidence outside scratch and removed only owned scratch; SIGINT cancelled safely; failed run stayed distinct from clean retry; original checkout and sentinels unchanged",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/01-isolation.txt"
    ],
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
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/02-attribution.txt"
    ],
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
  },
  {
    "id": "isolation",
    "attempt": 2,
    "revision": "44141ea7b21 + review correction inputs",
    "digest": "58cde38368aa6cd6b8e338c16be1f532ee4c8d0156e1dccab98e73aefd5ea44e",
    "observed": "Correction pass passed focused review regressions: output guards preserve dirty pre-existing edits and during-run changes, explicit existing output requires overwrite guard and alias rejection, absent sentinel reports unknown, boundary rechecks stop on peer/load/lock contention with partial evidence and scratch cleanup, process-group lifetime and exit timing are bounded, warm output removal/retention asserted, dual-target link identity matched or flagged unknown, fixture/race/edit reporting corrected, and development timestamp failures/missing outputs/missing traces fail without publishing or claiming zero links",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/07-isolation-r2.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/07-isolation-r2.txt": "173fa2ddda6d5baf4dd1e98d30acf6457c29b8f3261ebb80059b267c7b8c4f15"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Reopened for review corrections; focused isolation regressions added and passed."
  },
  {
    "id": "attribution",
    "attempt": 2,
    "revision": "44141ea7b21 + review correction inputs",
    "digest": "58cde38368aa6cd6b8e338c16be1f532ee4c8d0156e1dccab98e73aefd5ea44e",
    "observed": "Correction pass full suite passed 9 tests including interval attribution, matrix rendering, dev timestamp failure/unknown handling with warm same-timestamp repeat, dual-target link matching, group lifetime/timing, output integrity/sentinels, boundary contention and accurate report fields; historical warm rows remain historical and are not relabelled",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/08-attribution-r2.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/08-attribution-r2.txt": "9956d1ef91ce8c2f1343f3db61615ffd58c0385f2fce28ca2efee0d22c10e756"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Reopened for review corrections; full suite passed with focused regressions."
  },
  {
    "id": "go-baseline",
    "attempt": 2,
    "revision": "44141ea7b21 + review correction inputs",
    "digest": "58cde38368aa6cd6b8e338c16be1f532ee4c8d0156e1dccab98e73aefd5ea44e",
    "observed": "Correction pass verified reviewer probes in isolated HEAD archive and local PR documentation coverage passed (covered). Corrected full-baseline rerun was admitted only after quiet checks and stopped safely at the first boundary with shared-host contention (run 20261222T172359Z-dd6af8d1c244; no build launched, partial evidence retained, scratch removed, baseline not overwritten). Historical baseline 20261222T153743Z-95dea2fae6c3 is preserved with explicit limitations; corrected full-matrix rows remain open rather than fabricated or relabelled",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/09-go-baseline-r2.txt",
      "docs/plans/go-build-diagnostics/evidence/10-docs-coverage-r2.txt",
      "docs/plans/go-build-diagnostics/evidence/11-validation-r2.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/09-go-baseline-r2.txt": "95986ac647a68b99ce25b3c42a53f81b86f8f709a1e6b05331717d577d38dece",
      "docs/plans/go-build-diagnostics/evidence/10-docs-coverage-r2.txt": "b57c64443752e3490418bc32f588232dd49db86501ab42a2841c62ab21e37629",
      "docs/plans/go-build-diagnostics/evidence/11-validation-r2.txt": "2b6c7fb07a260d437740cd6c7c17d6cc78b31e4d259130b9d3a50d818bdd704a"
    },
    "verdict": "blocked",
    "proof_kind": "local",
    "resolution": "Corrected driver, tests, documentation heading and focused probes verified; corrected full-matrix rerun is blocked by shared-host contention and must not be started on a busy host. Historical baseline limitations are documented without relabelling."
  },
  {
    "id": "isolation",
    "attempt": 3,
    "revision": "review correction r3 + working tree inputs",
    "digest": "82a04d2c6207e95e13414f401d73e260673f85f5004aafd383538ec4ca44623f",
    "observed": "Correction pass 3 passed focused remaining-budget boundary regression: admission requires full budget plus reserve; after consumed scratch, 12 GiB free with 10 GiB remaining budget and 1 GiB reserve passes; tight remaining budget/reserve fails; check_quiet_boundary uses consumed scratch against actual filesystem while preserving reserve and load/lock gates. EOF blank lines removed; all 10 tests pass including isolation.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/12-isolation-r3.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/12-isolation-r3.txt": "db09d14a637444d6b4c1f965cff5ce2654b769a34bb38d5b0836da1dc1a765bd"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Addressed remaining-budget boundary double-counting and EOF whitespace; focused regressions passed."
  },
  {
    "id": "attribution",
    "attempt": 3,
    "revision": "review correction r3 + working tree inputs",
    "digest": "82a04d2c6207e95e13414f401d73e260673f85f5004aafd383538ec4ca44623f",
    "observed": "Correction pass 3 full suite passed 10 tests including remaining-budget boundary; all prior interval, matrix, dual-target, group-lifetime, output-integrity, boundary and timestamp regressions remain green.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/13-attribution-r3.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/13-attribution-r3.txt": "19bcc59d1ecf9d5d42a775675f9ee8618f54fca7968fb138099b4e38adf30400"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran full suite after boundary repair; 10 tests passed."
  },
  {
    "id": "go-baseline",
    "attempt": 3,
    "revision": "review correction r3 + working tree inputs",
    "digest": "82a04d2c6207e95e13414f401d73e260673f85f5004aafd383538ec4ca44623f",
    "observed": "Correction pass 3 verified remaining-budget boundary and local PR documentation coverage; corrected full-baseline rerun was not started because the host was not genuinely quiet with sufficient free disk for the configured budget plus reserve. Shared space was not cleared and checks were not bypassed. Previous safe contention abort 20261222T172359Z-dd6af8d1c244 and historical baseline limitations remain preserved without relabelled/fabricated rows.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/14-go-baseline-r3.txt",
      "docs/plans/go-build-diagnostics/evidence/15-validation-r3.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/14-go-baseline-r3.txt": "7434242e2d8b7f7dfb1fc95d0a3bfc1e98a521412c7b1f4573ec83eae06670d0",
      "docs/plans/go-build-diagnostics/evidence/15-validation-r3.txt": "ce13ca27601a44bcce80afbdf910ac6919f11fb53f42ec17027dcd8a1906a709"
    },
    "verdict": "blocked",
    "proof_kind": "local",
    "resolution": "Boundary and whitespace repairs verified; corrected full-baseline rerun remains blocked by host quiet/disk prerequisites and must not bypass checks."
  },
  {
    "id": "isolation",
    "attempt": 4,
    "revision": "review correction r4 + working tree inputs",
    "digest": "48fb6ec61deaf9e0ec8c74c29b24685a9ccd65c627b5e95af9101d5eb564f7c5",
    "observed": "Correction pass 4 passed focused isolation test after updating the baseline historical notice and task private-output verification command; full 10-test suite and repository validation passed on the updated inputs.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/17-isolation-r4.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/17-isolation-r4.txt": "6200aefbef0b3b0a86eb49cea0fa669992461e31400da703c7822b24d3b62bda"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran isolation proof after baseline/task documentation correction; isolation test passed."
  },
  {
    "id": "attribution",
    "attempt": 4,
    "revision": "review correction r4 + working tree inputs",
    "digest": "48fb6ec61deaf9e0ec8c74c29b24685a9ccd65c627b5e95af9101d5eb564f7c5",
    "observed": "Correction pass 4 full suite passed 10 tests on the updated inputs including remaining-budget boundary, attribution, dual-target, group-lifetime, output-integrity, boundary and timestamp regressions.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/18-attribution-r4.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/18-attribution-r4.txt": "bcf788541452199c46d9c948a07cdf4ab7640ac027639aa2cc9b3acbd6dbd465"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran full suite after documentation correction; 10 tests passed."
  },
  {
    "id": "go-baseline",
    "attempt": 4,
    "revision": "review correction r4 + working tree inputs",
    "digest": "48fb6ec61deaf9e0ec8c74c29b24685a9ccd65c627b5e95af9101d5eb564f7c5",
    "observed": "PR validation handoff corrected via GitHub REST PATCH on head 6238743 preserving user edits and all walkthrough/cubic/preview markers: removed stale 3-test and passing full-matrix claims, added current head, 10 passing tests, historical timing limitations, unresolved corrected baseline, three current-head safe contention stops (175841, 180609, 180925) with scratch removed, adequate disk and load/lock blocker, and reproducible private-output command. Baseline notice and task verification updated to private output. Corrected full-matrix rerun remains open; no retry was started under current contention and the bounded waiter was terminated.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/16-go-baseline-r4.txt",
      "docs/plans/go-build-diagnostics/evidence/20-pr-handoff-r4.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/16-go-baseline-r4.txt": "d6937a0e4609ab556a55b136cff76e7424f96c6de3166e5d8059b55a12a34235",
      "docs/plans/go-build-diagnostics/evidence/20-pr-handoff-r4.txt": "63196a8a7c486bcce0899793b40f3fe6153d7c18718d0fb1e58c53787d8e83d6"
    },
    "verdict": "blocked",
    "proof_kind": "local",
    "resolution": "Corrected PR validation handoff and baseline/task documentation verified; corrected full-matrix baseline remains open because shared Go locks, peer activity and host load block admission/boundaries despite adequate disk. Coordinate a genuinely quiet window without bypass or overlap."
  },
  {
    "id": "isolation",
    "attempt": 5,
    "revision": "review correction r5 + remote Sprite trial evidence inputs",
    "digest": "d51f5043cd807f1e4284dd473446c6a0efcb76b7818cfa9501a2eea12b02703c",
    "observed": "Correction pass 5 passed focused isolation test after recording the remote Sprite trial evidence and updating the historical baseline notice; full 10-test suite and repository validation passed on the updated inputs.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/22-isolation-r5.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/22-isolation-r5.txt": "be57b4e0c75d7c336c7fec8645f8bee9bcabca57c2282a407a50bba2cd7d8b30"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran isolation proof after remote Sprite trial evidence update; isolation test passed."
  },
  {
    "id": "attribution",
    "attempt": 5,
    "revision": "review correction r5 + remote Sprite trial evidence inputs",
    "digest": "d51f5043cd807f1e4284dd473446c6a0efcb76b7818cfa9501a2eea12b02703c",
    "observed": "Correction pass 5 full suite passed 10 tests on the updated inputs including remaining-budget boundary, attribution, dual-target, group-lifetime, output-integrity, boundary and timestamp regressions.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/23-attribution-r5.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/23-attribution-r5.txt": "ca71db46a222e955c44682aaa944ebb2ac5df8e18cd1b9613d9600ff0a7127ab"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran full suite after remote Sprite trial evidence update; 10 tests passed."
  },
  {
    "id": "go-baseline",
    "attempt": 5,
    "revision": "review correction r5 + remote Sprite trial evidence inputs",
    "digest": "d51f5043cd807f1e4284dd473446c6a0efcb76b7818cfa9501a2eea12b02703c",
    "observed": "Parent-endorsed remote 16 GB Sprite trial ran on dedicated Sprite kandev-go-diag-6095 (8 CPU, ~16 GB RAM, no swap, 99 GiB overlay scratch, Go 1.26.0 linux/amd64 CGO=1, clean head 372e921f74ec8586e2b2acf72a00fc0069d186bc) with effective GOFLAGS=-p=1 -trimpath -mod=readonly, GOMAXPROCS=2, GOMEMLIMIT=10GiB verified in actual subprocess environment. Orchestrator-only pilot (run 20261222T200304Z-8bf2826e9bd5) stopped safely at unsafe memory pressure during cold build: MemAvailable 402 MiB below 512 MiB monitor threshold, cgroup peak 6.84 GiB, max individual process RSS 6.52 GiB (6,839,052 KiB, distinct from cgroup peak), no OOM events, no swap, build elapsed 509.79s, exit 143, children_exited=true, owned scratch removed, partial evidence retained privately. Full matrix was not started; corrected full-matrix rows remain open and no relabelled rows produced. Dedicated Sprite destroyed after evidence pull; sanitized evidence and hashes recorded in evidence/21.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/21-remote-sprite-pilot.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/21-remote-sprite-pilot.txt": "164289bb8fb6687c8a944dfe6b69b6f2d90627b4b465e717be5eb37011cf709a"
    },
    "verdict": "blocked",
    "proof_kind": "local",
    "resolution": "Remote 16 GB Sprite pilot stopped safely on unsafe memory pressure before completion; corrected full matrix remains unresolved and requires a memory-safe configuration or different authorized resource, not a blind retry or bypass."
  },
  {
    "id": "isolation",
    "attempt": 6,
    "revision": "review correction r6 + reporting correction inputs",
    "digest": "f000d22d9b5e67b01dc3238eb87905a0711a0ed4b6acf949a4dc7f32a60909eb",
    "observed": "Correction pass 6 passed focused isolation test after correcting the remote pilot max individual process RSS reporting to 6.52 GiB (6,839,052 KiB; monitor 6,834,520 KiB also 6.52 GiB), distinct from cgroup peak 6.84 GiB, while preserving original evidence 21-24 and historical caveat.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/25-isolation-r6.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/25-isolation-r6.txt": "9148d5da13b7b8510dff3343d016f00192dc9ef6e6fc96dea41c7d15a5e05897"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran isolation proof after reporting correction; isolation test passed."
  },
  {
    "id": "attribution",
    "attempt": 6,
    "revision": "review correction r6 + reporting correction inputs",
    "digest": "f000d22d9b5e67b01dc3238eb87905a0711a0ed4b6acf949a4dc7f32a60909eb",
    "observed": "Correction pass 6 full suite passed 10 tests on the updated inputs including remaining-budget boundary, attribution, dual-target, group-lifetime, output-integrity, boundary and timestamp regressions; original evidence 21-24 and historical limitations preserved.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/26-attribution-r6.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/26-attribution-r6.txt": "979d4d16704fa9405b3100210e1f64012cfc3ad1c85132095584fac097345621"
    },
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Re-ran full suite after reporting correction; 10 tests passed."
  },
  {
    "id": "go-baseline",
    "attempt": 6,
    "revision": "review correction r6 + reporting correction inputs",
    "digest": "f000d22d9b5e67b01dc3238eb87905a0711a0ed4b6acf949a4dc7f32a60909eb",
    "observed": "Reporting correction applied in baseline.md, plan.md, task Resume/Results and live PR body: max individual process RSS is 6.52 GiB (6,839,052 KiB; monitor 6,834,520 KiB also rounds to 6.52 GiB), distinct from cgroup peak 6.84 GiB. Original evidence 21-24, historical timing caveat and no-blind-retry blocker remain preserved; corrected full baseline remains unresolved.",
    "evidence": [
      "docs/plans/go-build-diagnostics/evidence/21-remote-sprite-pilot.txt"
    ],
    "sha256": {
      "docs/plans/go-build-diagnostics/evidence/21-remote-sprite-pilot.txt": "164289bb8fb6687c8a944dfe6b69b6f2d90627b4b465e717be5eb37011cf709a"
    },
    "verdict": "blocked",
    "proof_kind": "local",
    "resolution": "Corrected the memory reporting label without altering original evidence; corrected full matrix remains blocked pending a memory-safe configuration or different authorized resource."
  }
]
```
