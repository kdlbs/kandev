---
created: 2026-12-30
status: done
requirements:
  - REQ-PLATFORM-OPENCODE-STORE-RECOVERY-001
system_design:
  - ../../specs/platform/system-design/opencode-storage-failure-recovery.md
legacy_specs: []
---

# Implementation Plan: OpenCode storage failure retry

## Overview

First make the backend recognize the failure and recover. Then give it the quiet
amber presentation and prove the journey in a browser.

Root cause: SQLite `database is locked` inside OpenCode, with several OpenCode
servers sharing one database. Kandev receives only a generic `-32603`.

## Scope

### In scope

- Recognition, bounded retry, continuation after settled tools.
- Compact amber status on desktop and phone.

### Out of scope

- The exclusions in the [requirements](../../specs/platform/requirements/opencode-storage-failure-recovery.md).
- Publication is deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/platform/system-design/opencode-storage-failure-recovery.md)
and [decision](../../decisions/2026-12-30-continue-after-failed-tools-on-store-failure.md).

## ASCII UI preview

UI-01: Recovering (chat timeline, after the failed turn)

```text
+-- amber -------------------------------------------------+
| (spinner) Reconnecting...                        Cancel  |
+----------------------------------------------------------+
```

UI-02: Stopped, desktop. Details is collapsed by default.

```text
+-- amber -------------------------------------------------+
| || The agent paused unexpectedly.    Details  [Continue] |
+----------------------------------------------------------+
|   raw diagnostic (only when Details is open)             |
|   Copy   Dismiss                                         |
+----------------------------------------------------------+
```

UI-03: Stopped, phone. Text wraps; controls are at least 44px high.

```text
+-- amber -----------------------+
| || The agent paused            |
|    unexpectedly.               |
|    Details         [Continue]  |
+--------------------------------+
```

## Tests

Task 01 covers `.1` to `.5` and `.8` with Go tests beside the changed files.
Task 02 covers `.6` and `.7` with component tests.

## E2E tests

`apps/web/e2e/tests/session/opencode-storage-retry.spec.ts` (desktop) and
`mobile-opencode-storage-retry.spec.ts` (phone).

## Work orders

- [x] [Task 01: Recover from storage failures](task-01-backend-recovery.md)
- [x] [Task 02: Quiet amber status](task-02-amber-status.md)

## Verification results

Both work orders completed on 2026-12-30 in the user-started session.

- Task 01: routingerr, routingpolicy, streams, ACP, mock-agent, targeted
  orchestrator, and the full orchestrator package passed (452.727s). The native
  disposable OpenCode 2.6.7 probe passed with one completed tool, a held/released
  disposable SQLite lock, and same-session continuation after `continue`; no
  `~/.local/share` state was touched.
- Task 01 review fix: OpenCode continuation evidence is emitted only for the
  exact storage envelope; non-storage peer-disconnect, generic `-32603`, and
  native retry wait failures publish no snapshot, and the orchestrator default
  branch rejects the OpenCode support value. Fresh adapter/routing/streams/mock
  packages, targeted orchestrator, and full orchestrator (544.651s) passed.
- Task 02: `components/task/chat/messages` Vitest passed (85 files, 936 tests);
  desktop `opencode-storage-retry.spec.ts` passed 2/2 (32.9s); phone
  `mobile-opencode-storage-retry.spec.ts` passed 2/2 (25.1s); typecheck, oxlint,
  i18n checks, and E2E sleep lint passed. Fresh backend and web E2E artifacts
  were built before the no-build Playwright runs.
- Captured desktop and phone reconnecting/paused screenshots are recorded in
  the Task 02 Results; `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed after the documentation
  updates.
- After syncing `origin/main` (`c367d2b82e`), the full orchestrator package (483.779s)
  and affected Go suites, `components/task/chat/messages` (86 files, 938 tests),
  and desktop/phone Playwright specs passed again with fresh
  captures; typecheck, lints, and spec validation passed. The installed
  OpenCode 2.6.7 probe remains valid because the probed adapter, dialect, and
  continuation inputs are unchanged by the sync.

- PR review fixup: tightened OpenCode settled-permission accounting, refused
  lost-runtime storage replays, preserved a human successor prompt across
  storage replay retirement, and hid the reconnecting row once replay work
  resumes. Post-fix Go package tests, the full orchestrator package
  (443.560s), component tests (86 files, 942 tests), and rebuilt
  desktop/phone Playwright specs passed with fresh captures.

## Risks

- The error envelope may change in a later OpenCode release; recovery then stops
  matching and the current manual card returns.
- Same-process follow-up was verified with the installed OpenCode 2.6.7 after
  tool use in a disposable data directory; later releases are not qualified.
- E2E recognition uses `KANDEV_MOCK_PROVIDERS=opencode-acp` with the real
  `opencode-acp` identity and exact wire envelope; production code trusts no mock
  marker.
