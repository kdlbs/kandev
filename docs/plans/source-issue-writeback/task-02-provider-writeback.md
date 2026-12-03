---
id: "02-provider-writeback"
title: "Route capability reads and existing writes"
status: complete
wave: 2
depends_on:
  - "01-provider-link"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SOURCE-ISSUE-001
  - REQ-PLUGINS-SOURCE-ISSUE-002
acceptance_criteria:
  - AC-PLUGINS-SOURCE-ISSUE-001.4
  - AC-PLUGINS-SOURCE-ISSUE-002.1
  - AC-PLUGINS-SOURCE-ISSUE-002.2
  - AC-PLUGINS-SOURCE-ISSUE-002.3
  - AC-PLUGINS-SOURCE-ISSUE-002.4
system_design:
  - ../../specs/plugins/system-design/source-issue-writeback.md
---

# Task 02: Route capability reads and existing writes

## Summary

Expose capability reads, comments, and transitions for a plugin-linked task
through the existing `HostSourceIssueWriteback` helper. Preserve the native
Jira and Linear paths and their receipt behavior.

## In scope

- Add the optional typed provider interface and RPCs. Resolve a provider by
  stored installation and active generation with a bounded dispatch context.
- Extend `GetCapabilities`, `ApplyWriteback`, and intent validation. Keep
  native source hashes and payload digests. Check the current plugin link,
  operation, and transition before `beforeSend` reserves the write.
- Release the approval lock for network calls. Recheck caller and provider
  grants at the send reservation. Protect a live operation from duplicate
  completion and reuse the receipt on replay.

## Out of scope

- Worklog payloads and native Jira worklog requests.
- New tracker triggers or user interface changes.

## Acceptance

- A caller uses existing SDK methods against a task linked through the fixture.
  It receives and uses capabilities, then observes the comment, transition,
  and existing receipt shape.
- Stale observations, invalid transitions, replacement owners, and revocation
  before reservation prevent an external mutation. A timed-out provider does
  not delay an unrelated write.
- A concurrent same-key request receives the durable result. Existing native
  provider and SDK tests pass with their original requests.

## Verification

```bash
make -C pluginsdk proto
(cd pluginsdk && go test -trimpath -race . -run 'Test(ExactSourceIssueWritebackGrpcRoundTrip|SourceIssueProviderGrpc)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/backendapp ./internal/plugins ./internal/plugins/state ./internal/jira ./internal/linear -run 'Test(PluginSourceIssue|SourceWriteback|CommandStoreSourceWriteback|PluginWriteback)' -count=1)
```

## Files likely touched

- `pluginsdk/exact_source_writeback.go`, the provider SDK and tests, and `pluginsdk/proto/kandev/plugin/v1/`.
- `apps/backend/internal/plugins/host_source_writeback.go`, `host_exact_queries.go`, `invoke.go`, and `state/source_writeback.go`.
- `apps/backend/internal/backendapp/plugin_source_issue.go` and `services.go`.
- `apps/backend/internal/plugins/runtime/testdata/fixtureplugin/main.go` and related Host and runtime tests.

## Dependencies

Task 01 provides the verified link, workspace gate, and active owner.

## Risks

A duplicate can observe `sending` while the first call is still running. Test
the successful first receipt after the duplicate arrives. Test a provider
callback that enters the Host while the write is in flight.

## Parallelism

`sequential`

## Inputs

- [Observation and dispatch](../../specs/plugins/system-design/source-issue-writeback.md#observation-and-dispatch)
- [Approval and send ordering](../../specs/plugins/system-design/source-issue-writeback.md#approval-and-send-ordering)
- [Receipts and recovery](../../specs/plugins/system-design/source-issue-writeback.md#receipts-and-recovery)

## Results

Complete.

- `GetSourceIssueProviderCapabilities` and
  `ApplySourceIssueProviderWriteback` dispatch through the typed plugin
  contract with Host-derived workspace, task, plugin, installation, and
  provider identity, a 15-second deadline, and the active dispatch lease.
- Capability results normalize and bound operations and transitions, and the
  controller binds plugin source versions to the owner installation, dispatch
  generation, tracker revision, and sorted operations. Native Jira and Linear
  hashes are unchanged. The persisted link URL stays authoritative.
- Writes compare the observed generation before and after the dispatch lease.
  The reservation rechecks the caller grant, the owner's active installation,
  manifest digest, generation, and grant, the local task version, and the
  stored link in one approval critical section before reserving the send.
- Command replays and live-send waiters reload and reauthorize the caller.
  Successful replays report `ALREADY_APPLIED`; duplicate waiters cannot mark a
  live send uncertain.
- A provider `FailedPrecondition` is a stale revision (`CONFLICT`); a missing
  or oversized revision fails before dispatch.
- `TestPluginSourceIssueProviderHostSDKEndToEnd` drives link, capability read,
  comment, transition, and worklog through the Host SDK managers against a live
  provider gRPC fixture and the production controller.
- Verification passed: SDK round-trip tests, concurrent-duplicate and
  pre-reservation revocation tests, the Host SDK end-to-end fixture, all
  focused backend suites, and `golangci-lint` with 0 issues.
