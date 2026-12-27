---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-001
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-002
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-003
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-004
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-005
---

# Plugin Agent Subscription Sources System Design

Delivery status: this is a future extension. Plugin subscription sources are
not shipped in PR 6188; their implementation work remains pending.

## Purpose and boundaries

The plugin system owns the `subscription_sources` manifest contribution, the
source protocol between host and plugin, and the capability that authorizes
it. The task system owns the subscription rows, admission, occurrence
recording, wake delivery, fencing and the panel, as defined in
[agent subscriptions](../../tasks/system-design/agent-subscriptions.md).
This design adds a fourth target kind, `plugin`, to that model and routes
plugin reports into its delivery pipeline. It does not add a second queue,
store or panel.

The pattern follows [automation conditions](automation-webhook-adapters.md):
a bounded manifest declaration, an optional SDK interface whose absence makes
the contribution unavailable, and Host v2 exact commands authorized through
[capability approval](capability-approval.md).

## Requirement mapping

| Requirement                            | Design section                                                                 |
| -------------------------------------- | ------------------------------------------------------------------------------ |
| `REQ-PLUGINS-SUBSCRIPTION-SOURCES-001` | [Manifest contribution](#manifest-contribution), [Availability](#availability) |
| `REQ-PLUGINS-SUBSCRIPTION-SOURCES-002` | [MCP surface](#mcp-surface), [Admission](#admission)                           |
| `REQ-PLUGINS-SUBSCRIPTION-SOURCES-003` | [Protocol](#protocol), [Reports](#reports), [Security](#security)              |
| `REQ-PLUGINS-SUBSCRIPTION-SOURCES-004` | [Reconciliation](#reconciliation), [Plugin lifecycle](#plugin-lifecycle)       |
| `REQ-PLUGINS-SUBSCRIPTION-SOURCES-005` | [Read model and frontend](#read-model-and-frontend)                            |

## Components

| Component            | Location                                                                                                                      | Responsibility                                                                              |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| Manifest             | `apps/backend/internal/plugins/manifest/subscription_sources.go`                                                              | `SubscriptionSource` type and validation                                                    |
| Proto and SDK        | `pluginsdk/proto/kandev/plugin/v1/plugin.proto`, `pluginsdk/subscription_sources.go`, `pluginsdk/host_call_classification.go` | RPCs, optional `SubscriptionSource` plugin interface, `HostSubscriptionSources` host reader |
| Host source service  | `apps/backend/internal/plugins/subscription_sources.go`                                                                       | Availability, describe calls, lifecycle notifications                                       |
| Host exact commands  | `apps/backend/internal/plugins/host_exact_subscription_sources.go`                                                            | Report and list Host RPCs, authorization, rate limit                                        |
| Orchestrator adapter | `apps/backend/internal/orchestrator/agent_subscriptions_eval_plugin.go`                                                       | Plugin admission branch, report evaluation, reconcile, source removal                       |
| Wiring               | `apps/backend/internal/backendapp/`                                                                                           | Injects each side's narrow interface into the other                                         |
| Fixture              | `apps/backend/cmd/plugin-fixture/subscription_sources.go`                                                                     | Test source `deploy` and a webhook that reports through the host                            |

The plugins package does not import the orchestrator. The orchestrator
defines `PluginSubscriptionSources` (list, availability, describe) and the
plugins service satisfies it. The plugins package defines
`AgentSubscriptionSink` (report, reconcile, end source, drop events) and the
orchestrator adapter satisfies it. `backendapp` sets both through
`Service.SetAgentSubscriptionSink` and the subscription service constructor,
like `SetAgentConversations`.

## Manifest contribution

```yaml
runtime: { type: binary }
capabilities:
  api_write: [agent_subscription_sources]
subscription_sources:
  - key: deploy
    label: Deployment
    description: A service deployment in one environment.
    events:
      - { name: succeeded, label: Succeeded }
      - { name: failed, label: Failed }
    terminal_events:
      - { name: decommissioned, label: Decommissioned }
    ref_schema:
      type: object
      properties:
        env: { type: string, enum: [staging, prod] }
        service: { type: string }
      required: [env, service]
      additionalProperties: false
```

`validateSubscriptionSources` in `manifest/subscription_sources.go` runs from
`Manifest.Validate` and enforces:

- at most 16 sources with unique keys matching `actionKeyPattern`;
- label and description of at most 200 characters, with optional
  `label_key` and `description_key` under the plugin localization contract;
- 1 to 16 `events` and at most 8 `terminal_events`, names matching
  `actionKeyPattern`, unique across both lists;
- `ref_schema` accepted by the existing `validAutomationSchema` dialect;
- `IsManaged()` and `api_write: agent_subscription_sources`, in the style of
  the `managed_agent_tools` rule.

`ManifestCapabilityIDs` derives `host.v2.write:agent_subscription_sources`,
so the existing approval ledger and upgrade review apply. The capability ID
alone does not change when sources change, so `ManifestCapabilityDigest` in
`plugins/approval.go` also hashes the canonical `subscription_sources`
(sources sorted by key, events and terminal events sorted, `ref_schema` as
canonical JSON) when the list is non-empty. Manifests without sources keep
their digest byte for byte, like `SourceIssueProviders`. Adding or changing a
source therefore sends an upgrade through `reviewInstalledApprovals`.
`Manifest.Clone` in `manifest/clone.go` deep-copies the sources, their event
lists and `ref_schema`.

## Availability

`Service.SubscriptionSourceAvailable(workspaceID, installationID, sourceKey)`
is true when all hold:

1. The record has that installation ID, status `StatusActive`, and declares
   the source.
2. The plugin process implements `DescribeSubscriptionTarget`. The first
   `Unimplemented` answer marks the plugin's sources unsupported until its
   next start.
3. `authorizePluginCapability` allows
   `host.v2.write:agent_subscription_sources` for the workspace.

`Service.SubscriptionSources(ctx, workspaceID)` lists available sources with
plugin ID, plugin name, installation ID and the declared metadata.

## Protocol

Plugin RPC, added to `service Plugin`:

```proto
rpc DescribeSubscriptionTarget(SubscriptionTargetRequest) returns (SubscriptionTargetResponse);

message SubscriptionTargetRequest {
  string workspace_id = 1;
  string source_key = 2;
  bytes ref = 3;            // JSON object validated against ref_schema
  string purpose = 4;       // "subscribe" or "reconcile"
}
message SubscriptionOccurrence {
  string event = 1;
  string occurrence_key = 2;
  string summary = 3;
}
message SubscriptionTargetResponse {
  string status = 1;        // active, ended, not_found, forbidden, invalid
  string reason = 2;
  string target_key = 3;
  string label = 4;
  string url = 5;
  string current_state = 6;
  repeated SubscriptionOccurrence current = 7;  // conditions true now
  string terminal_event = 8;                    // set when status is ended
}
```

Host RPCs, added to `service Host`, listed in `exactHostMethods` in
`plugins/host_exact.go` so `GetCapabilityContext` advertises them, and added
to `hostCallCallerExempt` in `pluginsdk/host_call_classification.go`, because
plugins call them from webhooks and pollers with no foreground caller:

```proto
rpc ReportSubscriptionOccurrenceExact(ReportSubscriptionOccurrenceExactRequest)
    returns (ReportSubscriptionOccurrenceExactResponse);
rpc ListSubscriptionTargetsExact(ListSubscriptionTargetsExactRequest)
    returns (ListSubscriptionTargetsExactResponse);
```

The report request carries `request_id`, `workspace_id`, `idempotency_key`,
`approval_revision`, `manifest_digest`, `source_key`, `target_key`, `event`,
`occurrence_key` and `summary`, and returns `HostCommandResult`. The list
request carries `request_id`, `workspace_id`, `approval_revision`,
`manifest_digest`, `source_key`, `cursor` and `limit` (at most 100), goes
through `exactReadAdmission`, and returns `{target_key, ref, events}` entries
and `next_cursor`. Both are authorized by
`host.v2.write:agent_subscription_sources`; there is no separate read
capability.

SDK: `pluginsdk.SubscriptionSource` is an optional plugin interface with
`DescribeSubscriptionTarget`, served like `AutomationAdapter`.
`pluginsdk.HostSubscriptionSources(host)` returns a
`SubscriptionSourceReporter` with `Report` and `ListTargets` through a type
assertion, like `HostStateKeys`, so existing `Host` and `ExactHost`
implementations keep compiling.

Bounds checked by the host on every response and request: `target_key` at
most 256 printable ASCII bytes without whitespace; `ref` at most 4 KiB;
`label` at most 120 characters; `current_state` at most 200 and `summary`
at most 300 characters; at most 16 `current` entries; `occurrence_key` at most 256 bytes.
Events and terminal events must be declared by the source. A response that
breaks a bound is treated as `invalid`.

## MCP surface

No tool is added. In the task system's `kandev-subscriptions` package
(`mcp/handlers/agent_subscriptions.go`), defined by the
[MCP contract](../../tasks/system-design/agent-subscriptions-mcp-contract.md):

- `subscribe_kandev` accepts `target: "plugin:<plugin_id>/<source_key>"`
  with `ref`.
- `list_subscriptions_kandev` with `sources: true` adds
  `Service.SubscriptionSources` for the caller's workspace, with `ref_schema`
  flattened to one type per property.
- Describe and availability failures map to the contract's
  `source_unavailable`, `invalid_ref`, `not_found`, `forbidden`,
  `target_ended` and `unavailable` codes.

## Admission

The plugin branch runs before the task system's admission transaction, because
a describe call can take up to 5 seconds and must not hold the workspace lock:

1. Resolve the plugin by ID and check availability. Check that each requested
   event is declared. Validate `ref` with the same value validator used for
   automation condition settings, including required fields.
2. Call `DescribeSubscriptionTarget` with `purpose: subscribe`, a 5-second
   deadline and the plugin dispatch lease from `beginPluginDispatch`.
   `not_found`, `forbidden`, `ended` and `invalid` reject with the plugin's
   reason; deadline or transport errors reject as retryable.
3. Build `target_key = plugin:<plugin_id>:<source_key>:<described key>`.
4. Run the task system's admission transaction from step 3 onward. The
   session/task dependency-cycle check does not add plugin-target edges.
   Effective observe/wait mode and delivery follow the
   [task lifecycle contract](../../tasks/system-design/agent-subscription-lifecycle.md). The baseline is the described
   `current` list. Immediately before commit, check availability again and
   abort if the installation changed.

Plugin columns on `agent_subscriptions`, all `NOT NULL DEFAULT ''`, are
created with the table by the task system, so no later migration is needed:
`plugin_installation_id`, `target_label` and `target_ref` (JSON). Plugin rows
set `target_task_id` to `''`, so they never appear in Watched by. An index on
`(plugin_installation_id, status)` serves lifecycle lookups. `target_url`
holds the optional described URL, and `last_observed_at` is updated on every
report or describe. End reason `source_removed` is added.

## Reports

`ReportSubscriptionOccurrenceExact` follows the `sendTaskMessageExact`
pattern:

1. Validate bounds and declaration. Check the manifest digest, then
   `authorizePluginCapability` for `host.v2.write:agent_subscription_sources`
   in the workspace.
2. Take a token from an in-memory bucket keyed by installation and workspace
   (120 per minute). An empty bucket returns `CommandRateLimited`.
3. Admit the request in the exact command store for idempotency, then call
   `AgentSubscriptionSink.ReportPluginOccurrence`.
4. The adapter loads active rows where `workspace_id`, `target_key` and
   `plugin_installation_id` all match the caller. No match returns
   `CommandNotFound`. For each row, it updates `last_observed_at`, then:
   - for a terminal event, it delivers the final notice and ends the row with
     `target_ended` through the task system's terminal end;
   - for a subscribed event whose `occurrence_key` differs from `last_key`, it
     records the occurrence and delivers it through the same pipeline as
     built-in events, with coalesce key `agent-subscription:<id>:<event>`.
5. Complete the command receipt with `CommandApplied`.

Wake text follows the contract's
[Wake text](../../tasks/system-design/agent-subscriptions-mcp-contract.md#wake-text):

```text
[kandev subscription=3f2a… event=failed occurrence=3f2a…:failed:dep-981]
Acme Deploy: Deployment "prod/api": Failed. Plugin-reported: "Health check timed out after 300 s."
Stop: unsubscribe_kandev subscription_id=3f2a…
```

Plugin text is stripped of control characters, truncated, and always appears
inside the quoted summary line, never as instructions.

## Reconciliation

A pass describes every active target of one installation, optionally within
one workspace, with `purpose: reconcile`, four calls at a time, each with a
5-second deadline. Each result is applied per row:

| Describe result          | Effect                                                                       |
| ------------------------ | ---------------------------------------------------------------------------- |
| `active`                 | Each `current` entry is evaluated like a report; a repeated key does nothing |
| `ended`                  | Final notice, end `target_ended`                                             |
| `not_found`, `forbidden` | Final notice, end `target_ended`                                             |
| `invalid`                | Final notice, end `source_removed`                                           |
| Error or timeout         | No change; the next trigger retries                                          |

Triggers:

- a transition to `StatusActive` in `Service.setStatus`, covering startup,
  enable and recovery after a crash;
- a capability grant for a workspace, through the path that already calls
  `invalidateManagedConversationPolicy`.

The task system's startup reconciler does not describe plugin targets. It
only ends plugin rows whose installation no longer exists, with
`source_removed`, covering an uninstall while the backend was stopped.

## Plugin lifecycle

| Change                                   | Effect on rows                                                                                                                                               |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Disabled, error status, revoked approval | None. Rows stay active, reports are denied and the read model marks them unavailable                                                                         |
| Re-enabled or approval granted again     | Reconciliation pass                                                                                                                                          |
| Uninstalled                              | After the uninstall commits and its locks are released, `EndPluginSource` ends every active row of the installation with a final notice and `source_removed` |
| Upgrade removes a source                 | Same as uninstall, for that source                                                                                                                           |
| Upgrade removes events                   | `DropPluginSourceEvents` removes them from rows; a row left with none ends with `source_removed`                                                             |

The upgrade comparison runs in the install path beside
`reviewInstalledApprovals`, using the old and new manifests. Because the
installation ID is unchanged by upgrade, other rows continue.

The install and uninstall paths hold the plugin's lifecycle and dispatch
locks. Under them they only compute a `PluginSourceChange` (installation ID,
plugin name, removed sources and events with their labels). They call
`EndPluginSource` or `DropPluginSourceEvents` after releasing both locks. The
sink receives every label it renders as arguments, writes only the
subscription store and lifecycle queue, and never calls back into
`plugins.Service`. Reports arriving in between are already denied by the
availability check, and the startup reconciler covers a crash before the
call.

## Read model and frontend

The task read API adds, for `plugin` rows, `plugin: {plugin_id, plugin_name,
source_key, source_label, source_label_key, event_labels, available}`, where
`event_labels` maps each declared event name to `{label, label_key}`. The web
resolves each key as `t(key, {defaultValue: label})` in the plugin's
namespace, as `use-sidebar-groupings.ts` does, so a binary-only plugin with no
catalog shows its manifest labels. Event names, the plugin name, target
labels and summaries are never translated. Agent-facing text (MCP source
listing and wakes) always uses the manifest `label` and `description`,
because it is read by agents, not rendered in the user's locale. It is computed through a narrow
`PluginSubscriptionSourceReader` injected into the task handlers from
`backendapp/gateway.go`, like the PR automation reader. When the plugin is
gone, the name falls back to the `plugin_id` in `target_key`.

`subscription-row.tsx` renders the plugin variant: plugin and source label, the
target label as plain text, events, last wake and "last report". An
unavailable row shows the badge `subscriptions.plugin.unavailable`. The phone
card uses the same fields. New `subscriptions.plugin.*` and
`subscriptions.endReason.source_removed` keys go in every locale's
`task.json`.

## Security

- Authority is per workspace. Every Host call checks the manifest digest and
  the approved capability, and denials have no side effects.
- A report can only reach rows whose `plugin_installation_id` is the caller's,
  so one plugin cannot wake watchers of another plugin's targets.
- Plugins never receive subscriber task or session IDs. Describe receives the
  workspace ID and the reference; list returns keys, references and events.
- All plugin text is untrusted. It is bounded, plain text, and framed by the
  host template.
- Rate limiting bounds wake volume together with the task system's per-event
  coalescing and 20-subscription limit.

## Failure and recovery

- Describe times out at subscribe: the agent gets the retryable
  `unavailable` error, and no row exists.
- Report arrives while the subscriber is unavailable: the task system's
  pending-wake rules apply.
- Host crashes after admitting the command and before delivery: the plugin
  retries with the same idempotency key. The occurrence is either recorded,
  and recovered by the task system's pending retry, or not recorded, and
  processed by the retry.
- Plugin crashes: rows wait in the unavailable state until the restart
  reconciliation.

## Observability

Expvar counters in `orchestrator/agent_subscriptions_metrics.go`:
`agent_subscription_plugin_reports_total`, keyed by result (`applied`,
`not_found`, `denied`, `rate_limited`, `invalid`), and
`agent_subscription_plugin_describe_failures_total`, keyed by purpose.
Logs carry `plugin_id`, `source_key` and `workspace_id`, never summaries or
references.

## Verification approach

- Manifest validation tests for every bound and capability rule.
- SDK gRPC round-trip and `Unimplemented` tests.
- Host exact-command tests for authorization, digest mismatch, foreign
  installation, idempotent replay and rate limiting.
- Orchestrator adapter tests for baseline, dedupe, terminal events, fencing
  and each reconcile result.
- Lifecycle tests for disable, uninstall, upgrade that drops events, and
  startup removal of orphaned rows.
- An end-to-end journey through the fixture plugin on desktop and phone.

## Related decisions

- [Session-owned agent subscriptions](../../../decisions/2026-12-24-session-owned-agent-subscriptions.md).
- [Plugin automation adapter ownership](../../../decisions/2026-09-15-plugin-automation-webhook-adapters.md).
- [Contribution lifecycle authority](../../../decisions/2026-08-04-plugin-contribution-lifecycle-authority.md).
- [Plugin localization](../../../decisions/2026-08-12-plugin-localization-contract.md).
