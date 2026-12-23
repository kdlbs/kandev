---
created: 2026-12-21
status: implemented
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
legacy_specs: []
---

# Implementation Plan: Install the Sprite 1 controller with the correct owner

## Overview

Repair fresh Sprite 1 launches in one work order. The [runtime requirement](../../specs/executors/requirements/sprite-runtime.md) covers fresh installation in AC-EXECUTORS-SPRITE-RUNTIME-001.5. Follow the [transfer design](../../specs/executors/system-design/sprite-runtime.md).

## Scope

Restore root ownership and preserve the previous executable on verification failure. Exclude token settings, migration, user files, changes to retry policy and changes to the UI. Publication is deferred to the assigned PR step.

## Technical approach

On a disposable Sprite 1, the filesystem PUT accepted 54,857,890 synthetic bytes with HTTP 200 and created a mode 0600 file owned by UID 1001. The deployed promotion script moved that inode into place and exited 39. Renaming a file preserves its owner. A temporary privileged copy followed by the same verification succeeded with UID 0 and mode 0755. The original task did not retain the generation or exit code.

In executor_sprites_transfer.go, isolate controller staging in spritePromoteScript and verify the private copy before publication in spriteTransferPublishScript. Extend spriteCleanupScript to cover interrupted staging. No schema or API changes.

| Backend | Transfer and identity | Expected result | Proof |
| --- | --- | --- | --- |
| Sprite 1 | Filesystem PUT as guest, privileged installation | Verified root-owned executable | Real shell with distinct owners and provider smoke test |
| Sprite 2 | Exec streaming | Existing transfer behavior | Large upload regression |
| Unknown | No verified generation | Stop before upload | Existing backend validation |

## Tests

Run the focused shell regression first. Then run the combined lifecycle checks in the work order. CI owns broad backend tests and static checks.

## E2E tests

Repeat the disposable Sprite 1 check with the production installer and a synthetic helper. Verify executable startup and clean up only the fixture. No rendered interface changes or viewport checks.

## Work orders

- [x] [Task 01: Verify ownership before controller publication](task-01-owner.md)

## Verification results

The pre-fix regression exited 39 and replaced the old controller on owner mismatch. The focused owner, failure, cleanup, upload, retry, v2 streaming and launch classification checks now pass. On a disposable Sprite 1, the authenticated CLI replayed the production uploader’s payload, promotion command and executable probe. The synthetic controller ran once with matching digest, UID 0 and mode 0755. Teardown confirmed absence. The live task and stored token were untouched. No complete agent session was run.

Backend Static Checks flagged the test file close. The fixup checks its result and repeats focused lifecycle and disposable Sprite 1 verification.

## Risks

A guest may retain a writable handle to the upload. A separate privileged copy isolates the verified executable. Bound temporary storage to the current attempt and preserve the old executable if copying fails.

## Open questions

None.
