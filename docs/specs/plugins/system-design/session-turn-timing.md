---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-SESSION-TURNS-001
---

# Plugin session turn timing system design

## Purpose and boundaries

The plugin system owns the public Host method, authorization, and pagination.
The task service owns the source query and the rules for visible turn history.
This method follows the existing typed, capability-gated Host read pattern.
[Host data API decision](../../../decisions/0043-plugin-host-data-api.md).

## Requirement mapping

The suffixes refer to `AC-PLUGINS-SESSION-TURNS-001`.

| Criteria | Design sections |
| --- | --- |
| .1, .3 | [Source query](#source-query) |
| .2 | [Public contract](#public-contract) |
| .4 | [Authorization](#authorization) |
| .5 | [Paging and errors](#paging-and-errors) |
| .6, .7 | [Compatibility and persistence](#compatibility-and-persistence) |

## Public contract

Add `ListSessionTurnsExact` to the `kandev.plugin.v1.Host` gRPC service. The
request contains `request_id`, `workspace_id`, `task_id`, `session_id`, optional
`started_from` and `started_before` timestamps, and `ExactReadPage`. An empty
selector field means it is absent. Exactly one selector must contain a bounded ID.

The response contains `ExactReadPageInfo` and items with these fields.

| Field | Representation |
| --- | --- |
| `turn_id` | Opaque ID from the stored turn |
| `session_id` | Opaque ID from the turn's parent session |
| `started_at` | UTC RFC3339Nano string |
| `completed_at` | Optional UTC RFC3339Nano string |

The SDK represents `completed_at` as `*string`. The adapter preserves timestamp
precision and presence. For an abandoned turn that Kandev settled at zero
duration, the two timestamps are equal.

The public entry point is `pluginsdk.HostSessionTurns(host)`. It returns an
optional `SessionTurnReader` with `ListSessionTurns(ctx, SessionTurnQuery)`.
The SDK uses the extension pattern from the automation history reader.
[Automation history design](automation-history-reads.md#public-contract).

## Source query

Add `ListSessionTurnTimings` to `task/service.Service` and its `TurnRepository`.
The task service applies the existing workspace read check and validates that
the workspace is explicit. The Host uses a narrow type assertion on `taskData`.
Backend assembly already passes the task service through `SetDataSources`.

The repository uses one statement on `r.ro`. A common table expression resolves
the selected task or session inside `tasks.workspace_id`. The timing query
joins the target to `task_sessions` and `task_session_turns`. The session's
parent task determines ownership. The query omits filters on task archive or
session state so retained history stays available in its current workspace.

The query reuses `turnHistoryPredicate` and excludes rows matched by
`turnLifecycleOnlyPredicate`. A pending reservation with a persisted message is
visible under the existing history rule. The query can use these predicates
without selecting message content or turn metadata.
[Turn history rules](../../tasks/system-design/clarification-active-lifecycle.md#api-surface).

Apply the optional start-time bounds before the row limit. Order by
`started_at` and turn ID, both ascending. The repository returns four scalar
fields per item. A left join from the scoped target yields an empty result
with a visible target flag when the target exists without matching turns.
Zero matching target rows indicate a missing or out-of-scope target.

## Authorization

Require `api_read: [session_turns]` and the active workspace grant
`host.v2.read:session_turns`. A dedicated grant lets an owner approve access
to detailed turn timing independently of the session summary grant.
`exactReadAdmission` uses the caller's installation and current approval.
The Host applies that check before loading source data or using a snapshot.

The first page reads ownership and timing in the same SQL statement. For a
continuation, the Host uses the same scoped statement with a zero row limit.
The statement then reads target visibility only. The Host can return cached
timing after that check succeeds. If the task transfer commits before the scope
check, the old workspace cannot continue either selector. The new workspace
can read history with its own grant. [Task transfer design](../../tasks/system-design/cross-workspace-task-transfer.md).

## Paging and errors

Use `exactPage` and the existing snapshot store. Parse time bounds as RFC3339
timestamps and normalize them to UTC for the filter digest. `started_from` is
inclusive. `started_before` is exclusive. If both bounds are present, the
inclusive bound must be earlier than the exclusive bound. A continuation
repeats the selector and bounds, snapshot version, and cursor. The snapshot
freezes the public values from the first query. A new query can observe
completions or newly recorded turns.

The snapshot has a five-minute lifetime and limits of 5,000 rows and 8 MiB.
The page size is at most 200 rows. The initial query reads at most 5,001 rows
so it can detect overflow. After `ResourceExhausted`, the plugin can select one
session or a smaller time range. The smaller query must also fit the limits.

| Condition | gRPC result |
| --- | --- |
| Missing or malformed identifiers, invalid time bounds, or malformed cursor | `InvalidArgument` |
| Missing capability grant or revoked approval | `PermissionDenied` |
| Missing or foreign target in an authorized request | `NotFound` |
| Expired snapshot, changed filters, or replaced approval revision | `FailedPrecondition` |
| Snapshot row or byte limit exceeded | `ResourceExhausted` |
| Missing reader or storage error | `Unavailable` with a bounded message |

The existing snapshot identity binds continuations to the installation,
workspace, method, normalized filters, and approval revision. The Host
preserves request cancellation and deadline status. A valid empty query
returns a complete empty page.

## Compatibility and persistence

Use the existing `Host` and `ExactQueryManager` interfaces as the base SDK
contracts. The new method is an optional extension and an additive RPC.
The generated gRPC method uses the existing capability-call classification.
An older server can return `Unimplemented` even when the SDK provides the wrapper.
Register the operation with `GetCapabilityContext`. `Supported` reflects the
configured timing reader. `Authorized` reflects the current workspace approval.

The reader uses retained rows and the existing SQLite and PostgreSQL schema.
A new read observes the currently retained history. Snapshots expire under
the existing exact-read policy. This path uses the existing read diagnostics.
It returns timing data only and has no task lifecycle effects.

## Related documents

- [Requirement](../requirements/session-turn-timing.md).
- [Implementation plan](../../../plans/plugin-session-turn-timing/plan.md).
