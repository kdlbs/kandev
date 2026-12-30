---
id: "07-plugin-sources-host"
specification_version: 1
title: "Plugin sources in Kandev"
status: pending
wave: 3
depends_on:
  - "06-plugin-source-protocol"
finishes_after:
  - "02-mcp-tools"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-001
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-002
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-003
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-004
acceptance_criteria:
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-001.3
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-002.1
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-002.2
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-002.3
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-002.4
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-003.1
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-003.2
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-003.3
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-003.4
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-003.5
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-003.6
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-004.1
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-004.2
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-004.3
system_design:
  - ../../specs/plugins/system-design/agent-subscription-sources.md
  - ../../specs/tasks/system-design/agent-subscriptions-mcp-contract.md
---

# Task 07: Plugin sources in Kandev

## Summary

Make plugin sources work end to end in the backend. Agents can list and
subscribe to available sources, plugins report occurrences through the
authorized exact commands, and wakes flow through the existing delivery.
Plugin restarts, outages, upgrades and uninstalls keep subscriptions
consistent.

## In scope

- `plugins/subscription_sources.go`: availability, source listing,
  describe calls under `beginPluginDispatch` with a 5-second deadline and
  response bound checks, and lifecycle notifications from `setStatus`,
  capability grants, `Uninstall` and the upgrade review.
- `plugins/host_exact_subscription_sources.go`: report and list commands with
  digest and capability checks, the per-installation-and-workspace rate limit,
  and command-store idempotency.
- `orchestrator/agent_subscriptions_eval_plugin.go`: the plugin admission
  branch, report evaluation, reconciliation passes and source removal, using
  the task system's admission, occurrence and terminal-end paths.
- Store: plugin lookups and writes on the `plugin_installation_id`,
  `target_label` and `target_ref` columns and index that task 01 creates.
  No migration.
  The task system's startup reconciler ends plugin rows whose installation
  no longer exists.
- MCP: the `plugin:<plugin_id>/<source_key>` target with `ref` on
  `subscribe_kandev`, the `sources` option of `list_subscriptions_kandev`,
  the plugin `state` and `detail`, and the mapping of plugin outcomes to the
  contract's error codes. No tool is added.
- Wiring in `backendapp` and the expvar counters.
- Public docs: the manifest section, the authoring guide and the agent
  communication page.

## Out of scope

- Panel rendering of plugin rows and the browser journey, owned by task 08.
- Official plugin repositories.

## Acceptance

- The fixture plugin's `deploy` source can be listed, subscribed, reported
  and reconciled against a real plugin process in a Go integration test.
- Every report path, including denials, rate limits, replays and foreign
  installations, has the outcome the requirement states.
- Uninstall, upgrade and restart produce the stated row changes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/subscription_sources.go",
    "apps/backend/internal/plugins/subscription_sources_test.go",
    "apps/backend/internal/plugins/host_exact_subscription_sources.go",
    "apps/backend/internal/plugins/host_exact_subscription_sources_test.go",
    "apps/backend/internal/plugins/host_exact_task_messages.go",
    "apps/backend/internal/plugins/host.go",
    "apps/backend/internal/plugins/invoke.go",
    "apps/backend/internal/plugins/approval_service.go",
    "apps/backend/internal/plugins/approval_api.go",
    "apps/backend/internal/plugins/host_exact.go",
    "apps/backend/internal/plugins/service_lifecycle.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/automation.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_plugin.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_plugin_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_metrics.go",
    "apps/backend/internal/task/models/agent_subscription.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/cmd/plugin-fixture/subscription_sources.go",
    "pluginsdk/subscription_sources.go",
    "docs/public/plugins-manifest.md",
    "docs/public/plugins-authoring.md",
    "docs/public/agent-communication.md",
    "docs/public/coverage.json"
  ],
  "scenarios": [
    {
      "id": "source-availability",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-001.3",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-002.1"
      ],
      "owner": "07-plugin-sources-host",
      "setup": "Fixture plugin active with the capability approved in workspace W1 only. A second plugin that declares a source but does not implement the RPC.",
      "action": "Call list_subscriptions_kandev with sources true from a session in W1 and one in W2, and once without sources in W1. Disable the fixture, list again, re-enable, revoke the W1 approval, list again. Install 51 fake sources and list.",
      "expected": "W1 lists the fixture's deploy source as target plugin:<id>/deploy with label, description, events, end_events, the flattened ref and required fields. The call without sources has no sources key. W2, the disabled state and the revoked state return an empty sources list. The non-implementing plugin is never listed. 51 sources return 50 with truncated true.",
      "check": "go test ./internal/plugins -run TestSubscriptionSourceAvailability and go test ./internal/mcp/handlers -run TestListSubscriptionsKandevSources",
      "surfaces": []
    },
    {
      "id": "plugin-admission",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-002.2",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-002.3",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-002.4"
      ],
      "owner": "07-plugin-sources-host",
      "setup": "A fake source whose describe can return each status, a current occurrence, an oversized label, or sleep past the deadline",
      "action": "Subscribe with a valid ref, the same ref again with more events, a ref missing a required field, an undeclared event, each non-active status, an oversized response and a slow describe. Uninstall the plugin between describe and commit. Then report the baseline occurrence key.",
      "expected": "Valid subscribe creates one row and returns the plugin label, state active and the quoted current state as detail, and the repeat returns the same id with created false. The other cases return invalid_ref, unsupported_event, not_found, forbidden, target_ended, invalid_ref for the oversized response, unavailable for the slow describe, and source_unavailable for the uninstall race, and create no row. The baseline occurrence produces no wake.",
      "check": "go test ./internal/orchestrator -run TestPluginSubscriptionAdmission and go test ./internal/mcp/handlers -run TestSubscribeKandevPluginSource",
      "surfaces": []
    },
    {
      "id": "plugin-reports",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-003.1",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-003.2",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-003.3",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-003.4",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-003.5",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-003.6"
      ],
      "owner": "07-plugin-sources-host",
      "risk": "high",
      "cadence": "early",
      "setup": "Two sessions subscribed to the same fixture target, one for failed and one for succeeded. A second installed plugin with its own approval. Real lifecycle queue.",
      "action": "Report failed, the same occurrence again, the same request again, a new failed occurrence, an undeclared event, a 280-character summary with control characters and newlines, a 900-character summary, then the terminal event. Separately report with a stale manifest digest, without approval, from the second plugin on the fixture's target key, for a target with no subscriptions, and 121 times in one minute. List targets with a cursor.",
      "expected": "The failed watcher gets one wake per new occurrence; replays return the original result and add nothing. The wake follows the contract format, names plugin, source, target and event, quotes the sanitized summary on one line and stays within 600 characters. The 900-character summary is rejected as invalid. The terminal event gives both watchers a final notice and ends both rows as target_ended. Each rejected report has no effect and returns denied, invalid, not found or rate limited. The list returns each target once with its ref and event union and no subscriber identity.",
      "check": "go test ./internal/plugins -run 'TestReportSubscriptionOccurrenceExact|TestListSubscriptionTargetsExact' and go test ./internal/orchestrator -run TestPluginSubscriptionReport",
      "surfaces": []
    },
    {
      "id": "plugin-lifecycle",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-004.1",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-004.2",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-004.3"
      ],
      "owner": "07-plugin-sources-host",
      "risk": "high",
      "cadence": "early",
      "setup": "Active fixture subscriptions on three targets. The fixture can change its describe answers while stopped.",
      "action": "Stop the plugin, change one target to a new failed occurrence and one to ended, then start it. Disable it and report. Revoke and grant again. Upgrade to a manifest without succeeded, then one without the source. Uninstall with a fresh subscription. Separately delete the installation record while the backend is stopped and start it.",
      "expected": "Restart wakes the new occurrence once and ends the ended target with a final notice. Disabled reports are denied and rows stay active. Re-grant runs one reconcile pass. Dropping succeeded removes it from rows and ends rows left with no events. Removing the source or uninstalling ends rows with a final notice and source_removed. The orphaned rows end as source_removed at startup.",
      "check": "go test ./internal/plugins -run TestSubscriptionSourceLifecycle and go test ./internal/orchestrator -run 'TestPluginSubscriptionReconcile|TestPluginSubscriptionSourceRemoved'",
      "surfaces": []
    }
  ]
}
```

## Verification

`plugin-reports` and `plugin-lifecycle` are early checkpoints. Run them
before task 08 starts. Plausible failures:

- A report from a second plugin reaches the fixture's watchers because the
  row lookup ignores the installation ID.
- A plugin that stays stopped across a backend restart never reconciles
  because only the startup hook triggers it.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/plugins -run 'TestSubscriptionSource|TestReportSubscriptionOccurrenceExact|TestListSubscriptionTargetsExact')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/orchestrator -run 'TestPluginSubscription')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/mcp/handlers -run 'TestSubscribeKandevPluginSource|TestListSubscriptionsKandevSources')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/task/repository/sqlite -run 'TestAgentSubscription')
bash scripts/lint-go-changed apps/backend/internal/plugins/subscription_sources.go apps/backend/internal/plugins/host_exact_subscription_sources.go apps/backend/internal/plugins/service_lifecycle.go apps/backend/internal/plugins/service_install.go apps/backend/internal/plugins/approval_service.go apps/backend/internal/orchestrator/agent_subscriptions_eval_plugin.go apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go apps/backend/internal/orchestrator/agent_subscriptions_metrics.go apps/backend/internal/task/repository/sqlite/agent_subscriptions.go apps/backend/internal/mcp/handlers/agent_subscriptions.go apps/backend/internal/backendapp/gateway.go
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

See the scenario inputs.

## Dependencies

Starts after `06-plugin-source-protocol`. Finishes after `02-mcp-tools`: it
can start on task 02's
implemented code but cannot complete any phase before task 02 does.

## Risks

- Describe calls must never run inside the admission transaction or while
  holding `approvalEffectMu`.
- Lifecycle hooks run on plugin status paths that other contributions share;
  failures there must log and continue, not block enable or uninstall.

## Parallelism

`sequential`

## Inputs

- Plugin requirement sections 001 to 004. Plugin system design sections
  Availability through Observability. Task system design sections Admission,
  Occurrences and delivery, and Ending and fencing.
- Patterns: `sendTaskMessageExact`, `AcquireAutomationAdapter`,
  `invalidateManagedConversationPolicy`.

## Results

Pending.
