---
id: "01-select-newer-healthy-session"
title: "Select a newer healthy session"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PRIMARY-SESSION-OWNERSHIP-001
acceptance_criteria:
  - AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.2
  - AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.4
  - AC-TASKS-PRIMARY-SESSION-OWNERSHIP-001.5
system_design:
  - ../../specs/tasks/system-design/primary-session-ownership.md
---

# Task 01: Select a newer healthy session

## Outcome

Open the newest eligible conversation when the primary or remembered session
cannot continue. Reuse the eligibility rule for automatic promotion and
default navigation.

## Scope

- Check promotion eligibility in the orchestrator and task repository.
- Include `default_session_id` in compact session summaries. Use it in task
  routes, the board preview, and task selection.
- Preserve explicit session selection, startup ownership, and the original
  session for queued messages. Workflow recipient selection and database
  migrations are outside this work.

## Acceptance

1. A newer live candidate can replace an unusable primary. A healthy primary
   or a live, unaccepted resume attempt keeps ownership.
2. The transaction preserves the current primary if the observed primary
   recovers or changes, or if the candidate is no longer eligible.
3. Desktop and phone navigation use the backend default for implicit opens.
   Explicit session links and tab choices keep the requested session.

## UI-01 Open the newer conversation

See the [plan preview](plan.md#ui-01-open-the-newer-conversation).

```text
Desktop: [ Task card ] -> [ Preview: newer session selected ]
Phone:   [ Open task ] -> [ Session picker: newer session  ]
                          [ Chat: newer session history   ]
```

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 \
  ./internal/orchestrator ./internal/task/repository/sqlite ./internal/backendapp \
  -run '^(TestNewerLive.*|TestOlderLiveSessionDoesNotReplaceDeadPrimary|TestSessionSummaryProjectionExcludesUnrelatedMetadata|TestBootTaskDetailSessionSelectionRequiresTaskMembership)$' -count=1)
pnpm --dir apps --filter @kandev/web exec vitest run \
  lib/session/default-session.test.ts components/task/task-select-helpers-default-session.test.ts
```

For browser verification, seed an older primary waiting for input with an
error and a newer session ready for input in the isolated Playwright
fixture. Open the board card on desktop and the task route without a
session ID on phone. Check that both show the newer transcript. The
[PR](https://github.com/kdlbs/kandev/pull/5832) contains the captures.

The removal tests start from a stopped primary. Their live siblings start
earlier so the task initially opens the primary. Deleting the primary
then exercises the existing handoff to a surviving session.

After building the E2E runtime for the revision under test, run:

```bash
pnpm --dir apps/web e2e:run --host --no-build --project chromium \
  e2e/tests/session/session-primary-removal.spec.ts -- --retries=0
pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome \
  e2e/tests/task/mobile-task-unread-dot.spec.ts -- --retries=0
```

## Files and dependencies

- Orchestrator promotion and resume attempt registry.
- SQLite and PostgreSQL task repositories and session summaries.
- Go task boot payload and the web route, task picker, and board preview.
- The [session ownership design](../../specs/tasks/system-design/primary-session-ownership.md).

## Results

- The resume ownership regression passed with the Go race detector.
- Focused promotion, summary projection, and task boot tests passed in all
  three Go packages.
- Four focused frontend tests passed.
- The isolated Playwright check passed on desktop and phone. In both
  views the newer transcript opened while the older session still held
  the primary flag.
- The complete removal specs passed with retries disabled on the CI merge
  tree after the fixture update. The desktop spec passed all 36 tests.
  The phone spec passed all 10 tests.
