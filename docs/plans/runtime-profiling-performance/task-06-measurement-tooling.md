---
id: "06-measurement-tooling"
specification_version: 1
title: "Build explicit performance comparison tooling"
status: cancelled
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.4
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 06: Build explicit performance comparison tooling

## Summary

Cancelled at the user's request. The comparison driver, its tests and the managed E2E workload are removed from this change; copies are kept outside the repository. The text below describes the withdrawn work and is retained for history.

Deliver an opt-in short, bounded before/after comparison that reports correctness, timing, CPU, memory and observed variability without claiming unproven non-inferiority.

## In scope

Own the Python driver and deterministic tests plus a managed fixed workload. Implement the one baseline pair, five alternating comparison pairs, identity checks and hard deadlines in measurement.md. Reuse isolated build and E2E mechanisms. Keep the legacy runtime-efficiency tool and reports unchanged.

## Out of scope

Sleep/query optimizations, profiling proxy, Linux provisioning, user margin
selection, automatic benchmark execution, and granting candidate acceptance.

## Acceptance

- Baseline noise and individual paired results are reported separately; missing data, correctness failures, deadlines and busy hosts do not pass.
- Driver checks workload/source identity, alternates variants, enforces the 30-minute proposed hard cap including cleanup, and cleans up only owned processes and files.
- The real workload records completion time, backend and agentctl CPU, peak and settled memory and ordered exactly-once readback. A short run does not claim 1% non-inferiority or select a margin.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "scripts/runtime-profiling-performance.py",
    "scripts/runtime-profiling-performance.test.py",
    "scripts/runtime-profiling-performance-samples.test.mjs",
    "apps/web/e2e/tests/task/runtime-profiling-performance.spec.ts",
    "apps/web/e2e/helpers/runtime-profiling-performance.ts",
    "scripts/runtime-efficiency.py",
    "apps/web/e2e/helpers/runtime-sample.ts",
    "apps/web/e2e/helpers/runtime-efficiency.ts",
    "docs/plans/runtime-profiling-performance/measurement.md"
  ],
  "scenarios": [
    {
      "id": "06-measurement-tooling-evaluator",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.4"
      ],
      "owner": "06-measurement-tooling",
      "setup": "Deterministic equivalent, improving, worsening, noisy, missing and malformed paired measurements.",
      "action": "Report the baseline-versus-baseline pair and five candidate pairs without inferring an unselected slowdown margin.",
      "expected": "Small or inconsistent results are inconclusive; missing data and correctness failures never pass; no synthetic fixture certifies non-inferiority.",
      "check": "python3 scripts/runtime-profiling-performance.test.py",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "06-measurement-tooling-runner",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.4"
      ],
      "owner": "06-measurement-tooling",
      "setup": "Injected process runner and clock plus managed E2E configuration fixtures; unsupported macOS platform fixture.",
      "action": "Check Linux prerequisites, fixed-workload identity, pair order, hard deadlines, owned-process teardown and missing data.",
      "expected": "No silent skips, unsafe cleanup, retries or timeout extensions; simulated checks do not claim live Linux validation.",
      "check": "python3 scripts/runtime-profiling-performance.test.py; pnpm --dir apps/web exec playwright test --config=e2e/playwright.config.ts --list --project=chromium runtime-profiling-performance.spec.ts",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

After implementing the declared files, run:

```bash
python3 scripts/runtime-profiling-performance.test.py
node --test scripts/runtime-profiling-performance-samples.test.mjs
pnpm --dir apps/web exec playwright test --config=e2e/playwright.config.ts --list --project=chromium runtime-profiling-performance.spec.ts
```

The Python tests must cover injected clock, process and platform fixtures, pair ordering, missing data, deadlines and cleanup. The Node tests cover retained workload helpers; replace obsolete rate-scheduler tests where appropriate. The Playwright command verifies discovery only and must discover at least one test. Real Linux measurements and any acceptance decision remain with the consuming orders; the user has not selected a margin.

## Files likely touched

- `scripts/runtime-profiling-performance.py`
- `scripts/runtime-profiling-performance.test.py`
- `scripts/runtime-profiling-performance-samples.test.mjs`
- `apps/web/e2e/tests/task/runtime-profiling-performance.spec.ts`
- `apps/web/e2e/helpers/runtime-profiling-performance.ts`

## Dependencies

None. Can progress independently of the sleep-query change after implementation
is requested. Other orders use finishes_after for verified tooling; they own
separate real-environment acceptance.

## Risks

False confidence from one baseline pair, implicit margins, missing readback, host contention, incomplete cleanup or ignoring a deadline.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/runtime-profiling-performance.md),
[design](../../specs/platform/system-design/runtime-profiling-performance.md),
[measurement protocol](measurement.md), and declared source/test files.

## Resume

```json
{
  "progress": "Removed the superseded rate-pilot CLI and fixed-rate collector. Added tested short paired summaries, source snapshots and identity digests, bounded owned-command handling, and a discoverable fixed three-session browser workload with ordered prompt readback and Linux process sampling. The CLI now wires source preparation, bounded builds, the managed workload, paired reporting and owned-scratch cleanup; it returns inconclusive without a user-selected margin.",
  "files": "scripts/runtime-profiling-performance.py, scripts/runtime-profiling-performance.test.py, scripts/runtime-profiling-performance-samples.test.mjs, apps/web/e2e/helpers/runtime-profiling-performance.ts and this work order.",
  "evidence": "Short-run evaluator, source snapshot, bounded orchestration, host-pressure, port-selection and readback helper tests passed after recorded failing tests. On macOS, 29 Python tests passed with the live Linux process-group case skipped, and two Node helper tests passed. Playwright discovers one workload test. A correctness-only isolated managed run passed on macOS, including three sessions, ordered readback and completed checkpoints; it deliberately recorded no performance metrics. Linux capture, real process-group cleanup and an end-to-end comparison remain unverified; the Linux-only live-process test is skipped on macOS.",
  "remaining": "Verify the wired CLI, hard deadline, process cleanup and real managed workload on an authorized idle Linux host; keep partial failures and records. The sampler must identify every agentctl; peak RSS is sampled, and settled RSS is measured after a fixed two-second idle period, not proof of long-term stability. No foreground margin has been selected.",
  "next": "Prove the isolated runner cleanup and real workload before using it on a host with live work; it must never claim a passing non-inferiority verdict without sufficient evidence and an approved margin. Do not build the old rate pilot, calibration phase, multi-cell matrix or percentile collection."
}
```

## Results

Short-comparison helper and snapshot tests passed. The fixed workload passed a correctness-only isolated browser run on macOS; the sandboxed attempt could not launch Chromium, and host access was required. The integrated runner is wired but not yet proven on Linux; no live benchmark or performance acceptance is claimed.
