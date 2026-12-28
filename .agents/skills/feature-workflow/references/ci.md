# Verification on a shared host

Start with [focused verification](../../../../VERIFICATION.md) in every phase. Keep
the host's CPU, memory, process and Go lock limits in force. Do not edit
wrappers, bypass hooks, kill another task's processes or start parallel
copies to jump a queue.

## Choose where to verify

1. Keep code inspection, formatting, cheap file checks, focused regression
   checks and high-risk prerequisites local. Exercise affected UI flows and
   perform independent usability and visual review. Use isolation for
   candidate code, toolchains and executable configuration.
2. Prefer PR CI for backend lint, broad Go builds, package suites, race detection,
   multi-database upgrades, cross-platform builds and broad browser suites
   when a verified job covers the required behavior. Preserve focused tests
   for the behavior at risk. Group related fixes before expensive runs.
3. Before approval, check the actual workflow trigger, base and path filters,
   draft eligibility, fork permissions, job conditions, matrix, services,
   historical inputs, test selectors, skip guards and uploaded evidence.
   A PostgreSQL service alone cannot prove a historical upgrade. Check every
   required engine, revision and control. Add a scoped read-only job if
   authorized and necessary. Otherwise keep the check local or report a gap.
4. Record the approved CI check alongside its local scenario. Preserve
   existing deadlines. A queue delay does not authorize moving a gate.

## Local Go queue budget

Default to two minutes waiting for a shared compile lock before switching to
other independent work. At five minutes of confirmed contention, prefer the
approved CI path for the expensive check. Use tighter or longer limits when
the user or repository specifies them. These thresholds guide scheduling,
not test timeouts. Distinguish a queued compiler from a running test.
Keep one job handle and use a blocking wait. Before a retry or the next
matrix, reconcile available steering and pending corrections. If steering is
queued but unavailable, record a checkpoint and yield for it. Never assume
a sibling message can interrupt a running tool. Preserve partial logs and
confirm owned processes have exited before retrying. An unproven mandatory
check stays blocked. Never automatically extend a timeout to hours.

## Pre-review publication

Use this route only when the user or assigned workflow authorizes publication
before independent review. An explicit assignment authorizing commit, push
and PR creation is sufficient. Never infer permission from a step title.
Honor local-only restrictions, draft-only requests and required prior approvals.

1. Require complete implementation proof, including the affected build or
   runnable target. Fix known breakage first. Verify scope, base, normal
   [commit](../../commit/SKILL.md) hooks and [PR](../../pr/SKILL.md) gates.
   Recheck changed inputs after hooks. Reuse the existing PR if present.
2. Open ready for review unless a draft is required. Do not silently promote
   an existing draft or downgrade a ready PR. Record the intended final state.
3. Verify URL, open state, draft flag, remote head, base and check registration
   or permission holds. Send the revision, QA instructions and remaining
   obligations to Review without waiting for the full matrix. Publication
   starts feedback. It confers no review approval or permission to merge.

- Check **base** and **head** repository permissions separately. For an
  external contributor, use their writable fork as head and `kdlbs/kandev:main`
  as base. Preserve their remotes. If the branch or fork is not writable,
  report the missing permission. Do not create a fork without authorization.
- Read status with the contributor's current credentials. On `action_required`,
  name the head and run URL for a maintainer. Continue independent review.
  A contributor cannot approve their own held run, apply maintainer exceptions
  or borrow secrets. Never run untrusted code under `pull_request_target`.
  Unavailable artifacts, missing checks or approvals block final delivery.
- For an explicit draft workflow keep the draft open during review. A corrected draft may be updated within
  publication authority to trigger CI. Recheck affected behavior and renew
  approval for the new candidate. Only mark ready after approval and all
  required pre-ready checks. If a job requires a ready PR, explicitly plan
  its later deadline and obtain authority before marking ready. Never mark
  ready just to bypass a hold.

## Label-only full verification

Every direct PR uses lightweight checks, including drafts and forks. The
required direct suite contexts are `Backend quick checks`, `Frontend quick
checks` and `E2E quick checks`, alongside the three common required checks.
Keep the existing full-wrapper context names stable for branch protection.
Before admission, those required jobs are skipped successfully as placeholders
and do not publish suite verdicts. Full CI Gate can pass an unlabeled PR after
all six quick checks pass; a labeled PR stays pending until full evidence
succeeds. Only admitted wrappers publish full-suite verdicts.
Run independent Review while quick checks finish. Use the
[quick waiter](../../pr-fixup/references/waiting.md#before-full-ci-admission)
for feedback. Leave full verification to Delivery. Confirm the current head,
tested merge SHA and six successful quick checks. Resolve accepted QA and
external findings, including independently checking reviewer edits, before
adding the label. After a corrective push, verify renewed approval and quick
checks on that head.

If authorized and no matching request exists, request one full set by adding
the exact `run-full-ci` label. Record the PR number and head SHA in the request.
If the session cannot add labels, give the maintainer the PR URL, current head
SHA and exact label. Confirm the label event and `Full CI Request` run before
claiming admission. A fork run with `action_required` is held for maintainer
approval; keep it pending and continue independent review work without trying
to approve it or using privileged workflow events.

The label stays active and admits at most one automatic full set per candidate.
Do not remove and re-add it. A later push requests Full CI for the new head, and
it can start when the six quick checks pass before renewed review finishes.
Remove the label if future sets should wait. Review and quick-check evidence
still need renewal for delivery.

A live `main` tip move alone requires no branch update, rebase, label cycle,
approval renewal or CI run while the head, tested merge SHA and successful
exact-SHA checks are unchanged. `MERGEABLE/BLOCKED` can be a check or review
hold; only `CONFLICTING/DIRTY` is a conflict.

If GitHub regenerates the merge SHA, old results cannot satisfy it. Compare
`gh api repos/<owner>/<repo>/pulls/<PR> --jq .merge_commit_sha` with each
required job's `Verify tested revision <sha>` step:

```bash
gh api repos/<owner>/<repo>/actions/runs/<run-id>/jobs --paginate \
  --jq '.jobs[] | {name,conclusion,markers:[.steps[].name | select(startswith("Verify tested revision "))]}'
```

Let current-SHA jobs finish. Retry only a diagnosed failed current-SHA job under
the existing retry authority. A rerun keeps its original SHA, so never rerun an
older-SHA run to cover the new one. If nothing ran for the new SHA, update the
PR branch when authorized; otherwise report the head, recorded base, live tip,
merge SHA and check names, and stay blocked. Never refresh automatically, cycle
the label or substitute local checks.
`Full CI Gate` is successful only when the current PR head has the required
lightweight checks and the applicable full suites. A status for an older head
or merge revision is not evidence for the current candidate.

For a terminal failure, inspect the exact workflow attempt, failing jobs and
logs. Fix assertion failures and request renewed review when code changes. A
transient infrastructure retry needs explicit authority and may rerun failed
jobs once on the same workflow run; preserve the run ID and attempt. Do not
start another full set to replace an unexplained failure. A repeated failure,
missing report, held run or stale candidate keeps delivery open.

## Exact GitHub Actions evidence

An optional `ci` object on a local implementation scenario adds a separate
delivery obligation. It cannot replace that scenario's local Results. Example
for a Go test, after verifying the actual shard and test name:

```json
{
  "ci": {
    "workflow": "backend-tests.yml",
    "job": "Backend Tests (1/4)",
    "step": "Run tests",
    "approval": {"scope":"delivery","approved_by":"planner","rationale":"Broad race suite runs on the PR"},
    "go": {
      "artifact":"backend-test-results-1",
      "report":"test-results-1.json",
      "package":"github.com/kandev/kandev/internal/example",
      "tests":["TestExample","TestExample/postgres"]
    }
  }
}
```

Omit `go` only for a job-step obligation such as a build or lint. When a
particular Go test must run, require `go` and every exact case. The collector
queries workflow history by the immutable PR source head and verifies the
source repository, PR and base. It checks each selected job against the
current tested merge SHA. For label-only PR verification it maps reusable child jobs to
their qualified names in the parent Full CI run, then selects the latest
attempt containing each job so a successful sibling from an earlier attempt
remains usable. A Go artifact must belong to that same run, source head and
selected job attempt. The receipt records the source head, tested merge SHA,
parent job, attempt and artifact digest. Use separate required evidence for
unsupported providers, formats and specialized reports. A passing job cannot
prove individual test execution. Use the trusted harness and an authenticated
read-only GitHub CLI in a clean checkout at the PR source head.

```bash
python3 scripts/plan.py ci-evidence "$package" --pr "$number" --json
python3 scripts/plan.py handoff "$package" --phase delivery --base origin/main --report "$approval" --pr "$number" --summary
```

The first command inspects coverage. Only the second checks the full review
report and revalidates the live CI obligations. Keep the final evidence
privately with the head, run, attempt and job IDs. Do not commit CI receipts
to the tested branch and create another head. Verify required branch checks
and review feedback separately. No CI declaration means the existing
handoff contract applies. Never treat missing proof as success.
