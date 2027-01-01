---
id: "01-managed-ssh-prepare"
title: "Prepare managed SSH checkouts"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-EXECUTOR-001
  - REQ-EXECUTORS-SSH-WINDOWS-001
acceptance_criteria:
  - AC-EXECUTORS-SSH-EXECUTOR-001.25
  - AC-EXECUTORS-SSH-EXECUTOR-001.26
  - AC-EXECUTORS-SSH-EXECUTOR-001.27
  - AC-EXECUTORS-SSH-EXECUTOR-001.28
  - AC-EXECUTORS-SSH-WINDOWS-001.8
  - AC-EXECUTORS-SSH-WINDOWS-001.9
system_design:
  - ../../specs/executors/system-design/ssh-executor.md
  - ../../specs/executors/system-design/ssh-windows-remote.md
---

# Task 01 Prepare managed SSH checkouts

## Summary

Use the remote base ref to select the object format for a fresh SSH task
checkout. Apply the repair to current and recognized saved defaults on POSIX
and Windows.

## In scope

- From the task directory, query Git with
  `git ls-remote --exit-code --refs -- <remote> <full-base-ref>`. Require a
  single case-sensitive exact ref and a full hexadecimal object ID. Resolve a
  missing base branch before initialization. Treat malformed output and
  transport errors as failed queries. Repository-less tasks proceed directly
  to setup.
- Keep the format probe, initialization, and fetch diagnostics reusable within
  each shell for Task 02. Use `--object-format=sha256` for SHA-256. Scope
  `GIT_DEFAULT_HASH=sha1` to the SHA-1 init call so older Git keeps working.
- Keep origin checks, the base fetch, repository setup, and branch selection.
  When a retained checkout fetch fails, compare Git's local object format
  with the required remote ref. Report both formats when they differ.
- Recognize the exact previous default after trim and legacy refspec repair. At the
  investigation revision, the normalized SHA-256 checksum is
  `540f82645d28100fbec62a558a17b31d60caa2543a279b2cf8d6866e317c2a20`.
  The pre-#3383 stored default produces that checksum after normalization.
  Capture the old template from that revision for the upgrade regression.
- Update the SSH section of the [executor guide](../../public/executors.md)
  with host Git compatibility and fresh-task recovery for a confirmed mismatch.

## Acceptance

- POSIX and PowerShell scripts check out the requested base and task branch in
  the remote's format. Exercise both formats with the opposite Git default and
  an existing `.kandev` marker. Confirm that repository setup runs.
- A failed probe leaves a fresh directory available to retry. Match the full
  ref even if Git advertises a suffix match. A retained mismatch preserves the
  checkout, local work, and session files. Prepare progress reports a stable
  reason without echoing raw Git output or credentials.
- Empty and recognized saved defaults reach the updated built-in. A custom
  script follows the existing resolution path. A separate session that
  requires workspace reuse keeps using its existing checkout.

## Regression coverage

Add `TestSSHDefaultPrepareScriptMatchesRemoteObjectFormat` first. The
SHA-256 case initially fails during fetch because the script chose SHA-1.
Use real bare repositories and a resolved script. Extend existing reuse,
origin-conflict, and selected-checkout coverage where it already exercises
those paths. Add `TestSSHDefaultPrepareScriptReportsGitFailure` for an
absent full ref, an unavailable remote, and a retained mismatch. Use a
non-secret sentinel in failing Git output to check the progress boundary.

Replace the dynamically derived legacy fixture with the actual prior script in
`TestSSHPrepareScriptUpgradesPriorBuiltin`. Include the braced and unbraced
snapshots and a variant with a custom change. Extend
`TestSSHWindowsExecDefaultPrepare` and add
`TestSSHWindowsExecPrepareObjectFormatFailures` through the local SSH
server for `powershell` and `pwsh`.

On retry after a transient Git error, a fresh or matching checkout must remain
usable. On retry after a format mismatch, the old checkout must remain
available for recovery. The existing reuse-required directory tests cover the
separate sibling path that bypasses managed preparation.

## Verification

Run from the repository root. Run the Go selection on POSIX. Run the same
selection on native Windows or in the Windows backend job for the
`TestSSHWindowsExec` cases.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^Test(SSHDefaultPrepareScript|DefaultPrepareScript_SSH|SSHPrepareScript|RepairLegacyFetchRefspec|SSHResolvePrepareScript|SSHExecutorRunPrepareScript|SSHWindowsExec|ReuseRequiredRemoteTaskDir|EnsureReuseRequiredRemoteTaskDirExists)' -count=1 -v)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --project containers tests/ssh/launch-task.spec.ts -- --grep 'launches a session and records ssh runtime')
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/default_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_checkout_git.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_object_format_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_exec_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/testdata/ssh-prepare-pre-object-format.sh`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

Git returns exit code 2 for an absent ref. It can also return success for a
suffix match. Check the full ref and capture Git's status before a POSIX pipe
or PowerShell pipeline changes the status.

## Results

- Added shared POSIX and PowerShell object-format helpers. Fresh managed
  checkouts probe the exact base ref and initialize with the matching format;
  a successful query keeps the exact ref alongside suffix matches and reports a
  missing ref when only suffix matches exist. Retained fetch failures report a
  missing branch, an operation failure, or both incompatible formats without
  exposing raw Git output, and only a validated local format can produce the
  mismatch diagnostic.
- POSIX and Windows resolvers upgrade the recognized prior built-in default
  while preserving customized scripts. The prior template is captured in
  `testdata/ssh-prepare-pre-object-format.sh`.
- Added `TestSSHDefaultPrepareScriptMatchesRemoteObjectFormat`,
  `TestSSHDefaultPrepareScriptReportsGitFailure`, and
  `TestSSHPrepareScriptUpgradesPriorBuiltin`; extended the Windows default
  prepare case and added `TestSSHWindowsExecPrepareObjectFormatFailures`,
  `TestSSHWindowsExecObjectFormatRefMatching`, and
  `TestSSHWindowsExecLocalObjectFormatValidation`.
- POSIX tests and the full lifecycle package passed on Linux. The native
  Windows execution tests are skipped here and run in the Windows backend job,
  which remains the plan's closure gate.
- The `containers` SSH launch E2E case passed against the packaged runtime.
- Updated `docs/public/executors.md`; the public documentation and specification
  checks passed.
