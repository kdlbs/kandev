---
id: "10-cutover"
specification_version: 1
title: "Observe post-merge gate and recovery"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-001, REQ-CI-VERIFY-002, REQ-CI-VERIFY-003]
acceptance_criteria: [AC-CI-VERIFY-001.1, AC-CI-VERIFY-001.2, AC-CI-VERIFY-001.3, AC-CI-VERIFY-002.1, AC-CI-VERIFY-002.2, AC-CI-VERIFY-003.1, AC-CI-VERIFY-003.2]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Order 10: Post-merge live evidence

## Summary

After default-branch deployment, observe real Kandev PRs according to
[GitHub operations](../../../GITHUB-OPERATIONS.md#review-first-rollout-on-kandev-prs).
Leave automatic CI and existing protections intact.

## Acceptance

- On a naturally occurring fork review, bind event-time artifact to the
  reviewed head, source repository and trusted publisher. Compare concurrent
  review/status or docs events to confirm ordering and independent progress.
- Match effective rules, publisher application, source head, tested merge
  SHA and required outcomes. An observed pending status is not proof of
  enforcement unless effective rules require it from the verified publisher.
- On a naturally occurring recovery, verify the unchanged-candidate retry
  reuses valid proof, or a refreshed candidate requires fresh proof. Leave
  every unobserved, mode-gated, or unauthorized case open.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "GITHUB-OPERATIONS.md",
    ".github/workflows/full-ci-gate.yml",
    ".github/workflows/full-ci-review-signal.yml",
    ".github/workflows/full-ci.yml",
    ".github/workflows/pr-docs.yml",
    ".github/scripts/ci-gates_test.py",
    ".github/scripts/full-ci-gate.py",
    ".github/scripts/full-ci-gate_test.py",
    "scripts/check-workflows.py",
    "scripts/pr-state"
  ],
  "scenarios": [
    {
      "id": "local-trusted-gate",
      "ac": ["AC-CI-VERIFY-002.1"],
      "owner": "10-cutover",
      "setup": "Candidate workflow and gate scripts on a local checkout",
      "action": "Run the workflow checkout contract and the gate unit tests, then validate workflow syntax",
      "expected": "Trusted event checkouts use the workflow revision and the gate tests and workflow validation pass",
      "check": "CI gate contract, gate unit tests and workflow syntax",
      "surfaces": []
    },
    {
      "id": "live-relay-and-order",
      "ac": ["AC-CI-VERIFY-001.2", "AC-CI-VERIFY-002.1", "AC-CI-VERIFY-003.1", "AC-CI-VERIFY-003.2"],
      "owner": "10-cutover",
      "setup": "Workflows on main, automatic CI unchanged, real fork PR and overlapping eligible events",
      "action": "Observe artifact handoff, same-head serialization and independent docs/review work",
      "expected": "Only trusted publisher updates the correct head and obsolete signals never unlock a new head",
      "check": "Artifact identity, head SHA, publisher and chronological jobs/statuses",
      "phase": "delivery",
      "blocking_gate": "delivery",
      "approval": {
        "approved_by": "Requesting user",
        "rationale": "The requested pre-merge and rollout split keeps natural fork and concurrent-event proof due after deployment.",
        "scope": "delivery"
      },
      "verification_kind": "hosted",
      "prerequisites": ["Default-branch deployment and natural fork/concurrent events"],
      "surfaces": []
    },
    {
      "id": "live-enforcement-and-recovery",
      "ac": ["AC-CI-VERIFY-001.1", "AC-CI-VERIFY-001.2", "AC-CI-VERIFY-001.3", "AC-CI-VERIFY-002.1", "AC-CI-VERIFY-002.2"],
      "owner": "10-cutover",
      "setup": "Deployed main, real PR with applicable effective policy and a natural hold, failure or changed candidate",
      "action": "Observe admission, enforcement and maintainer-directed recovery without issuing mutations",
      "expected": "Required checks block unverified heads; applicable reviews, quick checks and full proof are tied to the correct candidate on recovery",
      "check": "Effective rules, candidate identity, review timeline and exact run/job/attempt",
      "phase": "delivery",
      "blocking_gate": "delivery",
      "approval": {
        "approved_by": "Requesting user",
        "rationale": "The requested pre-merge and rollout split keeps effective enforcement and recovery proof due after deployment, without authorizing policy changes.",
        "scope": "delivery"
      },
      "verification_kind": "hosted",
      "prerequisites": ["Natural PR events and separately authorized rollout actions wherever current policy cannot exercise the scenario"],
      "surfaces": []
    }
  ]
}
```

## Verification

### Local implementation gate

```bash
python3 -B .github/scripts/ci-gates_test.py
python3 -B .github/scripts/full-ci-gate_test.py
python3 -B scripts/check-workflows.py .github/workflows/full-ci-gate.yml
```

### Post-deployment evidence

Local checks cannot establish any hosted outcome. Keep rollout observations
open until real PR evidence is available.

```bash
gh pr view 6239 -R kdlbs/kandev --json state,mergeCommit,mergedAt
gh api repos/kdlbs/kandev/rules/branches/main
scripts/pr-state --summary "${PR:?real observed PR}"
gh run view "${RUN_ID:?observed workflow run}" -R kdlbs/kandev --json headSha,attempt,event,jobs
gh api "repos/kdlbs/kandev/commits/${HEAD_SHA:?observed head}/status"
```

Record artifact ID, digest, run and attempt without publishing raw reports.
No synthetic fork or PR, forced review or failure, dispatch, ruleset or
flag changes, protection removal, or merge to obtain evidence.

## Resume

```json
{"progress":"Main publishes trusted shadow statuses. Same-head ordering, independent docs work, and same-repository artifact transfer were observed on PR 6241. The stale-base checkout defect has a verified local patch.","files":"GITHUB-OPERATIONS.md; .github/workflows/full-ci-gate.yml; .github/workflows/full-ci-review-signal.yml; .github/scripts/ci-gates_test.py","evidence":"Real PRs 6188 and 6241, live main rules, and local gate regression checks below.","remaining":"Deploy and verify the stale-base fix when authorized; observe a natural fork relay, required enforcement, and recovery.","next":"Leave automatic CI and the six existing protections intact. Shadow status does not demonstrate enforcement."}
```

## Results

```json
[{"id":"local-trusted-gate","attempt":1,"observed":"2026-12-26","revision":"6bd3e3b8fea6083c8a77771dc49d51be2d044833","digest":"3d91cf5f7e0eba98115f6a16c9e5d88502783de2b266cc19f4c9b14b7afb4283","verdict":"pass","evidence":["docs/plans/review-first-ci-follow-up/evidence/2026-12-26-review-local-checks.md"],"sha256":{"docs/plans/review-first-ci-follow-up/evidence/2026-12-26-review-local-checks.md":"305e35ac8fbc17ecb1219e6ea0dea002618ff467104f478b31272b36a4750f78"}}]
```

- `main` still requires the six existing checks; `Full CI Gate` is not a
  required context in the effective rule response. No policies or variables
  were changed.
- [Deployed run 51934111843](https://github.com/kdlbs/kandev/actions/runs/51934111843)
  resolved a `workflow_run` event on `main` but skipped publication. The
  successful run conclusion is not evidence that a status was written.
- [PR #6188](https://github.com/kdlbs/kandev/pull/6188) has automatic frontend,
  backend and E2E proof for its current source head from before deployment.
  Its [natural post-merge gate run](https://github.com/kdlbs/kandev/actions/runs/51934499035)
  failed closed: the resolver checked out base SHA `382d234e7`, which
  predates the gate script, and publication was skipped. This is a verified
  rollout failure, not a recovery or enforcement result.
  The sampled fork PRs did not show a corresponding post-merge artifact transfer.
- The local patch pins all three `pull_request_target` checkouts to
  `github.workflow_sha`, the revision that supplied the trusted workflow.
  Merge-group checkout and manual dispatch behavior are unchanged. The
  checkout contract failed before the patch; all 9 CI gate contract tests
  and 91 gate tests passed afterward, as did workflow validation. The patch
  is on [PR #6255](https://github.com/kdlbs/kandev/pull/6255); this is not
  deployment evidence.
- On [PR #6241](https://github.com/kdlbs/kandev/pull/6241), the
  [first](https://github.com/kdlbs/kandev/actions/runs/51936287952) and
  [second](https://github.com/kdlbs/kandev/actions/runs/51936323332) gate
  publishers for head `79492865` ran at 10:43:29–10:44:00 and
  10:44:06–10:44:24 UTC. Their resolve jobs overlapped; the publishers did
  not. The [docs run](https://github.com/kdlbs/kandev/actions/runs/51936287901)
  finished at 10:43:33 UTC while the first publisher was still running.
  `github-actions[bot]` wrote pending statuses to this head while backend
  checks were running. No required-gate enforcement was exercised.
- The two trusted review-signal consumers
  [51936327184](https://github.com/kdlbs/kandev/actions/runs/51936327184)
  and [51936332038](https://github.com/kdlbs/kandev/actions/runs/51936332038)
  downloaded artifacts `17907726924` and `17907965753` with matching
  SHA-256 digests and published pending on the same head. This was a
  same-repository relay, not a fork relay.
- On the same head, [automatic E2E](https://github.com/kdlbs/kandev/actions/runs/51936290281)
  failed on attempt 1 and passed on attempt 2; the independent
  [backend run](https://github.com/kdlbs/kandev/actions/runs/51936290379)
  failed. At observation the gate still showed its earlier pending backend
  result and the new reconciliation jobs were queued. This proves an
  automatic E2E retry on an unchanged head, not gate recovery or enforcement.
  None of the six sampled open forks had a `Full CI Gate` status.
