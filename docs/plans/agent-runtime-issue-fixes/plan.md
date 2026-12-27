---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/session-authentication-recovery.md
legacy_specs: []
---

# Agent runtime issue fixes

## Overview

Repair two paths that leave background work running and one noisy ACP notification.
Follow issue order for review. Each correction can ship independently.

## Scope

Agents owns provider evidence and workload lifecycle. Existing desktop and phone
views consume the corrected states. No rendering, permission policy, SDK upgrade,
schema change, historical backfill or new provider support is planned.

## Technical approach

Read-only traces at `7a331d2f9594` identified the following paths. The reports
supply reproduction examples. The work orders record the executable regressions.

### [#6253](https://github.com/kdlbs/kandev/issues/6253) Fail denied background launches

The input recognizer stamps detached work before permission is known. A failed patch maps to error but leaves Ended false. The detached branch in buildObservationFromNormalized therefore keeps the job running.

In acpv2/tools.go, handle the explicit failed launch in setToolEvent after shell normalization and before recordToolPayload. Require the recognized detached Claude shell and preserve its identity and capabilities. Keep numeric exit handling intact. Use the existing normalized observation path.

### [#6204](https://github.com/kdlbs/kandev/issues/6204) Settle work after verified idle release

When cleanup returns (false, nil), releaseIdleRuntime repairs a dead row and returns before noteIdleRuntimeReleased. The tracked branch reaches settlement.

In reconcile_liveness.go expose an applied boolean from the existing repair logic while preserving the error-only wrapper for other callers. Only a committed RepairExecutorRunningDeadIfCurrent qualifies for the skipped-cleanup path. Keep missing, rotated and pending recovery outcomes distinct from success. Reuse noteIdleRuntimeReleased under the held lock and retain the final process probe and tracked path.

### [#6203](https://github.com/kdlbs/kandev/issues/6203) Ignore advisory ACP v2 auth notifications

The v2 dispatcher at SDK revision 6e5770a2bfe2 falls through to NewMethodNotFound for auth/status_update. Strict logging hides the method. The v1 extension allowlist has no effect in this dispatcher.

In update_order.go let gateLine return a consume decision alongside its error. Reuse its bounded decode. Consume only a JSON-RPC 2.0 auth/status_update notification with no request ID and no result or error. Continue the Read loop preserving pending EOF or other errors. Adapt direct gateLine tests. Keep strict SDK handling for all other frames.

## Compatibility and tests

| Boundary | Positive case | Control |
| --- | --- | --- |
| Claude ACP v2 Bash | Explicit failed detached launch | Completed launch stays active |
| Runtime cleanup across providers | Dead local owner and matching repair | Unknown or rotated owner stays protected |
| ACP v2 peers | Exact auth advisory | Requests and other methods retain SDK dispatch |

- [AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4](../../specs/agents/requirements/claude-background-jobs.md) uses `TestWireFailedBackgroundLaunch` in `agentctl/server/adapter/transport/acpv2/background_launch_failed_test.go`. Inferring failure from output text or generic tool completion could retire a live sibling.
- [AC-AGENTS-BACKGROUND-WORK-010.1](../../specs/agents/requirements/background-work.md) uses `TestIdleReclaimSettlesOpenBackgroundWork` in `orchestrator/background_work_settlement_paths_test.go`. A nil repair error can mean a skipped compare-and-set. Treating that as release can close work owned by a successor.
- [AC-AGENTS-SESSION-AUTHENTICATION-001.5](../../specs/agents/requirements/session-authentication-recovery.md) uses `TestWireAuthStatusAdvisory` in `agentctl/server/adapter/transport/acpv2/update_order_test.go`. A broad filter could hide real authentication failures or stall later permission requests.

## Work orders

- [x] [Task 01 - Fail denied background launches](task-01-failed-launch.md)
- [x] [Task 02 - Settle work after verified idle release](task-02-idle-reclaim.md)
- [x] [Task 03 - Ignore advisory ACP v2 auth notifications](task-03-auth-advisory.md)

## Verification results

The focused commands in all three orders passed after reproducing the failures.
Wire fixtures exercised denied and successful launches, notification ordering
and request errors. SQLite readback and event recording verified settlement,
replay and successor protection. These backend changes have no layout changes.

Additional local checks passed on the same candidate.

```bash
make -C apps/backend build-agentctl build-kandev
(cd apps/backend && go test -trimpath -race -count=1 -run 'Test(Wire.*(Background|AuthStatus|Ordering)|AuthStatus|UpdateOrdering|IdleReclaim|ReclaimIdleSession|RepairDeadRowLiveness|RemotePendingReclaim|FailedBackgroundLaunch|ClaudeBackgroundTerminalProjection|StartupSettlement)' ./internal/agentctl/server/adapter/transport/acpv2 ./internal/orchestrator)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The three work-order commands passed again against the updated base after PR review.
The idle reclaim order also verified retry after a transient database write failure
and checked that a retry leaves a successor execution’s jobs open.

## Risks

The main risk is ending live jobs. Exercise mixed workloads and ownership
changes before accepting settlement. The auth fix addresses only the identified
notification and cannot account for every generic SDK error.
