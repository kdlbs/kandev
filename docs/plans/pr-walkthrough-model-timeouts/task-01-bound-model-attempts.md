---
id: "01-bound-model-attempts"
title: "Bound PR walkthrough model attempts"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-PR-WALKTHROUGH-001
acceptance_criteria:
  - AC-UI-PR-WALKTHROUGH-001.13
  - AC-UI-PR-WALKTHROUGH-001.14
  - AC-UI-PR-WALKTHROUGH-001.15
  - AC-UI-PR-WALKTHROUGH-001.16
  - AC-UI-PR-WALKTHROUGH-001.17
  - AC-UI-PR-WALKTHROUGH-001.18
  - AC-UI-PR-WALKTHROUGH-001.19
system_design:
  - ../../specs/ui/system-design/pr-walkthrough.md
---

# Task 01 for bounded model attempts

## Summary

Give each model a deadline that leaves time to try another free model. Stop
and reap the old process group before the next attempt starts. Report the
model timeout separately from the total deadline.

## Scope

- Derive the model deadline from its selection time and the remaining total
  time. Reuse this deadline for the single incomplete zero-exit retry.
- Apply cancellation and the total deadline before starting any new process.
  At the model deadline, use the existing receipt and process outcome checks.
  If the model times out, retain diagnostics and start the next eligible free
  model after cleanup succeeds.
- Require the existing provider-error conditions for the Go fallback. Report
  the reason when a free-model timeout prevents that fallback.
- Align the workflow step and job timeouts with the runner's deadlines.
  Preserve the verified-output gate for the existing publication jobs.

## Scope boundaries

The [walkthrough system design](../../specs/ui/system-design/pr-walkthrough.md)
owns the portable renderer, trusted checkout, and publication contracts. This
work order owns the runner, its diagnostics, and its GitHub Actions budgets.

## Acceptance

- When the first free model keeps running without a receipt, the runner stops
  its process group at the model deadline. Then a second eligible free model
  starts with clean output state and can render a verified walkthrough.
- The total deadline and cancellation stop model rotation. Cleanup and
  verification errors are terminal. An incomplete retry uses the original
  model deadline. The Go eligibility test covers mixed timeout and provider
  error outcomes.
- The summary identifies a model timeout and the total deadline. Exhausted
  generation reports an advisory warning. Publication still requires a
  verified receipt for the exact PR head.

## Verification

Add `test_free_model_timeout_tries_next_model` to
`.github/scripts/pr-walkthrough-runner_test.py`. Give the first fake process
ongoing INFO logs and an incomplete draft. Make the second verify with the
real renderer. The regression fails on the current runner because it never
starts the second process.

Cover the mixed free timeout and quota sequence with a configured Go
credential. Verify that only the two free candidates start. Reuse the
existing Go fallback test for a recognized provider error. Extend the
shared-deadline, cleanup, and summary cases for the new timeout result.

Extend `test_generation_budgets_preparation_and_generation_time` in
`.github/scripts/pr-walkthrough-workflow-contract_test.py`. Verify that the
step allows the 22-minute run plus cleanup and verification. Verify that
the job leaves time for setup and diagnostics upload. Run the existing
advisory and trusted-workflow contract tests with it.

```bash
python3 .github/scripts/pr-walkthrough-runner_test.py PRWalkthroughRunnerTest.test_free_model_timeout_tries_next_model
python3 .github/scripts/pr-walkthrough-runner_test.py
python3 .github/scripts/pr-walkthrough-workflow-contract_test.py
python3 .github/scripts/lint-action-pinning_test.py
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files

- `.github/scripts/pr-walkthrough-runner.py`
- `.github/scripts/pr-walkthrough-runner_test.py`
- `.github/scripts/pr-walkthrough-workflow-contract_test.py`
- `.github/workflows/pr-walkthrough.yml`
- This work order and its plan for verification results

## Dependencies and risks

This work order can start independently. A later eligible Actions run on the
deployed revision supplies live provider and publication evidence. The
per-model time limit can still cut off a model that needs more than 10 minutes.

## Results

Implemented on 2026-12-02. The runner keeps one 1,320-second total deadline and
gives each selected candidate up to 600 seconds from selection, capped by the
remaining total time. A model timeout stops and reaps the process group, keeps
its diagnostics, and rotates to the next free candidate after successful
cleanup. Total-deadline and cancellation stop reasons remain terminal. A timeout
blocks the Go fallback because that fallback still requires a recognized
provider error from every free candidate. The summary reports `model_timeout`
separately from the total `deadline`.

The workflow step timeout is 23 minutes and the generation job timeout is 37
minutes. Publication still requires the verified exact-head output pair.

Review remediation: the model deadline is now checked before every launch, not
only while a process is running. If cleanup after an incomplete zero exit
crosses the model deadline, the runner does not relaunch the same model. It
uses the timeout path to rotate to the next free candidate and leaves the run's
single incomplete retry available. The existing outcome keeps its actual exit
reason and records the timeout rotation separately so the workflow summary
explains the rotation and the blocked Go fallback. A deterministic clock test
moves time past the model deadline during cleanup and asserts that the next
launch uses the alternate model. The timeout-rotation test also records a
SIGTERM-ignoring descendant and asserts its process group is stopped.

The requirement now qualifies timeout rotation with successful cleanup, matching
the runner and system design.

Verification: the new `test_free_model_timeout_tries_next_model` failed before
the runner change because the second model never started, then passed after the
change. The complete runner suite passed 52 tests. The workflow contract suite
passed 31 tests, the action-pinning suite passed 9 tests, document validation
and specification lint passed, and `git diff --check` is clean. A later eligible
Actions run supplies live provider and publication evidence.
