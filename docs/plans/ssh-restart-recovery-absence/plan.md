---
created: 2026-12-23
status: complete
requirements:
  - REQ-EXECUTORS-SSH-EXECUTOR-001
system_design:
  - ../../specs/executors/system-design/ssh-agentctl-reconciliation.md
legacy_specs: []
---

# SSH restart recovery after a proven controller absence

## Overview

In [#6098](https://github.com/kdlbs/kandev/issues/6098), SSH sessions stayed
guarded after the remote host rebooted, so messages were queued without
delivery. The launch receipt proved the old controller gone,
but recovery reported the same outcome as the weaker legacy PID check, which
does not settle SSH owners.

## Approach and risks

1. Report receipt-verified absence as the existing `recorded_resource_absent`
   outcome.
2. Accept that outcome for SSH where recovery settles the guard.
3. Keep the legacy no-match outcome non-settling. Records without a receipt
   therefore stay guarded, as before.

4. Settle an interrupted turn once the absence is proven. Startup
   reconciliation skipped it while recovery was pending, so the session would
   otherwise stay busy. Keep the guard if turn or session settlement fails.
   Reconcile the task without changing the state of a task with a working
   sibling session.

5. Count the outcome in the startup recovery summary, which otherwise reports it
   as unknown.

Explicit SSH stops use the persisted-owner path and do not change.

The change relies on the helper returning `absent` only for a changed boot or
for a dead controller with no surviving session children.

## Work orders

- [x] [Task 01: Settle receipt-verified SSH absence](task-01-settle-verified-absence.md)

## Verification results

The product test runs are recorded in the work order. These checks ran on the
final package and passed:

- `python3 scripts/plan.py validate docs/plans/ssh-restart-recovery-absence`
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `git diff --check origin/main -- docs/plans/ssh-restart-recovery-absence`
- `git status --short -- docs/plans/ssh-restart-recovery-absence` showed no
  untracked work order.
- Documentation coverage: `validateCoverage` from `.github/scripts/pr-docs.cjs`,
  run locally on the changed paths of this branch, returned `covered`.

`golangci-lint` was not run locally.

For [#6182](https://github.com/kdlbs/kandev/issues/6182), the joint restart
check also covers a changed launch receipt between startup and a deferred
probe. See the latest work order result for the isolated SSH runs.
