---
id: "02-confirm-absence"
title: "Retire stale Local Docker executions after confirmed container loss"
status: done
wave: 2
depends_on:
  - "01-protect-attached-containers"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-002
acceptance_criteria:
  - AC-EXECUTORS-LOCAL-DOCKER-002.1
  - AC-EXECUTORS-LOCAL-DOCKER-002.2
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
---

# Task 02: Confirm absence before retiring stale execution state

## Summary

Allow stale execution cleanup to finish when the helper has disappeared
with a removed Local Docker container. Keep the existing retry and checkpoint
behavior wherever termination remains uncertain.

## In scope

- First add `TestDockerStaleProjectMCPCleanup`. Use the real Local Docker
  adapter with an HTTP test daemon. Successfully prepare project MCP through
  `newRemoteProjectMCPHelper`, close its server, and return 404 on inspection
  of the recorded container. Today `CleanupStaleExecutionBySessionID` returns
  a release error before inspection.
- In `cleanupTrackedExecution`, after releasing the client lease on MCP
  failure, restrict the exception to stale Local Docker cleanup. Inspect
  once under the current lifecycle lock with a bounded context, checking
  full ID and the configured Docker backend. Use the existing typed error
  check from `stopPolicyDockerRecord`. Never classify unrelated errors.
- On proven absence skip provider stop and continue through the existing
  checkpoint and exact execution cleanup. Exercise a failed checkpoint,
  a successful retry, repeated cleanup and rotated inventory. Check that
  a live sibling and successor remain tracked. Keep the normal helper-success
  route intact.

## Out of scope

Replacing a missing environment, volume cleanup, resetting a session, changing
terminal reclaim or suppressing all agentctl errors.

## Acceptance

1. Only a typed inspect result confirming absence permits retirement after
   helper failure. No Docker mutation or environment deletion occurs.
2. Running or stopped containers, missing identity, 403, 500, timeout and
   unavailable daemon retain the original failure and tracking. Include the
   same error text across HTTP statuses and a non-Docker control.
3. Checkpoint failure preserves retry state. Repetition and stale observations
   cannot retire a successor or damage resumable inventory.

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestDockerStaleProjectMCPCleanup$' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'Test(DockerStaleProjectMCPCleanup|Manager_CleanupStaleExecution|SilentRestoreCleanup|ProjectMCPCleanup|DockerStopInstanceStopsButPreservesContainerOnStaleCleanup|DockerAttachedLaunchRollback)' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under `apps/backend/internal/agent/runtime/lifecycle/`:

- `manager_lifecycle.go`, `executor_docker.go`
- `manager_docker_stale_cleanup_test.go` (new)

## Dependencies

[Task 01](task-01-protect-attached-containers.md) establishes the preservation
controls and recording Docker fixture.

## Risks

Helper and Docker HTTP errors can have the same message. A stopped container
can be restarted. Treat either ambiguous case as retryable. Never use a
session-derived container name to prove absence.

## Parallelism

Sequential.

## Inputs

[Requirement 002](../../specs/executors/requirements/local-docker-lifecycle.md)
and [stale cleanup design](../../specs/executors/system-design/local-docker-lifecycle.md).
See `manager_executor_policy.go`, `silent_restore_cleanup_test.go`,
`project_mcp_files_test.go` and `persistence.go`.

## Results

Implemented. `TestDockerStaleProjectMCPCleanup` covers confirmed absence,
checkpoint failure and successful retry, repeated cleanup, a live sibling and
rotated successor inventory. `TestDockerStaleCleanupKeepsContainerSharedWithLiveSibling`
proves stale cleanup returns a retryable failure before any Docker stop when
another tracked execution still uses the container, preserving both executions.
`TestDockerStaleCleanupUncertaintyRetainsFailure` covers running and stopped
containers, 403, 500, a timed-out inspection, an unavailable daemon and a
non-Docker control. All uncertainty cases return the original helper failure
with the execution still tracked and no Docker mutation.
`TestDockerStaleCleanupRejectsNonCanonicalContainerReferences` proves that
empty, name, short, truncated, oversized, non-hex and uppercase references
never reach Docker inspect. Only a canonical 64-character lowercase hex ID can
establish absence.

Verification: the regression failed on unchanged code and passes with the fix;
the full lifecycle package, lint and the Playwright pair pass as recorded in
the [plan verification results](plan.md#verification-results).
