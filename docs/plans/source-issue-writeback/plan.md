---
created: 2026-11-30
status: complete
requirements:
  - REQ-PLUGINS-SOURCE-ISSUE-001
  - REQ-PLUGINS-SOURCE-ISSUE-002
  - REQ-PLUGINS-SOURCE-ISSUE-003
system_design:
  - ../../specs/plugins/system-design/source-issue-writeback.md
legacy_specs: []
---

# Implementation plan for source-issue provider write-back

## Overview

Give a tracker plugin a durable source-issue link. Then let existing Host
consumers comment and change status on that issue. Add worklogs after the
shared dispatch and receipt path works. [GitHub issue #5611](https://github.com/kdlbs/kandev/issues/5611)

The [requirements](../../specs/plugins/requirements/source-issue-writeback.md)
define the intended behavior. The [system design](../../specs/plugins/system-design/source-issue-writeback.md)
defines the API, effect boundary, and failure handling.

## Scope

### In scope

- Provider declaration, active owner checks, and exact task link creation.
- Plugin capabilities, comments, and transitions through the existing Host SDK.
- Optional worklogs, the native Jira adapter, and author documentation.

### Out of scope

- Issue watches, new workflow triggers, and time measurement.
- Relinking, ownership transfer, and a task UI.
- Changes to Windshift or another external plugin repository.

## Technical approach

`pluginSourceIssueController` resolves Jira and Linear links and validates
versions before a send. `host_source_writeback.go` already admits exact writes
and records durable send reservations. The state store also limits intents to
those two providers and their two operations. Extend both layers. Reuse the
active-generation dispatch lease for plugin RPCs and the command ledger for
worklogs.

| Provider | Transport and identity | Expected behavior | Planned evidence |
| --- | --- | --- | --- |
| Jira Cloud | Workspace client, existing native issue key, REST v3 | Comment, transition, and worklog. Worklog uses an optional ADF comment. | Existing Jira write-back tests and Cloud worklog HTTP fixture |
| Jira Server/Data Center | Workspace client, existing native issue key, REST v2 | Comment, transition, and worklog. Worklog uses an optional plain-text comment. | Existing native controller tests and Server worklog HTTP fixture |
| Linear | Workspace client and existing native issue link | Comment and transition. A worklog request returns `UNSUPPORTED` before dispatch. | Existing Linear write-back tests and unsupported-operation case |
| Plugin provider | Typed gRPC to the installation on the stored workspace/task link | Dispatch advertised operations. A disabled owner returns unavailable. An omitted operation returns `UNSUPPORTED`. | Live fixture for link, read, and write plus timeout and replay cases |

## Tests

Extend the existing exact Host, controller, and SDK suites. Add cases for the
provider lifecycle, workspace scope, and concurrent send behavior that those
suites cannot currently exercise.

| Criteria | Planned test evidence |
| --- | --- |
| `001.1` | `manifest/source_issue_provider_test.go` (`TestSourceIssueProviderManifest`) and `plugins/source_issue_provider_test.go` (`TestSourceIssueProviderOwnership`). |
| `001.2`, `001.3` | `plugins/host_source_issue_test.go` (`TestLinkTaskSourceIssueExact`) and `plugins/state/source_issue_link_test.go` (`TestCommandStoreSourceIssueLink`). |
| `001.4`, `002.1`, `002.2` | `backendapp/plugin_source_issue_provider_test.go` (`TestPluginSourceIssueProviderEndToEnd`) and `backendapp/plugin_source_issue_e2e_test.go` (`TestPluginSourceIssueProviderHostSDKEndToEnd`). |
| `002.3` | `plugins/host_source_issue_test.go` (`TestSourceWritebackProviderIsolation`) exercises a blocked callback, an unrelated write, and revocation before reservation. |
| `002.4` | Existing `TestPluginSourceIssueController*` in `backendapp/plugin_source_issue_test.go`, `TestPluginWriteback` in the Jira and Linear `service_plugin_writeback_test.go` files, and `TestExactSourceIssueWritebackGrpcRoundTrip` in the SDK. |
| `003.1`, `003.2` | `backendapp/plugin_source_issue_test.go` (`TestPluginSourceIssueWorklogCapabilities`), SDK `exact_source_writeback_test.go` (`TestSourceIssueWorklogGrpcRoundTrip`), and `jira/cloud_client_worklog_test.go` (`TestJiraWorklogPayload`). |
| `003.3`, `003.4` | `plugins/host_source_issue_test.go` (`TestSourceIssueWorklogReceipts`) and the existing `TestCommandStoreSourceWritebackReceiptPersistsAndNeverRestartsSending` in `plugins/state/command_store_test.go`. |

The end-to-end check uses the installed binary fixture and SDK gRPC. It links
one task, reads capabilities, and observes the external comment and transition
through the verified provider process. Extend the case for worklogs. The API
extension uses the existing capability approval screen and needs no rendered
UI changes.

## Work orders

- [x] [Task 01: Register providers and persist links](task-01-provider-link.md)
- [x] [Task 02: Route capability reads and existing writes](task-02-provider-writeback.md)
- [x] [Task 03: Add optional idempotent worklogs](task-03-worklog.md)

## Investigation results

These commands passed on the checkout before implementation.

```bash
(cd apps/backend && go test -trimpath ./internal/backendapp ./internal/plugins ./internal/plugins/state ./internal/jira ./internal/linear -run 'TestPluginSourceIssueController|TestSourceWritebackReceipts|TestCommandStoreSourceWriteback|TestPluginWriteback' -count=1)
(cd pluginsdk && go test -trimpath . -run '^TestExactSourceIssueWritebackGrpcRoundTrip$' -count=1)
```

## Verification results

All three work orders completed on the branch. PostgreSQL conformance is
pending because `KANDEV_TEST_POSTGRES_DSN` is not configured in this
environment.

```bash
(cd pluginsdk && go test -trimpath -race . -count=1)                         # ok
(cd apps/backend && go test -trimpath -race ./internal/plugins ./internal/plugins/state ./internal/plugins/manifest ./internal/backendapp ./internal/jira ./internal/linear -count=1)  # ok
(cd apps/backend && go test -trimpath -race ./internal/backendapp -run TestPluginSourceIssueProviderHostSDKEndToEnd -count=1)  # ok
(cd apps/backend && go test -trimpath -race ./internal/backendapp -run TestJiraWorklogUnconfirmedRetry -count=1)  # ok
(cd apps/backend && go test -trimpath ./internal/... -count=1)               # ok
make -C apps/backend sqlguard                                                # ok
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)  # ok (SQLite)
(cd apps/backend && golangci-lint run ./internal/plugins/... ./internal/backendapp/... ./internal/jira/... ./internal/linear/... ./internal/persistence/storeconformance ./internal/persistence/requiredstores)  # 0 issues
node --test scripts/validate-public-docs.test.mjs                            # 63 pass
node scripts/validate-public-docs.mjs                                        # 56 pages
python3 scripts/lint-spec-files.py --all                                     # pass
python3 scripts/list-docs.py validate                                        # pass
```

## Fixup remediation

Review remediation for PR #5627 added a task-row lock to the link insert, a
process token to plugin provider generations, worklog validation inside the
live-send lock with transient lookup results left retryable, Jira client
capability detection for worklog advertising, and a native link identity fence
at reservation. Provider reads now require the read grant; provider writes
require a revision and a non-empty receipt. Link conformance moved to a
dedicated `plugin-source-issue-links` descriptor with conflict and transaction
probes.

Focused race suites, the SQLite conformance suite, required-store tests, and
the full backend suite passed after these changes. PostgreSQL conformance
remains pending without `KANDEV_TEST_POSTGRES_DSN`.

## Risks

- A crash after a send reservation can leave a worklog outcome uncertain. The
  same key stays reserved to prevent duplicate time entries.
- Provider callbacks can call the Host. Test that the approval lock is free
  during callbacks and that approval revocation still blocks an unreserved send.
- A plugin can lose its owner installation. The existing link then fails
  closed. A new task can link to the replacement installation.
- Jira time tracking and project permissions determine whether Jira accepts a
  worklog. Verify both REST payload shapes and retain the workspace credential path.
