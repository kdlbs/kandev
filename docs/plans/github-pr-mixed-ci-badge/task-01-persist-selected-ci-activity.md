---
id: "01-persist-selected-ci-activity"
title: "Persist and project selected CI activity"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.7
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.8
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.12
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.13
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.17
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.19
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.20
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.21
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
  - ../../specs/integrations/system-design/github-pr-check-results.md
---

# Work order 01. Persist and project selected CI activity

## Summary

Preserve selected current-head activity near a failure in the stored display
observation. Deliver this evidence to the compact task summary from the same
source for live updates and rebuilds.

## In scope

- Derive the new display field from selected checks in the shared status and
  feedback path. Validate head and source. Include activity in the persisted
  display comparison and event change detection.
- Use validated GraphQL counters as refresh hints. Extend the existing bounded
  failure read for watched PRs and apply the same validation in the full
  URL-linked Inbox refresh. Clear activity on a definitive current-head zero.
- Project the optional activity value for the chosen failing PR in source
  rebuilds and `github.task_pr.updated` events. Prefer a confirmed mixed PR
  before a failure-only PR. Attribute both conditions to the chosen PR.

## Out of scope

- Visual components, translations, and help text.
- Provider check selection and changes to watch cadence or action policy.

## Acceptance

- A detailed status and a persisted feedback read produce the same mixed
  evidence for two independent current checks. A superseded or other-head
  check cannot produce the combined signal.
- A batch can request confirmation when activity changes at the same failure
  count. Repeated and deferred reads respect the existing budget and throttle.
  Definitive zero activity and newer selected rerun results clear the mixed
  state. Older samples cannot restore it.
- The compact rebuild and event path agree on the selected PR and the activity
  clear. A failing PR and a running sibling never produce a combined badge.

## Verification

Start with `TestGetPRStatusRecordsSelectedMixedChecks` next to the selected
failure test. Use one failed and one queued check on one head. Assert both
checks in feedback and the new flag in the saved observation. The temporary
baseline reproduction failed at the JSON assertion.

Reuse the existing escalation and Inbox fixtures. Cover `0 → 1 → 0 → 1`
active counts while the provider keeps the same failure count. Also exercise
a selected replacement with equal raw counts. Verify budget exhaustion and
recovery with call counts. Include wrong-head or incomplete counters and
successive zero-active batches after mixed feedback. A mixed sample observed
between the two batches must stay inactive when delivered after both. A
newer mixed sample can restore activity. Verify that a timed-out confirmation
leaves time to apply the batch for the slow PR and its siblings. Reuse the
zero-failure progress test from the earlier repair.

Extend the adapter and projector fixtures with a same-head mixed sample,
two distinct PR identities, and a clear event. Include a read after
persistence of the optional field.

```bash
(cd apps/backend && go test -trimpath -tags fts5 \
  ./internal/github ./internal/task/statussummary ./internal/backendapp \
  -run 'CheckDisplay|CheckSummary|SelectedFailure|SelectedMixed|BatchedFailureEscalation|InboxAttention.*(Refresh|Monitor)|PullRequestDisplayChecks|GitHubTaskStatusSummaryPRReader|TaskPRDisplayChecks|NewerStoredDisplay' \
  -count=1)
```

## Files likely touched

- `apps/backend/internal/github/check_summary.go`, `client_helpers.go`, and
  `service_pr_feedback_sync.go` for selected evidence.
- `apps/backend/internal/github/check_display.go`, `graphql.go`, and
  `service_pr_watch_batched_failure_escalation.go` for batch observations and
  settlement.
- `apps/backend/internal/github/service_pr_watch_batched.go` and
  `service_inbox_refresh.go` for the two bounded refresh owners.
- `apps/backend/internal/backendapp/status_summary_adapter.go` and
  `apps/backend/internal/task/statussummary/{model,rebuild,projector,projector_pr,projector_events}.go`
  for shared projection.
- Existing tests alongside those files, including
  `apps/backend/internal/github/check_selected_failure_test.go`,
  `check_summary_test.go`, `check_display_test.go`,
  `service_pr_watch_batched_failure_escalation_test.go`, and
  `service_inbox_refresh_test.go`.
- `apps/backend/internal/backendapp/status_summary_adapter_test.go` and
  `apps/backend/internal/task/statussummary/projector_pr_display_test.go`.

## Dependencies

None.

## Risks

Batch counters lack execution identity. Confirm positive mixed evidence
through selection. Scope settlement to the admitted PR target and head.
Keep the existing per-pass read cap when new and repeated candidates coexist.

## Parallelism

`sequential`

## Inputs

- [Selected display evidence](../../specs/integrations/system-design/github-pr-ci-bubble.md#failure-with-active-checks).
- [Revalidation of check activity](../../specs/integrations/system-design/github-pr-check-results.md#revalidation-of-check-activity).
- [Root cause and baseline reproduction](plan.md#root-cause-and-reproduction).

## Results

The regression tests first failed on missing selected activity and a
failure-only compact projection. The focused Go command above passed for
`github`, `statussummary`, and `backendapp` after implementation.
The full `github` and `statussummary` package suites and changed-package Go
lint also passed.

PR fixup reproduced a stale display timestamp after the second zero-active
batch in `TestTaskPRDisplayChecksClearsActivityWithCompleteBatch`. The test
passed after the saved timestamp advanced through both clears. It verifies
that only a newer selected observation can restore activity.

```bash
go test -C apps/backend -trimpath -tags fts5 -race ./internal/github \
  -run 'TaskPRDisplayChecks|ChooseCheckDisplayObservation|UpdateTaskPRPreservesNewerStoredDisplay|BatchedFailureEscalation' -count=1
```

The Inbox timeout regression first reproduced a failed refresh for both PRs.
It passed with a separate confirmation deadline and persisted both batch
observations without reporting unconfirmed activity.

```bash
go test -C apps/backend -trimpath -tags fts5 -race ./internal/github \
  -run 'InboxAttention.*(Refresh|Monitor)|TaskPRDisplayChecks|ChooseCheckDisplayObservation|UpdateTaskPRPreservesNewerStoredDisplay|BatchedFailureEscalation' \
  -count=1 -timeout 90s
```
