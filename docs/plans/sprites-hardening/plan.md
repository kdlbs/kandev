---
created: 2027-01-01
status: draft
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-SPRITE-RUNTIME-003
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
  - ../../specs/executors/system-design/sprite-runtime.md
legacy_specs: []
---

# Implementation Plan: Sprites hardening

## Overview

New Sprites 2 environments start again, and the problems found in the review of
the Sprites integration are fixed with it. Everything ships in **one pull
request**. Task 01 comes first because it restores launches and adds the launcher
file that tasks 02 and 03 build on.

## Root cause of the failed launch

PR 6550 (`e61f91d144`) wraps the prepare script in a runner and passes the whole
text as one `bash -c` argument. Sprites 2 rejects an argument of about 8 KiB or
more, so the script never starts. The confirm command then fails because its
files do not exist, and the original error is discarded. The affected profile's
script is 4,961 bytes, and 10,533 bytes inside the runner.

## What changes

| # | Problem today | Result | Task |
| --- | --- | --- | --- |
| 1 | Long prepare scripts stop every Sprites 2 launch | Scripts run from an uploaded file | 01 |
| 2 | Tokens travel in request URLs | Values travel in the private file | 01 |
| 3 | Cleanup scripts and agent configuration are command arguments | Same file delivery | 01 |
| 4 | The Sprites account token reaches the sandbox | It stays in the backend | 02 |
| 5 | Every stopped launch says `sprite command failed` | The first safe cause is shown | 03 |
| 6 | A failed credential setup looks successful | The step shows a warning | 03 |
| 7 | A failed launch records a duration of 2 ms | The real duration is recorded | 03 |
| 8 | A create timeout can leave a billed sandbox | It is deleted by name | 04 |
| 9 | A failed cleanup is only logged | It is retried, then named in the error | 04 |
| 10 | One slow close blocks all Sprites tasks for 6 s | Closing happens outside the lock | 04 |
| 11 | The 57 MB controller is sent uncompressed | It is compressed, about 25% faster | 05 |
| 12 | Office agents cannot read their instructions | The files move to a readable folder | 05 |
| 13 | Only the first 100 sandboxes are listed | All are listed | 06 |
| 14 | Destroy all hides failures and can remove new sandboxes | Exact names, result per name | 06, 07 |
| 15 | Test only lists sandboxes | It also creates, runs and deletes one | 06, 07 |
| 16 | Destroy has no confirmation and no sign of use | Both are added | 07 |
| 17 | The list says that stopping an agent destroys its sandbox | The text is corrected | 07 |

## Evidence

Measured on three temporary Sprites 2 sandboxes on 2027-01-01, all deleted:

| Check | Result |
| --- | --- |
| Streamed argument, 8,109 bytes | Runs |
| Streamed argument, 9,009 bytes or more, on both exec routes | HTTP 400 `invalid_argv` |
| Runner command uploaded, then run from its file | Runs; a failing script returns exit 7 and is confirmed |
| 20 KB launcher that removes itself and exports a quoted value | File gone, value intact, exit 7 returned |
| File uploaded under `/root/.kandev/runtime` | The agent user gets Permission denied |
| Same file under `/usr/local/libexec/kandev/runtime` | Readable, with the existing transfer code |
| Controller upload, uncompressed | 57.2 MB in 3,243 ms |
| Controller upload, gzip fastest level | 21.3 MB in 378 ms to compress and 2,017 ms to send |
| Controller upload, gzip default level | 19.0 MB in 1,281 ms and 2,068 ms |
| Create a sandbox | 2,066 ms |

A local provider fixture shows `SPRITES_API_TOKEN` and `GH_TOKEN` in the request
URL on both generations, and `SPRITES_API_TOKEN` in the agent instance request.
Each launch-path result is one sample, not a benchmark.

## Scope

### Out of scope

- SSH, Kubernetes and Docker behavior, except the recorded duration, which is shared.
- Changes to saved scripts or to mise trust. Required steps already install the
  agent from `$HOME`, so an untrusted `mise.toml` gives a warning and the task starts.
- Removing the token from sandboxes that already received it. See Risks.
- Showing which task uses a sandbox, because another user can own it.
- Publication, which waits for the PR step.

## Technical approach

The designs own the contracts: [Private launcher files](../../specs/executors/system-design/sprite-runtime.md#private-launcher-files),
[Failed first launch](../../specs/executors/system-design/sprite-runtime.md#failed-first-launch),
[Sandbox management](../../specs/executors/system-design/sprite-runtime.md#sandbox-management)
and [Account token](../../specs/executors/system-design/sprite-runtime.md#account-token).

One new helper, `runSpriteLauncher`, uploads with the existing `writeFileWithRetry`
and executes the file. It replaces environment arguments at every call site, so
the combined and streaming command functions lose their `env` parameter. The
compiler then finds any site that was missed.

| Transport | Delivery | Evidence |
| --- | --- | --- |
| Sprites 2 | Input stream upload, then run the file | Size-limited fixture and live checks |
| Sprites 1 | Filesystem upload, then run the file | Fixture; its limit was not measured |
| SSH, Kubernetes, Docker | Unchanged | Existing tests |

## UI mocks

Source: approved HTML mock from the task workspace, used during implementation
and retained outside the repository. Before is drawn from the checked source of
`sprites-settings.tsx` and `profile-general-groups.tsx`, not from a screenshot.

| View | Shows | Criteria |
| --- | --- | --- |
| UI-01 | Sandbox list on desktop, before and after | 003.1, 003.6 |
| UI-02 | Confirmations on desktop: one, all | 003.2 |
| UI-03 | List after some deletions failed | 003.4 |
| UI-04 | Test result: before, passed, failed | 003.5 |
| UI-05 | Phone list, confirmation drawer, failure | 003.2, 003.4, 003.7 |

Required structure: the use marker is in every row; Cancel comes before Destroy;
the confirmation states the number in use; a failed row keeps its destroy action
and shows its reason below the name. Spacing and exact wording are illustrative.

Phone design: the entry point is the profile's General tab, as on desktop. The
nearest exemplar is the secret delete confirmation, which uses the shared phone
drawer. The page owns scrolling. Icon actions have a 44 px target with a smaller
visible face.

## Tests

| Criteria | Evidence |
| --- | --- |
| Recovery 001.1, 001.8; runtime 001.9 | `prepare_output_test.go`, `script_runner_test.go`, `executor_sprites_transport_test.go` |
| Runtime 001.8 | `executor_sprites_remote_test.go` |
| Recovery 001.2, 002.3, 002.4, 002.9; runtime 001.11 | `prepare_output_test.go`, `manager_launch_prepare_events_test.go` |
| Runtime 001.10 | `executor_sprites_lifecycle_test.go` |
| Runtime 001.1, 001.5, 001.12 | `executor_sprites_transport_test.go`, `skill/deployer_test.go`, Office service tests |
| Runtime 003.1, 003.3 to 003.5 | `internal/sprites/handlers_test.go`, `sprites-settings.test.tsx` |

## E2E tests

One shared browser flow covers list, confirm, partial failure, retry and token
test on desktop and phone (runtime 003.1, 003.2, 003.4 to 003.7). It mocks the
Sprites routes, as `sprite-resources-flow.ts` does, because the browser suite
cannot reach the provider. Live tests cover the provider side.

## Work orders

- [x] [Task 01: Deliver Sprites commands as private files](task-01-deliver-as-file.md)
- [x] [Task 02: Keep the account token out of the sandbox](task-02-account-token.md)
- [x] [Task 03: Report setup results correctly](task-03-report-setup-results.md)
- [x] [Task 04: Clean up after a failed first launch](task-04-failed-launch-cleanup.md)
- [x] [Task 05: Fix and speed up managed uploads](task-05-managed-uploads.md)
- [x] [Task 06: Make the sandbox API safe](task-06-sandbox-api.md)
- [x] [Task 07: Update the sandbox settings](task-07-sandbox-settings.md)

Order: 01, 02, 03, 04, 05, 06, 07. Only 02 and 03 need 01, and 07 needs 06. The
others share files, so one session does them in sequence.

## Verification results

- Task 01 local fixture checks passed, including the 20 KB production prepare path. Its live Sprites 2 scenario has not run and remains a Review gate under the user-approved deferral.
- Task 02 token isolation and process environment stripping checks passed. It depends on Task 01 implementation completion, not the later live Review check.
- Task 03 failure-cause, unconfirmed-stop, credential-warning and duration checks passed in 202.111s with the documented 300-second timeout. It depends on Task 01 implementation completion, not the later live Review check.
- Task 04 exact-name cleanup and race checks passed on current inputs.
- Task 05 now shares `SpritesRuntimeBase` through `internal/common/instructionrefs`; uploads use `/usr/local/libexec` as the allowed root and keep the full runtime destination. Compressed transfer integrity and Office/deployer checks passed. Its live managed-upload scenario has not run and remains a Review gate under the user-approved deferral.
- Task 06 listing, launch-in-progress use state, destroy and token-test checks passed on current inputs.
- Task 07 focused UI tests, typecheck, locale checks and desktop/phone E2E passed. Existing desktop and phone captures were rechecked against the approved mocks.
- Formatting, changed-file Go lint, web lint, `git diff --check` and all applicable pre-commit hooks passed. See `implementation-quick-checks-current.md` and the order receipts for current evidence.

A PR may be opened with the live-check gap stated plainly. Review must not pass and the PR must not merge until both live scenarios print an explicit PASS.

## Risks

- **Tokens already exposed.** Sandboxes created earlier received the Sprites
  token. Users should replace it. The release highlight and the public
  documentation say so.
- **Scripts that use the token.** A prepare script that calls the Sprites API with
  `SPRITES_API_TOKEN` stops working. This is intended. The documentation covers it.
- **Extra time per launch.** Each launcher adds one short upload. It took about
  half a second in the experiment. The faster controller upload offsets most of it.
- **Token test.** It now creates a real sandbox for about 3 seconds.
- **Size of the pull request.** It crosses several areas. One commit per task
  keeps it reviewable.
- The provider's argument limit is undocumented here and can change. The fix does
  not depend on its value.
