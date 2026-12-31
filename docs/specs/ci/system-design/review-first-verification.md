---
status: draft
system: ci
requirements:
  - REQ-CI-VERIFY-001
  - REQ-CI-VERIFY-002
  - REQ-CI-VERIFY-003
  - REQ-CI-VERIFY-004
  - REQ-CI-VERIFY-005
  - REQ-CI-VERIFY-006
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
| REQ-CI-VERIFY-005 | Reviewed candidate clearance and scheduling |
| REQ-CI-VERIFY-006 | Queue relief and cancellation safety |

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
continues and other waiters rediscover it. Restart a cancelled set by
removing and adding the label; removal cannot invalidate evidence.

In `feature-workflow` and `pr-fixup`, split the initial wait from final
delivery. Collect available external feedback under existing bounded waits,
resolve independent review, batch fixes, renew changed approvals and verify
the remote head. Request once, confirm admission or hold, then use one waiter.
Do not await Full CI Gate before requesting it. Reconcile late changes and
restart on a changed candidate. Provide equivalent step instructions for
user-owned workflows, not a migration that rewrites live tasks.

### Quick prerequisites and checkout

For 001.6, full-ci.yml runs on labeled, synchronize and reopened. Admission
runs when run-full-ci was just added or a pushed PR carries it. It rechecks
the live label, candidate, duplicates and six quick checks, then admits or
ends as not admitted. It never waits. JS and helper both run from the
verified merge's first parent, since the event base can predate them. Fork
runs carry no PR link, so admission and the gate match the head branch.

`Full CI Gate` already runs trusted main code when each quick workflow and
Full CI complete. Its read-only step also names a run to start when the PR
is open and labeled, all six checks pass for the live merge, no run was
admitted for it, and its newest not-admitted run started before the last
quick check completed. That time rule also covers checks that finish during
admission, and prevents loops. Only then does a separate job with
`actions: write` re-run that exact run. It checks out no PR code. Admission
decides again, so a stale or repeated start admits nothing. Serialize starts
per run and act only on the selected attempt. Runs with every job skipped
do not wake the gate.

A re-run keeps its event, merge and read-only PR token. A recomputed merge
is denied until the branch updates. Rejected: a waiting job holds one of 60
runners; workflow_run suites would run PR code with trusted privileges.

For 001.5, only backend static_checks fetches the PR merge at depth two. It
verifies github.sha, the source parent and both parent objects, else retries
with full history and checks again. gofmt and --new-from-rev use the first
parent, never the possibly older event base. Other events keep full history.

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
workflow files need review unless a person opened the PR from a repository
branch alone at that head. A change request from any commit blocks.
Page attempt jobs 50 at a time; require all pages. Retry 502,
503 and 504 at most twice with waits. Other errors and incomplete lists block.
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

A live `main` tip move with unchanged source, tested SHA and successful hosted
markers requires no refresh, rebase, label cycle, approval renewal or CI.
`base_advanced_since_head` is ancestry, not a pending cause; `pr-await` trusts
the gate. `MERGEABLE/BLOCKED` can be a check or review hold.

After merge-SHA regeneration, old markers cannot satisfy the new SHA and the
gate names the pending check. Wait for active jobs and retry only current-SHA
failures. Reruns keep their original SHA, so with no run for the new SHA,
recovery is a manual PR branch update. Never refresh, rebase or cycle
`run-full-ci` automatically. Apply this to existing PRs.

Local merge-tree, path and synthetic-merge checks are advisory and never replace
hosted markers. Publisher, admission, `ci_evidence.py` and merge-group proof
stay strict; missing or ambiguous publisher associations block on identity.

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

## Reviewed candidate clearance and scheduling

### Resolver scheduling

In `full-ci-gate.yml` retain the dispatch main guard and additionally exclude
only `event_name == workflow_run && workflow_run.event == push` at job
eligibility. The watched push producers have no target in
`resolve_status_target`. Preserve the exceptional review signal path and
its identity errors, including malformed events (exempt the signal by name
and path from this optimization). Preserve PR edits, labels, synchronize
cleanup, groups and dispatch. A skipped job may still create a workflow run.
Never filter on a missing PR array, branch name, success or conclusion.

### Queue relief and cancellation safety

P0.1 owns scheduling, status and cancellation policy. Go and Vitest selectors
operate inside admitted work and inherit its cancellation state. Each rollout
stage must preserve the seven contexts, independent group and main inventory,
draft eligibility, exact revision markers and per-attempt provenance.

#### Ordinary refreshes before resolver allocation

Keep the push guard independent. Classify a potential replacement at the
resolver job boundary using only server-provided upstream workflow_run
metadata. Consider only completed successful ordinary quick PR workflows
with an exact trusted workflow ID/path pair and pull_request event. Require
one authoritative PR association, positive base and head repository IDs,
PR number, matching source ref, immutable run head SHA matching association
head, main base ref/SHA and independently established tested merge identity.
Use that complete tuple as a namespaced key. Never key on the outer gate
SHA, title, branch alone, empty association, fallback sentinel or unverified
artifact. A run ID and attempt identify an observation within the tuple.
An absent field, ambiguous fork, mismatched base, unknown workflow or
unproven ordering goes through the original independent resolver.

Keep Full CI and review-signal completions, failed, cancelled, skipped and
held outcomes, retry transitions, PR lifecycle events, manual dispatch,
merge groups and any potential invalidation outside replacement. Use a
unique lane per such event. All writers still acquire the same target SHA
lock with queue: max and re-read holds. Never cancel an active resolver
or publisher. Only a pending ordinary refresh could be replaced. Under
the lock the survivor must fetch the complete current runs, attempts,
reviews and candidate again, publish the current decision and prove a
successor covers changes through its final read. An older success arriving
last cannot overwrite a failure. A cancelled survivor needs a guaranteed
successor even if no more events arrive. A manual repair path alone cannot
supply this guarantee.

**No-go on current evidence.** The upstream source SHA does not establish
the tested merge. The gate learns that from job steps after allocation.
There is no durable handoff for a lost last waiter. Retain one resolver per
supported event. Exercise the counterexamples offline before considering
any replacement. Do not introduce a timer, new privileged broker or
global cancellation group to approximate these guarantees.

#### Verdict jobs and SSO isolation

Change only job eligibility for backend `test`, `frontend-gate`,
`e2e-report`, `sso-gate` and the three Full CI wrapper gates. Use an
explicit status predicate `!cancelled()` so ordinary dependency failures
still reach the verdict. Preserve each existing admission predicate,
especially `needs.admission.outputs.admit == 'true'`, and all selection
and verdict checks. Keep failure diagnostics and true resource teardown
under their existing step conditions. Audit teardown before suppressing
any report job. Move indispensable cleanup to its owning job if necessary.
A run cancelled while reporting cannot earn credit even if a step already
emitted success. Require successful run, selected jobs, outputs and exact
revision. Preserve only proven policy skips, including direct quick SSO
with expected skipped children and an explicitly excluded SSO call.

On an active run, omit only the direct review-first PR verdict when
validate, prerequisite-focused and access-ui-browser each report skipped.
Keep the three named results synchronized with needs. Run the existing
verdict shell for missing or unexpected results. Keep full_suite first
because reusable calls inherit pull_request. Retain manual and legacy
execution, the existing cancellation guard and all required evidence.
Omission removes the direct revision comparison, positive confirmation of
skips and success output. The admitted backend wrapper and publisher
continue to require the separate full verdict when selected. Revert the
condition alone if an independent consumer needs direct confirmation.

Separate SSO concurrency before expanding supersession. Test
`inputs.full_suite` first because a reusable call inherits the caller event.
Use disjoint prefixes for full (PR number, source SHA and parent run ID),
manual (run ID), and direct PR (PR number and source SHA). Give unknown
routes an isolated run key. Keep cancel-in-progress false. Never infer
authorization to cancel a full call from a quick event. Keep existing
parent admission serialization. A reusable job belongs to its parent run.

#### Trusted cleanup on close and synchronize

The authorized stage uses a separate read-only `observe_cleanup` job in
`full-ci-gate.yml` and `--observe-obsolete`. Only `observe` enables it.
The existing synchronize job runs independently. No new write route is
enabled. The following expansion design requires separate review. Accept only trusted main pull_request_target
closed (merged or unmerged) and synchronize. Exclude closed from resolve
before allocation. Reopened follows normal pending reconciliation. Check
out only github.workflow_sha with credentials disabled. Only the existing synchronize job receives actions:write. Keep publisher and resolver read-only for
Actions. No candidate checkout, artifact consumption, PR commands or secrets.
Serialize cleanup by base repository ID and PR, without cancelling a writer.
Keep the existing older Full CI behavior separate from opt-in extensions.
Propose a base-controlled repository variable `KANDEV_PR_CLEANUP` read by
the trusted job. Unset or unknown keeps only legacy synchronize behavior.
Use exact values `observe`, `closed-full`, `closed-all` or `closed-and-superseded`
for incremental expansion. In observe mode classify added targets without
POSTs. Guard closed events at job level when disabled. Bind the mode to the
job and repeat the same policy in the helper. To roll back, first disable
expansion and drain or stop previously queued cleanup jobs under maintainer
control. A variable change cannot retract an issued cancellation.

1. Allowlist only native pull_request runs in the base repository for
   `full-ci.yml`, `backend-tests.yml`, `frontend-tests.yml`,
   `e2e-tests.yml` and `sso-account-lifecycle-validation.yml`. Verify
   workflow IDs against exact canonical paths. Never cancel gate publishers,
   review signals, review jobs, previews or teardown, release jobs, push,
   dispatch, group or other unrelated runs. A gate workflow_run on main
   cannot be attributed using its outer SHA.
2. Validate the event and live PR number, base repository ID/ref, source
   repository ID/ref, event head and state. For close require still closed
   with matching head and closure generation (closed_at and merge state).
   Include that final head and proven earlier heads. For synchronize require
   still open on the event head and cancel only proven older source heads.
   Never cancel for base drift alone. Require matching historical PR evidence
   for old commits. Skip a deleted fork or unprovable history.
3. Discover queued, pending and running attempts through fully paged run
   lists. Validate totals, caps, page continuity and unique IDs before any
   write. A branch filter only narrows discovery. Require one matching PR
   association and immutable source run identity. Empty fork associations
   need complete independent commit-to-PR evidence identifying exactly this
   PR, repository and ref. Reject conflicting or shared ownership. Refuse
   incomplete or changing listings. Deduplicate by run ID and attempt.
   The read-only observer accepts a single matching run association for a
   closed, unmerged PR when the commit lookup returns no owners and the
   association carries the immutable run head. GitHub can refresh a run's
   association to the live PR head. Accept that head only when the immutable
   run SHA independently resolves to the same unique PR. Reject any other
   association SHA or conflicting commit owner.
4. Immediately before each cancellation fetch the individual run, latest
   attempt and PR again. Compare every identity field and generation,
   including workflow ID/path, event, base and head, and recheck eligibility.
   Skip completion, attempt change, reopen, head reversal, changed ownership or
   ambiguity. Send only normal run cancellation by ID. On conflict or lost
   response reread before any further action. Never force-cancel or loop.
   A request accepted by GitHub is still pending until terminal readback.
5. The endpoint targets a run ID with no atomic PR-state or attempt fence.
   Record the snapshot and post-request state. A racing reopen or new attempt
   requires a visible incident, renewed quick evidence and explicit recovery
   for any affected full set. Stop expansion on a false cancellation. If
   the residual race is unacceptable, keep new routes observation-only.
   Log bounded reason, PR, workflow, head, run and attempt for selected,
   skipped, denied and confirmed outcomes. No sweeping historical backlog.

### Review before request

Feature3 CI hands off the published identity and quick checks to independent
Review. One owner uses `scripts/pr-await <PR> --mode quick-checks --format json`
from #6261 for the six `checks_for_pull(True)` jobs. Treat unverified policy
as blocking. Delivery owns the one authorized label request. Exclude Full CI Gate and dependent
wrappers from the initial wait. Keep the existing 15-minute initial feedback
window across corrections. At expiry list outstanding providers and hand off
a hold. Delivery uses `scripts/pr-await` for the whole PR after admission.
Recheck at promotion, on late feedback and immediately before delivery.

| Source | Applicability and proof | Recovery |
| --- | --- | --- |
| Claude | Same-repo initial review including conflict recovery, or authorized fork review. Require actual review execution and submitted result pinned to source head. | Retained opening run or suppressed synchronize cannot cover a correction. Request authorized fresh review under existing policy. Keep fork trust and Actions approval separate. |
| OpenCode | Enabled and configured, ready, eligible same-repo or authorized fork. Verify trusted target run, input head and completed analysis and posting, including explicit zero findings. | Disabled or draft is an explained exclusion. Missing configuration while enabled, supersession, absent proof or unexplained skip blocks. Renew at promotion. |
| Independent Review | Assigned reviewer approves exact inputs after checking summaries, inline and hidden threads, edits, top-level comments and CI. | Batch fixes, explain rejected findings, resolve addressed threads and renew affected review. A timeout grants nothing. |

Recompute eligibility from trusted base policy and repository variables.
Do not infer exclusion from absent data. A fork awaiting trust needs a
maintainer decision. Never apply trust labels automatically for admission.
Isolate `run-full-ci` in Claude workflow concurrency before job conditions
and exclude it from both OpenCode job conditions before their locks. Preserve
existing review triggers and separate permission boundaries. No new
privileged checkout, provider access or execution of PR content.

### What each authority can establish

- Feature3 Review owns the private approval report and renewal. Delivery
  verifies its identity against the candidate. A GitHub job cannot read that
  report. A maintainer can attest to having checked it under the proposed
  policy. For contributors outside Feature3, define an equivalent independent
  review record before enforcement. Without one, hold the request.
- Provider history can establish completion and source identity where
  available. Deciding whether a finding is actionable and whether a reply
  resolves it remains reviewer judgment. Reject unexplained missing evidence
  even if GitHub reports an approving review.
- GitHub separately evaluates effective ruleset approvals and thread
  resolution at merge. A zero approval requirement supplies no independent
  approval. Recheck dismissals and changes requested on the current head.
  A ruleset bypass can merge without any of these proofs. Record it as an
  exception, exclude it from successful admission samples and retain any
  observed runner cost. The publisher cannot prevent a bypass.

### Enforced mode proposal

See the deferred policy proposal ADR-2026-12-26-reviewed-candidate-clearance.
Use a separate default-off repository variable `KANDEV_REVIEW_CLEARANCE`
with explicit observe and enforce values under review-first mode. Invalid
configured values hold. Observe records reason codes in existing summaries
without changing admission or publishing a second status.

1. An independent non-author maintainer submits a review on the source
   commit after triage. Accept a COMMENTED review on drafts or an APPROVED
   review, with one bounded exact JSON record (version, repository IDs,
   PR, head, main base, merge SHA, provider run IDs/attempts and result IDs
   or policy exclusions, independent approval and disposition booleans).
   Keep the private report local. Verify stable actor ID, current maintain
   or admin authority via a read-only API, commit ID and server timestamps.
   Reject unknown fields, duplicates, edits, competing records, dismissal,
   stale policy or unavailable permissions. Use the latest unambiguous valid
   generation and require fresh submission after invalidation. COMMENTED
   never substitutes for required workflow-definition approval.
2. Run a read-only preflight in the existing admission job using the
   base checkout and shared Python gate logic before emitting admit.
   Compare event and live repository IDs, refs, PR, head, base and
   `github.sha` to the live merge and its ordered base/head parents.
   Bind the request cutoff to the original Full CI run creation time,
   never queue exit or rerun start. Require provider completion before
   clearance, clearance and six successful exact quick jobs before cutoff.
   Reject ties with insufficient ordering evidence. Page all histories,
   validate workflow ID/path, trusted definition, attempt, actual steps,
   actor and head. For target runs require independent source binding
   (trusted step records PR/head or verified provider review on that commit).
   An Actions bot name alone is insufficient. Unsupported result formats
   stay pending. Require complete review and thread reads, no open threads
   or active changes requests, no superseding review work or failed signal
   hold. Treat new findings or edited feedback since clearance as requiring
   triage again. Never parse candidate output as instructions.
3. Keep `decideFullCiAdmission` duplicate and final snapshot guards. Repeat
   identity and clearance checks after selection immediately before release.
   Publish only after independent recomputation from trusted metadata in
   `evaluate_pull` using the selected admitted run's original cutoff and
   current blockers. Check before and after the expensive work. Bind the
   marker and wrappers to the tested merge and workflow definition. Reject
   missing evidence even if the PR caller reports success. A changed caller
   could bypass its own preflight. Existing workflow-definition review and
   trusted publication remain essential. No global spend guarantee follows.
4. Review signals re-evaluate same-head changes. Thread changes, issue
   comments, base advances and missing signals may leave an older green
   visible. Require live reconciliation and fresh independent review at
   delivery. Before enforcing, prove an independent current-revision merge
   barrier and review protection, including when a signal is lost. If absent,
   keep rollout blocked. Manual main dispatch recomputes evidence and can
   release only the signal hold. For premature requests re-arm after proof.
   If a completed set predates clearance, block reuse and refresh the branch
   for a new candidate. For a late finding after valid admission with no
   code change require renewed clearance and reconciliation, preserving the
   original valid admission history. Missing history requires a new candidate.

### Suite interface

Retain `full_suite: true`, wrapper names and SSO selection. Downstream
Go and Vitest selectors may narrow only admitted PR work with complete identities for
affected plus mandatory tests. Require selector policy version, candidate,
selected IDs, executed IDs, suite, run, attempt and exclusion or fallback
reason in the parent-agreed evidence. Compare against trusted expectations
before credit. A selection proposal alone cannot satisfy a terminal job or authorize a successful gate. Unknown selection runs the full applicable inventory.
Missing execution proof blocks credit. Until that interface is verified,
keep full execution. Main and synthetic groups remain automatic and full.
For a transient retry verify live eligibility before an authorized failed-job
rerun, since it can omit admission. Retain matching siblings only within the
same run and revision. Never infer eligibility from a newest all-skipped run.

## Related decisions

- [Review-first CI](../../../decisions/2026-12-23-review-first-ci.md)
- [Fork-safe review status relay](../../../decisions/2026-12-25-fork-safe-review-status-relay.md)
- [Complete latency](../../../decisions/2026-10-14-complete-ci-latency-budget.md)
- [Burst prerequisites](../../../decisions/2026-12-19-ci-burst-prerequisites.md)
- [Fork approval](../../../decisions/2026-12-03-scope-fork-ci-approval-to-kandev-workflows.md)
