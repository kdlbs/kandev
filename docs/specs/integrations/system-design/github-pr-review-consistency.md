---
status: draft
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001
---

# GitHub PR review consistency design

## Requirement mapping

[REQ-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001](../requirements/github-pr-review-consistency.md)
maps to review evidence (.1), recovery (.2) and delivery (.3).

## Review evidence

In `apps/backend/internal/github`, normalize the batched GraphQL review nodes
and single-PR REST or gh reviews to the existing author, state and timestamp
samples. Use one reducer in `client_helpers.go` for latest reviews per author,
approval counts and decision precedence. Keep changes requested above approval.
Keep review decisions separate from request counts. With no decision, actual
requests imply pending. A comment alone implies neither approval nor a request.
Use the same result from `graphql.go` and `deriveReviewSyncState`, including
the feedback writer in `service_pr_feedback_sync.go`.

Use `PR.RequestedReviewCount` when observed, including zero. GraphQL supplies
the total, REST supplies users and teams, and gh supplies review requests.
Do not infer missing requests from review history. Respect adapter presence
flags and partial responses. Preserve independent evidence for threads,
required reviews, checks and provider decisions. Check downstream automation
in `internal/orchestrator` before changing persisted values. Unknown evidence
must never newly authorize a merge, suppress a blocker or trigger review work.

## Recovery

At the existing `service_pr_watch.go` persistence boundary preserve unknown
fields separately from known ones. If the combined `ReviewCountsPopulated`
flag cannot distinguish them, carry request presence internally using the
existing optional count. Preserve an earlier known request and its pending
classification when only the request field is absent. Accept an explicit
zero and recompute. Apply existing identity, freshness and head guards.
Keep partial, deferred and failed observations from clearing valid evidence.
Resume via existing monitoring continuation under admission limits. No extra
provider reads, table migration or change to credential scope is needed.

## Delivery

Use the existing task PR row and semantic update events. A review-only change
must reach `status_summary_adapter.go`, `task/statussummary/projector_pr.go`
and `task.status_summary.updated` even with unchanged lifecycle and CI.
Compare the summary aggregate with `pr-task-icon.tsx` and
`pr-task-status.ts` after detail hydration. Keep existing precedence and
multi-PR selection. Reload reads the persisted result. A corrected previously
stale row converges on its next complete sync.

Use existing changed-field logs and continuation outcomes to locate writes.
They do not prove specific provider values. Compare fixture inputs, stored
rows and delivered summaries in tests without logging provider payloads.
