---
id: "02-attention-projection"
title: "Derive a bounded authorized attention projection"
status: done
wave: 2
depends_on:
  - "01-head-scoped-evidence"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
acceptance_criteria:
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.2
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.3
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.4
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.5
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.6
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.7
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.9
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.10
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.11
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.14
  - AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.15
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
---

# Task 02: Derive a bounded authorized attention projection

## Summary

Expose actionable PR task groups and safe completeness/connection status through an independent local read. Route explicit recovery requests through the existing GitHub synchronization owner.

## In scope

- Pure reason classifier implementing the explicit design decision table for eligibility, independent blockers, unknown/stale provenance, task activity, lifecycle, queue/automation waiting, and manual-merge evidence.
- GitHub-store bounded candidate pages plus narrow task/activity enrichment; association-level keyset continuation through skipped candidates, max 1,000 scanned associations/200 emitted PRs per response, and oversized-task continuation merged into one visible task row. Use SQL EXISTS for activity, never unbounded session hydration.
- GET `/api/v1/github/inbox-attention` and POST `/api/v1/github/inbox-attention/refresh`, with workspace/repository-scope authorization, cancellation/deadline handling, safe health, and Retry-After semantics from the design.
- Extract/reuse the orchestrator queue-removal normalization/classifier into a GitHub-owned pure helper, leaving existing automation semantics/tests intact; do not port the permissive frontend automation readiness algorithm.
- Use existing read credential resolver, `ClassifyPRDiscoveryError` safe enums, and status/admission owner; provider status collection health must not be misrepresented by branch-discovery-only state. GET performs no transport. Retry acceptance is not completion.

## Out of scope

Workflow events, clarification contracts, UI/boot aggregation, new provider mutation or merge authority, persistence of classification/membership.

## Acceptance

1. Decision-table tests prove all criteria 2-6, including any STARTING/RUNNING session, terminal/missing/archived task, workflow independence, sibling PRs, provider reviewDecision and explicit requests (not historical COMMENTED), supported/CLEAN versus unknown merge states, no policy inference from nil, explicit no checks versus missing rollup, current native auto-merge, base retarget, and and independent human blockers during CI/queue waiting.
2. Endpoint tests prove authorization before enumeration, stable grouping/limits/cursor, bounded enrichment and timeout, single-task oversized association groups and duplicate-free continuation, empty-prefix continuation rather than false empty, local error vs provider-partial distinction, and no GitHub call on GET.
3. Explicit retry coalesces through existing admission, respects provider Retry-After and credential scope, and never resets health just because a request was accepted; cancelled callers do not cancel unrelated shared provider work.

## Verification

Run from repository root. Delivered regressions include `TestInboxAttentionDecisionTable`, `TestInboxAttentionUnknownChecksDoNotImplyNoChecks`, `TestInboxAttentionPaginationGroupsSiblingsAndExcludesRunning`, `TestInboxAttentionEmptyBoundedScanContinuesToEligibleTask`, `TestInboxAttentionHTTPAccessLossReturnsSafeNotFound`, `TestInboxAttentionProviderFailureRetainsApplicableStateAndDeadline`, and the target-scoped health tests in `service_inbox_health_test.go`.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/github -run 'InboxAttention|InboxEvidence|MergeAccess' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/task/service -run 'Access|Workspace' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/orchestrator -run 'TaskPRWorkflow|QueueRemoval|CIAutomationQueue' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Apply changed-file Go lint after the focused tests; record its exact file list and any further affected suite in Results.

## Files likely touched

- New `apps/backend/internal/github/{inbox_attention.go,inbox_attention_test.go,service_inbox_attention.go,controller_inbox_attention.go,controller_inbox_attention_test.go}`
- `apps/backend/internal/github/{controller.go,store.go,service.go}` or narrow companion query/reader files
- Shared queue helper extraction from `apps/backend/internal/orchestrator/event_handlers_github_ci_automation.go` and its existing automation regressions
- Relevant narrow task/activity reader wiring in `apps/backend/internal/backendapp`
- Existing provider status/admission health plumbing; no new scheduler

## Dependencies

[Task 01](task-01-head-scoped-evidence.md) supplies attested observations and URL-only monitor coverage.

## Risks

Unbounded existing workspace lists cannot be reused as the candidate page. Distinguish page count from global count. Unknown head/policy/check state cannot classify awaiting manual merge. Retry failure and provider incompleteness must not turn into a successful empty page.

## Parallelism

`sequential`

## Inputs

[Classification/read design](../../specs/integrations/system-design/inbox-pr-attention.md#classification-and-bounded-reads), task session-state constants, existing GitHub authorizer/credential resolver, clarification endpoint bounds/error tests, and queue-removal normalization.

## Results

Implemented the conservative reason classifier, local authorized cursor projection, bounded task/session EXISTS enrichment, combined reason grouping, service-owned explicit refresh, and target-scoped health/deadline recovery. GET reuses its candidate batch for health relevance and performs no provider I/O.

The final GitHub race selection above passed with real PostgreSQL (9.082s), including unknown/stale policy, independent Actions gates, oversized siblings, 51 distinct tasks, empty 1,000-association prefix, safe HTTP access loss, retirement and unrelated-target recovery. `LoadPRInbox` task-repository regression passed (2.302s); orchestrator queue/workflow selection passed (3.382s). Access/workspace service selection passed (20.014s) with `TMPDIR=/private/tmp`; the initial default macOS temporary path failed existing symlink-sensitive workspace tests, and the focused canonical-path rerun passed before repeating the selection. No task-service production code changed.

Changed-Go lint, specification/public-document/architecture checks and whitespace checks passed. [Review and evidence](review.md#implementation-review-and-verification) records the final contract refinements.
