---
created: 2026-12-28
status: implemented
requirements:
  - REQ-PLATFORM-SQLITE-SNAPSHOT-001
  - REQ-PLATFORM-STARTUP-LIFECYCLE-001
system_design:
  - ../../specs/platform/system-design/sqlite-snapshot-copy.md
legacy_specs: []
---

# Implementation Plan: Faster upgrade backups

## Overview

Cut upgrade restarts on large SQLite databases without adding work after readiness.
First make a new backup cheaper to verify. Then reuse a backup less than 24 hours old.
Verification comes first because reuse relies on its published result.

## Scope

### In scope

- Compare an upgrade backup with its source instead of running integrity_check.
- Reuse the last verified upgrade backup for 24 hours.
- Preserve short upgrade filenames and shared two-file rotation for upgrade
  and pre-reset backups; maintenance snapshots use their own retention prefix.
  Keep the Backups page action column reachable at desktop and phone widths.
- Update the operations guide with the new rollback tradeoff.

### Out of scope

- Manual, maintenance, repair and legacy-adoption backup creation.
- Creating pre-reset snapshots; existing pre-reset files participate in upgrade
  rotation.
- A setting for the window, database size reduction and PostgreSQL.
- Any verification after readiness.

Publication is deferred to the assigned PR step.

## Decisions

- **2026-12-28, Review correction (authority: task owner's Review instruction
  and direct review message):** For AC .001.6 and `reuse-recent`, preserve the
  user-approved 24-hour time-only reuse behavior. The previous PR wording
  implied reuse required an unchanged live database; the corrected wording says
  that a snapshot can be nearly 24 hours old at upgrade and restoring it later
  discards all writes since creation, including post-upgrade work. Repeat reuse
  tests and public changelog/docs validation.
- **2026-12-28, Review correction (authority: task owner's Review instruction
  and CodeRabbit comment 5074581631; superseded by the following correction):**
  The first review response proposed per-database automatic filenames and
  rotation to protect a selected receipt from another database's pruning. The
  next reviewer run showed that this stranded older backups and widened the
  Backups table enough to move actions off-screen. Keep the receipt's database
  identity, but use the shared rotation and short filenames below; if rotation
  removes a selected file, its receipt becomes ineligible and the next upgrade
  creates a new verified snapshot. Factory Reset still clears its receipt
  before dropping user tables.
- **2026-12-28, Review correction (authority: task owner's Review correction
  instruction and reviewer recheck of PR #6363):** For AC .001.6 and
  `reuse-shared-directory`, restore the short `kandev-<version>-<timestamp>.db`
  names and shared newest-two rotation for upgrade and pre-reset snapshots.
  Existing old-name and pre-reset files must remain eligible for pruning, while
  maintenance backups keep their separate prefix and retention. Keep the
  receipt's database identity; if another database's rotation removes its
  selected file, its next upgrade creates a new verified backup. The previous
  per-database names stranded old copies and widened the Backups table beyond
  the visible action area. Add an exact retention regression and desktop/phone
  Backups action geometry coverage. Repeat persistence, maintenance, i18n,
  public-doc and specification validation.

## Technical approach

Task 01 adds `persistence/snapshot_compare.go` with the checkpoint, the block
comparison and its two exemptions. `createPreMigrationBackup` in `provider.go` calls
it. `db.Pool` owns the raw source handle and closes it after both connection pools,
including the direct close path used by Restore.

Task 02 adds `persistence/backup_reuse.go` with a database-identified receipt and
eligibility check. `provideSQLite` consults it after `shouldBackup`. It reuses
`writeKey` and `readKey`, then checks published backups with
`inspectSQLiteBackupCandidateLightweight`, which uses an immutable read-only
connection and leaves the backups directory unchanged. Receipts stay tied to one
database while short automatic upgrade names use shared newest-two rotation with
pre-reset snapshots; maintenance retention matches its own prefix. Factory Reset
clears the receipt before table drops. No table, setting or dependency is added.

## Tests

| Criterion | Evidence in `apps/backend/internal/persistence` |
| --- | --- |
| .001.5 | `snapshot_compare_test.go`: `TestCompareSQLiteCopy`, `TestPreMigrationBackupComparison` |
| .001.6 | `backup_reuse_test.go`: recent reuse, retry, ineligible receipts and legacy upgrade/pre-reset rotation; `snapshot_test.go`: shared rotation keeps maintenance retention separate; `reset_test.go`: reset removes the receipt before dropping user tables; managed desktop and phone E2E verify Backups action geometry and phone hit targets |
| .001.3, .001.4, STARTUP-LIFECYCLE-001.7 | Existing `upgrade_test.go`, `snapshot_copy_test.go` and `snapshot_version_test.go` |

Provider tests with real temporary databases are the end-to-end evidence. The
Backups page copy is localized to describe time-based reuse and shared retention;
its table markup is unchanged. Desktop and phone E2E keep generated short names
from pushing the action column out of the visible table area.

## Work orders

- [x] [Task 01: Verify upgrade backups by comparison](task-01-compare-backup.md)
- [x] [Task 02: Reuse a recent upgrade backup](task-02-reuse-backup.md)

## Verification results

### PR #6363 session continuity checks

The rebased branch and main shared 22 failing browser cases. All 22 passed
locally with retries disabled after the corrections. A separate hosted shard
timed out without a usable log. Hosted verification is still required.

- Recovery and restart. Desktop and phone checks covered read-only resume,
  delivery cleanup, failed loads and provider-restored settings. Remote Docker
  resumed the same workspace after stopping the agent and restarting.
- Ownership and duplicate dispatch. The load-only workflow completed Plan,
  Implement and Review from their own turns. Send Now released a held prompt.
  The resumed-turn start check delivered the direct message once.
- Concurrent work. The nested OpenCode child stayed active after its parent
  finished and after reload. The load-only workflow kept earlier work alive.
- Entry paths. The browser checks exercised direct input, automated step
  prompts and recovery through the real backend. No queue schema changed.

The next hosted run passed the earlier failures but missed the Copilot
interruption notice on desktop and phone. Both failed locally before selecting
load-only replay in the shared fixture and passed afterward with retries off.
The workflow PR chooser timed out once in CI, passed on retry and passed twice
locally without changes. Run these checks from `apps/web`:

```bash
pnpm e2e:run --host tests/chat/copilot-interrupted-tool-notice.spec.ts:15 tests/workflow/workflow-completion.spec.ts:17 -- --retries=0
pnpm e2e:run --host --project mobile-chrome tests/chat/mobile-copilot-interrupted-tool-notice.spec.ts:66 -- --retries=0
```

Focused Go checks from `apps/backend`:

```bash
go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'Test(SetWorkflowInvocationID|WorkflowInvocationBindingMode|SessionMCP)' -count=1
go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp ./internal/agent/agents -run 'Test(OpenCode|MockAgent|.*ProviderMCPReplacement)' -count=1
go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1
```

### PR #6363 workflow and panel return checks

Full CI run 52524485794 exposed six failures reproduced locally without retries.
The workflow tests now use More options and inspect the planned and actual
models in Details. The chat probe checks the one-pixel limit after layout
before paint. A regression test reproduced a 57-pixel gap when missed messages
arrived during history refresh. After the fix, all 191 tests in
`message-list-native.test.tsx` and `timeline-inspection.test.tsx` passed.
Both panel return cases passed three consecutive runs without retries.
The final managed Playwright run passed eight desktop cases and the mobile
workflow override case with retries disabled.

### Backup verification

Implementation checks passed on the integrated candidate:

- `go test -trimpath -tags fts5 ./internal/persistence -count=1`
- `go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1`
- `go run ./cmd/sqlguard ./internal`
- Changed-file Go lint and format checks.
- Windows persistence vet and Windows production build.
- Managed desktop and phone Backups E2E paths, including action hit targets.
- i18n validation, public documentation tests and validation, specification
  catalog validation, and specification lint.

Scenario receipts and private evidence are in the two work orders.

## Risks

- Closing the raw source handle before both pool connections close drops SQLite's POSIX locks; every pool close path must run its hook.
- A missed lock-byte exemption would fail upgrades only for databases over 1 GiB.
- Shared rotation can remove another database's selected backup when both use
  one directory. Its database-local receipt then causes a fresh verified copy
  at that database's next upgrade.
- The estimate of about six minutes for a 36 GB database is unmeasured. Record the
  actual durations from the first real upgrade.
- The first upgrade to this version still makes a backup because no receipt exists.
