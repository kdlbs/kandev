---
id: "09-tuning"
specification_version: 1
title: "Evaluate retry and placement evidence"
status: pending
wave: 2
depends_on: []
finishes_after: ["10-cutover"]
plan: "plan.md"
requirements: [REQ-CI-VERIFY-004]
acceptance_criteria: [AC-CI-VERIFY-004.2, AC-CI-VERIFY-004.4]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Order 09: Retry and runner evidence

## Summary

Audit completed attempt histories and compare loaded real-PR samples. Do
not change current retry limits, fan-out, burst placement, or upgrade's
zero-retry policy during analysis.

## Acceptance

Use at least three comparable complete sets per arm, with the same coverage
and trust class. Compare eligible workload, queue time, critical path,
runner minutes, and downstream displacement. Incomplete or noncomparable
sets cannot support a change. Obtain separate authorization before any
different allocation or policy is exercised.

## Scenarios

```json
{"version":1,"inputs":[".github/scripts/ci-efficiency.py",".github/scripts/runner-plan.py","apps/web/e2e/scripts/retry-summary.ts","apps/web/e2e/scripts/plan-shards.ts"],"scenarios":[{"id":"retry-and-placement","ac":["AC-CI-VERIFY-004.2","AC-CI-VERIFY-004.4"],"owner":"09-tuning","setup":"Order 10 live evidence and at least three matched complete real-PR runs per arm","action":"Compare attempt outcomes, placement, queue and displaced runner cost without dropping selected cases","expected":"Only comparable evidence supports a proposed policy change; otherwise retain current settings","check":"Artifact attempt denominators and matched runner/job timings","verification_kind":"hosted","prerequisites":["Comparable complete real-PR samples and order 10 live evidence"],"surfaces":[]}]}
```

## Verification

```bash
python3 -B .github/scripts/ci-efficiency_test.py
python3 -B .github/scripts/runner-plan_test.py
gh run view "${RUN_ID:?matched real-PR run}" -R kdlbs/kandev --json headSha,attempt,event,jobs
gh run download "$RUN_ID" -R kdlbs/kandev -n e2e-retry-summary -D "${PRIVATE_DIR:?private evidence directory}/$RUN_ID"
```

## Resume

```json
{"progress":"Historical sample: five complete histories, 36 failed fourth attempts, no fourth-attempt rescue.","files":".github/scripts/ci-efficiency.py; .github/scripts/runner-plan.py","evidence":"Read-only historical receipt 09-retry-and-capacity-attempt-09.md.","remaining":"No comparable hosted placement arms or order 10 evidence.","next":"Keep existing policy and allocation; do not infer savings from cancelled work or zero observed rescues."}
```

## Results

The CI efficiency and runner-plan unit tests passed (8 and 11 tests).
Recent real-PR E2E history includes completed, cancelled, and authorization-
blocked runs, but it does not supply two matched placement arms. Keep the
existing policy and allocation until order 10 and the sample requirements
are met.

The [real E2E run for PR #6241](https://github.com/kdlbs/kandev/actions/runs/51936290281)
provides one current-policy sample. Its digest-verified retry summary
(`17909160698`, workflow attempt 1) reports 34 shards, 5,886 executed
tests, 15 that passed after retries, one unexpected result, and no
fourth test attempts. The workflow retried the same head, and its
second digest-verified summary (`17909342394`) retained 15 flaky results
and no unexpected result. A workflow rerun on the same head is not
a second independent sample or an alternative allocation arm.
