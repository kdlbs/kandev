---
created: 2026-12-23
status: implemented
requirements:
  - REQ-TASKS-DIRTY-WORKTREE-ARCHIVE-004
system_design:
  - ../../specs/tasks/system-design/dirty-worktree-archive.md
legacy_specs: []
---

# Remove files created after archive pins a worktree

## Overview

[Issue #6124](https://github.com/kdlbs/kandev/issues/6124) violates
[the archive requirement](../../specs/tasks/requirements/dirty-worktree-archive.md)
at AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.4. Tasks owns the archive decision.
The [manager removal design](../../specs/tasks/system-design/dirty-worktree-archive.md)
already covers script-created files and pinned deletion. Both contracts remain current.

## Scope and evidence

The manager opens the audited checkout before running the repository cleanup
script. On btrfs the reporter observed the first directory scan omit a new
top-level file. The final directory unlink returned ENOTEMPTY. The reporter
verified that rewinding restored the missing entry and the archive test passed.

At revision 4852921e10, a temporary ext4 experiment drained a directory,
added a file and read through a duplicate. The duplicate returned no names.
Seeking to zero exposed both names. This demonstrates the shared cursor.
The btrfs first-read behavior remains specific to the reported environment.

## Technical approach

In `apps/backend/internal/system/storage/workspaces/dependency_cleanup_unix.go`,
rewind the duplicate in `readUnixDependencyNames` before listing entries.
Duplication shares the open file description, including its cursor.
Keep removal relative to the audited handle as required by
AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.7. Preserve Windows behavior, archive
eligibility, branch policy, retries and UI. No path reopen or deletion retry loop.

## Tests and risks

The [work order](task-01-rewind.md) pairs a repeatable Unix cursor regression
with the existing archive job and path replacement tests. A passing first
scan on ext4 alone would miss the defect. Writes after enumeration can still
cause a legitimate retryable failure. The helper also serves dependency
cleanup, so check that replacement paths remain untouched. A delivery-only
CI follow-up stabilizes the existing standalone recovery deadline test after
the required backend suite exposed a race in its fixture setup. Renewed review
found a late-start timing gap; the fixture now holds DELETE on an explicit
release channel across the deadline and releases it after checking the guard.
A second delivery-only CI follow-up removes a transient running-state assertion
from a one-second reattachment prompt; stable completion and message-count
assertions continue to prove the follow-up prompt was accepted.
A third delivery-only E2E follow-up extends the async subagent fixture from 12
to 30 seconds. The failed CI trace showed the detached work clearing 2.6 seconds
after the foreground response, leaving a narrow window for the background-state
assertion under shard load. The completion check now allows 40 seconds for the
fixture's 30-second lifecycle to clear.

## Work orders

- [x] [Task 01: Rewind the pinned directory before enumeration](task-01-rewind.md)

## Verification results

The Unix dependency reader rewinds its duplicated directory descriptor before
enumerating, so entries created after an earlier scan are visible. The rescan
regression, both path-replacement protections, the archive cleanup job, both
standalone recovery deadline tests, and the focused durable reattachment and
async subagent E2E tests passed. The two failed hosted E2E cases were fixed from
their CI artifacts; 11 unrelated tests passed after retry. Results and private
log hashes are recorded in [Task 01](task-01-rewind.md). A release highlight
records the archive reliability fix.
