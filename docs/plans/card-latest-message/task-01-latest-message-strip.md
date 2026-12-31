---
id: "01-latest-message-strip"
specification_version: 1
title: "Show the latest message on task cards"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CARD-LATEST-MESSAGE-001
acceptance_criteria:
  - AC-TASKS-CARD-LATEST-MESSAGE-001.1
  - AC-TASKS-CARD-LATEST-MESSAGE-001.2
  - AC-TASKS-CARD-LATEST-MESSAGE-001.3
  - AC-TASKS-CARD-LATEST-MESSAGE-001.4
  - AC-TASKS-CARD-LATEST-MESSAGE-001.5
  - AC-TASKS-CARD-LATEST-MESSAGE-001.6
  - AC-TASKS-CARD-LATEST-MESSAGE-001.7
  - AC-TASKS-CARD-LATEST-MESSAGE-001.8
  - AC-TASKS-CARD-LATEST-MESSAGE-001.9
system_design:
  - ../../specs/tasks/system-design/card-latest-message.md
---

# Task 01: Show the latest message on task cards

## Summary

Add the toggle **Latest message on task cards**, off by default. While it is on, a card
ends with a strip that says who has to act and what the agent said last.

## In scope

- The toggle, the bounded preview in the task status summary, and its repair for tasks
  that existed before.
- The strip on the card: desktop board, phone board, drag copy and multi-select mode.
- Texts in every supported locale, and paragraphs in the public docs.

## Out of scope

- A personal or workspace setting, and the list, pipeline and sidebar views.
- Schema and migration changes.

## Acceptance

- With the toggle off, cards, responses and events are the same as before.
- With it on, the board shows the newest agent text or question of each task, follows
  the chat without a reload and shows it again after a restart.
- The status is always written out and agrees with the status icon of the card.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers
AC-TASKS-CARD-LATEST-MESSAGE-001.1, AC-TASKS-CARD-LATEST-MESSAGE-001.2, AC-TASKS-CARD-LATEST-MESSAGE-001.7 and
AC-TASKS-CARD-LATEST-MESSAGE-001.8.

```text
UI-01, desktop and phone, toggle on
+----------------------------+ +----------------------------+
| Repo                 ? ... | | Repo                   ... |  no agent message:
| Fix the payment outage     | | Rename a label             |  same card
|----------------------------| | Nobody has started this    |
| Question for you        5m | +----------------------------+
| The fix needs a restart.   |
| Should I do it now or...   |
+----------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/latest_message_loader_test.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/registry_test.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/status_summary_latest_message.go",
    "apps/backend/internal/task/repository/sqlite/status_summary_latest_message_test.go",
    "apps/backend/internal/task/repository/sqlite/task_status_summary.go",
    "apps/backend/internal/task/service/service_status_summary_latest_message.go",
    "apps/backend/internal/task/service/service_status_summary_latest_message_test.go",
    "apps/backend/internal/task/service/service_status_summary_rebuild.go",
    "apps/backend/internal/task/statussummary/latest_message.go",
    "apps/backend/internal/task/statussummary/latest_message_test.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/task/statussummary/projector_derive.go",
    "apps/backend/internal/task/statussummary/projector_events.go",
    "apps/backend/internal/task/statussummary/projector_latest_message.go",
    "apps/backend/internal/task/statussummary/projector_latest_message_test.go",
    "apps/backend/internal/task/statussummary/projector_unread.go",
    "apps/backend/internal/task/statussummary/rebuild.go",
    "apps/web/components/kanban-card-content.tsx",
    "apps/web/components/kanban-card-latest-message-status.test.ts",
    "apps/web/components/kanban-card-latest-message-status.ts",
    "apps/web/components/kanban-card-latest-message.test.tsx",
    "apps/web/components/kanban-card-latest-message.tsx",
    "apps/web/components/kanban-card-preview.tsx",
    "apps/web/components/kanban-card-status-icon.tsx",
    "apps/web/e2e/helpers/axe.ts",
    "apps/web/e2e/helpers/card-latest-message.ts",
    "apps/web/e2e/tests/kanban/card-latest-message.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-card-latest-message.spec.ts",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/lib/types/task-status-summary.ts",
    "apps/web/lib/ui/state-icons.tsx",
    "apps/web/src/locales/en/kanban.json",
    "apps/web/src/locales/fr/kanban.json",
    "apps/web/src/locales/ja/kanban.json",
    "apps/web/src/locales/ko/kanban.json",
    "apps/web/src/locales/pseudo/kanban.json",
    "apps/web/src/locales/pt-pt/kanban.json",
    "apps/web/src/locales/zh-cn/kanban.json",
    "apps/web/src/locales/zh-hk/kanban.json",
    "apps/web/src/locales/zh-tw/kanban.json",
    "docs/public/configuration.md",
    "docs/public/feature-status.md",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "toggle",
      "ac": [
        "AC-TASKS-CARD-LATEST-MESSAGE-001.1"
      ],
      "owner": "01-latest-message-strip",
      "setup": "An installation with agent messages, with the toggle off, on, and off again after it was on.",
      "action": "Load the board and receive live updates.",
      "expected": "While it is off, no message is read for this field, nothing about it leaves the server, and the card is the one from before. Turning it on needs a restart.",
      "check": "Run the Go tests of the runtimeflags, config, profiles, backendapp and task packages, and the web tests of the card.",
      "surfaces": []
    },
    {
      "id": "choose-and-mask",
      "ac": [
        "AC-TASKS-CARD-LATEST-MESSAGE-001.3",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.6"
      ],
      "owner": "01-latest-message-strip",
      "setup": "Sessions with agent text, questions, tool calls, thinking, status rows and user messages, long and Markdown text, and text that looks like a credential.",
      "action": "Build the preview from a live event and from the stored message.",
      "expected": "Both ways give the same short plain text. Only agent text and questions count, a session that waits goes first, and credentials are masked.",
      "check": "Run the Go tests of the statussummary and sqlite packages.",
      "surfaces": []
    },
    {
      "id": "follow-the-chat",
      "ac": [
        "AC-TASKS-CARD-LATEST-MESSAGE-001.4",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.5",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.9"
      ],
      "owner": "01-latest-message-strip",
      "setup": "A task with a preview, a task from before the toggle was on, and a failing database.",
      "action": "Stream, edit and delete a message, remove a session, reload the board and restart the server.",
      "expected": "The preview follows each change. Streamed text is saved in groups. Older tasks get their preview when the board loads. A failed read keeps the last preview.",
      "check": "Run the Go tests of the statussummary, task service and backendapp packages.",
      "surfaces": []
    },
    {
      "id": "say-who-has-to-act",
      "ac": [
        "AC-TASKS-CARD-LATEST-MESSAGE-001.2",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.7",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.8"
      ],
      "owner": "01-latest-message-strip",
      "setup": "Each task state, with and without a message, an open question, a permission request and an error.",
      "action": "Render the card, its drag copy and multi-select mode.",
      "expected": "The status word agrees with the status icon. The strip has two lines at most and no control. A task without a message keeps its description and today's card.",
      "check": "Run the web tests of the card, the strip and its status, with typecheck, lint and the locale check.",
      "surfaces": []
    },
    {
      "id": "read-the-board",
      "ac": [
        "AC-TASKS-CARD-LATEST-MESSAGE-001.1",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.2",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.3",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.4",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.5",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.6",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.7",
        "AC-TASKS-CARD-LATEST-MESSAGE-001.8"
      ],
      "owner": "01-latest-message-strip",
      "setup": "Four tasks with the default setting: finished, asking, working and never started. Two of them on the emulated phone.",
      "action": "Turn the toggle on, open the board in the light and the dark theme, add, edit and delete a message, and tap the strip on the phone.",
      "expected": "UI-01 is shown. The board follows the chat without a reload, the contrast check passes, and a tap opens the task.",
      "check": "Run card-latest-message.spec.ts and mobile-card-latest-message.spec.ts, with the existing board tests as controls. Inspect the captures against UI-01 and the shared UI review.",
      "surfaces": [
        "desktop/board-light",
        "desktop/board-dark",
        "phone/board"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && for part in 1 2 3 4; do TZ=UTC pnpm exec vitest run --maxWorkers=3 --shard=$part/4 || exit $?; done)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/backend && go test -trimpath ./internal/task/... ./internal/runtimeflags/... ./internal/common/config/... ./internal/profiles/... ./internal/events/... ./internal/gateway/... ./internal/backendapp/...)
(cd apps/backend && go run -trimpath ./cmd/settings-catalog --check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/card-latest-message.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-card-latest-message.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/kanban/kanban-board.spec.ts e2e/tests/kanban/kanban-reorder.spec.ts e2e/tests/kanban/task-multi-select.spec.ts e2e/tests/kanban/task-priority.spec.ts e2e/tests/kanban/large-column-virtualization.spec.ts e2e/tests/kanban/virtualized-column-spacing.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project mobile-chrome e2e/tests/kanban/mobile-kanban.spec.ts e2e/tests/kanban/mobile-kanban-reorder.spec.ts e2e/tests/kanban/mobile-task-priority.spec.ts e2e/tests/kanban/mobile-large-column-virtualization.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The summary carries agent text for the first time. The preview is bounded and masked,
  and it goes only to people who can already open the task.
- Agents stream text. Changes are held and written in groups, so a long answer does not
  cause a write for each piece.

## Parallelism

`sequential`

## Inputs

- [Requirement](../../specs/tasks/requirements/card-latest-message.md#req-tasks-card-latest-message-001-a-card-shows-what-its-agent-said-last)
  and [design](../../specs/tasks/system-design/card-latest-message.md).
- [Status summary delivery](../../specs/platform/system-design/bounded-task-status-delivery.md):
  the path the preview uses to reach the board.

## Results

```json
[
  {
    "id": "toggle",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "b29548d436df759286d49bf8a23030a5af77fa0109fe4e736e70675e1bb49fc3",
    "command": "cd apps/backend && go test -trimpath ./internal/task/... ./internal/runtimeflags/... ./internal/common/config/... ./internal/profiles/... ./internal/events/... ./internal/gateway/... # sqlite and backendapp ran from a built test program, in 3 and 4 parts\ncd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 --shard=1/4 # and 2/4, 3/4, 4/4",
    "observed": "With the toggle off, no loader runs, a stored preview is removed from the answers, and the card renders the same markup as without a preview. The toggle is off in every profile. The Go tests passed except two usage history tests in backendapp, TestUsageHistoryToggleOffStopsWritesAndKeepsErasure and TestUsageHistoryToggleReenableCatchesUpOffPeriodWork, which fail the same way on the base commit. TestStartHTTPServersAllFailIsFatal failed once in the split run, because it looks for open connections of the tests before it and the split changed the order. In the normal order it passed. The Go lint and the settings catalog check passed. The sqlite package needed more than the 10 minute limit of one go test run on this machine, so it ran again in three parts, and all passed. The PostgreSQL variants did not run here.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-packages.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-sqlite.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-new-tests.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-lint.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-backendapp.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-backendapp-order.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web1.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web2.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web3.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web4.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-packages.log": "790b9085174b4ce79d988f8e82f6f5543933b9ccaca130c20ce1aa326b75b460",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-sqlite.log": "712bc3ef773570704a08b058d4b26adcd33c0f83e85f160141711a307ab7548f",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-new-tests.log": "0946ea21fbe7792d65465e85a3449e2dbe5a73f05f6d89e925f401ac19c555ef",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-lint.log": "87e9bf4e72312cc02646311e5407c0c4e7346d647ab665dbba18151987d5da58",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-backendapp.log": "e1e947de00522a57435fd951d10c8b2df9ae8369b3ea53d3f89a5426520e27d2",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-backendapp-order.log": "254ad8d4787e93495193febbe43f5f4311764ce0c12d3f4181e3b9a812014960",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web1.log": "abf4164a51b887ac9e74955554fcd76640b5738d592b8424f769c3d958b23946",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web2.log": "bab4f5c305b68ceafb8a50a4aa62754f9d777ca5e8943a52063912f0f4514f50",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web3.log": "bdf1e9eb9e6a07b0be65aa7e4077f2f500eaffb6532b85354c9f47a26fada39f",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web4.log": "45979895bb14d77dde8e5ae83a176c94f0c6f05cbff9088dd66bc89edde47b63"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "choose-and-mask",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "b29548d436df759286d49bf8a23030a5af77fa0109fe4e736e70675e1bb49fc3",
    "command": "cd apps/backend && go test -trimpath ./internal/task/... ./internal/runtimeflags/... ./internal/common/config/... ./internal/profiles/... ./internal/events/... ./internal/gateway/... # sqlite and backendapp ran from a built test program, in 3 and 4 parts",
    "observed": "The live path and the database path build the same preview from the same message. Tool calls, thinking, status rows and user messages are skipped, a session that waits goes first, and credential-shaped values are masked. The Go lint and the settings catalog check passed. The sqlite package needed more than the 10 minute limit of one go test run on this machine, so it ran again in three parts, and all passed. The PostgreSQL variants did not run here.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-packages.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-sqlite.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-new-tests.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-packages.log": "790b9085174b4ce79d988f8e82f6f5543933b9ccaca130c20ce1aa326b75b460",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-sqlite.log": "712bc3ef773570704a08b058d4b26adcd33c0f83e85f160141711a307ab7548f",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-new-tests.log": "0946ea21fbe7792d65465e85a3449e2dbe5a73f05f6d89e925f401ac19c555ef",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-lint.log": "87e9bf4e72312cc02646311e5407c0c4e7346d647ab665dbba18151987d5da58"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "follow-the-chat",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "b29548d436df759286d49bf8a23030a5af77fa0109fe4e736e70675e1bb49fc3",
    "command": "cd apps/backend && go test -trimpath ./internal/task/... ./internal/runtimeflags/... ./internal/common/config/... ./internal/profiles/... ./internal/events/... ./internal/gateway/... # sqlite and backendapp ran from a built test program, in 3 and 4 parts",
    "observed": "Edits, deletions, removed sessions, streamed text, restarts and failed reads end with the right preview. Loading a board repairs older tasks. The Go lint and the settings catalog check passed. The sqlite package needed more than the 10 minute limit of one go test run on this machine, so it ran again in three parts, and all passed. The PostgreSQL variants did not run here.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-packages.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-sqlite.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-new-tests.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-lint.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-backendapp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-packages.log": "790b9085174b4ce79d988f8e82f6f5543933b9ccaca130c20ce1aa326b75b460",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-sqlite.log": "712bc3ef773570704a08b058d4b26adcd33c0f83e85f160141711a307ab7548f",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-new-tests.log": "0946ea21fbe7792d65465e85a3449e2dbe5a73f05f6d89e925f401ac19c555ef",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-lint.log": "87e9bf4e72312cc02646311e5407c0c4e7346d647ab665dbba18151987d5da58",
      "~/.cache/kdev-control/runs/card-latest-message/a1/go-backendapp.log": "e1e947de00522a57435fd951d10c8b2df9ae8369b3ea53d3f89a5426520e27d2"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "say-who-has-to-act",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "b29548d436df759286d49bf8a23030a5af77fa0109fe4e736e70675e1bb49fc3",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 --shard=1/4 # and 2/4, 3/4, 4/4\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "Every task state gives the status word of its icon, and a task without a message keeps its description. All locales have the new texts. 37,764 web tests passed. 24 more failed on this machine the same way as on the base commit.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a1/web1.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web2.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web3.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web4.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/typecheck.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/lint.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a1/web1.log": "abf4164a51b887ac9e74955554fcd76640b5738d592b8424f769c3d958b23946",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web2.log": "bab4f5c305b68ceafb8a50a4aa62754f9d777ca5e8943a52063912f0f4514f50",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web3.log": "bdf1e9eb9e6a07b0be65aa7e4077f2f500eaffb6532b85354c9f47a26fada39f",
      "~/.cache/kdev-control/runs/card-latest-message/a1/web4.log": "45979895bb14d77dde8e5ae83a176c94f0c6f05cbff9088dd66bc89edde47b63",
      "~/.cache/kdev-control/runs/card-latest-message/a1/typecheck.log": "ba97ab47bc9bc40bb7109c180f2f7d3534ba184acbc9e5935534bae3e6a7eb91",
      "~/.cache/kdev-control/runs/card-latest-message/a1/lint.log": "dcbb0fd410b9e18cef7455c99d5fe68998430e77629e867cd4d5d1fccfed9fc2",
      "~/.cache/kdev-control/runs/card-latest-message/a1/i18n.log": "34577e04211b967508733ba98034a834b34dfee722cdba09dcb508b63132edd5"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "read-the-board",
    "attempt": 1,
    "revision": "9686a13635 + working tree",
    "digest": "b29548d436df759286d49bf8a23030a5af77fa0109fe4e736e70675e1bb49fc3",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/card-latest-message.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-card-latest-message.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/kanban/{kanban-board,kanban-reorder,task-multi-select,task-priority,large-column-virtualization,virtualized-column-spacing}.spec.ts -- --retries=0\ncd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/{mobile-kanban,mobile-kanban-reorder,mobile-task-priority,mobile-large-column-virtualization}.spec.ts -- --retries=0",
    "observed": "An existing task got its strip after the toggle was turned on. The board showed a finished, an asking and a working task, followed added, edited and deleted messages without a reload, and passed the contrast check in both themes. On the emulated phone the strip stayed inside the card and a tap opened the task. The control files passed: 23 tests on desktop and 25 on the emulated phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a1/e2e-desktop.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/e2e-phone.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/control-desktop.log",
      "~/.cache/kdev-control/runs/card-latest-message/a1/control-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a1/e2e-desktop.log": "a76fb6c38640c99b36552b8ea7bfa6ef1537bb5b133f7138de966a9b6df1c696",
      "~/.cache/kdev-control/runs/card-latest-message/a1/e2e-phone.log": "1bd98a52434494c08da38f634662cb89a2a6900162eba7156e52edf3895ca4e7",
      "~/.cache/kdev-control/runs/card-latest-message/a1/control-desktop.log": "98aa0a508773df354d9256b67714748d821526ec87a055ddfad5ec26e16549d3",
      "~/.cache/kdev-control/runs/card-latest-message/a1/control-phone.log": "0620af0d75777d73061e3ff14017666399dcbd2e8bf387310ee0a2017923e55a",
      "~/.cache/kdev-control/runs/card-latest-message/a1/desktop-light.png": "1689b64775aeb8c8b23a9ffb0afa3e058e481e596d7b93781e813722e8d12f01",
      "~/.cache/kdev-control/runs/card-latest-message/a1/desktop-dark.png": "c8befbefc4f6054b680a79c7e814b5d36ecf8a388676ac804f8f3ab4bc59dcb9",
      "~/.cache/kdev-control/runs/card-latest-message/a1/phone-board.png": "60e4ae1eabdc2692f7bb7628774a8020e2862e223db7ee8b60575b1d2fb7c5a7"
    },
    "verdict": "pass",
    "review": {
      "desktop/board-light": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a1/desktop-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "One strip with a status, an age and two lines. No new control, and nothing on the task without an agent.",
        "visual_verdict": "pass",
        "visual": "The strip fills the card's width and ends with it. Blue and amber are easy to tell apart, and the message is easy to read."
      },
      "desktop/board-dark": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a1/desktop-dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same content as in the light theme.",
        "visual_verdict": "pass",
        "visual": "The tints stay quiet on the dark card, and the status word keeps enough contrast."
      },
      "phone/board": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a1/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same strip. The whole card opens the task.",
        "visual_verdict": "pass",
        "visual": "The question wraps to a second line and stays inside the card."
      }
    }
  },
  {
    "id": "toggle",
    "attempt": 2,
    "revision": "7f0a5fe5ad + working tree",
    "digest": "24cfcbdd2d8ca8dad09fc0a11bbcf3f3e7b20ea8096f3946376f625b1980b061",
    "command": "cd apps/backend && go test -trimpath ./internal/task/... ./internal/gateway/... ./internal/events/... ./internal/runtimeflags/... ./internal/backendapp/... # sqlite and backendapp from a built test program, in 4 parts each",
    "observed": "Same result as attempt 1 after the change of the message choice: nothing is read or returned while the toggle is off. The Go tests passed except TestUsageHistoryToggleOffStopsWritesAndKeepsErasure and TestUsageHistoryToggleReenableCatchesUpOffPeriodWork in backendapp, which fail the same way on the base commit. The Go lint and the settings catalog check passed. The PostgreSQL variants did not run here.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-packages.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-sqlite.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-lint.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-backendapp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-packages.log": "79df79f901508513ee83810d2eaab913b4177853bfe37e6f74bf9bf60564391a",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-sqlite.log": "5dbdabacb2db02b86fbc61e594b2d5dad9d8411078fa56b8fb6dd247f008a67f",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-backendapp.log": "4dc513122a94cee68ed6b06bb1de439f2514ea93b804030552006b7ca3d35583"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "An open question is no longer hidden by a sentence that is stored after it, and a malformed time shows no age. The checks of the changed parts ran again on the final code."
  },
  {
    "id": "choose-and-mask",
    "attempt": 2,
    "revision": "7f0a5fe5ad + working tree",
    "digest": "24cfcbdd2d8ca8dad09fc0a11bbcf3f3e7b20ea8096f3946376f625b1980b061",
    "command": "cd apps/backend && go test -trimpath ./internal/task/... ./internal/gateway/... ./internal/events/... ./internal/runtimeflags/... ./internal/backendapp/... # sqlite and backendapp from a built test program, in 4 parts each",
    "observed": "A hand test found a gap: a sentence that introduces a question can be stored right after it, and then hid the question. While a question is open, it is now shown instead of the text around it, on the live path and on the database path, and also after a restart. The PostgreSQL variants did not run here.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-packages.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-sqlite.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-packages.log": "79df79f901508513ee83810d2eaab913b4177853bfe37e6f74bf9bf60564391a",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-sqlite.log": "5dbdabacb2db02b86fbc61e594b2d5dad9d8411078fa56b8fb6dd247f008a67f",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "An open question is no longer hidden by a sentence that is stored after it, and a malformed time shows no age. The checks of the changed parts ran again on the final code."
  },
  {
    "id": "follow-the-chat",
    "attempt": 2,
    "revision": "7f0a5fe5ad + working tree",
    "digest": "24cfcbdd2d8ca8dad09fc0a11bbcf3f3e7b20ea8096f3946376f625b1980b061",
    "command": "cd apps/backend && go test -trimpath ./internal/task/... ./internal/gateway/... ./internal/events/... ./internal/runtimeflags/... ./internal/backendapp/... # sqlite and backendapp from a built test program, in 4 parts each",
    "observed": "After the answer the newest text is shown again. An edited, deleted or withdrawn message, a removed session and a failed read behave as in attempt 1. The PostgreSQL variants did not run here.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-packages.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-sqlite.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-lint.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-backendapp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-packages.log": "79df79f901508513ee83810d2eaab913b4177853bfe37e6f74bf9bf60564391a",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-sqlite.log": "5dbdabacb2db02b86fbc61e594b2d5dad9d8411078fa56b8fb6dd247f008a67f",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/card-latest-message/a2/go-backendapp.log": "4dc513122a94cee68ed6b06bb1de439f2514ea93b804030552006b7ca3d35583"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "An open question is no longer hidden by a sentence that is stored after it, and a malformed time shows no age. The checks of the changed parts ran again on the final code."
  },
  {
    "id": "say-who-has-to-act",
    "attempt": 2,
    "revision": "7f0a5fe5ad + working tree",
    "digest": "24cfcbdd2d8ca8dad09fc0a11bbcf3f3e7b20ea8096f3946376f625b1980b061",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/kanban app/\ncd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check",
    "observed": "2,355 web tests of the board and the pages passed. A malformed time shows no age instead of a wrong one. The rest of the web app did not change since attempt 1, so its other tests did not run again.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a2/web-cards.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/typecheck.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/lint.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a2/web-cards.log": "7d9a0be9fcd9443c05da6765452df03abdf29aa90db8159bc5583e2c6dca4486",
      "~/.cache/kdev-control/runs/card-latest-message/a2/typecheck.log": "ba97ab47bc9bc40bb7109c180f2f7d3534ba184acbc9e5935534bae3e6a7eb91",
      "~/.cache/kdev-control/runs/card-latest-message/a2/lint.log": "dcbb0fd410b9e18cef7455c99d5fe68998430e77629e867cd4d5d1fccfed9fc2",
      "~/.cache/kdev-control/runs/card-latest-message/a2/i18n.log": "34577e04211b967508733ba98034a834b34dfee722cdba09dcb508b63132edd5"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "An open question is no longer hidden by a sentence that is stored after it, and a malformed time shows no age. The checks of the changed parts ran again on the final code."
  },
  {
    "id": "read-the-board",
    "attempt": 2,
    "revision": "7f0a5fe5ad + working tree",
    "digest": "24cfcbdd2d8ca8dad09fc0a11bbcf3f3e7b20ea8096f3946376f625b1980b061",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/card-latest-message.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-card-latest-message.spec.ts -- --retries=0",
    "observed": "The asking agent now writes a sentence before its question, and the card shows the question. The other steps passed as in attempt 1. The control files run with the toggle off, which did not change, so they did not run again.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a2/e2e-desktop.log",
      "~/.cache/kdev-control/runs/card-latest-message/a2/e2e-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a2/e2e-desktop.log": "ebb60b3e99d03b110f697fbc398069e35dd79f7514c2093800035f2863b0971d",
      "~/.cache/kdev-control/runs/card-latest-message/a2/e2e-phone.log": "8e447f67b41a46173cf29258b20c78a9bc9638d10eb17a8a4dac4d7e57438cf6",
      "~/.cache/kdev-control/runs/card-latest-message/a2/desktop-light.png": "200056e948246ffaf8d47898dd7bf8e1905faa7670ff09827a8802e520b59217",
      "~/.cache/kdev-control/runs/card-latest-message/a2/desktop-dark.png": "13cd413a2199a6c38770ad7bd322db995358f4d3666aee09dbeed2b67b50a41d",
      "~/.cache/kdev-control/runs/card-latest-message/a2/phone-board.png": "60e4ae1eabdc2692f7bb7628774a8020e2862e223db7ee8b60575b1d2fb7c5a7"
    },
    "verdict": "pass",
    "review": {
      "desktop/board-light": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a2/desktop-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "One strip with a status, an age and two lines. No new control, and nothing on the task without an agent.",
        "visual_verdict": "pass",
        "visual": "The strip fills the card's width and ends with it. Blue and amber are easy to tell apart, and the message is easy to read."
      },
      "desktop/board-dark": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a2/desktop-dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same content as in the light theme.",
        "visual_verdict": "pass",
        "visual": "The tints stay quiet on the dark card, and the status word keeps enough contrast."
      },
      "phone/board": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a2/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same strip. The whole card opens the task.",
        "visual_verdict": "pass",
        "visual": "The question wraps to a second line and stays inside the card."
      }
    },
    "resolution": "An open question is no longer hidden by a sentence that is stored after it, and a malformed time shows no age. The checks of the changed parts ran again on the final code."
  },
  {
    "id": "toggle",
    "attempt": 3,
    "revision": "b3d0e1fc0c + working tree",
    "digest": "ae1efff9e9cb0a1ce9fb8720707aaece02fa349e87ee472298c8f5f7408396ae",
    "command": "cd apps/backend && go test -trimpath ./internal/task/statussummary ./internal/common/securityutil && go test -trimpath -run 'LatestMessage|StatusSummary' ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp && golangci-lint run ./internal/task/statussummary/...",
    "observed": "Same result as attempt 2. Only the text of the preview changed, so the other Go tests did not run again.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-tests.log",
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-tests.log": "1f54ccb5a6e8bed8f4dddb8157ee1d9d91b289028eba3ec71e0953b9d8a574d0",
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Marks and invisible characters no longer carry a credential past the mask. The checks of the changed part ran again on the final code."
  },
  {
    "id": "choose-and-mask",
    "attempt": 3,
    "revision": "b3d0e1fc0c + working tree",
    "digest": "ae1efff9e9cb0a1ce9fb8720707aaece02fa349e87ee472298c8f5f7408396ae",
    "command": "cd apps/backend && go test -trimpath ./internal/task/statussummary ./internal/common/securityutil && go test -trimpath -run 'LatestMessage|StatusSummary' ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp && golangci-lint run ./internal/task/statussummary/...",
    "observed": "A review found that a bold name such as **password**: value was not masked. Eighteen cases with bold, struck, linked, tagged, quoted or split names and values are masked now. Emoji and scripts that use invisible joiners keep them.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-tests.log",
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-tests.log": "1f54ccb5a6e8bed8f4dddb8157ee1d9d91b289028eba3ec71e0953b9d8a574d0",
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Marks and invisible characters no longer carry a credential past the mask. The checks of the changed part ran again on the final code."
  },
  {
    "id": "follow-the-chat",
    "attempt": 3,
    "revision": "b3d0e1fc0c + working tree",
    "digest": "ae1efff9e9cb0a1ce9fb8720707aaece02fa349e87ee472298c8f5f7408396ae",
    "command": "cd apps/backend && go test -trimpath ./internal/task/statussummary ./internal/common/securityutil && go test -trimpath -run 'LatestMessage|StatusSummary' ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp && golangci-lint run ./internal/task/statussummary/...",
    "observed": "Same result as attempt 2.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-tests.log",
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-tests.log": "1f54ccb5a6e8bed8f4dddb8157ee1d9d91b289028eba3ec71e0953b9d8a574d0",
      "~/.cache/kdev-control/runs/card-latest-message/a3/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Marks and invisible characters no longer carry a credential past the mask. The checks of the changed part ran again on the final code."
  },
  {
    "id": "say-who-has-to-act",
    "attempt": 3,
    "revision": "b3d0e1fc0c + working tree",
    "digest": "ae1efff9e9cb0a1ce9fb8720707aaece02fa349e87ee472298c8f5f7408396ae",
    "command": "cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/kanban-card",
    "observed": "The web app did not change since attempt 2. The 170 tests of the card passed again.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a3/web-cards.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a3/web-cards.log": "9cb0c3c6e7d69fc5d60f8215a66c9d9f86009c99168ce85caa000aea770f5769"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Marks and invisible characters no longer carry a credential past the mask. The checks of the changed part ran again on the final code."
  },
  {
    "id": "read-the-board",
    "attempt": 3,
    "revision": "b3d0e1fc0c + working tree",
    "digest": "ae1efff9e9cb0a1ce9fb8720707aaece02fa349e87ee472298c8f5f7408396ae",
    "command": "cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/kanban/card-latest-message.spec.ts -- --retries=0\ncd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/kanban/mobile-card-latest-message.spec.ts -- --retries=0",
    "observed": "The three browser tests passed as in attempt 2 on the rebuilt server.",
    "evidence": [
      "~/.cache/kdev-control/runs/card-latest-message/a3/e2e-desktop.log",
      "~/.cache/kdev-control/runs/card-latest-message/a3/e2e-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/card-latest-message/a3/e2e-desktop.log": "87071ee7a5f3b88251171acf454ebd3b9577b6a8c40d1ce3e736d9a9167341cd",
      "~/.cache/kdev-control/runs/card-latest-message/a3/e2e-phone.log": "7fae0bcc13c99b7938b300c1d2be620077d694cc28deabba9ffc9d267b354dfc",
      "~/.cache/kdev-control/runs/card-latest-message/a3/desktop-light.png": "fb4140d88146266544adcc607e997e1d44e930c572f1c1fa7b61a04ea1ae9b52",
      "~/.cache/kdev-control/runs/card-latest-message/a3/desktop-dark.png": "e249401136f0d729f84b5c12d7f78ea243f882a89f400d237061d39f5005437b",
      "~/.cache/kdev-control/runs/card-latest-message/a3/phone-board.png": "60e4ae1eabdc2692f7bb7628774a8020e2862e223db7ee8b60575b1d2fb7c5a7"
    },
    "verdict": "pass",
    "review": {
      "desktop/board-light": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a3/desktop-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "One strip with a status, an age and two lines. No new control, and nothing on the task without an agent.",
        "visual_verdict": "pass",
        "visual": "The strip fills the card's width and ends with it. Blue and amber are easy to tell apart, and the message is easy to read."
      },
      "desktop/board-dark": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a3/desktop-dark.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same content as in the light theme.",
        "visual_verdict": "pass",
        "visual": "The tints stay quiet on the dark card, and the status word keeps enough contrast."
      },
      "phone/board": {
        "capture": "~/.cache/kdev-control/runs/card-latest-message/a3/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same strip. The whole card opens the task.",
        "visual_verdict": "pass",
        "visual": "The question wraps to a second line and stays inside the card."
      }
    },
    "resolution": "Marks and invisible characters no longer carry a credential past the mask. The checks of the changed part ran again on the final code."
  }
]
```
