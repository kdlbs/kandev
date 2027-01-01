---
id: "01-provider-link"
title: "Register providers and persist links"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SOURCE-ISSUE-001
acceptance_criteria:
  - AC-PLUGINS-SOURCE-ISSUE-001.1
  - AC-PLUGINS-SOURCE-ISSUE-001.2
  - AC-PLUGINS-SOURCE-ISSUE-001.3
system_design:
  - ../../specs/plugins/system-design/source-issue-writeback.md
---

# Task 01: Register providers and persist links

## Summary

Make the provider declaration and task link available through the binary Host
SDK. Persist the link under the provider installation and task workspace.

## In scope

- Validate and clone `source_issue_providers`. Extend `ensureOwnershipAvailable`
  under the ownership lock. Bind the declaration to the approval digest.
- Add `LinkTaskSourceIssueExact` to the protocol, SDK, and exact method registry.
  Classify it as a live task-scoped mutation. Use Host-derived identity and the
  existing approval and command receipt APIs.
- Add the link table to the command store. Check native links before insert.
  Add required-store and real SQLite and PostgreSQL conformance coverage.

## Out of scope

- Provider callback dispatch, external tracker mutation, and worklogs.
- Reassigning or removing links.

## Acceptance

- A valid binary manifest claims an unoccupied ID. Reject a reserved,
  duplicate, malformed, or incompatible declaration. Preserve legacy digests.
- A scoped link to an unlinked task returns an exact result. A repeated link
  resolves to the same association after reopen. A conflicting link fails.
- Cross-workspace, undeclared provider, revoked approval, and task deletion
  cases prove that the binding cannot be redirected or orphaned.

## Verification

Run the conformance suite for SQLite and with the configured
`KANDEV_TEST_POSTGRES_DSN` for PostgreSQL. Record each result.

```bash
make -C pluginsdk proto
(cd pluginsdk && go test -trimpath -race . -run 'Test.*SourceIssueLink' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/plugins/manifest ./internal/plugins ./internal/plugins/state ./internal/backendapp -run 'Test(SourceIssueProvider|LinkTaskSourceIssue|CommandStoreSourceIssueLink|ManifestCapabilityDigest)' -count=1)
make -C apps/backend sqlguard
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
```

## Files likely touched

- `apps/backend/internal/plugins/manifest/manifest.go`, `validate.go`, and `clone.go`.
- `apps/backend/internal/plugins/service_lifecycle.go`, `registry.go`, `approval.go`, and exact Host method files.
- `apps/backend/internal/plugins/state/command_store.go` and `source_issue_link.go`.
- `apps/backend/internal/backendapp/plugin_source_issue.go` and `services.go`.
- `apps/backend/internal/persistence/requiredstores/catalog.go` and the command store conformance and upgrade fixture expectations.
- `pluginsdk/proto/kandev/plugin/v1/plugin.proto`, its generated Go files, `host.go`, and `host_call_classification.go`.

## Dependencies

None.

## Risks

A provider declaration can change manifest authority. Test digest stability
for existing manifests and ownership checks on enable and upgrade. Test the
foreign key and first insert on both database engines.

## Parallelism

`sequential`

## Inputs

- [Registration and links](../../specs/plugins/system-design/source-issue-writeback.md#registration-and-links)
- [Capability approval design](../../specs/plugins/system-design/capability-approval.md)
- [Backend persistence guidance](../../../apps/backend/PERSISTENCE-GUIDANCE.md)

## Results

Complete.

- `source_issue_providers` manifest validation rejects reserved, duplicate,
  malformed, undeclared-capability, below-floor, and non-binary declarations.
  Clone and the capability digest exclude the field when absent and sort it when
  present.
- Registry ownership takes the existing ownership lock; disable releases the
  provider ID, and an in-place upgrade excludes its own record.
- `LinkTaskSourceIssueExact` is in the Host method registry, SDK extension, and
  call classification. Authorization, active-provider ownership, validation,
  the insert, and command completion share one short approval critical section.
  The insert re-reads the expected task version inside its transaction,
  keyed by `(workspace_id, task_id)`, and replays identical associations.
- Concurrent same-key links store one stable success and return
  `ALREADY_APPLIED` to the follower.
- Verification passed: `make -C pluginsdk proto`,
  `go test -trimpath -race` for the plugins, state, manifest, backendapp, jira,
  and linear packages, `make -C apps/backend sqlguard`, and SQLite
  `storeconformance` against SQLite and an isolated PostgreSQL 16 schema.
