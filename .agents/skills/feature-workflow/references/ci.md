# Verification on a shared host

Start with [focused verification](../../../../VERIFICATION.md) in every phase. Keep
the host's CPU, memory, process and Go lock limits in force. Do not edit
wrappers, bypass hooks, kill another task's processes or start parallel
copies to jump a queue.

## Choose where to verify

1. Keep code inspection, formatting, changed-file lint, focused regression
   checks and high-risk prerequisites local. Exercise affected UI flows and
   perform independent usability and visual review. Use isolation for
   candidate code, toolchains and executable configuration.
2. Prefer PR CI for broad Go builds, package suites, race detection,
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

## Draft PR before final review

Identify the authorized outcome from the user request and workflow instructions
before publishing. Carry it through Draft, Review and Delivery in the existing
handoff alongside the revision. Distinguish local work, a requested draft and
a draft intended to become ready for review. A step title or writable branch
alone grants no authority. An explicit workflow instruction authorizing
commit, push and draft creation is sufficient for those actions. Proceed
without asking again, even if the original request did not mention a PR.
An implementation-only scope exclusion leaves publication to its assigned
step. Honor actual user restrictions and repository policy. Resolve genuine
conflicts or missing authority before acting.

Use only with permission to publish a draft. Require the complete
implementation handoff, the correct base, clean scope, normal [commit](../../commit/SKILL.md)
hooks and [PR](../../pr/SKILL.md) template and contribution gates.
Use the existing PR if present. Never convert a ready PR back to draft
without authorization. Verify the pushed head, URL, base and open state.
Do not start a second implementation session or wait for all CI before
sending the reviewer the candidate, head, pending checks and limitations.

- Check **base** and **head** repository permissions separately. For an
  external contributor, use their writable fork as head and `kdlbs/kandev:main`
  as base. Preserve their remotes. If the branch or fork is not writable,
  report the missing permission. Do not create a fork without authorization.
- Read status with the contributor's current credentials. On `action_required`,
  name the head and run URL for a maintainer. Continue independent review.
  A contributor cannot approve their own held run, apply maintainer exceptions
  or borrow secrets. Never run untrusted code under `pull_request_target`.
  Unavailable artifacts, missing checks or approvals block final delivery.
- Keep the draft open during review. A corrected draft may be updated within
  publication authority to trigger CI. Recheck affected behavior and renew
  approval for the new candidate. Only mark ready after approval and all
  required pre-ready checks. If a job requires a ready PR, explicitly plan
  its later deadline and obtain authority before marking ready. Never mark
  ready just to bypass a hold.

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
reads GitHub Actions PR runs and Go JSONL in ZIP artifacts. Use separate
required evidence for unsupported providers, formats and specialized reports.
A passing job cannot prove individual test execution. Use the trusted harness
and an authenticated read-only GitHub CLI in a clean checkout at the PR head.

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
