---
status: draft
system: ci
requirements:
  - REQ-CI-QUICK-REUSE-001
  - REQ-CI-QUICK-REUSE-002
---

# Quick check reuse system design

## Purpose and boundaries

This design owns credits for two already-executed jobs within the
[review-first suite interface](review-first-verification.md#suite-interface).
Admission, required checks, independent review, starter, cancellation and
status serialization retain their existing authorities. Use the existing
admission and suite jobs for evidence checks. Retain the 60-job capacity,
draft quick feedback and persistent `run-full-ci`. The two-branch
optimization removes work only after admission. The run inventory and
measurements are in the [plan](../../../plans/quick-check-reuse/plan.md).

| Requirements | Design sections |
| --- | --- |
| `REQ-CI-QUICK-REUSE-001` | [Producer identity](#producer-identity), [Applicable inputs](#applicable-inputs), [Admission and reruns](#admission-and-reruns) |
| `REQ-CI-QUICK-REUSE-002` | [Suite and gate contracts](#suite-and-gate-contracts), [Rollout and diagnostics](#rollout-and-diagnostics) |

## Producer identity

The only producers are the standalone `pull_request` runs in the target
repository of `backend-tests.yml` and `frontend-tests.yml`, with successful
`Backend quick checks` or `Frontend quick checks` and a successful executed
`Backend Static Checks` or `Run Frontend Lint and Build` respectively. A
standalone legacy full suite, dispatch, push, synthetic merge group, other
workflow or reusable child cannot supply a producer. Use structured GitHub
Actions metadata. Read job attempts with the attempt-qualified jobs endpoint.

In `full-ci-gate.py`, use the existing workflow ID, path and PR association
logic, and tighten the following checks specifically for reuse:

1. Match the destination repository ID, workflow ID and normalized exact
   path, source repository ID and ref, PR number, immutable source SHA and
   base branch. Require the exact test merge from the live PR and its Git
   parents. Its second parent is the source head and its first parent is the
   tested base. An advance of the live base tip alone has no effect. Use the
   existing unique commit/branch lookup when GitHub omits the association
   array, including for forks, and corroborate it with the original
   `refs/pull/<number>/merge` from the producer marker. Conflicting
   metadata, absent association and multiple candidates preclude reuse.
2. Select the newest distinct matching direct run by server creation order
   (workflow run number or creation time with ID tie-break), then its
   latest effective job by attempt. A later rerun of an older run must not
   hide a newer distinct failure. Require complete bounded history and
   terminal success of both the producer run and its effective quick
   verdict. Match the effective source head, job ID, run ID and attempt for
   each job. Under a successful partial rerun, a successful earlier sibling
   holds only if the later attempt left that job unchanged. A missing,
   duplicate, incomplete or contradictory job record precludes reuse. Do
   not look back to a different run to find a pass.
3. Require the producer leaf to have executed, with one successful exact
   `Verify tested revision <SHA>` step, a definition revision marker bound
   to its direct `github.workflow_sha`, and the versioned inputs marker.
   Check the quick verdict's own tested-revision marker independently.
   Direct workflow metadata identifies the workflow but does not publish
   a top-level definition SHA in `referenced_workflows`. The checked
   marker establishes that SHA against the tested merge, and GitHub
   repository data establishes the regular-file blob at that immutable
   revision. Compare the candidate and tested-base blobs for the producer
   workflow and, before crediting a skip, for the Full CI caller and
   affected reusable definition. All must match the corresponding trusted
   base definition. Verify the parent caller definition marker and hosted
   referenced-workflow inventory as well. A PR changing those definitions
   can still use the normal execution and existing review path.
4. Save only a bounded versioned locator with the producer workflow/run,
   job and producing attempt plus its input key. Job names and attempt
   numbers are attributes of the locator, never proof by themselves. Bind
   admission outputs to the current parent run and candidate, and record
   the actual supplying parent admission attempt if outputs survive a
   retry. Accept only the fixed expected latest job names and marker
   grammar. A repeated or conflicting marker is invalid.

Use the existing base-parent checkout for admission and the existing
trusted status publisher for readback. Fetch candidate definitions as
bounded regular-file metadata from exact commits. Never execute candidate
code or download contributor artifacts as part of verification. Required
success comes from hosted job and successful step records checked against
the trusted definition. Summaries, logs, branch names and latest-artifact
pointers cannot grant credit. Permissions remain read-only for evidence
collection.

## Applicable inputs

Same merge and trusted workflow bytes bind source, lockfiles, local
actions, build commands, flags and configuration files. Both leaf jobs
already run the same commands in PR context whether called directly or
through Full CI. The reusable call changes `inputs.full_suite`, caller
`github.workflow`, run and attempt IDs, concurrency groups and verdict
names. Other jobs and their evidence use those latter inputs. Static runner
allocation can also differ because the burst planner buckets singleton
jobs by workflow and run ID. Ignore cache hit/miss as an execution input
only where the same verification commands run on either case.

The current base image is a mutable `build-latest` tag. Neither matching the
tag nor reading today's digest proves what an old job used. On eligible
review-first PR invocations, resolve the existing image's Linux x64 digest
on the existing `changes` runner and use the exact digest for that
invocation's leaf via `needs.changes`. Use a validated digest from the known
image repository. A bounded registry read failure keeps the normal tag
execution and suppresses reuse eligibility. Keep all other jobs, triggers,
publishing and image selection behavior outside the two eligible leaf jobs
as they are. Treat image changes across producer and consumer as a miss.
Only the standard GitHub-hosted Linux x64 lane is eligible in the first
version. Confirm the producer's actual hosted labels and platform and the
consumer's runner plan. An external or unknown lane runs normally.

Bind the actual diff baseline too. Backend static resolves and verifies
the tested merge's first parent for Go formatting and incremental lint.
Frontend formatting and the two ratchets use the checkout's
`git merge-base HEAD origin/main`. Record the resolved value from the actual
producer checkout and compare it with the fresh full invocation's resolved
base, as read by `changes` on the same verified merge, for PRs targeting
`main`. Keep the current commands and verify the recorded value is the one
all three use. In the first version require the applicable frontend
baseline to equal the tested merge's first parent in both contexts. A
divergent/missing base or evidence that different bases were used is a
miss. The full invocation still computes path applicability and existing
suite/impact choices. `run=false` is a path exemption and cannot emit reuse
proof. A skip from an earlier quick path decision cannot satisfy a now
applicable full leaf.

The leaf's successful marker records original PR ref, run/attempt,
baseline, immutable image digest and hosted platform. Keep it a
versioned, bounded GitHub step field exposed in job metadata. Its
placement and conditions must bind successful execution with the input
configuration. Record consumer inputs and a locator on the full child
verdict. Require known exact kinds and complete inputs. Compare image,
platform and baseline before omitting a job. Bind any future coverage
input change in the contract before allowing reuse for it.

## Admission and reruns

`full-ci.yml` calls the trusted `--quick-admission` entrypoint after the
existing request, duplicate and applicable SSO decision. All six current
quick prerequisites and the live candidate/label recheck still run. After
a successful admission, collect optional per-leaf locators from the same
verified backend and frontend runs. Recheck the live request and
producer heads/attempts before exporting. A lookup or compatibility miss
on optional evidence clears that leaf's locator, while a failed
prerequisite still admits no suites. Share the existing API reads where
possible. Use the same read-only API client and a bounded query budget.

Pass independent optional inputs from the parent to the existing reusable
backend and frontend calls. Require `full_suite: true`, the known
review-first `full-ci.yml` PR caller, exact candidate binding and matching
consumer inputs before setting the reuse decision in the existing
`changes` job. The leaf's job `if` skips allocation only when that decision
is complete. Use defaults that schedule the original job on missing,
malformed or unsupported inputs. Direct, legacy, main, merge-group and
manual paths retain their existing checks. A fork with complete qualifying
evidence can reuse after admission, using the same read-only rules. Its
approval and workflow review requirements still apply.

Before the child `changes` job exports a reuse decision that can suppress a
leaf, re-read the current PR, request label and newest qualifying quick
producer. Scope the child token to read actions, contents and pull requests.
Keep this optional producer lookup bounded; an exhausted budget, missing
producer or changed locator selects fresh execution. Keep the final mandatory
PR and label checks outside that optional budget so a slow history scan cannot
deny otherwise valid admission.

Read eligibility from the admitted request and canonical direct quick
verdicts. Keep event triggers, label checks, mode selection and verdict
naming under the routing contract. The reuse decision does not depend on
the repository mode variable. When label-only routing lands, reconcile
the producer and consumer checks against its trusted definitions and
verdict names.

Full CI Gate independently reconciles the recorded locator on every
evaluation of a reuse verdict. Use the effective verdict and producer
attempts from hosted history. Re-read the current newest quick result and
candidate before publishing green. If the producing job has been
superseded, cannot be verified or differs from the recorded input key,
keep the verdict blocked. In-flight changes are checked at the existing
publication boundary and on existing completion events. Keep current
merge-group execution as independent proof. GitHub does not provide an
atomic read of PR/run history and status write. Preserve the existing
candidate reread and serialized publisher, and test changes during the
evidence read. Existing events and status expiry semantics are in the
[review-first design](review-first-verification.md#evidence-and-recovery).

A full rerun that executes admission takes a fresh snapshot. A partial
rerun can reuse earlier outputs only while their exact producing job,
attempt, inputs and live candidate still qualify. Current failures, held
runs and invalid evidence stay blocked. If the producer is superseded
after allocation and the required result is not established, use
authorized recovery through refreshed quick proof and an attempt that
re-enters admission. An already allocated run cannot schedule a job
retroactively. Preserve current label behavior and avoid automatic
replacement or retry loops.

## Suite and gate contracts

- The backend child verdict accepts a successful fresh leaf or a skipped
  leaf with explicit verified reuse when applicable. It still checks
  change selection, packed SDK and Docker builder, Go shards, repository
  shards, ambient integration, Postgres, sidebar and Windows according
  to current rules. SDK smoke embedded in the static leaf is part of the
  reused result. The SDK jobs for the full suite are separate.
- The frontend child verdict establishes separate static coverage and
  fresh unit-shard coverage. The checkout for local actions, frozen timing
  input download, shard-report downloads and reconciliation must still run
  on an applicable full suite with valid static coverage and successful
  shards. Derive a common predicate from the explicit verdict and the
  fresh shard result. Require successful report reconciliation before
  publishing the full child verdict. Preserve the existing main-only
  timing-profile publication policy and report/run/attempt checks. Quick
  jobs publish no production bundle needed by Full CI. E2E and upgrade
  build/evidence paths retain their own producers.
- Child verdicts distinguish fresh execution, path exemption and verified
  reuse. For the new interface, use successful versioned evidence steps in
  the qualified child verdicts, and check the matching actual full leaf
  result. Verify the trusted child definition implements the evidence marker
  for every mode. Require the caller locator and child reuse condition only
  for a reused skip, so removing the caller handoff restores fresh execution
  while readback still validates existing reuse evidence. Expected reuse proof
  that is missing, malformed or contradicted by a failed full leaf blocks the
  gate. Retain support for older definitions with their existing
  full-execution contract.
  Endow no skipped wrapper, child verdict, leaf or evidence step with a
  general success rule.
- The trusted `evaluate_full_ci_jobs` publisher path must validate these
  new proof modes before accepting a child aggregate that credits reuse.
  Parent wrapper names and their successful child-verdict checks,
  tested-revision markers, SSO exclusion policy, review holds and
  merge-group gates still apply. The publisher workflow's triggers,
  permissions and cancellation code need no change.
- `scripts/ci_evidence.py` currently maps an exact job-step obligation into
  the qualified Full CI child. When that exact leaf has valid reuse,
  resolve only its exact original producer and check the requested
  successful step there. Use the same trusted readback contract and
  record the producer's actual run, job and attempt. Retain the default
  qualified-child lookup for fresh runs and all other obligations. Keep
  report and Go test artifact proof on the producing fresh jobs. If the
  collector cannot establish the delegated execution, the obligation
  remains unverified.

## Rollout and diagnostics

Land proof production and compatibility before allowing a skip. Status
readback must understand and reject incomplete new-interface proof before
opt-in. Candidate definitions without the markers use full execution. A
rollout PR that changes the workflow definitions will exercise the fresh
path. Observe later ordinary eligible PRs through normal authorized CI for
the first reuse proof, including both exact leaf identities and fresh
shard reports. No permanent prerequisite is added to the 60 hosted slots.

Log `fresh`, `reused` or `path-exempt` per leaf, one bounded miss reason and
producer links/IDs when available. Derive occupancy from start to completion
for executed jobs, and record pool and attempt. Measure wall time and queue
delay separately. Avoid counting cancelled or preassigned skips as reuse
savings. The primary rollback disables the parent locator handoff in source
for future runs and retains strict readback for already-recorded reuse.
Run fresh on affected candidates under ordinary approval. A rerun of an
old definition is not a rollback deployment. Keep protections enforced
throughout.

## References

- [Review-first CI ADR](../../../decisions/2026-12-23-review-first-ci.md)
- [GitHub Actions reusable workflow context](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations)
- [GitHub Actions rerun semantics](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs)
- [GitHub Actions job endpoints](https://docs.github.com/en/rest/actions/workflow-jobs)
