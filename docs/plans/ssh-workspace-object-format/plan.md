---
created: 2026-12-02
status: in_progress
requirements:
  - REQ-EXECUTORS-SSH-EXECUTOR-001
  - REQ-EXECUTORS-SSH-WINDOWS-001
  - REQ-TASKS-REMOTE-CONTRIBUTION-TASKS-001
system_design:
  - ../../specs/executors/system-design/ssh-executor.md
  - ../../specs/executors/system-design/ssh-windows-remote.md
  - ../../specs/tasks/system-design/remote-contribution-tasks.md
legacy_specs: []
---

# SSH workspace object format fix plan

## Overview

Two SSH preparation paths create a repository with the host's default Git
object format. They then fetch the target base branch. When the formats differ,
Git rejects the fetch and Kandev reports that the branch is unavailable.
[GitHub issue #5659](https://github.com/kdlbs/kandev/issues/5659)

At `1b266bc58854`, a temporary Go test ran the resolved POSIX default and the
standalone contribution script against disposable SHA-256 repositories. Both
failed with the reported message. The default left a SHA-1 repository. A
direct fetch returned `fatal: mismatched algorithms: client sha1; server sha256`.

With Git 2.47.3, `ls-remote` advertised the exact SHA-256 base ref over file and
smart HTTP transports. Initialization with that format fetched and checked out
the expected commit in a directory that already contained `.kandev` files.
The SHA-1 control also worked with a SHA-256 host default.

## Scope

The executor system owns managed SSH checkout preparation. Use the existing
[SSH requirements](../../specs/executors/requirements/ssh-executor.md) and
[object format design](../../specs/executors/system-design/ssh-executor.md#git-object-format-during-preparation).
The
[Windows requirements](../../specs/executors/requirements/ssh-windows-remote.md)
own native PowerShell execution. The
[contribution requirements](../../specs/tasks/requirements/remote-contribution-tasks.md)
own provider head verification and source routing.

The package covers the built-in primary and contribution scripts on SSH. A
retained checkout with incompatible metadata needs a fresh task workspace.

## Technical approach

1. Use the exact target base ref to select the format for in-place
   initialization. The remote already sees the approved Git credentials.
2. Recognize normalized snapshots of the previous built-in script. Select the
   current shell's built-in before placeholder resolution and branch postludes.
3. Use the same format logic in the standalone contribution scripts. The
   contribution target determines the format. Existing source identity and
   head checks govern the contribution fetch.

The design uses one extra ref query on a fresh checkout. A retained checkout
needs that query only if its fetch fails. In-place initialization keeps the
task root and its session files in place. The existing fetch keeps the full
history for the base branch and the existing remote configuration.

| Path | Git transport and format | Evidence and failure behavior |
| --- | --- | --- |
| Linux or macOS built-in | Git transport that advertises SHA-1 or SHA-256 | Real Git script tests. A confirmed mismatch reports both formats and preserves the retained checkout. |
| Windows built-in | Same format contract through PowerShell | Native SSH execution tests in the Windows backend job. Git query and fetch failures use existing prepare progress. |
| SSH contribution | Target base and verified source ref use a compatible format | Real Git target and source fixtures on POSIX and Windows. An incompatible source fetch fails before checkout. |

## Tests

| Acceptance criteria | Coverage |
| --- | --- |
| `AC-EXECUTORS-SSH-EXECUTOR-001.25`, `AC-EXECUTORS-SSH-WINDOWS-001.8` | `TestSSHDefaultPrepareScriptMatchesRemoteObjectFormat` and `TestSSHWindowsExecDefaultPrepare` cover both formats and the checkout result. |
| `AC-EXECUTORS-SSH-EXECUTOR-001.26` and `.27`, `AC-EXECUTORS-SSH-WINDOWS-001.9` | `TestSSHDefaultPrepareScriptReportsGitFailure` and `TestSSHWindowsExecPrepareObjectFormatFailures` cover retained state, absent refs, and safe progress details. |
| `AC-EXECUTORS-SSH-EXECUTOR-001.28` | `TestSSHPrepareScriptUpgradesPriorBuiltin` covers the shipped profile snapshots and custom script selection. |
| `AC-TASKS-REMOTE-CONTRIBUTION-TASKS-001.2`, `AC-EXECUTORS-SSH-EXECUTOR-001.25` through `.27` | `TestSSHRemoteContributionObjectFormat` and `TestSSHWindowsExecRemoteContributionObjectFormat` cover SHA-256 target and source setup and an incompatible source. |

The fixed SHA-256 tests must fail on the corresponding current scripts before
implementation. The temporary reproduction recorded that failure on POSIX.

## E2E tests

Run the existing `containers` project case in
`apps/web/e2e/tests/ssh/launch-task.spec.ts` for the packaged-runtime launch
control. It verifies the real SSH connection, task branch, remote workdir, and
agent completion for `AC-EXECUTORS-SSH-EXECUTOR-001.25`. The real Git script
tests supply the format-specific assertions. Native PowerShell tests exercise
the Windows SSH command envelope.

## Work orders

1. [Prepare managed SSH checkouts](task-01-managed-ssh-prepare.md)
2. [Prepare SSH contribution checkouts](task-02-contribution-checkout.md)

Run the work orders in order. The contribution scripts use the format logic
from Task 01.

## Verification results

- The temporary Go reproduction failed in both POSIX paths as expected.
- Git transport tests passed for exact SHA-256 ref discovery, SHA-256 checkout,
  and SHA-1 checkout with a SHA-256 host default.
- Four existing preparation tests passed on Linux. They cover checkout and
  setup, origin conflict, progress redaction, and Windows script generation.
- Implementation completed. The selected POSIX preparation and contribution
  tests passed, including both object formats, retained mismatches, legacy
  default upgrades, and contribution source incompatibility.
- The full lifecycle package test selection passed on Linux. The native Windows
  execution tests compile here and run in the Windows backend job.
- The `containers` SSH launch E2E case passed against the packaged runtime.
- Native Windows execution is a closure gate: the Backend Tests Windows jobs on
  this PR run the PowerShell cases, and this plan stays in progress until that
  result is recorded. The SSH system design remains draft.
- The specification catalog, specification lint, and public documentation
  checks passed after the implementation.

## Risks

- `ls-remote` can return a ref with the requested name as a suffix. Check
  the entire ref name before selecting its format.
- Git refuses to initialize an existing repository in a different format.
  Preserve the old directory and explain the need for a fresh workspace.
- Failed Git commands can include a credentialed URL. Emit stable messages
  from managed preparation and keep native output inside the remote process.
