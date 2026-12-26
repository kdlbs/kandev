---
status: draft
system: tasks
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
---

# Agent Subscriptions System Design, Part 2: MCP Contract

Delivery status: PR 6188 exposes session and task targets only. GitHub and
GitLab change-request targets and plugin sources are not shipped yet.

## Purpose and boundaries

This part defines the exact agent-facing contract: the built-in package,
three tool definitions, response and error shapes, and the wake text. The
behavior behind each call, including admission, evaluation and delivery, is in
[agent subscriptions](agent-subscriptions.md). Plugin admission and reports
are in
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
  - subscribe_kandev: get woken later by a session, task, PR/MR or plugin target instead of polling or waiting.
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

### `subscribe_kandev`

Description:

```text
Get a queued message when a target changes; returns at once. Use instead of polling. target: session:<id>, task:<id>, a linked PR/MR URL, or plugin:<plugin>/<source> with ref. events: session/task settled|needs_input|failed; PR/MR checks_finished|new_feedback; plugin events via list_subscriptions_kandev sources=true. Endings always arrive. Same target again replaces events. Max 20.
```

Input schema:

```json
{
  "type": "object",
  "properties": {
    "target": { "type": "string" },
    "events": { "type": "array", "items": { "type": "string" }, "minItems": 1 },
    "ref": { "type": "object", "description": "Plugin target fields" }
  },
  "required": ["target", "events"],
  "additionalProperties": false
}
```

Target grammar, checked before any store or plugin call:

| Form                                                       | Kind           | Notes                                        |
| ---------------------------------------------------------- | -------------- | -------------------------------------------- |
| `session:<session_id>`                                     | session        |                                              |
| `task:<task_id>`                                           | task           |                                              |
| `https://…/pull/<n>` or `https://…/-/merge_requests/<iid>` | change request | Parsing and linking rules in the main design |
| `plugin:<plugin_id>/<source_key>`                          | plugin         | Split on the last `/`; `ref` required        |

`ref` is rejected for every kind except plugin. Duplicate events are
removed. Event names are case-sensitive.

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

Description: `List your active subscriptions. sources=true adds subscribable plugin sources.`

```json
{
  "type": "object",
  "properties": { "sources": { "type": "boolean" } },
  "additionalProperties": false
}
```

Built-in kinds are not listed, because the subscribe description already
names them. The separate `list_subscription_sources_kandev` tool from earlier
drafts is replaced by `sources`.

## Responses

Results are one compact JSON object in a single text content item, without
whitespace. Empty or default fields are omitted.

**Subscribe:**

```json
{
  "id": "3f2a…",
  "label": "Session \"API worker\" in task \"Add billing\"",
  "events": ["failed", "settled"],
  "state": "running",
  "created": true
}
```

`created` is `false` when an existing row's events were replaced. `detail` is
added when it adds information, at most 200 characters.

`state` is a closed set per kind:

| Kind           | `state` values                                                                                                                          | `detail`                                                                               |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| session        | `running`, `waiting`, `needs_input`, `settled`, `failed`                                                                                | `waiting` names the blocker: `background work`, `own subscriptions`, `queued messages` |
| task           | same as session, aggregated: `needs_input` or `failed` if any session is, else `running` or `waiting` if any session is, else `settled` | `2 of 3 sessions settled`                                                              |
| change request | `checks_running`, `checks_passed`, `checks_failed`, `checks_skipped`, `no_checks`                                                       | `12/14 passed, 2 running; 1 unresolved thread`                                         |
| plugin         | `active`                                                                                                                                | Plugin `current_state`, sanitized, quoted                                              |

`waiting` means the latest turn finished but a settled blocker remains.
`running` means a turn is in progress.

**Unsubscribe:** `{"id":"3f2a…","ended":true}`. When the caller owns the row
but it has already ended, the response is `{"id":"3f2a…","ended":false}` and
not an error.

**List:**

```json
{
  "subscriptions": [
    {
      "id": "3f2a…",
      "target": "session:9b1c…",
      "label": "Session \"API worker\" in task \"Add billing\"",
      "events": ["failed", "settled"],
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

- Subscription rows add `ref` for plugin targets and `pending: true` when a
  wake is recorded but not yet queued. `last` and `last_at` are omitted
  before the first wake.
- `sources` is present only when requested. Its `ref` field flattens the
  source's `ref_schema` to one type per property. The automation schema
  dialect allows only `string`, `boolean` and `string[]`, so the values are
  those three, or enum values joined with `|`. It lists at most 50 sources ordered by plugin then
  source key, and adds `"truncated":true` when there are more.

## Errors

Rejections are tool results with `isError: true` and one text item:
`{"error":"<code>","message":"<one sentence, at most 160 characters>"}`.
Codes are stable. Messages may change.

| Code                 | When                                                                                             | Message carries                          |
| -------------------- | ------------------------------------------------------------------------------------------------ | ---------------------------------------- |
| `no_session`         | Caller principal has no task session                                                             |                                          |
| `invalid_argument`   | Bad JSON, unknown property, bad target syntax, empty events, `ref` on a non-plugin target        | The problem                              |
| `not_found`          | Target, subscription or plugin target missing, in another workspace, or owned by another session |                                          |
| `self_target`        | Target is the calling session                                                                    |                                          |
| `target_ended`       | Target session, task or plugin target ended; change request merged, closed or locked             | The end state                            |
| `unsupported_event`  | Event not supported by the target kind or source                                                 | Valid events for that target             |
| `would_never_settle` | `settled` on the caller's own task, or a reciprocal `settled` pair                               |                                          |
| `limit_reached`      | 20 active subscriptions and a new target                                                         |                                          |
| `not_linked`         | Change request not linked to the caller's task, or detached                                      | How to link it                           |
| `source_unavailable` | Plugin or source unknown, disabled, unapproved or unsupported                                    | `list_subscriptions_kandev sources=true` |
| `invalid_ref`        | `ref` fails the source schema, or the plugin answers `invalid`                                   | First failing field                      |
| `forbidden`          | Plugin answers `forbidden`                                                                       | Sanitized plugin reason                  |
| `unavailable`        | Plugin timeout, transport error, or a transient store failure. The only retryable code           | `Retry later.`                           |

Errors never list all subscriptions or all sources, so a rejection stays
small.

## Wake text

Each wake is at most 600 characters, rendered by the host from a template:

```text
[kandev subscription=3f2a… event=checks_finished occurrence=3f2a…:checks_finished:abc1234]
PR github.com/acme/api#812: checks finished, failed. Head abc1234: 12 passed, 2 failed, 1 skipped. Failed: lint, e2e (+1 more).
Stop: unsubscribe_kandev subscription_id=3f2a…
```

- Line 1 is fixed and machine-readable. It carries the full IDs.
- Line 2 is `<label>: <event phrase>. <detail>`.
- Line 3 is the stop hint for a non-final wake, or `Subscription ended.` for
  a final notice.

Per-event detail:

| Event                      | Phrase and detail                                                                               |
| -------------------------- | ----------------------------------------------------------------------------------------------- |
| `settled`                  | `settled.` For a task: `All N sessions settled.` or `N settled, M ended.`                       |
| `needs_input`              | `needs input: question.` or `needs input: permission for <tool>.`                               |
| `failed`                   | `failed: <failure kind>.` using the session's recorded failure classification, never log output |
| `ended` (final)            | `ended: completed`, `cancelled`, `archived` or `deleted`                                        |
| `checks_finished`          | Result, short head SHA, counts, and at most 5 failed check names with `(+N more)`               |
| `new_feedback`             | Increases only: `+1 review (changes requested), +3 comments. Unresolved threads: 2.`            |
| `merged`, `closed` (final) | `merged.` or `closed without merging.`                                                          |
| Plugin event               | `<event label>.` then `Plugin-reported: "<summary>"`, summary at most 300 characters            |
| Plugin terminal event      | As a plugin event, then `Subscription ended.`                                                   |

Labels, check names and plugin text are stripped of control characters and
newlines before rendering. Plugin text appears only inside the quoted
summary.

## Budgets

`mcp/server/builtin_catalog_test.go` enforces:

- The three registered definitions (name, description and input schema
  serialized as the server sends them) total at most 1,600 bytes.
- `subscriptions_section` is at most 160 bytes.

Handler tests enforce response bounds: subscribe and unsubscribe at most 400
bytes, list rows at most 400 bytes each, source entries at most 600 bytes
each, and every error message at most 160 characters. The renderer test
enforces the 600-character wake limit.

## Verification

- Catalog tests: package membership and eligibility per surface, default
  selection, removal through task policy, and the budgets above.
- Handler tests: each target form and the `invalid_argument` cases, each error
  code, `created` true and false, `ended` true and false, the `sources` flag
  and truncation, and the state mapping for each kind.
- Prompt tests: `subscriptions_section` is present only with the package.
- Renderer tests: one golden wake per event row above, and plugin text
  sanitizing.

## Related decisions

- [Session-owned agent subscriptions](../../../decisions/2026-12-24-session-owned-agent-subscriptions.md)
- [MCP tool name stability](mcp-tool-name-stability.md)
