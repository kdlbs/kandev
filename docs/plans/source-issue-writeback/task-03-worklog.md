---
id: "03-worklog"
title: "Add optional idempotent worklogs"
status: complete
wave: 3
depends_on:
  - "02-provider-writeback"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SOURCE-ISSUE-003
acceptance_criteria:
  - AC-PLUGINS-SOURCE-ISSUE-003.1
  - AC-PLUGINS-SOURCE-ISSUE-003.2
  - AC-PLUGINS-SOURCE-ISSUE-003.3
  - AC-PLUGINS-SOURCE-ISSUE-003.4
system_design:
  - ../../specs/plugins/system-design/source-issue-writeback.md
---

# Task 03: Add optional idempotent worklogs

## Summary

Add the optional worklog API to the shared write-back path. Use the existing
receipt ledger and the native Jira worklog endpoint.

## In scope

- Add the optional SDK method, wire payload, and `source_issue_worklogs`
  approval resource. Validate task and session membership and the worklog input.
- Add `worklog` to the exact method, intent validation, and provider operation
  selection. Reuse send reservation with a task- and session-scoped key.
- Implement Jira Cloud and Server/Data Center worklog payloads. Exercise one
  supporting plugin and one provider that omits support.
- Update the public authoring and manifest pages and the source write-back
  section of the gRPC contract when the feature ships.

## Out of scope

- Automatic measurement of time, edit or delete of worklogs, and new triggers.
- Provider-side reconciliation when the tracker cannot establish the outcome.

## Acceptance

- Jira sends the correct Cloud or Server request with its workspace credentials
  and returns the worklog ID. A supporting plugin receives verified scope and
  the operation ID. Linear and opted-out plugins return `UNSUPPORTED`.
- A duplicate key returns the stored receipt across concurrency and restart.
  A payload change conflicts. A timeout after send stays uncertain on retry.
- A caller without the worklog grant or a session on the task cannot book time.
  Public examples cover provider setup, replay, and uncertain outcomes.

## Verification

```bash
make -C pluginsdk proto
(cd pluginsdk && go test -trimpath -race . -run 'Test(ExactSourceIssueWritebackGrpcRoundTrip|SourceIssueWorklog|SourceIssueProviderGrpc)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/backendapp ./internal/plugins ./internal/plugins/state ./internal/jira ./internal/linear -run 'Test(PluginSourceIssue|SourceIssueWorklog|SourceWriteback|CommandStoreSourceWriteback|PluginWriteback|JiraWorklog)' -count=1)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
```

## Files likely touched

- `pluginsdk/exact_source_writeback.go`, `host.go`, `host_call_classification.go`, and `pluginsdk/proto/kandev/plugin/v1/`.
- `apps/backend/internal/plugins/host_exact.go`, `host_source_writeback.go`, and `state/source_writeback.go`.
- `apps/backend/internal/backendapp/plugin_source_issue.go` and relevant fixtures.
- `apps/backend/internal/jira/plugin_writeback.go`, `cloud_client.go`, and `cloud_client_worklog_test.go`.
- `docs/public/plugins-authoring.md`, `docs/public/plugins-manifest.md`, and `docs/plans/plugins/GRPC-CONTRACT.md`.

## Dependencies

Task 02 provides provider dispatch, send reservation, and exact receipts.

## Risks

If Jira commits a worklog before losing the response, the same key must not
send again. Test this case at the HTTP boundary. Use `UNCERTAIN` if a response
fails to establish the outcome.

## Parallelism

`sequential`

## Inputs

- [Worklogs](../../specs/plugins/system-design/source-issue-writeback.md#worklogs)
- [Receipts and recovery](../../specs/plugins/system-design/source-issue-writeback.md#receipts-and-recovery)
- [SDK compatibility design](../../specs/plugins/system-design/sdk-distribution.md)

## Results

Complete.

- `LogSourceIssueWorkExact`, the optional `HostSourceIssueWorklog` extension,
  and the `source_issue_worklogs` approval resource are wired. The caller is
  admitted before task/session membership is read, so an unapproved caller
  cannot distinguish existing and absent associations.
- Start times keep RFC 3339 fractional precision in the payload digest and the
  provider request; Jira converts to its millisecond format in the adapter.
  A positive bounded duration and optional bounded comment are required.
- Worklog ledger keys are scoped to the task and session and reuse the durable
  send reservation and receipt. Changed input under the same key is
  `CONFLICT`; an unknown provider outcome remains `UNCERTAIN` without resend.
- Jira Cloud sends REST v3 with an ADF comment and Jira Server/Data Center
  sends REST v2 with plain text, both with `adjustEstimate=leave`. A 2xx
  response without a worklog ID is `UNCERTAIN`. Linear and opted-out providers
  return `UNSUPPORTED`.
- Public manifest, authoring, and gRPC contract pages are updated, including
  the approval/version sources and stable start-time example. Documentation
  validators and the full focused backend suite pass.
