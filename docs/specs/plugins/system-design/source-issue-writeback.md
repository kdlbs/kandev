---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-SOURCE-ISSUE-001
  - REQ-PLUGINS-SOURCE-ISSUE-002
  - REQ-PLUGINS-SOURCE-ISSUE-003
---

# Source-issue provider write-back system design

## Purpose and boundaries

The plugin system owns the Host API, provider registration, and the task link
that authorizes provider dispatch. Tracker plugins own tracker authentication
and translation. Jira and Linear continue to use their native clients and
link stores. The [managed coordination design](managed-coordination.md#workspace-administration-and-source-writeback)
defines the existing exact command and receipt semantics.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLUGINS-SOURCE-ISSUE-001` | [Registration and links](#registration-and-links) |
| `REQ-PLUGINS-SOURCE-ISSUE-002` | [Observation and dispatch](#observation-and-dispatch), [Approval and send ordering](#approval-and-send-ordering) |
| `REQ-PLUGINS-SOURCE-ISSUE-003` | [Worklogs](#worklogs), [Receipts and recovery](#receipts-and-recovery) |

## Registration and links

Add the top-level `source_issue_providers` list to binary plugin manifests. Use
the existing lowercase identifier rules. Reserve `jira` and `linear`. Require
`api_read: [source_issues]`, `api_write: [source_issues]`, and the minimum host
version that ships this contract. Validate the declaration for bundled, sideloaded, and packaged
plugins. Check unique active ownership through `Service.ensureOwnershipAvailable`
and the registry under the existing ownership lock. Include the sorted
declarations in the capability manifest digest when present. Preserve the digest
for manifests that omit the declaration.

Add `LinkTaskSourceIssueExact` to Host and expose it as an optional SDK extension.
It accepts a request ID, idempotency key, workspace and task IDs, provider ID,
opaque external issue ID, issue URL, approval revision, and manifest digest.
The authenticated Host call supplies the owner installation. Apply task-bound
Host call scope and `host.v2.write:source_issues` approval to the link command.
Check that the current active installation declares the provider ID. Validate
bounded IDs and an absolute HTTP(S) URL without user info. The URL is link
metadata. The Host never uses it to select credentials or make a network request.

Add `plugin_task_source_issue_links` to the existing `state.CommandStore` schema
owner. Key it by `(workspace_id, task_id)`. Store the provider ID, owning
installation ID, source ID, and URL. Reference `tasks(id)` with delete cascade.
Require the task's workspace in the insert predicate. Use the existing exact
command ledger and an atomic insert-if-absent. The insert re-reads the task
version inside its transaction and rejects a changed version. An identical
association is a successful replay even after a crash between insert and
receipt completion.
A different association or an existing native link yields `CONFLICT`.

The task resolver checks the existing Jira and Linear links and the plugin row.
If native and plugin paths later produce two links, it returns the existing
multiple-link conflict before contacting a provider. The plugin link survives a
restart and an in-place upgrade of its owner. A disabled owner, an owner that
drops the declaration, or a fresh installation with the same provider ID cannot
serve that link. The schema requires no backfill. Track the table and task-store
dependency in `requiredstores` and extend the corresponding SQLite and
PostgreSQL conformance coverage.

## Observation and dispatch

Extend the [exact SDK capability result](../../../../pluginsdk/exact_source_writeback.go)
with `operations`. Use `comment`, `transition`, and, for providers that support
it, `worklog`. Preserve the existing `HostSourceIssueWriteback` helper and Go
interface. Preserve the existing protobuf field numbers and RPCs. Existing Go
consumers can ignore the added field. New consumers use `GetCapabilityContext`
to discover new Host methods on a compatible host.

Mirror the optional binary provider dispatch pattern in
[`executor_providers.go`](../../../../apps/backend/internal/plugins/executor_providers.go).
Add two typed Plugin RPCs and an optional `SourceIssueProviderPlugin` SDK
interface. The Host supplies the workspace, task, provider ID, and source ID
from the verified task and stored link.

| Provider RPC | Request and result |
| --- | --- |
| `GetSourceIssueProviderCapabilities` | Reads the linked source ID. Returns its identifier, title, state, transitions, supported operations, and a tracker revision token. |
| `ApplySourceIssueProviderWriteback` | Takes the same link identity, expected tracker revision, Host operation ID, and a typed comment, transition, or worklog payload. Returns a provider receipt ID or a typed failure. |

The controller takes identity and URL from the binding. It validates the
provider result and bounds the response and transition list. It builds the task
version from the task and the source version from the existing normalized view.
For plugin links, also bind the source version to the owning installation,
current dispatch generation, tracker revision, and sorted operation set. Keep
the current native hashes for Jira and Linear.

Use the existing native cases in `pluginSourceIssueController` for Jira and
Linear. Use the plugin service to resolve all declared plugin providers. Pin
the resolved owner and generation for each observation and send with
`beginPluginDispatchContext`. Apply a 15-second deadline per callback before
waiting for a dispatch lease. Respect any earlier caller deadline.

The Host re-resolves the link and compares the task and source versions just
before it attempts the write. It checks the advertised operation and any
transition target. It passes the observed tracker revision to the provider.
Provider implementations check that revision before mutation and use tracker
conditional writes when available. Jira and Linear retain their current
observation and transition behavior.

## Approval and send ordering

The caller uses the existing workspace-scoped exact capability and approval
checks. The provider also needs a current source-issue link grant in the task's
workspace. The Host uses the installation recorded on the link to check that
grant. Provider callbacks get issue data for that workspace. They never get
another plugin's credentials or approval tokens.

For source-issue calls, limit `approvalEffectMu` to short approval and
persistence sections. For reads, release the lock after admission and before
calling the provider. For writes, admit the command, release the lock, and
resolve capabilities. After acquiring the provider dispatch lease, recheck the
caller approval and the owner grant under the approval lock. Verify the current
local task and binding before `StartSourceWriteback` reserves the send. Release
the approval lock before sending any RPC or HTTP request. This reservation is
the approval effect boundary. Revocation before reservation prevents the send.
Requests that pass the effect boundary can finish and record their outcome.

Follow the existing lock order when a call needs both a provider dispatch lease
and the approval lock. Never hold the shared lock while plugin code runs. Use
the existing exact Host scope policy for workspace, task, and session targets.
The provider lease prevents an authorized send from entering a replacement
process. A provider stall can delay its own operation until the deadline.

## Worklogs

Add `LogSourceIssueWorkExact` and an optional `HostSourceIssueWorklog` SDK
extension. Add the exact write resource `source_issue_worklogs`. Use the
existing approval ledger and manifest checks for `host.v2.write:source_issue_worklogs`.
This gives existing comment and transition grants the same authority they have
today.

Use the same scoped write request fields used by comments and transitions.
Add a session ID, positive `int32` duration in seconds, RFC 3339 start time, and
optional comment. Use the existing `GetTaskSession` service method to verify
that the session belongs to the task. Normalize the start time to UTC before
calculating the payload digest. Bound the comment like an exact source-issue
comment. The provider request carries the Host operation ID so providers can
pass a stable key to trackers that accept one.

Jira advertises worklog support through its existing capabilities response.
Jira still determines whether time tracking is enabled and whether the
workspace credentials can log work. Add the workspace-scoped write to
[`jira/plugin_writeback.go`](../../../../apps/backend/internal/jira/plugin_writeback.go).
Use `CloudClient` and its configured API base. Send `timeSpentSeconds`, `started`
with Jira's millisecond format, and the optional `comment`. Use Atlassian
Document Format for Cloud v3 and plain text for Server/Data Center v2. Retain the
remaining estimate with `adjustEstimate=leave` and return the Jira worklog ID
as the provider receipt ID. [Jira Cloud worklog API](https://developer.atlassian.com/cloud/jira/platform/rest/v3/api-group-issue-worklogs/#api-rest-api-3-issue-issueidorkey-worklog-post), [Jira Data Center worklog API](https://docs.atlassian.com/software/jira/docs/api/REST/9.17.0/).

Linear reports only comment and transition support. Plugin providers opt into
worklogs in the capability response. Reject an unadvertised operation before
the send reservation.

## Receipts and recovery

Reuse `state.CommandStore` and the existing source write-back receipt table.
Extend intent validation to accept the registered provider ID shape and the
`worklog` operation. The controller and registry enforce provider ownership.
Do not change the stored comment or transition payload digest format. For a
worklog, derive the ledger key from task ID, session ID, and the caller's key.
The existing ledger also scopes the key by caller installation, workspace, and
method. Hash the normalized worklog payload, including the observed versions.

Track live sends by operation ID in the source write-back manager. A concurrent
duplicate waits for that operation or its own context cancellation. It then
rechecks authorization and the durable result. Remove live entries on exit.
The existing `prepared` to `sending` compare-and-set permits one send after
admission. A duplicate cannot mark a live send as abandoned or overwrite the
winner's receipt. If a process restarts with a `sending` receipt, the retry
reports `UNCERTAIN` without resending.

Use the existing `SourceIssueWritebackReceipt` as the caller-facing receipt.
Record a successful provider receipt ID when available. Explicit provider
rejections keep their typed results. If a send times out, the connection drops,
or the response cannot establish the outcome, persist `UNCERTAIN`. The receipt
lets the caller reconcile the result with the tracker. Repeating the same key
retrieves that result without another tracker call. Keep the existing
`ALREADY_APPLIED` replay and payload mismatch behavior. The Host stores the
digest and receipt and omits the comment and credentials from diagnostic logs.

## Related decisions and delivery

- [Provider ownership decision](../../../decisions/2026-11-30-source-issue-provider-ownership.md)
- [Capability approval design](capability-approval.md)
- [Requirements](../requirements/source-issue-writeback.md)
- [Implementation plan](../../../plans/source-issue-writeback/plan.md)
- [Source-control provider precedent](https://github.com/kdlbs/kandev/pull/2117)
