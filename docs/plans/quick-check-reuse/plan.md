---
created: 2026-12-27
status: in_progress
requirements:
  - REQ-CI-QUICK-REUSE-001
  - REQ-CI-QUICK-REUSE-002
system_design:
  - ../../specs/ci/system-design/quick-check-reuse.md
legacy_specs: []
---

# Implementation plan for quick check reuse

An admitted Full CI set can omit redundant static jobs after independently
verifying the corresponding quick jobs. Keep the 60-job capacity, draft
quick CI, persistent `run-full-ci`, current checks and all applicable
coverage. The [requirements](../../specs/ci/requirements/quick-check-reuse.md)
and [design](../../specs/ci/system-design/quick-check-reuse.md) own suite
execution and verdict evidence. The sibling's `obsolete-pr-cleanup`
package owns merged-PR cancellation. Its separate `label-only-pr-ci`
package owns direct workflow routing and Full CI request policy.

## Analysis baseline

Local HEAD, `origin/main` and the advertised remote HEAD matched
`27b524f6603d52a85a460ad5ed0b9e2627ca63c1`. All five referenced PRs are merged.

### Implementation base synchronization

On 2026-12-27 the checkout was fast-forwarded to current `origin/main`,
`86ce6fefd4e676662ab45f46fb5ba54d8c415885`, after preserving the dirty
implementation in the worktree. The new base included PR #6305 and release
0.111.0; none of its changed paths overlap this package. The implementation
and final local evidence use that exact base.

- [#6284](https://github.com/kdlbs/kandev/pull/6284) bounded static PR checkout,
  retained full-history recovery, and supplied the quick-admission helper.
  The static lint baseline is the tested merge's first parent.
- [#6286](https://github.com/kdlbs/kandev/pull/6286) made the label persistent.
  `full-ci.yml` handles label, synchronize and reopen requests, and checks
  all six direct quick verdicts before starting its reusable suites.
- [#6289](https://github.com/kdlbs/kandev/pull/6289) added the trusted waiting
  request selector and separate starter. It can retry an exact refused run
  when quick prerequisites arrive. Already-admitted active, failed and
  cancelled runs remain outside that automatic route.
- [#6297](https://github.com/kdlbs/kandev/pull/6297) added unique open-main PR
  lookup by source owner/branch/head when a run omits its PR association.
  Approval and review policy remain separate.
- [#6296](https://github.com/kdlbs/kandev/pull/6296) narrowed applicable SSO
  paths in the workflow, admission and gate, and reduced the SSO matrix.
  It is the sampled repository baseline. The three historical Full CI
  attempts below still used the older SSO coverage.

The current main rules returned all three suite wrapper contexts
(`Run Backend Tests`, `Frontend Tests Passed`, `E2E Tests Passed`), architecture,
action pinning, harness lint, and App-bound `Full CI Gate` (15368). The
rules and hosted history were read through the GitHub API. Recent
non-heavy examples included skipped Full CI [#6276 run](https://github.com/kdlbs/kandev/actions/runs/52098873881)
and approval-held [#6301 run](https://github.com/kdlbs/kandev/actions/runs/52058015899).
Neither contributes a savings sample.

## Runner occupancy evidence

For each Full CI attempt, take the two qualified leaf jobs from
`actions/runs/{id}/jobs?filter=all` and subtract the GitHub-reported job
start from completion. Use the same-head standalone `pull_request`
workflow and its jobs endpoint to find the producer. All direct producers
below and their quick verdicts succeeded on attempt 1 before the repeat
jobs started. The job-level tested SHA markers match within each row.
GitHub metadata confirms repository ID 1131388506 and the producer workflow
IDs 222461243 (backend) and 223966543 (frontend). The reusable child refs
identify PR 6303 or 6286 and the exact tested merge. Both leaf workflow
blobs in each merge match their tested base definitions. The caller
definition in #6286 differs from its first
parent, as expected for a workflow-changing PR.

| Full run and attempt | Tested merge | Direct quick producers | Repeat jobs | Backend | Frontend | Gross occupied time | Attempt job span |
| --- | --- | --- | --- | ---: | ---: | ---: | ---: |
| [52079451438](https://github.com/kdlbs/kandev/actions/runs/52079451438/attempts/2), 2 | `514af09741bf07df25269cb9f6760cf3bf935652` | [backend](https://github.com/kdlbs/kandev/actions/runs/52079451383/job/161032676127), [frontend](https://github.com/kdlbs/kandev/actions/runs/52079451436/job/161032694167) | [backend](https://github.com/kdlbs/kandev/actions/runs/52079451438/job/161038457078), [frontend](https://github.com/kdlbs/kandev/actions/runs/52079451438/job/161038506979) | 12m15s | 4m27s | 16m42s | 46m52s |
| [52073628954](https://github.com/kdlbs/kandev/actions/runs/52073628954/attempts/1), 1 | `5602f86132cb7f0769b15f49785a8cb38ee4c255` | [backend](https://github.com/kdlbs/kandev/actions/runs/52065669322/job/160988776857), [frontend](https://github.com/kdlbs/kandev/actions/runs/52065669406/job/160988758891) | [backend](https://github.com/kdlbs/kandev/actions/runs/52073628954/job/161014147485), [frontend](https://github.com/kdlbs/kandev/actions/runs/52073628954/job/161014192568) | 13m06s | 4m18s | 17m24s | 45m10s |
| [52022851888](https://github.com/kdlbs/kandev/actions/runs/52022851888/attempts/2), 2 | `8fd67d543ece15b0db84eb02cb8bd155095f47fb` | [backend](https://github.com/kdlbs/kandev/actions/runs/52022851848/job/160851982633), [frontend](https://github.com/kdlbs/kandev/actions/runs/52022851854/job/160851499217) | [backend](https://github.com/kdlbs/kandev/actions/runs/52022851888/job/160858862901), [frontend](https://github.com/kdlbs/kandev/actions/runs/52022851888/job/160858855405) | 19m25s | 3m28s | 22m53s | 44m39s |

These executions account for 56m59s of gross runner occupancy across the
three attempts. All six repeated jobs occupied GitHub Actions runners.
For each pair the frontend job ran entirely inside the backend job's
interval. The span uses first started to last finished runner job in the
attempt, excluding the label wait and previous attempts. Backend and
frontend child verdicts finished later than both repeats and E2E and SSO
lasted longer still. The final job in each observed attempt was the backend
wrapper after SSO. At those observed schedules, removing the two leaves
does not directly shorten the final critical path. Queue effects from
freeing one or two of the shared slots, or wall-time savings after the SSO
change, are unmeasured. These are historical repeated-job costs. The
samples do not expose the new immutable input markers and cannot establish
the reuse hit rate or the net savings after evidence work.

### Read-only reproduction

Use the repository-approved GitHub identity. With older `gh`, pipe
paginated JSON through `jq -s` and verify all pages before processing.

```bash
gh api repos/kdlbs/kandev/rules/branches/main
gh api repos/kdlbs/kandev/actions/runs/52079451438
gh api --paginate 'repos/kdlbs/kandev/actions/runs/52079451438/jobs?filter=all&per_page=100'
gh api --paginate 'repos/kdlbs/kandev/actions/runs/52079451438/attempts/2/jobs?per_page=100'
gh api --paginate 'repos/kdlbs/kandev/actions/workflows/backend-tests.yml/runs?event=pull_request&head_sha=779bec96355bf21a13cd3184963eabf503578770&per_page=100'
gh api --paginate 'repos/kdlbs/kandev/actions/workflows/frontend-tests.yml/runs?event=pull_request&head_sha=779bec96355bf21a13cd3184963eabf503578770&per_page=100'
gh api 'repos/kdlbs/kandev/git/commits/514af09741bf07df25269cb9f6760cf3bf935652'
```

Use the other two run IDs, heads and attempts from the run metadata for
their matching queries. Keep raw captures outside the repository.

## Job and artifact boundaries

| Area | Direct review-first quick run | Admitted reusable call |
| --- | --- | --- |
| Backend | `changes` computes path/runner decisions. Applicable `static_checks` builds and verifies the Go and SDK contracts and lint. `Backend quick checks` expects those results and the quick-mode matrix skips. | The same leaf is scheduled when applicable. Full adds packed SDK and Docker consumers, Go and repository shards, ambient integration, Postgres, sidebar and Windows as selected. They depend on `changes`, not static outputs. Leaf build output is job-local. The child verdict rolls up the results and the wrapper also enforces SSO. |
| Frontend | When applicable, `changes` freezes and uploads the timing input even in quick mode. `frontend` runs install, license generation, format, lint, type, SDK, i18n and sleep checks and Vite build. `Frontend quick checks` handles the quick verdict. | The frontend leaf does not publish a bundle for the shards. Two independently scheduled Vitest shards download the timing input from the full call and upload `frontend-test-results-*`. The verdict currently downloads the frozen input and reports only when the lint/build leaf and shards both succeed. It must still do all of that on a reuse path and validate full-run/attempt identities. |
| E2E, upgrade and SSO | The E2E quick verdict reports preliminary coverage as before. | The E2E reusable call has its own build and shard inputs/results. Upgrade regression builds its own prerequisite artifacts. SSO uses its own build/test outputs when selected. Keep those producers and evidence paths. |
| Shared consumers | Six quick checks allow admission and the waiting starter. | Required wrapper names and success outputs remain. The trusted publisher revalidates the leaf evidence when a child verdict credits reuse. The exact obligation collector also resolves static step proof to its real producer. |

The reusable calls receive the parent's PR context and referenced definition
revision. Full calls enable `full_suite` and allocate different run-scoped
resources, including runner plans and frontend artifact names. Both leaf
checks still rely on a mutable image and the frontend PR baseline currently
uses fetched `origin/main`. Prove these applicable inputs before reuse. An
aggregate successful quick check can also mean the leaf was path-exempt.

## Scope and implementation order

1. Produce attributable evidence for the two quick leaves and verify
   eligibility in read-only mode on the existing admission runner. Full
   execution continues during this stage.
2. Connect per-leaf reuse and fallback to the full suites and mandatory
   publisher and collector readback. Sequence the reader before enabling
   a skip. Demonstrate the full contract with focused fixtures.

Mandatory shared edits are in `full-ci-gate.py` (strict reuse evidence
and readback in the admission and `evaluate_full_ci_jobs` paths),
`full-ci-gate_test.py` (reuse and gate outcomes), and `ci-gates_test.py`
(suite/parent execution and verdict contracts). `full-ci.yml` changes only
proof outputs and suite inputs for reuse. Merged-PR cleanup owns its
cleanup jobs, candidate selection, cancellation handlers and tests.
Label-only routing owns direct event and variable guards, label
eligibility, the fork starter, quick verdict names, gate mode and
waiter routing. In the shared admission and suite files, this package
owns producer and attempt eligibility, optional admission proof outputs,
reusable inputs, per-leaf skipping, verdict/report evidence, publisher
readback and exact-step collection. Keep routing and evidence decisions
distinct within shared functions. Raise any shared contract change with
the parent before implementation. Reuse needs no extra publisher
triggers, permissions or runners.

Use the existing CI system with an independent, narrowly scoped
`quick-check-reuse` pair and `REQ-CI-QUICK-REUSE-*` IDs. The shared
`review-first-verification` design is 32,622 of 32,768 bytes at baseline.
The cleanup sibling uses separate `obsolete-pr-cleanup` documents and
`REQ-CI-PR-CLEANUP-001` to elaborate `AC-CI-VERIFY-006.2`. Label-only
routing has its own `label-only-pr-ci` package. Keep the shared
review-first design within its existing boundary. Recheck sizes and IDs
on the combined candidate.

## Work orders

- [x] [Task 01: Establish attributable quick evidence](task-01-producer-evidence.md)
- [x] [Task 02: Apply reuse to the full suite verdicts](task-02-suite-verdicts.md)

## Verification

The work orders own all nonvisual scenarios and exact commands. Test the
highest-risk failure early: one relevant quick leaf has a green umbrella
verdict but never executed or was superseded by a newer failure. Neither
admission outputs nor publisher readback may credit it. Verify the frontend
report pipeline once with effective reuse, then with a missing report and
a stale report. Check SSO, approval hold, publisher and fork regression
fixtures where the boundary crosses shared code.

Analysis uses repository validation and existing hosted data only. Focused
deterministic fixtures gate implementation. Real provider behavior remains
an observation after separately authorized publication on ordinary traffic.
Record first eligible fresh and reused outcomes, producer and consumer
attempts, report checks and rule enforcement. Include normal same-repository
PR traffic, fork and merge-group activity when available. Do not start
synthetic PRs, reruns, VM workloads or forced CI failures for observation
without authorization. Treat cases that have not occurred as unobserved.

## Rollback

Restore parent full execution first by stopping locator handoff in source.
Leave the trusted reader validating existing reused runs while the older
definitions are in flight. If a previously green status depended on invalid
evidence, keep the affected candidate blocked, use the existing trusted
reconciliation path, and renew applicable hosted proof under ordinary
approval. Recheck all current required names, app binding, and merge-group
coverage. Keep review-first admission, persistent labels and branch rules
in effect. No cancellation, label cycling or rules/settings changes are
needed to roll back new reuse.

## Decisions and risks

- On 2026-12-27 the parent authorized this package to finish and open its
  own PR against current main, independently of the unpublished label-only
  routing and cleanup changes. The earlier order was a preference; no
  runtime dependency or trust invariant requires those changes to land
  first. This package tests current main routing and cancellation behavior
  only. Its optional locator flows from Full CI admission into each reusable
  leaf, where missing or invalid proof selects fresh execution; publisher
  and exact-step readers recheck that proof. Event and mode eligibility
  remain owned by the current caller and are not changed by reuse.
- Whichever routing or cleanup package lands second must repeat the combined
  contract suite for the changed package before its own publication. Include
  the #6245-shaped fork with and without the request label, current and
  absent mode, retained label after push, stale/retried/cancelled attempts,
  held forks, and main, merge-group and manual controls. This is a future
  integration check for that package. Do not mark it as passed in this
  quick-reuse candidate.
- A green aggregate cannot distinguish path exemption from a completed
  check. Use independently verified leaf metadata and exact input
  equivalence with explicit fresh/exempt/reused outcomes.
- The initial eligibility lane is built-in hosted Linux x64 and unchanged
  trusted workflow definitions. Digests, baseline drift, external runner
  placement and GitHub API gaps can reduce the hit rate. Normal execution
  remains available. If a necessary input cannot be proved in the existing
  jobs, keep that leaf on fresh execution and report the gap before
  broadening the contract.
- GitHub attempt data and status writes are separate API operations. Recheck
  the candidate and producer near publication with existing serialization.
  An intervening supersession is resolved on the next trusted reconciliation
  and independent merge-group verification. The plan adds no polling jobs.
- The fixed capacity is a parent constraint. Capture gross occupancy and
  additional evidence cost by pool/attempt, and compare wall time separately
  after the SSO change. Avoid extrapolating from these three historical runs.

## Verification results

The tested implementation commit is 21c7f23d9e3e0b6577212efb1eea6e3d75f612f5
on origin/main 139a23930d54c9b538e5e1a6ba850456d621fa8c. It restores the
GitHub token/API URL bindings and read scopes for both `if: always()` quick
reuse consumers, restores workflow contract assertions, and updates the pinned
backend workflow blob. The Full CI gate suite passes 172 tests, including the
workflow-shaped backend/frontend consumer CLI cases for `full_suite` false and
true plus the producer supersession and retry-during-read regressions. The
suite gate passed 24, exact evidence collector 30, backend/frontend workflow
contracts 35/17, frontend timing 9, action pinning 11, and external-runner
workflow contract 8. Repository workflow validation and the admission backend
lint test passed. The backend contract ran with the installed Go 1.26 toolchain;
the shell's default Go 1.24 binary was incompatible with its inherited Go 1.26
GOROOT. Zizmor reported the same 12 identifier/path pairs on the candidate and
origin/main, with no additions. actionlint is unavailable, so repository
workflow validation covers YAML and supported embedded scripts.
Superseded verbose Task 02 receipts are preserved in the private archive `/root/.cache/kdev-control/runs/quick-reuse-rebase-repair-20261227/task-02-results-before-compaction.json` (sha256 `023a6b471a59044be2975b7db603a73e33bdb4cf5be37440c0046d513b7eeed0`).

The PR's recorded base and current main tip are both
139a23930d54c9b538e5e1a6ba850456d621fa8c. Future combined routing/cancellation
checks, hosted reuse observations, and realized savings remain outstanding.
