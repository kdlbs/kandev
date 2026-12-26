---
status: draft
system: ci
requirements:
  - REQ-CI-VERIFY-001
  - REQ-CI-VERIFY-002
  - REQ-CI-VERIFY-003
  - REQ-CI-VERIFY-004
---

# Review-first verification system design

## Purpose and boundaries

GitHub owns events, job execution, permissions and branch enforcement. CI owns
admission and correlation. The feature skill requests work; it cannot certify
it. No Kandev service, client telemetry or external dashboard is needed.

| Requirement | Design section |
| --- | --- |
| REQ-CI-VERIFY-001 | Admission and delivery |
| REQ-CI-VERIFY-002 | Evidence and recovery |
| REQ-CI-VERIFY-003 | Independent feedback |
| REQ-CI-VERIFY-004 | Reliability decisions |

## Admission and delivery

Keep the native `pull_request` event so forks, merge-ref checkouts and Actions
approval remain native. Separate automatic quick work from the expensive
paths in `backend-tests.yml`, `frontend-tests.yml`, `e2e-tests.yml` and
`sso-account-lifecycle-validation.yml`. Retain automatic static checks,
web lint/typecheck/format and focused unit checks selected from existing
impact rules. Keep current architecture, harness, pinning, docs and review
policies. Never use a quick check as proof of a full job.

Use a single PR full-set entry workflow on `labeled` for `main`. Call the
existing suites through local `workflow_call` jobs, keeping their independent
push, merge-group and manual routes. Preserve event context, base comparisons,
test-only exclusions, matrix identities and paths; move SSO path applicability
into explicit selection for the call. Unknown impact means run, not omit.
Namespace shared-run artifacts and caches where needed. Verify nested job
names and token ceilings; retain the three existing required terminal names
as top-level aggregators checking each called suite's explicit verdict. Never
let caller and callee share a cancelling concurrency group.

Only `github.event.label.name == 'run-full-ci'` is a request. Use GitHub's
repository label permission as the admission boundary, not author text, a
persisting label, or a bot-generated comment. Use a maintainer identity with
label rights, not a workflow token whose events can be suppressed. Contributors
without rights ask a maintainer on the PR. No automatic approval of held runs.
Run PR code with least privilege, no inherited secrets or privileged checkout.
Recheck the live open PR, repository, base and head before expensive work.
Serialize matching requests per PR/head without cancelling active work;
unrelated labels use isolated no-op groups. Check prior admitted runs under
that lock. Coalesce an active or successful set, direct failed sets to targeted
recovery, and allow explicit replacement after cancellation or unusable inputs.
Use a distinct admission marker job; a no-op run never replaces a real one.
On synchronize cancel only obsolete PR sets after comparing current head;
never cancel by branch name alone. If a waiter disappears, the admitted run
continues and other waiters rediscover it. Re-arm by removing and adding the
label explicitly after checking the head; removal cannot invalidate evidence.

In `feature-workflow` and `pr-fixup`, split the initial wait from final
delivery. Collect available external feedback under existing bounded waits,
resolve independent review, batch fixes, renew changed approvals and verify
the remote head. Request once, confirm admission or hold, then use one waiter.
Do not await Full CI Gate before requesting it. Reconcile late changes and
restart on a changed candidate. Provide equivalent step instructions for
user-owned workflows, not a migration that rewrites live tasks.

## Evidence and recovery

Publish `Full CI Gate` as a required, base-controlled commit status. A trusted
metadata-only reconciler handles PR open/reopen/synchronize/base change,
review submission/edit/dismissal, and `workflow_run` state changes for the
allowlisted verification workflows.

Public-fork review events receive a read-only `GITHUB_TOKEN`, so
`full-ci-review-signal.yml` handles review events without repository
permissions, checkout, or candidate execution. It writes only the server-
provided PR number and source-head SHA to a short-lived artifact. The
base-controlled `workflow_run` publisher accepts that artifact only from the
expected signal workflow ID and path, uses the values only to locate the live
PR and event revision, validates the current base repository and open PR, and
re-reads review history before publishing under the source-head lock. It
cross-checks the captured source SHA against any available PR association and
the live PR head. It never substitutes the review workflow run's base SHA. A
signal for a superseded head does not publish on the newer head. The artifact
is a locator, not evidence; the publisher never executes it or uses
review-event content as a verdict. Nonempty run associations must be unique
and agree with the artifact locator and live PR; an empty fork association may
use the artifact only when its source SHA matches the live head. Run
associations alone cannot establish the review event's source head because
they are not guaranteed to preserve event-time PR state. If the artifact is
unavailable, fail the trusted resolver with visible manual-reconciliation
instructions rather than publishing against a possibly newer head. The gate
does not subscribe to its own workflow runs. A completed failed signal with a
safe current PR locator forces the gate pending under the source-head lock. If
the publisher cannot verify the current hold state, it keeps the gate pending.
A failed-signal hold survives unrelated same-head events and CI completions;
only an explicit trusted manual dispatch may clear it. Observe real Kandev PRs
with automatic checks still enabled before enforcing the new gate. Keep
independent review protection even after the relay has been observed.

Review events re-evaluate the live PR and republish the status on the current
source-head SHA without requiring a push or another Full CI request.
Use separate merge-group reconciliation on the synthetic SHA. Never check
out PR files, execute artifacts or use PR-provided output as privileged code.
The status publisher has `actions: read` and `statuses: write`; only a separate
synchronize-only cleanup job may use `actions: write`. Do not allocate a
resolver for requested or in-progress workflow-run events.
Bind the required context to the expected publisher where supported; verify
origin enforcement in the effective Kandev rules before switching modes. If untrusted code
can satisfy the context or the event policy blocks publication, stop rollout.

Resolve the status target SHA before entering a non-cancelling publisher
concurrency group keyed by that SHA, with `queue: max` so a new event cannot
replace a queued failed-signal hold or manual recovery. Re-read live state on
every event, including out-of-order completions, and recompute rather than
replaying event conclusions. A PR writer must stop without publishing if the
live source head no longer matches its resolved target. Resolve fork
associations from verified PR metadata and head repository when the run PR
list is empty. Direct
associations must identify exactly one PR; an empty list may use commit
metadata only when it identifies exactly one PR. Both paths must match the
source repository ID and branch and the current base repository, ref and SHA.
Reject ambiguous shared SHAs, conflicting bases, missing API pages and
unverified workflow identities. Record PR, head repo/SHA, base ref/SHA, tested
merge revision, workflow ID/path, run, attempt and jobs. Check expected
definition and required job inventory against trusted policy; changed
verification definitions need explicit review before trusting a new inventory.
REST run and job `head_sha` identify the immutable PR source head; a successful
workflow step records the actual tested `github.sha` and must match the live
merge revision. Verify every declared reusable-workflow definition, including
conditionally skipped calls, against the tested revision. A known SSO
exclusion may omit the SSO child verdict only with complete changed-path
evidence, a successful backend selector, and an explicit skipped SSO call.
For current-head workflow reviews, only approvals, changes requests, and
dismissals are decisive; a neutral comment does not supersede a reviewer's
latest decisive state. Key review history by stable GitHub user ID. Never copy
a PR pass to a merge group.

Initial state is pending with request instructions; distinguish hold and
running via status description and run link. Success requires the current
quick and full terminal checks plus selected suite evidence, including SSO
when applicable. Only independently established irrelevant-path exclusions
may omit execution. Fail or remain pending for every other non-success.
Recheck identity immediately before publishing. Provide trusted manual
reconciliation for missed events and an operator path to re-request proof.
The publisher never waits on its own status. Preserve all six existing
required checks. Verify actual branch rules, queue enabled state and event
policies rather than assuming documented settings are live.

If the base branch advances without a PR source-head update, the old quick
check runs still identify the source head but their tested revision is stale.
Keep the gate pending and direct the contributor to remove the request label,
update the PR branch from the current base, wait for all six quick checks, and
then re-add the label. Reapplying the label or rerunning the old quick jobs
does not refresh their tested revision. Apply the same recovery to existing
PRs during rollout.

Update `scripts/ci_evidence.py`, `pr-state` and `pr-await` for the parent run,
qualified job names and attempt-specific evidence. Only an authorized operator
retries a diagnosed transient unchanged-head failure, once, via GitHub failed
jobs or a specific job plus dependents. Reconcile latest job outcomes including
successful siblings from earlier attempts of that run; reject missing artifacts
or mixed revisions. Preserve first failure. If a rerun cannot reconstruct
reports, require a new explicit set rather than guessing. No automatic loops.

## Independent feedback

Replace the [docs design](pull-request-documentation-coverage.md)'s broad
workflow lock at implementation, not merely its key. Filter irrelevant label
and edit events before any shared lock. Separate ordinary PR jobs keyed by PR
from group writers. Route exception and merge-group updates through the same
non-cancelling normalized-base publication lane; finish affected groups before
PR publication. Serialize final PR writers by PR including exception events,
reread labels/head/base, and retry changed snapshots within bounds. Preserve
changelog reporting and exact member checks. Prove overlap and reversal cases
before retiring the old lock and updating `.github/AGENTS.md`.

For fork review, distinguish verified movement from a failed fetch. Compare
live head before preparation, on mismatch and before posting. Only confirmed
movement yields a superseded notice with no obsolete comment. Retain manual
fresh review or explicit maintainer reapproval under current trust policy;
do not add automatic review on every push. Preserve [same-repo admission](claude-initial-review.md).

## Reliability decisions

Use attempt histories to reproduce the five named cases under matching
fixtures and repair synchronization or isolation, not blanket timeouts.
Trace upgrade baseline process exits, SSO selectors, report production,
tool availability and failing Go packages to current revisions before edits.
Respect release, auth and platform owners; a product defect needs its own
reviewed fix. Compare retry caps offline; absence of fourth-attempt recoveries
in five samples is not sufficient to change policy. Preserve upgrade zero retries.
Compare existing 28-shard placement with bounded alternatives under comparable
load; reject displaced queue cost or reduced coverage.

## Related decisions

- [Review-first CI](../../../decisions/2026-12-23-review-first-ci.md)
- [Fork-safe review status relay](../../../decisions/2026-12-25-fork-safe-review-status-relay.md)
- [Complete latency](../../../decisions/2026-10-14-complete-ci-latency-budget.md)
- [Burst prerequisites](../../../decisions/2026-12-19-ci-burst-prerequisites.md)
- [Fork approval](../../../decisions/2026-12-03-scope-fork-ci-approval-to-kandev-workflows.md)
