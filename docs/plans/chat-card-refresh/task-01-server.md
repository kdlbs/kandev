---
id: "01-server"
specification_version: 1
title: "Task 01 · Schedules, ticker and tool"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDREFRESH-001
  - REQ-PLUGINS-CARDREFRESH-002
  - REQ-PLUGINS-CARDREFRESH-003
acceptance_criteria:
  - AC-PLUGINS-CARDREFRESH-001.1
  - AC-PLUGINS-CARDREFRESH-001.2
  - AC-PLUGINS-CARDREFRESH-002.2
  - AC-PLUGINS-CARDREFRESH-003.1
  - AC-PLUGINS-CARDREFRESH-003.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-refresh.md
---

# Task 01 · Schedules, ticker and tool

## Summary

The server stores schedules, sends due prompts and offers the tool and route in the design. Go only.
Follow the amended design's contract exactly. `everyMinutes` is 30 to 1440; there is no daily run
cap. Daily timezone precedence is explicit tool argument, latest valid timezone from the card state
read, then server zone (reported by name or UTC offset, with zero offset reported as `UTC`). Only
definite chat-gone/access-refused checks pause with `chat_gone`; other check errors leave the
schedule untouched for the next tick. A sent message has a 2-minute grace period and a 60-minute
maximum before `no_update`. Paths below are under `apps/backend/`.

## Steps

One commit each, with its test written first and seen failing.

1. `internal/plugins/card_refresh.go` (+`_test.go`): the file format, load and save (copy the atomic
   write of `writeJournal` in `card_store.go`), latest validated `defaultTimezone`,
   `nextRefresh(schedule, now)` including DST, and `SetRefresh(author, request)` with the tool rules.
   Validate `everyMinutes` as 30 to 1440 and resolve timezone precedence. Check `useSaved` with
   `tokenizeJS` on the verified module, as `card_abilities.go` does.
2. Show it: `CardView.Refresh` in `card.go` (`entryView`), filled from the file in `load`
   (`card_store.go`). Keep the schedule map on `cardRecord`, not on `cardEntry`.
3. Mark writes: in `ChangeData` (`card_data.go`), after `save`, call the refresh success function.
4. `internal/plugins/card_refresh_runner.go` (+`_test.go`): `RunDue(ctx, now)` with the amended
   ticker rules, and `Service.StartCardRefresh(ctx, deps) (stop func() error)` with a 60 second
   ticker. `deps` is two interfaces: `Check(ctx, taskID, sessionID) (Author, busy bool, error)` and
   `Send(ctx, taskID, sessionID, text) error`. Distinguish definitely gone/refused checks from
   transient errors. Persist `sentAt` before sending, never resend that marker after restart, check
   slow updates with a 2-minute grace and 60-minute maximum, and cancel and join tick/send work on
   shutdown. The send must happen outside the store lock.
5. Wire it in `internal/backendapp/card_refresh.go` (new: both interfaces, using
   `newPluginAuthorAccess` and `pluginsTaskMessengerAdapter.SendMessage` with source
   `card-refresh`, under a synthetic admin identity) and one block in `main.go` after
   `SetWriteDeps`, only when `cfg.Features.Workbench`.
6. Route `POST /refresh` in `internal/plugins/card_handlers.go`; validate and persist the optional
   `timezone=<IANA name>` query parameter on the existing state read, writing only when changed.
7. Tool: `pkg/websocket/actions.go` (`mcp.set_home_card_refresh`),
   `internal/mcp/server/plugin_refresh_tool.go` (new) registered from `plugin_tools.go`,
   `internal/mcp/handlers/plugin_refresh.go` (new) registered in `plugin_authoring.go`,
   `internal/mcp/profile/builtin_catalog.go`.
8. Agent text: in `internal/sysprompt/sysprompt.go` add the tool to the HOME CARDS list and one
   sentence: "For 'every morning' or 'every N minutes', call set_home_card_refresh_kandev; task
   lists are already live." Update the two tool name lists in tests that enumerate card tools.

## Out of scope

Any file under `apps/web`. The automation package.

## Acceptance

- Every row of the design's Tests section for Go passes.
- With `features.workbench` off, no route, tool or ticker exists.
- One manual run in a throwaway instance with `everyMinutes: 30` updates a summary card; use its own
  temporary home, database and port, set `KANDEV_FEATURES_WORKBENCH=true`, and use the mock agent.
  Never use the real Kandev service or real agent credentials. Report that the later isolated
  real-agent trial still needs to prove whether card tools prompt for permission.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/card_refresh.go","apps/backend/internal/plugins/card_refresh_test.go","apps/backend/internal/plugins/card_refresh_runner.go","apps/backend/internal/plugins/card_refresh_runner_test.go","apps/backend/internal/plugins/card.go","apps/backend/internal/plugins/card_store.go","apps/backend/internal/plugins/card_data.go","apps/backend/internal/plugins/card_handlers.go","apps/backend/internal/backendapp/card_refresh.go","apps/backend/internal/backendapp/main.go","apps/backend/pkg/websocket/actions.go","apps/backend/internal/mcp/server/plugin_refresh_tool.go","apps/backend/internal/mcp/server/plugin_tools.go","apps/backend/internal/mcp/handlers/plugin_refresh.go","apps/backend/internal/mcp/handlers/plugin_authoring.go","apps/backend/internal/mcp/profile/builtin_catalog.go","apps/backend/internal/sysprompt/sysprompt.go"],"scenarios":[{"id":"schedule","ac":["AC-PLUGINS-CARDREFRESH-001.1","AC-PLUGINS-CARDREFRESH-001.3","AC-PLUGINS-CARDREFRESH-003.1"],"setup":"live, removed and static cards","action":"set, replace, timezone selection and remove schedules","expected":"30-minute minimum, timezone precedence and three-card limit","check":"Go TestCardRefreshSet","surfaces":[],"owner":"01-server"},{"id":"due","ac":["AC-PLUGINS-CARDREFRESH-001.2","AC-PLUGINS-CARDREFRESH-002.2"],"setup":"fake clock and sender","action":"restart, busy chat, slow update, removed then undone card","expected":"one send per due time and no duplicate after restart","check":"Go TestCardRefreshRunDue","surfaces":[],"owner":"01-server"},{"id":"failure","ac":["AC-PLUGINS-CARDREFRESH-003.2"],"setup":"silent agent, transient check error and deleted chat","action":"run due and stop","expected":"three failures, transient retry, gone-chat pause and clean shutdown","check":"Go TestCardRefreshFailures","surfaces":[],"owner":"01-server"}]}
```

## Verification

```bash
cd apps/backend && env -i HOME=$HOME PATH=$PATH go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... ./internal/sysprompt ./internal/backendapp -count=1
cd apps/backend && gofmt -l internal pkg
```

## Files likely touched

- `apps/backend/internal/plugins/card_refresh.go`
- `apps/backend/internal/plugins/card_refresh_test.go`
- `apps/backend/internal/plugins/card_refresh_runner.go`
- `apps/backend/internal/plugins/card_refresh_runner_test.go`
- `apps/backend/internal/plugins/card.go`
- `apps/backend/internal/plugins/card_store.go`
- `apps/backend/internal/plugins/card_data.go`
- `apps/backend/internal/plugins/card_handlers.go`
- `apps/backend/internal/backendapp/card_refresh.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/mcp/server/plugin_refresh_tool.go`
- `apps/backend/internal/mcp/server/plugin_tools.go`
- `apps/backend/internal/mcp/handlers/plugin_refresh.go`
- `apps/backend/internal/mcp/handlers/plugin_authoring.go`
- `apps/backend/internal/mcp/profile/builtin_catalog.go`
- `apps/backend/internal/sysprompt/sysprompt.go`
