---
id: "01-show-comment-run-activity"
title: "Show activity for the linked Office chat run"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-CHAT-ACTIVITY-001
acceptance_criteria:
  - AC-OFFICE-CHAT-ACTIVITY-001.1
  - AC-OFFICE-CHAT-ACTIVITY-001.2
  - AC-OFFICE-CHAT-ACTIVITY-001.3
system_design:
  - ../../specs/office/system-design/chat-run-activity.md
---

# Show activity for the linked Office chat run

- Replace the claimed badge with evidence-based status. Verify that a claim,
  running event, connection loss, and failure produce distinct outcomes and
  that an unrelated session or previous run cannot advance the row.
- Add a closed-by-default disclosure. Verify a recent activity timestamp,
  quiet state, reply dismissal, and desktop keyboard and phone touch behavior.
- Keep scheduling, automatic recovery, and the advanced transcript out of scope.

## ASCII UI preview

UI-01: [Office Chat under the latest unanswered owner comment](plan.md#ascii-ui-preview)

```text
  Running   Last activity 8s ago   [v]
  Expanded: 10:42:18  Agent action recorded
```

## Likely files and verification

Start with `apps/web/components/task/simple/task-chat.tsx` and
`components/user-comment-run-badge.tsx` beside it. Reuse the existing Office
run detail API and WebSocket subscription. If needed, add the run owner to the
batched comment projection in `apps/backend/internal/office/dashboard` and
`apps/backend/internal/runs/repository/sqlite`. Keep status text in the task
locale files. Check whether the Office chat guide needs a short explanation.

From `apps/web`, run the targeted component and browser tests:

```sh
pnpm exec vitest run components/task/simple/components/user-comment-run-badge.test.tsx components/task/simple/components/comment-run-activity.test.ts
pnpm exec playwright test tests/office/comment-run-status.spec.ts --config=e2e/playwright.config.ts --workers=1 --project=chromium
```

If the run-owner projection changes, also run these from `apps/backend`:

```sh
go test ./internal/office/dashboard ./internal/runs/repository/sqlite
```

Run `make test-e2e` with the repository's supported E2E environment before the PR.

## Local validation

The targeted Go and Vitest suites, TypeScript check, and locale parity passed.
The run owner projection passed against SQLite and PostgreSQL 18.
All five cases in the Office comment-run Playwright spec passed using the
Windows E2E build. The new case verifies the waiting label, keyboard disclosure,
live activity update, and link to the exact run. The full `make test-e2e`
matrix is pending.
