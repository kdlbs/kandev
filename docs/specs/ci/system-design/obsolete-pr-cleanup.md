---
status: current
system: ci
requirements:
  - REQ-CI-PR-CLEANUP-001
---

# Obsolete PR verification cleanup design

## Boundary and mapping

CI owns event attribution and cancellation of hosted verification. The
[shared verification design](review-first-verification.md#queue-relief-and-cancellation-safety)
owns admission, verdicts and publication. Use the existing observer criteria
as the starting point for merged-PR cancellation. The
[capacity ADR](../../../decisions/2026-10-08-capacity-aware-ci-verification.md)
sets the optimization constraint.

| Criterion | Design section |
| --- | --- |
| `AC-CI-PR-CLEANUP-001.1` | [Observation and accounting](#observation-and-accounting) |
| `AC-CI-PR-CLEANUP-001.2` | [Write eligibility](#write-eligibility), [Teardown safety](#teardown-safety) |
| `AC-CI-PR-CLEANUP-001.3` | [Write protocol](#write-protocol), [Rollback and recovery](#rollback-and-recovery) |
| `AC-CI-PR-CLEANUP-001.4` | [Boundary and mapping](#boundary-and-mapping), [Rollback and recovery](#rollback-and-recovery) |

Keep `observe_cleanup`, `cancel_obsolete`, `start_full_ci`, `resolve`
and `reconcile` in [Full CI Gate](../../../../.github/workflows/full-ci-gate.yml)
on their existing triggers and authority. The new writer has a distinct
workflow so it can be disabled or drained without touching gate runs.
No new merge context or label is introduced.

## Observation and accounting

Reuse `observe_obsolete`, `cleanup_snapshot`, `cleanup_inventory` and
`cleanup_candidate` in
[`full-ci-gate.py`](../../../../.github/scripts/full-ci-gate.py).
`KANDEV_PR_CLEANUP=observe` remains GET-only on close and synchronize.
Keep its current five-workflow allowlist. Check the real #6245 replay
against the existing observer before adding any mutator. The writer never
uses a proposal or observer output as authority. It discovers and rechecks
its own targets using the same read-only identity checks plus its stricter
write policy.

Match job rows by repository, run, attempt and job ID. Report active jobs,
queued work, outcomes and already-spent runner time separately. For a job
occupied at cutoff, estimate `max(0, completed_at - cutoff)` using full
attempt job pages. Exclude terminal work before cutoff, prior attempts,
work already stopped by existing checks and unknown endpoints. Jobs without
runner assignment count toward queue relief but contribute zero occupied
minutes. Possible later starts, writer occupancy and stop lag are separate.
A 202 response alone establishes neither execution nor savings.
[GitHub job attempts API](https://docs.github.com/en/rest/actions/workflow-jobs#list-jobs-for-a-workflow-run-attempt)

## Write eligibility

Use the trusted `pull_request_target: closed` event from the approved
default-branch workflow in `kdlbs/kandev` (ID 1131388506) only when
`merged == true` and the base is `main`. On receipt and on final recheck,
bind event and live PR ID/number, destination repo/ref/base SHA, source
repo ID/ref/final head, closed and merged timestamps, and merge commit SHA.
Require the merge commit still belongs to the canonical branch's history.
A delayed event is usable only within the configured maximum age from
`merged_at` and for attempts created and started before the merge. Use a
proposed 60-minute maximum to bound late delivery and skip after expiry.
No sweep or action on closed-unmerged events. A write for a superseded
head needs separate review. The existing Full CI synchronize cleanup
continues independently.

Discover with fully paged, bounded lists and validate totals, unique IDs,
status and canonical repository. For the first scope allow exactly the
native `pull_request` instances of `backend-tests.yml` and
`e2e-tests.yml`. Resolve workflow IDs from their exact base-repository paths.
Exclude all other workflows and events, including `workflow_call` work
owned by a Full CI parent, pushes, dispatches, merge groups, preview and
release. Match the run's source repository ID, branch and immutable head
SHA to the merged PR's final head. Require that the source ref still points
to that SHA and the source repository still exists. Do not select an
older head, a reused source branch or a run started after the merge.

Require a complete exact-head `commits/{sha}/pulls` result that resolves to
this one closed merged PR, plus a complete open-PR query by source
`owner:ref` across bases in the canonical repository with no matches.
Validate live owner and repository IDs since owner names and refs are
locators. A listed association must uniquely match the same PR, source
SHA, repo/ref and base. An empty array qualifies only when both independent
queries and all run/repository/head checks pass. Null, malformed, missing
or conflicting arrays fail closed. No fallback authorizes a different
branch, fork, head, repo or PR. A second owner, ambiguity in paging or
a deleted/unavailable fork blocks the target. An open claim found at final
recheck blocks all writes for this event.

## Teardown safety

Use reviewed cancellation-safe definition metadata for each allowlisted
root workflow and its required local policy dependencies. A workflow ID
or a familiar job name alone is insufficient. Verify exact immutable
workflow and local-action identifiers against the maintained scope for
cancellation-safe workflows. For a direct run where REST reports only
the source SHA, a hosted tested-revision marker can locate the test merge.
Check the commit independently against the exact base and source parents
and GitHub's valid GitHub-signed commit metadata. Use a fixed read-only
query for signature attribution if REST cannot establish the signer.
Require the root YAML and audited runner/cleanup helper identifiers in the
test merge to match known reviewed blobs/trees. A marker alone confers no
trust. A missing marker, unknown run graph, changed definition or unknown
cleanup path skips the run. The trusted job reads API metadata only and
never checks out, executes or downloads artifacts from the PR.

For `e2e-tests.yml`, the audited helper set includes the external runner
action and `runner-plan.py` plus `ci-shadow.py`, which computes downstream
runner allocations from the test merge.

Allow only attempts whose materialized active or queued jobs have audited
GitHub-hosted labels and, when assigned, a GitHub-hosted runner group.
Default any unknown or external runner path to protected. Verify the
approved workflow and local planner cannot allocate a protected cleanup
job by normal cancellation, including downstream conditional work. The
reviewed E2E definition confines Kind and Docker test resources to the
ephemeral hosted runner. Preserve its `always()` cleanup and its cluster
ownership guard. Preserve GitHub job/container cleanup, and keep preview
teardown independent. A workflow using persistent, external or unaudited
resources remains protected. Normal cancellation can still terminate a
runner after GitHub's deadline, so `always()` alone does not establish
cleanup safety on a persistent host.
[GitHub cancellation behavior](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-cancellation)

## Write protocol

Use a separate `obsolete-pr-cleanup.yml` with a job-level and helper-level
check for the exact explicit operator mode `KANDEV_PR_CLEANUP=merged-direct`.
Unset, unknown values and `observe` allocate no writer. Grant the writer
short-lived `actions: write`, `pull-requests: read` and `contents: read`.
Check out only `github.workflow_sha` with pinned checkout and
`persist-credentials: false`. Use fixed query/REST destinations and validated
IDs. Serialize by base repository ID and PR number without cancelling work
in progress. Keep the existing observer permissions. No new environment,
broad reusable call or shared gate change is needed.

After discovery and slower provenance checks, re-read exact attempt and
latest run, recheck commit and open-branch ownership and the live PR
immediately before write. Require same run, workflow ID/path, attempt,
event, repository, source/ref/SHA and active state. A completion, rerun,
post-merge attempt start, drift or timeout skips the target. Send at most
one normal `POST /repos/{owner}/{repo}/actions/runs/{id}/cancel` per selected
attempt per invocation. Both attempts in the frozen #6245 positive fixture
must reach this step in a fake API, despite empty associations.

Read back the run, exact attempt and PR with bounded GETs. Record
`requested` on 202 and `confirmed` only if the intended attempt is terminal
cancelled and identity remained consistent. Read back 409 and lost
responses without a retry POST. Stop subsequent writes on unexpected API
failure, drift or unknown outcome. Duplicate deliveries take the same PR
lock and revalidate all fields, including unchanged pre-merge attempt.
Finished runs and new attempts are ineligible. A duplicate in GitHub's
brief accepted-but-still-active interval could request the same verified
attempt again. There is no cross-delivery exactly-once claim. Never
force-cancel, rerun or write gate status or labels.

GitHub cancels by run ID and provides no atomic attempt/state precondition.
An attempt can finish and rerun between final GET and POST. Post-request
readback detects some false positives and cannot reverse accepted requests.
If a writer encounters unknown outcome or later-attempt drift, halt pilot
and investigate. Keep the write mode disabled if provenance, attribution,
teardown or the residual race is unresolved.
[GitHub cancel endpoint](https://docs.github.com/en/rest/actions/workflow-runs#cancel-a-workflow-run)

## Rollback and recovery

Remove the opt-in mode and disable the dedicated workflow. Drain or stop
only its queued/running instances under maintainer authority. Confirm
remaining job and attempt state. A mode change does not revoke a captured
setting or retract a POST. Preserve legacy synchronization, the persistent
starter and all required contexts. If current work was potentially lost,
pause affected delivery, verify the six quick checks and Full CI Gate for
the exact current PR candidate, and use the existing typed recovery
procedure with explicit retry authority. No automatic label cycle or
coverage exemption. Record incidents, runner assignment counts and
uncertain results separately before any reactivation.
