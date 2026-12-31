---
status: draft
system: tasks
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
---

# Agent Subscriptions System Design, Part 2: MCP Contract

Delivery status: PR 6188 exposes session and task targets only. GitHub and
GitLab change-request targets are deferred to Task 03. The `plugin:` target,
subscribe `ref` field, and list `sources` option are planned for Task 07 and
are not accepted by the delivered tools yet.

## Purpose and boundaries

This part defines the exact agent-facing contract: the built-in package,
three tool definitions, response and error shapes, and the wake text. The
behavior behind each call, including admission, evaluation and delivery, is in
[agent subscriptions](agent-subscriptions.md). Future Task 07 plugin admission
and reports are in
[plugin subscription sources](../../plugins/system-design/agent-subscription-sources.md).

Every agent that receives these tools pays for their definitions in context on
every turn, while few turns use them. The contract therefore keeps the tool
count, definition text and response size small, and reads as plain text
without examples.

## Requirement mapping

| Requirement                         | Section                                                                                               |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `REQ-TASKS-AGENT-SUBSCRIPTIONS-001` | [Package](#package), [Tools](#tools), [Responses](#responses), [Errors](#errors), [Budgets](#budgets) |
| `REQ-TASKS-AGENT-SUBSCRIPTIONS-004` | [Wake text](#wake-text)                                                                               |

## Package

The tools form a new optional built-in package instead of joining Core:

| Field          | Value                                                                                    |
| -------------- | ---------------------------------------------------------------------------------------- |
| `PackageID`    | `subscriptions` (`PackageSubscriptions` in `mcp/profile/builtin_packages.go`)            |
| Runtime name   | `kandev-subscriptions`                                                                   |
| Default policy | `default`: selected unless workspace or task package policy removes it                   |
| Surfaces       | Kanban task and automation. Office, configuration and external surfaces are not eligible |
| Tools          | `subscribe_kandev`, `unsubscribe_kandev`, `list_subscriptions_kandev`                    |

Changes follow the existing package pattern:

- `PackageEligible` admits `PackageSubscriptions` for `SurfaceKanbanTask` and
  `SurfaceAutomation`. `BuiltinPackageCatalog` adds the descriptor, and
  `builtinToolPackages` in `mcp/profile/builtin_catalog.go` maps the three
  tools to it.
- `registerBuiltinPackage` in `mcp/server/builtin_registration.go` calls
  `registerSubscriptionTools`. The tools are also added to
  `mcp/server/tool_argument_validation.go`, and their WebSocket actions to
  `pkg/websocket/actions.go`.
- `sysprompt/builtin_packages.go` sets `subscriptions_section` only when the
  manifest includes the package. `config/prompts/kandev-context.md` places
  `{subscriptions_section}` after `{walkthrough_section}`. The section is:

  ```text
  - subscribe_kandev: observe by default; mode=wait blocks settlement. Wakes may coalesce; reread target state.
  ```

- The web package settings add `builtinMcp.packages.subscriptions.label` and
  `.description` in every locale.
- The web allowlists accept the new ID, or manifests that include it are
  rejected: the `BuiltinMCPPackage` union in `lib/types/builtin-mcp.ts`,
  `PACKAGES` in
  `lib/state/slices/session-runtime/builtin-mcp-validation.ts`, the package
  and reserved-name lists in
  `components/task/chat/mcp-explorer/builtin-mcp-view-model.ts`, the known
  servers in `components/task/chat/mcp-explorer/builtin-provider-binding.ts`,
  and `KANDEV_SERVER_NAMES` in
  `components/task/chat/messages/kandev/parse.ts`, so tool-call cards
  recognize `kandev-subscriptions`.

A separate server lets clients that load tool schemas on demand skip the three
definitions until an agent searches for them. Removing the package removes
the tools. Existing rows still deliver wakes, and users end them from the
Subscriptions panel.

## Tools

Schemas set `additionalProperties: false`. Property descriptions are omitted
where the tool description already defines the value.

PR 6188 ships the session and task targets with `settled`, `needs_input` and
`failed` events only. Linked GitHub/GitLab change-request targets and events
are a Task 03 extension. Plugin targets, `ref` and source listing with
`sources` are Task 07 extensions. These extensions are not accepted by the
tools shipped in PR 6188.

### `subscribe_kandev`

Description:

```text
Get a queued message when a session or task changes; returns at once. Use instead of polling. target: session:<id> or task:<id>. events: settled|needs_input|failed. Endings always arrive. Same target replaces events. mode: observe (new default) or wait (blocks settlement); omitted preserves existing mode. Max 20.
```

Input schema:

```json
{
  "type": "object",
  "properties": {
    "target": { "type": "string" },
    "events": { "type": "array", "items": { "type": "string" }, "minItems": 1 },
    "mode": { "type": "string", "enum": ["observe", "wait"] }
  },
  "required": ["target", "events"],
  "additionalProperties": false
}
```

Target grammar, checked before any store call. Only session and task targets
are supported in PR 6188; change-request and plugin rows are future extensions:

| Form                                                       | Kind           | Notes                                        |
| ---------------------------------------------------------- | -------------- | -------------------------------------------- |
| `session:<session_id>`                                     | session        |                                              |
| `task:<task_id>`                                           | task           |                                              |
| `https://…/pull/<n>` or `https://…/-/merge_requests/<iid>` | change request | Tasks 03 and 09 extension; parsing and linking rules in [part 3](agent-subscriptions-change-requests.md) |
| `plugin:<plugin_id>/<source_key>`                          | plugin         | Task 07 extension; split on the last `/`; `ref` required |

In the future Task 07 extension, `ref` is required for plugin targets and
rejected for other kinds. The delivered tools reject `ref` as an unsupported
property. Duplicate events are removed. Event names are case-sensitive.

### `unsubscribe_kandev`

Description: `Stop one of your subscriptions.`

```json
{
  "type": "object",
  "properties": { "subscription_id": { "type": "string" } },
  "required": ["subscription_id"],
  "additionalProperties": false
}
```

### `list_subscriptions_kandev`

Description: `List your active subscriptions.`

The `sources` argument is a Task 07 extension and is not accepted by the
delivered tool. When Task 07 ships, `sources=true` will add subscribable plugin
sources to the response.

```json
{
  "type": "object",
  "additionalProperties": false
}
```

Built-in kinds are not listed, because the subscribe description already
names them. The separate `list_subscription_sources_kandev` tool from earlier
drafts is replaced by the future Task 07 `sources` extension.

## Mode and notification semantics

Subscribe and every list item include `mode: "observe" | "wait"`. Omitted
mode preserves an existing row; new rows default to observe, while upgrade
migration preserves old rows as wait. Invalid modes return `invalid_argument`.
Cycle rejection precedes atomic event/mode update, using `would_never_settle`.
See [lifecycle contract](agent-subscription-lifecycle.md).

Every wake includes `Read current target state; notifications may coalesce.`
within the existing 600-character bound. Trim optional detail first. Responses
retain the 400-byte bound; mode is mandatory and optional detail/label is
shortened by Unicode code point. Definitions remain within the 1,600-byte
combined budget and prompt guidance within 160 bytes.

## Responses

Results are one compact JSON object in a single text content item, without
whitespace. Empty or default optional fields are omitted; effective `mode` is always present.

**Subscribe:**

```json
{
  "id": "3f2a…",
  "label": "Session \"API worker\" in task \"Add billing\"",
  "events": ["failed", "settled"],
      "mode": "observe",
  "state": "running",
  "created": true
}
```

`created` is `false` when an existing row's events were replaced. `detail` is
added when it adds information, at most 200 characters.

`state` is a closed set per kind. PR 6188 returns session and task states;
change-request states are a Task 03 extension and plugin states are a Task 07
extension:

| Kind           | `state` values                                                                                                                          | `detail`                                                                               |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| session        | `running`, `waiting`, `needs_input`, `settled`, `failed`                                                                                | `waiting` names the blocker: `background work`, `blocking waits`, `queued messages` |
| task           | same as session, aggregated: `needs_input` or `failed` if any session is, else `running` or `waiting` if any session is, else `settled` | `2 of 3 sessions settled`                                                              |
| change request | `checks_running`, `checks_stalled`, `checks_passed`, `checks_failed`, `checks_skipped`, `no_checks` | `18 passed, 1 unfinished: Full CI Gate; 1 unresolved thread` |
| plugin         | `active`                                                                                                                                | Plugin `current_state`, sanitized, quoted                                              |

`waiting` means the latest turn finished but a settled blocker remains.
`running` means a turn is in progress.

**Unsubscribe:** `{"id":"3f2a…","ended":true}`. When the caller owns the row
but it has already ended, the response is `{"id":"3f2a…","ended":false}` and
not an error.

**List:**

The delivered response includes `subscriptions` only. The `sources` member
below is a Task 07 extension and is not returned by the tools shipped in PR
6188.

```json
{
  "subscriptions": [
    {
      "id": "3f2a…",
      "target": "session:9b1c…",
      "label": "Session \"API worker\" in task \"Add billing\"",
      "events": ["failed", "settled"],
      "mode": "observe",
      "last": "settled",
      "last_at": "2026-12-24T10:02:11Z"
    }
  ],
  "sources": [
    {
      "target": "plugin:acme-deploy/deploy",
      "label": "Acme Deploy: Deployment",
      "description": "A service deployment in one environment.",
      "events": ["failed", "succeeded"],
      "end_events": ["decommissioned"],
      "ref": { "env": "staging|prod", "service": "string" },
      "required": ["env", "service"]
    }
  ]
}
```

- Subscription rows add `ref` for plugin targets in the Task 07 extension.
  `pending: true` marks a wake recorded but not yet queued. `last` and
  `last_at` are omitted before the first wake.
- `sources` is present only when requested. Its `ref` field flattens the
  source's `ref_schema` to one type per property in the Task 07 extension. The
  automation schema dialect allows only `string`, `boolean` and `string[]`, so
  the values are those three, or enum values joined with `|`. It lists at most
  50 sources ordered by plugin then source key, and adds `"truncated":true`
  when there are more.

## Errors

Rejections are tool results with `isError: true` and one text item:
`{"error":"<code>","message":"<one sentence, at most 160 characters>"}`.
Codes are stable. Messages may change. The tool shipped in PR 6188 supports
the session and task errors; change-request errors are a Task 03 extension and
plugin-specific errors are a Task 07 extension.

| Code                 | When                                                                                             | Message carries                          |
| -------------------- | ------------------------------------------------------------------------------------------------ | ---------------------------------------- |
| `no_session`         | Caller principal has no task session                                                             |                                          |
| `invalid_argument`   | Bad JSON, unknown property, bad target syntax or empty events; Task 07 adds `ref` on a non-plugin target | The problem                              |
| `not_found`          | Target or subscription missing, in another workspace, or owned by another session; Task 07 adds plugin targets |                                          |
| `self_target`        | Target is the calling session                                                                    |                                          |
| `target_ended`       | Target session or task ended; Task 03 adds change requests and Task 07 adds plugin targets        | The end state                            |
| `unsupported_event`  | Event not supported by the target kind or source                                                 | Valid events for that target             |
| `would_never_settle` | Any blocking wait dependency cycle, including task aggregation                               |                                          |
| `limit_reached`      | 20 active subscriptions and a new target                                                         |                                          |
| `not_linked`         | Task 03 extension: change request not linked to the caller's task, or detached                   | How to link it                           |
| `source_unavailable` | Task 07 extension: plugin source unknown, disabled, unapproved or unsupported                    | `list_subscriptions_kandev sources=true` |
| `invalid_ref`        | Task 07 extension: `ref` fails the source schema, or the plugin answers `invalid`                | First failing field                      |
| `forbidden`          | Task 07 extension: plugin answers `forbidden`                                                    | Sanitized plugin reason                  |
| `unavailable`        | Transient store failure; Task 07 adds plugin timeouts and transport errors. The only retryable code | `Retry later.`                         |

Errors never list all subscriptions or all sources, so a rejection stays
small.

## Wake text

Each wake is at most 600 characters, rendered by the host from a template:

```text
<kandev-system>[kandev subscription=3f2a… event=failed occurrence=abc1234]
Target: session:9b1c…
Read current target state; notifications may coalesce.
Stop: unsubscribe_kandev subscription_id=3f2a…</kandev-system>
**API worker** in "Add billing" failed: process exited.
```

- The `kandev-system` block is for the agent. Chat hides it, and the raw
  message view still shows it.
- Its first line is fixed and machine-readable. It carries the full
  subscription ID. `occurrence` is a short reference: the stored occurrence ID
  without its subscription and event prefix, replaced by the first 16 hex
  characters of its SHA-256 when longer than 32 characters. The full occurrence
  ID stays in the message metadata. The
  `Target:` line carries `session:<id>`, `task:<id>` or
  `owner/repo#N head <short SHA>` (`group/project!N` on GitLab). The last line
  is the stop hint for a non-final wake, or `Subscription ended.` for a final
  notice.
- A `checks_stalled` block adds `Something may be blocking CI, such as a
  missing label or approval. Investigate.`
- The visible line is one plain sentence for the user, without IDs, commit
  SHAs or the word "settled". Chat labels the message "Subscription", not as
  a workflow step.

The visible line starts with a bold subject:

| Target                               | Subject                                          |
| ------------------------------------ | ------------------------------------------------ |
| Session in the subscriber's own task | `**<session name>**`                             |
| Session in another task              | `**<session name>** in "<task title>"`           |
| Unnamed session                      | `**Agent session**`, with the same task suffix   |
| Deleted session or task              | The same, from the quoted names in the stored label. An ID used there as a name reads `**Agent session**` or `**Task**` |
| Task                                 | `Task **<task title>**`                          |
| Pull or merge request                | `**PR #N**` or `**MR !N**`                       |

| Event                      | Text after the subject                                                                          |
| -------------------------- | ----------------------------------------------------------------------------------------------- |
| `settled`                  | ` finished its turn.` For a task with several sessions: `: all N sessions finished.` or `: N finished, M ended.` |
| `needs_input`              | ` is waiting for an answer.` or ` needs permission for <tool>.`                                 |
| `failed`                   | ` failed: <failure kind>.` using the session's recorded failure classification, never log output |
| `ended` (final)            | ` completed.`, ` was cancelled.`, ` was archived.`, ` was deleted.`, otherwise ` ended.`         |
| `checks_finished`          | `: CI passed, N passed, K skipped.`, `: CI failed, N passed, M failed (<names>), K skipped.` or `: CI finished, all K checks skipped.` Zero counts are omitted. At most 5 names, then `+N more` |
| `checks_stalled`           | `: CI stuck for N min, waiting on <name> ("<description>").` At most 3 checks, then `+N more`. Without reported checks: `: no CI checks appeared for N min.` |
| `new_feedback`             | Increases only: `: changes requested, 1 new approval, 3 new comments, 2 unresolved threads.` A state change without a new approval reads `changes requested`, `approved`, otherwise `review status changed` |
| `merged`, `closed` (final) | ` was merged.` or ` was closed without merging.`                                                |
| Plugin event               | Task 07 extension: `<event label>.` then `Plugin-reported: "<summary>"`, summary at most 300 characters |
| Plugin terminal event      | Task 07 extension: as a plugin event, then `Subscription ended.` in the block                   |

A stall states facts and leaves the diagnosis to the agent:

```text
<kandev-system>[kandev subscription=3f2a… event=checks_stalled occurrence=9c1e4b7a20d35f68]
Target: acme/app#482 head abc1234
Something may be blocking CI, such as a missing label or approval. Investigate.
Read current target state; notifications may coalesce.
Stop: unsubscribe_kandev subscription_id=3f2a…</kandev-system>
**PR #482**: CI stuck for 10 min, waiting on Full CI Gate ("Add run-full-ci after review").
```

At least 200 of the 600 characters are reserved for the visible line. When the
block does not fit in the rest, the project path in `Target:` is shortened in
the middle; the number and head SHA always stay.
Descriptions are dropped before names, and names before counts, to stay within
the limit. `checks_stalled` is delivered to every `checks_finished`
subscription. It cannot be selected, so the tool definitions do not grow.

Every count uses the singular for one: `1 unresolved thread`, and
`CI finished, 1 check skipped.`

Names, titles, check names and descriptions are data. Session names and task
titles are cut to 60 characters, so the event text always fits. Only the
characters that would change formatting inside the line are escaped, because
the agent reads the same text: backslash, backtick, `*`, `_`, `~`, `[`, `]`
and `<`. The head SHA is a plain 12-character prefix.

Labels and check names are stripped of control characters and newlines before
rendering. The Task 07 extension applies the same rule to plugin text, which
appears only inside the quoted summary.

## Budgets

`mcp/server/builtin_catalog_test.go` enforces:

- The three registered definitions (name, description and input schema
  serialized as the server sends them) total at most 1,600 bytes.
- `subscriptions_section` is at most 160 bytes.

Handler tests enforce response bounds: subscribe and unsubscribe at most 400
bytes, list rows at most 400 bytes each, and every error message at most 160
characters. Task 07 adds the 600-byte source-entry bound. The renderer test
enforces the 600-character wake limit.

## Verification

- Catalog tests: package membership and eligibility per surface, default
  selection, removal through task policy, and the budgets above.
- Handler tests shipped in PR 6188: session/task targets and `invalid_argument`
  cases, each supported error code, `created` true and false, `ended` true and
  false, and state mapping for each shipped kind.
- Prompt tests: `subscriptions_section` is present only with the package.
- Renderer tests: one golden wake per shipped event. Task 03/07 add
  change-request and plugin wake cases; Task 07 also tests plugin-text
  sanitizing.

## Related decisions

- [Session-owned agent subscriptions](../../../decisions/2026-12-24-session-owned-agent-subscriptions.md)
- [MCP tool name stability](mcp-tool-name-stability.md)
