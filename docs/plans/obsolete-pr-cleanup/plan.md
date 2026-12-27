---
created: 2026-12-27
status: implemented
requirements: [REQ-CI-PR-CLEANUP-001]
system_design: [../../specs/ci/system-design/obsolete-pr-cleanup.md]
legacy_specs: []
---

# Implementation plan for obsolete PR verification cleanup

## Scope and ownership

Deliver a default-disabled writer ready to cancel exact active attempts
of direct Backend and E2E on verified PR merges to `main`, including
forks. Keep the 60 hosted slots, draft checks, persistent `run-full-ci`
and all required coverage. Use the existing observer with real history
first, then implement the write path with #6245 as mandatory positive
proof. A new shadow campaign is unnecessary for implementing this
scope. Approval of implementation and live activation are separate.
No production changes, live CI actions, settings, labels, pushes, PRs
or VMs are authorized in Analysis.

[Requirements](../../specs/ci/requirements/obsolete-pr-cleanup.md) and
[design](../../specs/ci/system-design/obsolete-pr-cleanup.md) elaborate
`AC-CI-VERIFY-006.2`. The [shared design](../../specs/ci/system-design/review-first-verification.md)
is 32,622 of 32,768 bytes and remains untouched.
[Order 05](../reviewed-ci-admission/task-05-cleanup.md) established the
observer. [Order 06](../reviewed-ci-admission/task-06-refresh.md) retained
independent completion processing. P1 owns cleanup-specific Python, YAML
and assertions. P0 owns suite/admission evidence and verdict consumers.
Neither package gates the other's start or landing. Reconcile shared hunks
and repeat both packages' affected tests before combined delivery, including
cancellation during admission and stale attempts. Keep shared matching,
publisher, starter and API defaults intact. Flag any required overlap to
the parent. Nonvisual scope.

The user approved [label-only PR admission](../label-only-pr-ci/plan.md) for
planning after #6245. That package owns the start policy across direct
workflows, admission, starter and gate. The cleanup writer uses its own
merged-state and attempt checks and can be implemented independently.

## Current baseline and replay

The implementation candidate was refreshed to `origin/main` at `0a73c8bf962e66c107537f44cb6af7090ceceae5` before P1 changes. P1 is isolated on `feature/obsolete-pr-cleanup-writer`; the label-only admission package remains in its separate worktree and PR.

Initial checkout and `origin/main` were
`27b524f6603d52a85a460ad5ed0b9e2627ca63c1`. Remote main had advanced to
`4948d7b03cb806c8e2435bd2c21e59e7849df24c` at revision. The comparison
showed two commits and no changes under `.github/`. #6269 shipped read-only
expansion. The current repository variable list shows `KANDEV_PR_CLEANUP`
unset. Organization inheritance was inaccessible (403). The #6245 close
gate skipped its observer and legacy synchronize cancellation.
[PR #6269](https://github.com/kdlbs/kandev/pull/6269)
[#6245 close gate](https://github.com/kdlbs/kandev/actions/runs/52101273731)

### #6245 mandatory positive replay

#6245 merged at 11:24:39 UTC on December 27. Direct Backend run
`52096526200` and E2E run `52096525990`, both attempt 2, were active
with `pull_requests: []`. Base repo ID was `1131388506` and fork ID
was `1511982189`. Both runs had source ref
`fix/session-target-delete-race` and SHA
`ad40e0528ce269b8b8d688a1e50d04971e1156c2`. The source ref still
resolved to that SHA, commit ownership returned only #6245 and the
open-source-branch query across base refs returned no rows. The
merge commit `2fef380a708da78353166bbc3506bef989af61a0` was an
ancestor of main. Both attempt job lists reported the tested merge
`fe0239f12f435b62c836cb120aca1816b766805e`. Its GitHub-verified
signature and exact base/head parents checked out. Both root YAML
blobs and the local Actions and scripts tree identities matched at
source, tested merge, recorded base and landed merge. The checked
materialized jobs used GitHub-hosted Ubuntu/Windows runners. No writer
permission or external resource fixture was granted during Analysis.

Replayed the existing `observe_obsolete` on read-only snapshots, using
the real active status recorded before cancellation and the independently
read exact run and PR metadata. Both attempts were selected despite the
empty run associations. Adding another commit owner rejected both.
Post-cancellation terminal snapshots selected neither. Order 01 must
make both pass the complete proposed write picker with verified metadata.
Order 02 must produce exactly two intended POST calls in the fake API.
The historical live event cannot be re-issued, and the fixture does
not authorize targeting these now-completed attempts.

By 11:31:12 UTC, GitHub reported both attempts cancelled, updated at
11:30:14 UTC. Backend had 7 cancelled jobs and E2E 33, of which 26
total had no runner assignment or steps. At 11:26:19 UTC, 17 jobs had
still been running, 26 queued, and five already started after merge.
Independent replay of final job timestamps gives 67.6 hosted runner-minutes
spent after merge by 11:28:29 UTC and 93.9 by final termination. Sum only
overlap with the interval after merge on assigned jobs with real start
and end, including jobs that finished normally during the gap. These are
spent minutes. Queued work without assignments contributes zero minutes
and has unknown duration had it run. There is no estimate of the
counterfactual duration of the jobs that were stopped. This task did
not issue any live cancellations.
[PR #6245](https://github.com/kdlbs/kandev/pull/6245)
[Backend attempt 2](https://github.com/kdlbs/kandev/actions/runs/52096526200/attempts/2)
[E2E attempt 2](https://github.com/kdlbs/kandev/actions/runs/52096525990/attempts/2)

### Why the fork ran expensive direct suites

These were native `pull_request` runs of the two direct workflows,
without reusable references. Review-first Full CI on the same head
was skipped. Both tested workflow definitions emit
`full = inputs.full_suite || vars.KANDEV_REVIEW_FIRST_CI != 'true' || github.event_name != 'pull_request'`.
The native event and absent reusable input leave the variable fallback
as the explanation for `full=true`. Heavy jobs gated by `changes.outputs.full`
executed. The repository variable read showed `true` since December 26
at 14:20:31 UTC, and the tested definitions matched those on the base.
The effective variable comparison in those fork attempts was therefore
false for equality to `true`. GitHub attempt logs name the output but
do not reveal whether the effective variable was empty or held a
different value. Fork variable visibility is consistent with the observed
fallback. Confirm that boundary before changing admission. Changing
fallback or coverage belongs to the parent/P0 decision, not to cleanup.
[GitHub variables context](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#vars-context)
[GitHub fork variable discussion](https://github.com/orgs/community/discussions/44322)

### Earlier read-only baseline

The 48-hour sample ending 11:13:00 UTC used the observer selector over
878 native runs across the existing five paths, 66 merged PRs and two
unmerged closures. At +5 minutes from closure, same-repo runs that
matched observer identity had up to 27.8 Full CI and 287.2 direct
runner-minutes remaining on already-running jobs. The direct subtotal
included SSO and other workloads outside the first write scope. These
are gross timing estimates before teardown restrictions, stop lag and
writer overhead. Excluded baseline cancellations, terminal jobs and work
that already ran. Nine superseded timing proxies had no attributable
estimate. No live savings are claimed. #6245 adds exact observed fork
evidence and motivates narrowing the initial writer to the two proven
direct paths.

Read-only source snapshots and replay are private under
`~/.cache/kdev-control/runs/obsolete-pr-cleanup-2026-12-27/`. Reproduce
from the PR, commit association and source-branch REST GETs, exact attempt
and attempt-jobs endpoints, canonical workflow identifiers and documented
owner or signature readback. Keep raw metadata out of the repo.

## Work orders

- [x] [Task 01. Prove merged direct attempt selection](task-01-select.md)
- [x] [Task 02. Deliver the gated writer and rollback](task-02-writer.md)

Order 01 covers the full prospective eligibility decision including
#6245, with a fail-closed provenance check. Order 02 adds the trusted
write entry point, readback and independent rollback. Normal CI coverage
is unaffected. There is no separate hosted observer milestone.

## Rollout and rollback

1. **Implement and review using offline transports.** Require the
   #6245 positive fixture to name both exact run IDs and attempt 2, plus
   negative controls for source reuse, active PRs, provenance, API errors
   and protected cleanup. Confirm workflow and integrated contract checks.
2. **Maintain the off default.** Separately confirm the exact event policy
   allows the new trusted workflow on default branch and that required
   main checks still hold. Review the audited workflow/cleanup digest
   scope, verify that default and unknown modes are off and name an
   operator for readback and rollback. Record explicit approval before
   any live mode change, with two exact workflow paths, limited
   observation window for the first natural merges, accepted attempt
   race and named stop conditions. Lack of provenance, teardown proof,
   approval or ability to isolate rollback keeps the writer disabled.
3. **Run the approved merged-only route.** Inspect the first natural
   eligible merges and every exact attempt outcome. Report occupied
   job-time, queued jobs and elapsed time to release separately, net of
   writer overhead where possible. If accepted-but-unconfirmed outcomes,
   current-check impacts, resource cleanup failures or incorrect targets
   occur, disable the writer immediately and use check recovery. No
   widening through mode changes. Full CI on close, unmerged closures
   and superseded direct workflows stay read-only pending distinct
   evidence and decisions. Legacy synchronize continues.
4. **Roll back independently.** Clear the writer mode and disable the new
   workflow. Stop or drain only its previously admitted runs with
   explicit operator authority and inspect issued requests and latest
   attempts. Keep preview teardown and all other protected workflows
   available. Reconcile exact current proof for any affected PR and
   obtain explicit authority before recovering a full attempt.

## Decisions and risks

The parent requested a revised deployment design after live #6245
evidence, including fork attempts. The original observation-first
requirement is satisfied in Analysis with the unchanged selector and real
history. Activation remains a maintainer decision. The proposed path
scope and 60-minute event limit are planning choices. The writer remains
disabled when GitHub cannot prove tested workflow provenance or hosted
teardown safety. A run-ID cancellation cannot atomically fence an attempt.
