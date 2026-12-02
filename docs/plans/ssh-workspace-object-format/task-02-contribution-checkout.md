---
id: "02-contribution-checkout"
title: "Prepare SSH contribution checkouts"
status: done
wave: 2
depends_on:
  - 01-managed-ssh-prepare
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-EXECUTOR-001
  - REQ-EXECUTORS-SSH-WINDOWS-001
  - REQ-TASKS-REMOTE-CONTRIBUTION-TASKS-001
acceptance_criteria:
  - AC-EXECUTORS-SSH-EXECUTOR-001.25
  - AC-EXECUTORS-SSH-EXECUTOR-001.26
  - AC-EXECUTORS-SSH-EXECUTOR-001.27
  - AC-EXECUTORS-SSH-WINDOWS-001.8
  - AC-EXECUTORS-SSH-WINDOWS-001.9
  - AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.2
system_design:
  - ../../specs/executors/system-design/ssh-executor.md
  - ../../specs/executors/system-design/ssh-windows-remote.md
  - ../../specs/tasks/system-design/remote-contribution-tasks.md
---

# Task 02 Prepare SSH contribution checkouts

## Summary

Use the same object format logic when SSH contribution preparation creates a
target checkout. Keep the provider head, upstream, and target and source
identity checks in the existing contribution path.

## In scope

- Use the Task 01 helpers in both standalone script generators. Probe the
  target base for initialization. After a failed required base or source
  fetch, report a confirmed mismatch through the managed diagnostic path.
- Run the generated script from a task directory that already has session
  files. Reuse the target and fork fixture with explicit object formats.
  Exercise the target checkout even when the profile hook leaves it uninitialized.

## Acceptance

- With a SHA-256 target and source, preparation keeps the target as `origin`,
  checks out the expected 64-digit head, and sets the source upstream.
- When a required remote has an incompatible format, preparation reports the
  mismatch before it selects a contribution head. The existing branch and
  local work remain available. Native Git output stays inside the remote process.
- Existing SHA-1 tests cover local descendant reuse, divergence handling, and
  push identity checks. An advertised source head that differs from the
  provider head still fails before checkout.

## Regression coverage

Add `TestSSHRemoteContributionObjectFormat` and
`TestSSHWindowsExecRemoteContributionObjectFormat` with real target and
source repositories. Run the fresh SHA-256 case against the unmodified
contribution script first. It fails on the target base fetch even after the
default primary script is fixed. Add a mixed-format case with a mismatched
source and an existing checkout to prove failure before branch selection.

Use the existing contribution checks for repeated preparation and local
history. Check stale provider head in the new fixture by supplying a different
expected commit. Use a no-op profile hook to reach the standalone script
through the resolver and SSH command envelope in the native Windows case.

## Verification

Run from the repository root. Run the native Windows cases on Windows or in the
Windows backend job.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^Test(SSHRemoteContribution|SSHWindows(Exec)?RemoteContribution|SSHResolvePrepareScriptUsesRemoteWorkspaceForContributionDestination|SSHExecutorResolvePrepareScriptRequiresACloneURLForContributions)' -count=1 -v)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_remote_contribution.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_contribution.go`
- `apps/backend/internal/agent/runtime/lifecycle/ssh_contribution_fixture_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_contribution_object_format_test.go`

## Dependencies

[Task 01](task-01-managed-ssh-prepare.md) supplies the probe, initialization,
and diagnostic logic.

## Risks

The checkout can use only one storage format. The target base determines it.
The source fetch and exact head check must still succeed before branch selection.

## Results

- Both standalone contribution script generators now use the shared helpers.
  A fresh target checkout probes and initializes in the target format, and
  failed target or source fetches report the same stable diagnostics. A source
  mismatch reports both formats without the fresh-task advice, which applies
  only when a retained target checkout conflicts with the target remote.
- Added `TestSSHRemoteContributionObjectFormat` and
  `TestSSHWindowsExecRemoteContributionObjectFormat`, covering a SHA-256
  target and source, a stale provider head, and an incompatible source with an
  existing checkout that must stay intact.
- The contribution fixture supports explicit target and source formats and
  seeds the `.kandev` session directory.
- Materialized contribution failures report the redacted managed diagnostic
  through prepare progress while returning the generic checkout error.
- POSIX contribution tests passed on Linux. The Windows execution cases are
  skipped here and run in the Windows backend job.
