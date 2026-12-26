---
created: 2026-12-26
status: draft
requirements: [REQ-CI-VERIFY-005, REQ-CI-VERIFY-006]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# P0.1 Review-first admission and scheduling

## Overview

CI owns [admission and merge evidence](../../specs/ci/requirements/review-first-verification.md).
Extend its [design](../../specs/ci/system-design/review-first-verification.md).
Start with an independently reversible job guard. Prioritize queue relief before clearance. Require a policy decision before stronger enforcement.
This package leaves [original delivery](../review-first-ci/plan.md) and
[live validation and tuning](../review-first-ci-follow-up/plan.md) intact.

## Scope

Gate scheduling, review eligibility, Feature3 handoff, admission and evidence
contracts only. Nonvisual, no viewport or browser changes. No selector
implementation, new capacity, provider changes, automatic activation, live
workflow edits, publication or settings changes in Analysis. Keep 60 hosted
slots and manual external bursts. Parent owns shared suite integration.

## Audit and baseline

Read-only on 2026-12-26 UTC. HEAD and remote main matched
`ef59da173a93c5c780fdd418a3f34b3362bebd6e`. [#6239](https://github.com/kdlbs/kandev/pull/6239)
introduced label admission, marker, wrappers, review relay and serialized
publisher. [#6255](https://github.com/kdlbs/kandev/pull/6255) changed all
three gate target checkouts to workflow SHA for PR target events. Preserve
that fix. Neither validates AI disposition. The JS helper checks live PR,
label, duplicate history, SSO paths and stable merge, without comparing
that merge to the triggering github.sha. The marker runs alongside suites.
Python checks six quick verdicts at publication. Its human approval check
covers changed workflow definitions or uncertain paths. The review relay
carries only a locator. At the initial SHA the waiter could await the
pending gate before requesting it. During Analysis main advanced to
`bd3e2527c918d86eb2bceb3977dd890cd579fdca`. Inspected the #6261 delta.
It adds the quick waiter and assigns the request to Delivery. Update to
that baseline before implementation. Reuse its quick-complete, deferred
and unverified outcomes. It leaves the gate and admission code unchanged.

### Live evidence

Use GitHub REST under `repos/kdlbs/kandev`. Compare Actions runs and
`actions/workflows/full-ci-gate.yml/runs` with
`created=2026-12-26T14:20:31Z..2026-12-26T14:50:30Z`. The start matches
creation of KANDEV_REVIEW_FIRST_CI=true. Reproduced 41 of 164 runs
(34 workflow_run, seven PR target). This is event volume only. Around
15:18, 21 queued, ten pending, six cancelled, two successful and two
failed. [51960408086](https://github.com/kdlbs/kandev/actions/runs/51960408086)
waited 3,214 seconds for 12 seconds of resolver execution with publisher
skipped. [51960844077](https://github.com/kdlbs/kandev/actions/runs/51960844077)
and [51961525912](https://github.com/kdlbs/kandev/actions/runs/51961525912)
failed on conflicting review associations for #6259 at 3d4768a0.
Live head later read 3b058685. Preserve the refusal and investigate event
identity before recovery. Never classify these failures as redundant.

Separate historical sample from completed gate history at 15:13, latest 30
by creation (12:12:32 through 14:09:09, all before activation). Fetch
`actions/runs/{id}/jobs` and group by job name. The 30 resolvers had
median create-to-start 1,941.5 s and median execution 23 s, total 689 s.
Sixteen successful resolvers had skipped publishers (370 s), two failed,
12 reached a publisher. Publisher median wait 3,459 s and execution 22 s,
total 289 s. Four cleanup jobs occupied 79 s. Total 1,057 s (17.62 runner
minutes). This completion-biased sample demonstrates earlier backlog.
The 6.17 minutes without publication are an upper bound within this sample
for removing those resolvers. No per-event push attribution from the outer
workflow_run alone. No net savings established.

Compare PR target run creation to same-head `commits/{sha}/statuses`
Full CI Gate timestamps within publisher execution. [#6193 run](https://github.com/kdlbs/kandev/actions/runs/51955422484)
at 1fda18e0 took 90m32s to pending (13:37:10 to 15:07:42).
[#6188 run](https://github.com/kdlbs/kandev/actions/runs/51951843725) at
6526f006 took 63m48s (13:05:30 to 14:09:18). These are temporal matches,
not direct writer IDs or successful merge latency. Neither proves admission.

Full CI history at 15:18 contained only [51960117535](https://github.com/kdlbs/kandev/actions/runs/51960117535)
and [51961686991](https://github.com/kdlbs/kandev/actions/runs/51961686991).
Both skipped admission and marker for fork #6260, f7c1b6b9. Issue events
place run-full-ci at 14:18:41 before activation and safe-to-review at
14:32:14. The reported bypass merge supplies no positive evidence.
OpenCode was disabled. Effective main ruleset 13341245 showed the existing
three terminal and three static contexts plus Full CI Gate (integration
15368), thread resolution, zero required approvals and strict checks off.
App binding alone does not distinguish workflows using the same App.
Independent approval, current-base enforcement, group behavior and publisher
exclusivity require separate proof before wider reliance.

### Reported queue snapshots

A peer reported 112 obsolete runs cancelled, split into 80 closed or merged
and 32 superseded. A separate snapshot put Full CI Gate at 176 of 257
waiting runs. These are unverified point observations with different
denominators. A queued cancellation may save no occupied seconds. Do not
combine these counts with measured job durations or infer savings. Gate
runs on main are deliberately outside the PR cleanup allowlist.

## Decisions

2026-12-26. Independent review of PR #6269 found that GitHub can refresh a
run's PR association after a head update. For AC-CI-VERIFY-006.2, accept a
matching live-head association only with independent and unique commit
ownership of the immutable run head. Keep exact historical association
evidence for the closed, unmerged fallback. Verify open and closed cases,
missing or shared ownership, conflicting SHAs and association drift. Keep
the required Full CI Gate during rollout and rollback in review-first mode.

2026-12-26. PR #6269 review identified a closed, unmerged PR lookup gap
and a duplicate cancellation test name. Accept an empty commit lookup for
read-only observation only when the run has a single verified association
to the closed, unmerged PR. Reject missing run associations and conflicting
owners. Use a distinct test name for replacing an earlier green status after
a required workflow is cancelled. Refresh the four queue orders with the
focused tests on the corrected inputs.

2026-12-26. User instructions in Improve CI Speed at 15:54 and
16:04 UTC confirmed local implementation after the 15:57 design
checkpoint. The direct verdict would otherwise allocate a runner solely
to confirm a known exclusion. Separate 005.1 and 006.1 through 006.3
from deferred 005.2 through 005.4. Keep every attempt and scenario. Reopen
queue orders for fresh evidence after the split. For AC-CI-VERIFY-006.1
change cancel-verdict from mandatory direct skip confirmation to omission
only for the three expected skips. Recheck sso-lanes separately. Require
all four orders and a complete Implement handoff. No policy waiver.

2026-12-26. Parent authorized local queue relief on 661c9e0d3f including
#6261. Keep 02 and 03 pending for separate policy review. For 006.2,
cleanup-proof, cleanup-race and cleanup-burst cover read-only proposals
and final reads only. All new mutation modes and live validation remain
deferred. Preserve the existing synchronize path. For 006.3 use offline
replay only. Recheck all queue scenarios after integration.


2026-12-26. Parent coordination confirmed P0.1 owns admission and the
review-first specification pair. P0.2 and P0.3 own Go and Vitest selection
inside admitted PR suites only. This clarifies 005.3 and 005.4 without
changing their thresholds. Include bypass, dismissal, fixed-head base
movement and selection-only controls in forged-clearance, renew-proof and
one-set. No ruleset changes. The proposed maintainer duty remains undecided.

2026-12-26. Parent relayed the request to prioritize queue relief.
Add 006.1–006.3 and orders 04–06 ahead of 03. Preserve existing IDs.
The earlier design covered only synchronize cleanup of older Full CI heads.
Extend coverage to closed current heads, attempt races, cancellation-aware
verdicts and ordinary refresh delivery. Recheck sso-lanes, cancel-verdict,
cleanup-proof, cleanup-race, cleanup-burst, resolver-identity, lost-refresh
and one-set together before clearance. No prior implementation receipts.

## Technical approach and tests

- 005.1 uses the existing resolve job condition. Replay push and signal
  permutations in `full-ci-gate_test.py` and `ci-gates_test.py`.
- 005.2 isolates label-triggered review paths and separates initial and
  final waits. Use provider contract tests and mocked waiter histories.
- 005.3 and 005.4 reuse gate decisions for admission and publication.
  Exercise malicious callers and retry histories through the Python gate
  and Node admission fixtures. Keep existing suite APIs. See each order
  for cases and checks.

- 006.1 checks SSO isolation and the seven verdict job conditions in
  ci-gates_test.py. Keep shell checks and true cleanup intact.
- 006.2 uses a separate read-only observer and fake API fixtures,
  testing event permissions and final eligibility reads separately.
- 006.3 exercises a pre-allocation model against resolve_status_target.
  Retain independent processing when the model drops a wakeup.

## Work orders

One P0.1 owner works sequentially in the priority order below. Waves encode
prerequisites. 01 and 04 are independently testable. 05 requires 04 before
expanding supersession. 06 proves the scheduling boundary over 01 and can
finish with the safe no-go. 02 uses #6261 unchanged as its waiter baseline.
03 integrates all prior outcomes and remains policy-gated. Coordinate with
P0.2 and P0.3 before changing shared suite files. Land 04 first, then have
selectors consume the preserved verdict and admission contracts. Re-run
the cancellation matrix on their combined diff before selector adoption.


- [x] [01 Filter unsupported pushes](task-01-filter.md)
- [x] [04 Isolate SSO and stop cancelled verdict jobs](task-04-verdicts.md)
- [x] [05 Observe attributable obsolete PR runs](task-05-cleanup.md)
- [x] [06 Protect ordinary completion delivery during bursts](task-06-refresh.md)

Deferred 02 and 03 in the separate `reviewed-ci-policy` package retain all policy obligations.

## Rollout, risks and rollback

After separate authorization ship 01 alone. Compare matched loaded windows
using existing run, attempt, job, status and summary data. Log upstream event
kind and run ID on retained events. Replay the old predicate on archived
payloads where available. Unknown source stays unclassified. Require zero
allocated push resolvers, no missing supported updates and positive net
savings before expansion. Revert only the guard on missed writes.

For 04 verify distinct SSO keys before changing job predicates. Require
failure reporting, no lost teardown, no incorrect success and fewer
runner starts on cancelled sets. Revert the affected predicates on any
regression. Disable expanded cleanup before reverting isolation.

For 05 compare proposed actions with independently reconstructed live PR
and attempt histories in observation mode. Require complete provenance
for every proposed cancellation and zero false targets. Explicit operator
authorization is required separately for closed-head and superseded-run
expansion. Start with closed Full CI, then the remaining allowlist, then
open superseded suites. On any wrong target, ambiguous write or lost
teardown stop expansion, restore the previous synchronize-only scope,
inspect the exact run and recover affected current candidates. Keep the
new behavior off if the final-read race is unacceptable. Record cancelled
before-start counts separately from occupied seconds, cleanup overhead,
follow-on resolver load, retries and replacement work.

For 06 retain independent resolution. Reject replacement on any missing
identity, lost invalidation or survivor cancellation without takeover.
A future implementation needs a separate reviewed design and rollback to
independent processing. Never weaken the publisher lock for throughput.

Ship 02 independently after checking provider trigger parity.

For 03 first confirm the proposed role in deferred ADR-2026-12-26-reviewed-candidate-clearance,
draft review support, token visibility, provider evidence and independent
merge protections. Observe before enforcement. Keep off if anything is
unprovable. Require real normal ready, draft, corrected, fork-held then
approved, retry, base refresh and merge-group histories. Compare expected
and observed admission, required contexts and publisher, full fallback and
exact test IDs against complete reference runs. Require zero false greens,
missed failures, premature starts or duplicate matrices. No synthetic live
events or permanent measurement jobs. Missing cases keep rollout open.

Pair by change class, fork, draft, base churn and load. Show sample sizes,
median and p95 queue (job creation to start, including concurrency), execution
(start to finish), trigger to first job, last prerequisite to status, review
wait and PR update to merge readiness. Count actual allocated seconds across
all jobs and attempts including cancelled work, reviews, retries and selector
overhead once per job ID. Exclude runnerless placeholders, flag incomplete
timestamps. Net minutes saved equal baseline minus candidate seconds divided
by 60 per comparable delivered PR. Report external usage separately. Require
lower net minutes and no worse loaded p95 readiness at matched coverage.
Retain existing latency budget. Hold on sparse or mixed evidence.

On any trust discrepancy freeze delivery, preserve pending holds and
reconcile affected heads from trusted main. With operator authorization
restore the last verified policy and full applicable selection, suspend new
label requests until independent manual clearance, revalidate all seven
contexts and group checks. Never drop the gate, replay a stale green or
use bypass as recovery. Changing mode alone cannot refresh outstanding PRs.

## Verification results

Local candidate based on 661c9e0d3f, with uncommitted changes. The private
run directory is `~/.cache/kdev-control/runs/reviewed-ci-admission/`.
It contains the independently applicable `01.patch`, the first failing
fixtures and `proof.sha256`. Results in each order refer to that order's
Scenarios and Verification commands. The tests exercise workflow predicates,
shell programs and the trusted Python publisher with fake GitHub responses.
There is no UI or persistent service to restart.

- 01 originally allocated a push resolver. The guard removed that allocation.
  Failed, stale and conflicting signal histories retain their safeguards.
- 04 originally had two keys for seven distinct SSO cases and all seven
  verdict conditions used always(). The new keys and conditions passed.
  Backend fixture compilation initially mixed Go 1.24 and 1.26. Using
  `PATH="$GOROOT/bin:$PATH" GOMAXPROCS=2 GOFLAGS=-trimpath` with private
  scratch fixed the environment. Backend, frontend and E2E workflow
  contracts passed 34, 16 and 30 tests respectively.
- 05 originally lacked close observation and the read-only CLI. The first
  inventory returned the correct attempts grouped by status. Compare exact
  membership with multiplicity, then check the final GET order separately.
  Live expansion, write conflicts and post-write recovery remain deferred.
- 06 reproduced the lost final update when replacing waiters and cancelling
  the survivor. Retain independent processing and the existing publisher lock.

The final Python gate and workflow suites passed 97 and 15 tests. Admission
passed 40 Node tests. Pinning passed 11 tests. Workflow validation with
`scripts/check-workflows.py`, specification checks and diff checks passed.
Raw actionlint 1.7.12 still rejects the existing queue field on both inputs.
The repository checker explicitly handles that schema limitation. Zizmor
exits 14 with byte-identical baseline output. Both standalone checks remain
nonzero. No policy change, remote publication or hosted trial was authorized.

The amended 04 regression initially allocated the direct verdict for three
explicit skips. It now omits only that active case across 2,250 combinations
of mode, route, cancellation and dependency results. The actual shell rejected
124 unexpected active direct results. Standalone actionlint passed the SSO
workflow. Only the previously reported raw queue schema and unchanged
repository-wide security findings remain. The direct path no longer emits
a revision comparison or success output when all three children skip.
The parent reported seven required contexts excluding direct SSO. No other
in-tree direct success consumer was found. External consumers remain unknown.

Run the queue handoff in the isolated checkout containing this package,
the shared CI specification pair, operations guide and workflow changes.
Verify the deferred package separately in the combined workspace. Keep
the proposed ADR and pending policy orders out of the queue patch.

## Resume

Orders 02 and 03 await separate review and authorization.
Rerun the affected checks when those orders or shared inputs change, then
repeat the complete Implement handoff. Hosted savings remain unmeasured.
