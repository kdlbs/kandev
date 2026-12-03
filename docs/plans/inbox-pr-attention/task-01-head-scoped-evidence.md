---
id: "01-head-scoped-evidence"
title: "Preserve head-scoped PR evidence"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.9
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.14
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.15
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
---

# Task 01: Preserve head-scoped PR evidence

## Summary

Make persisted review/check/mergeability facts distinguishable from partial, unavailable, and earlier-head observations. Extend the existing synchronization owner to supply those facts for eligible open URL links while preserving credential partitions and retirement.

## In scope

- `TaskPR` additive evidence/provenance JSON, SQLite/PostgreSQL migration and table-rebuild copy lists, decode/upgrade replay, required-store conformance.
- Canonical REST, GraphQL, feedback and lifecycle writer population rules; per-group expected-head/base fences prevent a delayed old-head write from certifying successor data. Preserve applicable same-head positives as stale on actual provider failure, not on local admission deferral.
- Extend `prFieldsBlock`/existing converters with provider `reviewDecision` and preserve explicit `reviewRequests.totalCount`; persist current native auto-merge from existing decoded `PR.AutoMergeEnabled`. Keep legacy review/pending/ever-armed fields unchanged. Bind policy/mergeability to base branch/OID and original observation/cache time; do not modify branch-protection caches or PAT 403/404 behavior.
- Open URL-link full-evidence inventory within the existing poller/admission/continuation owner, deduplicated by credential partition/host/repository/PR and preserving intentional retirement. No synthetic watch or second scheduler.

## Out of scope

Inbox classifier/API/UI, new GitHub writes, closed-PR monitoring, broad changes to current PR icon semantics.

## Acceptance

1. New provider-boundary/store regressions demonstrate same-head positive -> provider failure/stale -> fresh negative; changed heads invalidate old evidence and delayed old-head writes cannot bless newer state.
2. Legacy/SQLite/PostgreSQL upgrade and rebuild paths preserve existing fields and round-trip provenance without fabricated backfill; provider gate unavailable differs from observed null/CLEAN; same-head base retarget invalidates old policy; native auto-merge armed -> disarmed -> unknown is current-state accurate without changing historical attribution.
3. URL-only open links converge after restart through existing monitoring, deduplicate shared targets, respect credential scope/retirement, and preserve local admission/deferred continuation behavior.

## Verification

Run from repository root after reading scoped guidance. Proposed test names are added in this work order; record actual executed test names in Results. A missing PostgreSQL DSN blocks the PostgreSQL acceptance condition; it is not a passing skip.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/github -run 'InboxEvidence|Unwatched|WorkflowAttention|Retire|BatchedBudget|Continuation' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/persistence/storeconformance -count=1)
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/github -run 'InboxEvidence.*Postgres|InboxEvidenceUpgradeReplay' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Run `bash scripts/lint-go-changed` with the exact changed Go-file list once stable. Record the expanded command. Do not run unrelated full product suites.

## Files likely touched

- `apps/backend/internal/github/{models.go,store.go,service_pr_watch.go,service_pr_watch_result.go,service_pr_unwatched.go,service_pr_status.go,graphql.go,pat_client.go,poller.go}`
- New `apps/backend/internal/github/inbox_evidence.go`, `inbox_evidence_test.go`, `inbox_evidence_postgres_test.go`
- Existing GitHub schema/upgrade fixtures and `apps/backend/internal/persistence/storeconformance` fixtures if their manifests enumerate this schema change

## Dependencies

None. Existing workflow-attention provenance, PR monitor and writer semantics are prerequisites already present at the baseline.

## Risks

Populated flags differ between transports; historical ReviewState/PendingReviewCount/AutoMergeObservedAt cannot supply current provider gate facts. Respect task scope and current operation fences in every write. Additional monitoring must share rate budgets and cannot reactivate retired consumers.

## Parallelism

`sequential`

## Inputs

[Observation design](../../specs/integrations/system-design/inbox-pr-attention.md#observation-provenance-and-existing-polling), GitHub `AGENTS.md`, existing `store_workflow_attention_test.go`, `service_pr_unwatched_test.go`, polling/admission/retirement tests, and backend persistence guidance.

## Lifecycle evidence

The rows cover criteria 9, 14, 15. Completed implementation and verification are recorded in Results and the integrated review record.

| Scenario | Owning regression and invariant |
| --- | --- |
| Pause/resume or retirement | `TestInboxAttentionRefreshHonorsRetirementBeforeAndDuringFetch`: no implicit polling consent restoration |
| Server restart | `TestInboxEvidenceUpgradeReplay`, desktop `inbox-pr-attention.spec.ts` restart journey: same facts/targets recovered without inferred eligibility |
| Duplicate/stale delivery | `TestInboxEvidenceHeadFence`, `TestInboxEvidenceBaseRetargetAndPartialSnapshot`: data/provenance commit together; old head/base cannot overwrite successor |
| Credential/ownership change | `TestInboxEvidenceWorkflowDirectWriterPrincipalAndNoChange`: target cache/results do not cross principal scopes |
| Shared/concurrent work | `TestInboxAttentionRefreshDeduplicatesProviderTargetAndUpdatesSiblings`: one transport target serves all authorized consumers |
| Entry paths | `TestInboxEvidenceWriterParity`: REST, GraphQL, gh/unsupported fallback, feedback and orphan lifecycle apply population rules consistently; `TestInboxEvidenceNativeAutoMerge` and `TestInboxEvidenceProviderReviewDecision` exercise new facts |

## Results

Implemented current provider facts and independent review/check/thread/merge/queue/auto-merge/Actions provenance, atomic canonical persistence, head/base/principal/time fences, partial-write retention, migration and rebuild replay. The GitHub CLI keeps base-sensitive facts unknown because its base OID is fetched separately; existing CLI behavior is unchanged.

Verified with `go test -trimpath -race -tags fts5 ./internal/github -run 'InboxAttention|InboxEvidence|Unwatched|WorkflowAttention|Retire|BatchedBudget|Continuation|MergeAccess' -count=1` using the isolated PostgreSQL DSN: passed (9.082s). Required-store conformance passed on SQLite and real PostgreSQL (210.297s); its schema inputs remained unchanged by subsequent JSON provenance repairs. SQL guard, changed-Go lint, and whitespace checks passed. [Review and integrated evidence](review.md#implementation-review-and-verification) records scope and remaining external validation limits.
