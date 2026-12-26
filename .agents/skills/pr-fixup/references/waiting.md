# Waiting for PR checks

Load this reference when checks are pending or a user requests PR monitoring.
Before waiting, handle `approval_required_runs` as described in
[PR Fixup](../SKILL.md#1-gather-pr-state).
Use one `scripts/pr-await` process. Do not run `pr-state` on a timer.

## Before full CI admission

When the repository enables review-first CI, use
`scripts/pr-await <PR> --mode quick-checks --format json` during Review,
after correction pushes and before requesting full CI. After draft promotion,
also pass `--after-ready` for the [registration window](#after-marking-ready).
Use this mode instead of the ordinary full wait below. Bound initial feedback
to the remaining review window. Inspect late reviews separately.

The waiter checks six named workflow jobs. Missing jobs remain pending.
Skipped or neutral quick jobs and failures anywhere on the PR count as
findings. Exit 0 with `quick-complete` covers quick feedback only. Inspect
`summary.deferred_checks` and `summary.full_ci` for the remaining work.
An `unverified` result means the required policy or publisher could not be
confirmed. Resolve that blocker before relying on a successful status.
Verify the actual label event, run and tested revision before acting. Never
infer permission or trigger a duplicate run from a missing admission marker.

Delivery follows the [admission procedure](../../feature-workflow/references/ci.md#review-first-full-verification).
Once admitted, switch to the default full waiter. Only full verification
can establish delivery readiness.

## Initial review window

Start independent QA immediately on an authorized ready PR. One owner
collects CI and review feedback while QA runs. Count up to 15 minutes from
publication for initial external feedback. Do not restart the window on
handoff, resume or each push. For a draft promotion use the procedure below.

Use the quick waiter before admission. Otherwise use `scripts/pr-await <PR>`.
If automatic CI has already settled
and an expected review is still starting, use the following command only
for the remaining whole minutes, replacing N with a positive integer.

```sh
scripts/pr-await <PR> --mode strict-deadline --deadline-min N
```

Skip extra waiting when feedback is in. Inspect new comments, edited
summaries, submitted reviews, inline threads and CI failures together on
the same head. Missing optional reviewers are a limitation, never approval.
A deadline does not waive required CI, review or permission gates.

Send build blockers immediately. Otherwise deduplicate with QA and address
accepted findings together. Check the current head before editing and after
the push. Renew affected approval, collect late feedback and verify the
new revision. A late blocker can require another pass.

## Correction wait

When responsible for CI during repairs, monitor the whole PR with
`scripts/pr-await <PR>`. Reuse an active waiter. Match required runs to the
current head and attempt. Track any required runs missing from the rollup
separately by run ID, including manual dispatches. A single `gh run watch`
cannot cover the PR. Use [bounded waits and explicit handoffs](../../feature-workflow/references/evidence-handoff.md#waiting-for-verification)
for each outstanding handle.

Before admission, use [quick checks](#before-full-ci-admission) instead.
For other fresh correction heads, use `--mode first-failure` once to start
diagnosis while other checks run. If a failure is already known, go
straight to triage. Confirm the failing job and step. If checks remain,
continue with one default all-terminal waiter while investigating. Combine
confirmed findings before pushing. Never treat an early exit as final
coverage. Preserve explicit holds, deadlines and post-ready registration.

For review-first CI, keep the exact `Review-first Full CI` run ID and current
PR head alongside the current PR merge SHA. A run's `head_sha` identifies the
immutable PR source head; verify its `pull_requests` association identifies the
same PR and source head. A successful `Verify tested revision <github.sha>` step
in each required job proves the tested merge revision and must match the current
PR merge SHA. `Full CI Gate` must be on the current source head. When a fork run
is `action_required`, give the maintainer its URL and keep delivery pending
until approval and terminal evidence appear.

## After marking ready

Add `--after-ready` to the quick waiter before admission or the default
waiter otherwise. Start it once immediately after an authorized
draft-to-ready transition. Use it on resume if promotion happened but the
post-ready check is unverified. For an existing ready PR with that check
already recorded, use the normal waiter. Never promote a draft-only request.

The waiter monitors immediately, allows 90 seconds for additional checks to
register and requires a fresh confirming read. This window counts toward the
deadline. It cannot guarantee that every integration has responded. Let active
jobs finish within the wait budget. A timeout is inconclusive.

1. Check the exit status, then refresh `scripts/pr-state --compact <PR>` and
   `scripts/pr-resolve list <PR>`. Inspect new and edited issue comments,
   review bodies and inline threads, including bots that post no check.
   If new jobs appeared, resume ordinary monitoring on this head.
2. Verify required checks and any explicitly required reviewer verdicts.
   Missing required evidence, approval holds and unresolved blocking findings
   keep Delivery open. Report optional reviewer quota errors, skips or outages
   as limitations. Never count them as approvals or let them waive required
   checks. Follow repository policy for any failed status.
3. Address actionable findings. If the candidate changes, renew approval and
   verify checks and feedback on the new head. Record the final PR state,
   head and review outcome in the existing delivery evidence.

## Recover a slow or failed run

1. Use one `scripts/pr-await` process per PR. Resume its handle. Avoid custom
   polling loops and duplicate monitors. A waiter deadline only limits the wait.
2. Leave queued or running CI alone. Elapsed time, silent logs and a waiter
   timeout do not establish a stall. Check the current head, event, job status
   and runner annotations. Cancel only with authority and concrete evidence
   such as a confirmed lost runner with an orphaned job. Record the evidence
   and await terminal status before any retry.
3. Reuse the PR run. Avoid a manual dispatch for covered work. A separate
   dispatch cannot satisfy a required pull_request run even on the same SHA.
4. For a terminal infrastructure failure, preserve the failing job URL, attempt
   and cause. When authorized, retry failed jobs once with
   `gh run rerun <run-id> --failed` and resume the waiter. Count previous
   retries for that run and candidate across sessions. Confirm the run still
   belongs to the same PR, source head and tested merge SHA. Respect cooldowns
   and fork restrictions. Investigate test assertions before retrying. Do not
   add another `run-full-ci` label to bypass targeted recovery.
5. On recurrence, stop automatic retries. Report the repeated failure and
   remaining checks, continue independent work and keep Delivery open.
   Never classify a cancellation you initiated as a runner outage.

## Select the wait mode

- Use `--mode all-terminal` by default. It waits for parent workflows and all
  registered checks to finish before reporting the complete failure set.
- For an explicit fixed-duration hold, use
  `--mode strict-deadline --deadline-min <N>`. It continues after terminal CI
  until the deadline, unless the PR closes or evidence becomes blocked.
- For an upper time limit that permits an early result, use
  `--mode all-terminal --deadline-min <N>`.
- Use `--mode first-failure` for [correction triage](#correction-wait)
  or an explicit first-failure request.

Distinguish a post-creation hold from check monitoring. If the user asks to
wait N minutes after creating the PR before starting fixup, record the PR
creation time, wait in bounded chunks of 60 seconds or less with progress
updates, and invoke `scripts/pr-await` only after that hold expires. Use
`strict-deadline` when the user asks the waiter to monitor checks during the
interval; do not use it to represent an unmonitored delay.

The default deadline is 45 minutes and the default cadence is 60 seconds.
Pass an explicit deadline for a user-specified limit. Use `--interval-sec <S>`
when the user specifies a cadence. Pending matrix counts can grow as jobs appear.
For an interactive wait, leave per-poll progress enabled; `--quiet` suppresses
it and can make a slow API-backed wait look stalled. Keep the same waiter handle
and do not start a second monitor.

If the host supports longer process waits, resume a silent waiter at 45-55
second intervals. Cap each wait at the remaining user deadline.
Set the outer orchestration yield interval to cover the nested process wait.
Print only new progress or the final exit status.
Keep user updates within 60 seconds.

Before starting the waiter, validate the GitHub credential with `gh auth status`.
If it is stale or invalid, try an explicit `GH_TOKEN="$(gh auth token)"` prefix
for the helper or use the structured connector fallback. Classify REST 401/403
and rate-limit responses as authentication or transport blockage, not CI
failures. A read-only status rollup can show current-head checks while required
policy and review evidence remain unknown; it cannot prove the PR clean.

## Interpret the final result

Read the final tool result's `exit_code`, including for PTY/session commands.

| Exit | Meaning | Action |
| --- | --- | --- |
| 0 | Terminal CI/review counts are clean | Refresh and classify review bodies before delivery. |
| 1 | Findings, review threads, conflicts, or base drift | Triage findings. First-failure mode can leave checks pending. |
| 2 | Pending checks or an unconfirmed terminal rollup at the deadline | Report the pending work at the user's limit. Otherwise continue waiting. |
| 3 | Closed PR or unavailable/blocked evidence | Read the stated reason. Never infer a clean result. |

If exit 1 reports only base drift, use the advanced-base procedure in
[merge-conflicts.md](merge-conflicts.md). Record its separate validation result.
The helper's exit code remains 1 even when that validation succeeds.
An `all-terminal` exit 1 can therefore show every check green, such as 59
passed with 0 failed and 0 pending, when only the base relationship is stale.
Treat that as a merge-result validation finding, not a CI failure; preserve the
counts and validate against the live base before deciding what to change.

Exit 1 can be a review-only blocker: if `failed_checks` and `pending_checks`
are empty while unresolved review threads remain, proceed to thread disposition
instead of CI remediation. After every waiter result, run both
`scripts/pr-state --compact <PR>` and `scripts/pr-resolve list <PR>`; do not
call the PR clean until the thread list is also clear.

Exit 2 can report zero pending and failed checks when the terminal rollup is
still unconfirmed. Do not classify the wait as clean from those counts. Refresh
`scripts/pr-state --compact <PR>`, `scripts/pr-resolve list <PR>`, and PR
mergeability, then require the exact head, `checks_snapshot_complete=true`,
empty failed and pending lists, no unresolved or hidden review threads, and
`MERGEABLE`/`CLEAN` before calling it clean.

Apply the same rule after `gh run rerun --failed`: a provisional terminal
rollup may show zero failed and pending checks before the rerun evidence is
confirmed. Poll once more through `scripts/pr-await`, then require a fresh
matching-head `scripts/pr-state --compact <PR>` snapshot before triage or
reporting completion.

The structured report can also say `outcome: deadline` with zero failures while
E2E jobs remain pending. Treat that outcome as non-terminal, refresh PR state,
and report the pending checks separately; a deadline is not a green result.

If no user limit prevents further waiting, rerun after exit 2 with a larger
deadline. Do not replace the waiter with timer-driven snapshots.
An `all-terminal` result can arrive before the deadline. Report actual elapsed time.
Strict-deadline returns 0 or 1 for confirmed terminal evidence, 2 for pending or
unconfirmed work, and 3 for blocked evidence.

Exit 3 includes approval-required runs, access errors, unknown mergeability,
incomplete snapshots, and unknown required-check policy. The reported toolchain
versions are diagnostic context, not substitute evidence.
For `blocked-approval`, follow the CI approval instructions in
[PR Fixup](../SKILL.md#1-gather-pr-state).
Do not repeatedly restart the waiter while CI authorization remains pending.
If a transient `pr-state` or GitHub API timeout causes exit 3 or populates
`errors` while checks are still progressing, treat the result as unavailable
evidence. Rerun `scripts/pr-await` after transport recovers and require a
terminal snapshot whose check SHA matches the current PR head before acting.
If the REST fallback is also rate-limited or returns a transient 403/5xx, use
the authenticated GitHub connector for one bounded exact-head snapshot, then
refresh state; keep checks or review evidence blocked while any required data
remains unknown.
When the report says `blocked-required-statuses` or `INCOMPLETE EVIDENCE`, use
that connector to fetch the current PR, exact-head workflow runs, compare or
merge-base, and review threads. Recovered context does not prove clean: keep
the fixup blocked while required-status policy or review evidence is unknown.

## Refresh after waiting

Run `scripts/pr-state --compact <PR>` and `scripts/pr-resolve list <PR>` after
each report. Require the check SHA to match the fresh PR head.
If delayed checks appear, restart the waiter. A sparse early rollup cannot
prove completion. The helper requires two matching terminal snapshots.

Inspect every current-head review body, including aggregate bot reviews.
`pr-state --summary` filters to the current head and can show zero unresolved
threads while `pr-resolve list <PR>` still reports hidden threads from an older
head. Inspect and revalidate each hidden thread, reply/resolve it, then run
`scripts/pr-state --summary --all <PR>` before declaring the fixup clean.

If a job exceeds its configured timeout or contradicts the rollup, query its
exact job/run before diagnosing a hang. Verify that its SHA matches the PR head.

If the PR becomes `MERGED` or `CLOSED`, stop. For a merge, report `mergedAt`
and `mergeCommit.oid`. Do not recreate, update, or re-enqueue its stale branch.
For synthetic merge-group checks, use [merge-queue.md](merge-queue.md).

## Interrupted or unavailable waiters

Retain the session handle until the command ends. An interrupted waiter has no
verdict. If the handle is lost, inspect and stop only its owned process tree
before starting a replacement. Never launch duplicate monitors.

Use the read-only `pr-poller` when the user explicitly requests monitoring and
`pr-await` is unavailable or exits 3 with a transient
`blocked-required-statuses` policy lookup failure. Give it the user's deadline,
or a 20-minute cap when no limit exists. Preserve exact-head matching and treat
the result as provisional or blocked while required-status policy or review
thread evidence is unknown; never report the PR clean from that fallback alone.
Do not use interactive `gh pr checks --watch` in the primary conversation.
