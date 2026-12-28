---
status: current
system: ci
requirements:
  - REQ-CI-VERIFY-001
  - REQ-CI-VERIFY-002
  - REQ-CI-VERIFY-005
  - REQ-CI-VERIFY-006
  - REQ-CI-SSO-001
---

# Label-only PR verification system design

## Purpose and boundaries

This design restores the label-only PR verification boundary that was omitted
from the obsolete PR cleanup package. Direct PR workflows provide quick
feedback; the persistent `run-full-ci` label requests an admitted full set
after current quick proof. CI owns routing, admission, exact candidate proof,
and the required merge status. GitHub continues to own fork approval, event
permissions, runner scheduling and branch enforcement. This design adds no
observer or rollout flag.

The [review-first verification design](review-first-verification.md) remains
the shared evidence and merge-gate design. Quick-check evidence reuse is owned
by [PR #6313](https://github.com/kdlbs/kandev/pull/6313), including producer
evidence and per-leaf reuse validation. This design consumes its stable
quick-check verdicts without duplicating its evidence format. The [obsolete
PR cleanup design](obsolete-pr-cleanup.md) owns cancellation selection and
cleanup.

| Requirement | Design section |
| --- | --- |
| `REQ-CI-VERIFY-001` | [Direct routing and admission](#direct-routing-and-admission) |
| `REQ-CI-VERIFY-002` | [Exact candidate and merge proof](#exact-candidate-and-merge-proof) |
| `REQ-CI-VERIFY-005` | [Trusted starter and event-driven waiter](#trusted-starter-and-event-driven-waiter) |
| `REQ-CI-VERIFY-006` | [Cancellation and failure safety](#cancellation-and-failure-safety) |
| `REQ-CI-SSO-001` | [Direct routing and admission](#direct-routing-and-admission) |

## Direct routing and admission

Backend, frontend, E2E and SSO workflows always run applicable quick checks on
direct `pull_request` events, including drafts and forks. Their expensive PR
jobs are skipped. This result is independent of whether
`KANDEV_REVIEW_FIRST_CI` is unset, `false` or `true`; that variable is not an
admission input or rollout switch.

Use the stable six direct-PR prerequisite contexts without a
variable-dependent name set:

1. `Backend quick checks`
2. `Frontend quick checks`
3. `E2E quick checks`
4. `Architecture boundaries do not regress`
5. `All action refs are SHA-pinned`
6. `Harness files pass lint`

Keep `Full CI Gate` and the existing main required-context set unchanged. The
three wrapper contexts `Run Backend Tests`, `Frontend Tests Passed` and `E2E
Tests Passed` remain required and are emitted for PRs only by admitted full
wrappers. Direct quick contexts are admission inputs, not replacements for
those wrappers. A quick-only success shall not satisfy any full wrapper or
suite verdict.

The reusable Backend, Frontend, E2E and SSO workflows schedule expensive PR
jobs only when `full_suite: true` is passed through the admitted Full CI call.
Their direct `pull_request` paths remain quick-only. Existing push-to-main,
merge-group and manual dispatch paths retain their full behavior. When all
three direct SSO jobs explicitly skip, the SSO verdict job also skips without
allocating a runner or publishing a verdict. This no-op grants no SSO or Full
CI credit. An admitted SSO call publishes its normal full verdict. Full CI
selects SSO when the impact filter matches or is unknown.

Only the exact authorized `run-full-ci` label requests a PR full set. A
`safe-to-review` label or any other label cannot admit it. The label is
persistent across pushes and is not itself proof: each new head needs six new
successful quick verdicts. Removing the label prevents later starts but does
not cancel an admitted set. Duplicate label events or reruns coalesce against
the exact candidate; failure or cancellation does not trigger an automatic
retry.

## Exact candidate and merge proof

Treat a candidate as the PR number, base repository, head repository, source
branch, source SHA, base ref and SHA, and the actual tested merge SHA. Match
all six quick checks to the current source, base and tested merge. Missing,
failed, skipped, ambiguous, stale or approval-held quick checks block start.
The required gate also remains pending or fails when quick or full evidence is
missing; no direct quick result can authorize merge by itself.

Retain mandatory check names and exact tested-SHA markers through the gate.
For a merge group, require proof for its synthetic SHA. A base-tip-only move
does not invalidate proof when the source and tested merge stay identical.
Every changed or regenerated merge SHA needs its own current markers and
evidence. Fork runs with empty GitHub PR associations still require unique
live PR, repository, branch and head matching before they can count.

## Trusted starter and event-driven waiter

The existing Full CI entry workflow remains a native `pull_request` workflow
for label, synchronize and reopen events. Its admission job checks the live
open PR, exact label, current candidate, the six quick contexts and duplicate
or prior attempts before any reusable suite call. The entry job does not wait
on runners for quick checks and does not schedule expensive jobs on an
unadmitted path.

The trusted `pull_request_target`/`workflow_run` publisher reads metadata and
rechecks the live PR and selected exact Full CI run. A separate narrow
`actions: write` starter reruns only that non-admitted run after all six exact
quick checks pass and the label remains. The publisher checks out no PR code,
executes no downloaded artifact, and never uses candidate output as trusted
input. Full CI and its reusable test calls keep read-only candidate execution.

Each quick-check completion can wake the gate through a completed
`workflow_run` event. A waiter holds no runner; it starts nothing until the
last required exact success is visible. A run that began before the quick
checks completed is eligible only when its timestamp and attempt identify the
current non-admitted Full CI entry. Re-evaluation reads the latest live state,
so out-of-order events, duplicate starts, removed labels and pushed heads
cannot admit stale work.

Fork workflows retain GitHub's ordinary approval hold. A label and the
trusted starter cannot approve a pending fork run or raise its token
permissions. Once the normal approval is granted, current exact quick proof
and label eligibility still apply. No PR code runs in `pull_request_target`
or `workflow_run` privileged jobs.

## Cancellation and failure safety

Keep same-candidate Full CI concurrency non-cancelling. Do not add a cleanup
path, broaden an allowlist or use branch-name-only cancellation. For every
changed cleanup-eligible workflow definition, refresh its reviewed immutable
blob pin from the final integrated tree in the same change. A stale pin shall
reject selection. Prove a positive selection with the new reviewed blobs and
a negative selection using the prior stale pin before allowing a write. Keep
the exact active-run selection and SHA-pinned action scope introduced by
#6310. A changed definition must not cancel an admitted same-candidate run or
cause the cleanup writer to select another workflow.

The #6310 cleanup route remains a separate merged/superseded-run concern. Its
selector must continue to reject ambiguous PR ownership, unrelated workflow
IDs, changed attempts, live PR heads and completed runs. The historical #6245
positive fixture remains the offline replay case; no live cancellation is
part of this feature. When rebasing the route onto quick-check evidence reuse
(#6313), preserve that change's producer, input, attempt and consumer proof
internals. Reconcile only the routing and exact quick-check consumers owned
here, then rerun the combined controls.

Quick-check failure or missing proof blocks the starter and Full CI Gate.
Unexpected SSO results fail the active suite; only the expected explicit
quick-only skips on direct PRs receive no-credit treatment. Reuse misses stay
on the sibling design's fresh execution path. No retry loop may hide a
failure, create a second automatic set, or weaken exact tested-merge proof.

## Required verification matrix

| Event state | Direct expensive jobs | Full CI start |
| --- | --- | --- |
| PR, any variable value, no label | Skipped | No |
| PR, `safe-to-review` only | Skipped | No |
| PR, `run-full-ci`, any quick check missing or failed | Skipped | No; gate blocks |
| PR, persistent label, all six exact successes | Skipped in direct runs; eligible full calls run | One exact admitted set |
| New push with persistent label | Fresh quick checks; old full proof is stale | Starts once after six fresh successes |
| Fork run held for ordinary approval | No run until GitHub approval | No |
| Main push, merge group or manual dispatch | Existing full behavior | Existing automatic/manual behavior |

Local contract tests must evaluate expensive-job conditions and prove direct
PR cases are skipped before runner allocation. Validate both the current
`#6315` negative run history and `#6245` cleanup fixtures from saved/read-only
data. Do not re-run, cancel or dispatch hosted work to manufacture a result.
