---
created: 2026-12-03
status: complete
requirements:
  - REQ-SYSTEM-PAGE-SYSTEM-PAGE-001
system_design:
  - ../../specs/system-page/system-design/system-page-01.md
---

# Restore recovery status

Both Stable releases, 0.104.0 and 0.105.0, installed the selected SQLite
snapshot. Existing WebSockets received success. After the database closed,
new WebSockets failed and the job status and restart capability routes returned
503. The restore job tracker and restart manager are available in memory, but
the persistence middleware rejects requests before they reach those handlers.

The contract belongs to `REQ-SYSTEM-PAGE-SYSTEM-PAGE-001`. See acceptance criteria
.9 through .11 and the Restore status during database downtime section of
[System Page design, part 1](../../specs/system-page/system-design/system-page-01.md).

| Order | Work order | Expected result |
| --- | --- | --- |
| 1 | [Restore recovery proof](task-01-restore-recovery-proof.md) | The authorized restore initiator can read the exact job and request restart during restore downtime. |
| 2 | [Restore dialog and documentation](task-02-restore-dialog.md) | Desktop and phone keep the current restore dialog useful after reconnect. |

Reproduce with a known SQLite snapshot, hold a WebSocket open, submit restore,
and read the job after the database file changes. Repeat with the client
disconnected. Do not use a production database. Preserve the existing corrupt
snapshot rejection and manual fallback. Factory reset and full browser reload
are outside this package.

The existing desktop and mobile dialogs still present the same sequence:

```text
Restore backup
  Confirm RESTORE
  Restoring…
  Restore complete
  Restart Kandev / Manual relaunch
```

The change affects how the existing success and restart states obtain their data.

## Verification

- The backend, System, and backup suites passed. A separate disposable runtime
  completed restore and accepted a supervisor restart through the recovery route.
  The new backend exposed the snapshot contents and omitted a task created
  after the snapshot.
- All 51 focused web tests and web typechecking passed.
- One desktop and one phone Playwright reconnect case passed with real browser
  sessions and intercepted restore responses. The local runner omitted global
  setup for unrelated fixtures after its Go build hit the memory limit.
