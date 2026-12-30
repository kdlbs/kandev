# Delivery

The existing session assigned to delivery owns commit, push, PR creation
and fixup. Use the user-started primary conversation by default.

For authorized early publication follow [pre-review publication](ci.md#pre-review-publication).
Final delivery reuses that PR. For an already ready PR skip promotion and
verify [live CI evidence](ci.md#exact-github-actions-evidence) and late feedback.
Check the candidate and approval again after the wait.

For multiple PRs, track each repository, PR, base and head separately.
Repeat admission, feedback resolution and final checks for every required
PR. A workflow condition verifies only its selected PR. If selection is
ambiguous, report the links and required selection. Never infer approval
for the rest. Confirm independent evidence for reviewer-authored fixes
before requesting full CI.

For review-first CI, run `scripts/pr-await <PR> --mode quick-checks` before
admission. Resolve findings, then request or reuse full CI for the approved
candidate before starting the default waiter. Confirm the label, exact PR association, source
head SHA and tested merge SHA before treating `Full CI Gate` as delivery
evidence. If label access is unavailable, the maintainer handoff in
[CI instructions](ci.md#label-only-full-verification) is the next action.

Check the active workflow step, assigned reviewer and outstanding requests
on entry. For any change to reviewed inputs, follow [renewal](renewal.md).
Use [carried approval](#carried-approval) only when the step authorizes it.
When authorized, send the request to the reviewer before yielding. On a
matching verdict resume the interrupted action. Keep PR open during renewal.

Use `python3 scripts/plan.py context <package> --phase delivery --json`
to locate obligations before checking the approved report. Reuse unchanged
evidence. Wait for CI completion and inspect failures selectively. Return
material corrections to Review before delivery.

Use [bounded waits](evidence-handoff.md#waiting-for-verification) for builds.
For CI follow the [single waiter and retry limits](../../pr-fixup/references/waiting.md#recover-a-slow-or-failed-run).
Check the revision after any wait and inspect only new or failed jobs.

Compare the [handoff](evidence-handoff.md) and reviewer verdict with the
changes being published. If review is required, pause on missing approval,
unresolved blockers or changed behavior pending a fresh verdict. Check
the [individual judgments](review.md#verdict-and-correction-loop) and
independent probe before accepting an overall pass. Use the saved [approved report](review-report.md).
After appending delivery proof, validate the original reviewed prefix with
the delivery handoff. Rerunning standalone Review would treat the appended
attempts as new review inputs.

Before committing, check [formatting](evidence-handoff.md#formatting-before-evidence)
without writing. Preserve any hook failure and inspect the resulting diff.
If the hook changes files, stop publication and follow [renewal](renewal.md).
Do not bypass the hook or silently retry with a different candidate.

Before final delivery of a versioned package, run the delivery handoff with the
approved report. Require exit zero and `action=complete`; this rechecks the
reviewed identity and every carried delivery obligation. Return stale reviewed
inputs or missing proof to the assigned reviewer.

1. Apply the [publication instructions](ci.md#pre-review-publication).
   When the assigned step explicitly authorizes promotion, proceed without
   reconfirmation after approval and pre-ready checks. Honor user restrictions.
   Follow [commit](../../commit/SKILL.md),
   [push](../../push/SKILL.md) and [PR](../../pr/SKILL.md). Preserve any
   requested post-creation wait. Report only verified results.
2. Follow [PR fixup](../../pr-fixup/SKILL.md) for authorized monitoring and
   remediation. Rerun affected checks after corrections. If a fix changes
   reviewed behavior, return the affected scope and fresh evidence to the
   assigned reviewer. When the workflow explicitly authorizes a correction
   push before recheck, send the verified new head. Otherwise obtain renewed
   approval before pushing. Never close Delivery on stale approval.
3. Verify the [publication outcome](#publication-outcome). Report the PR link,
   current head, checks, review threads and any remaining
   limitations. Keep delivery open for failed or pending required checks,
   unresolved blocking findings or stale approval. A clean PR grants no
   permission to merge.

## Carried approval

Use only when the assigned step says the Review verdict stands for fixes that
do not change visible UI or intended behavior. Examples are lint, types, test
stability and a refactor that existing tests cover.

1. On entry, independently check any commits the reviewer made. Keep their UI
   decisions and raise disagreements with them.
2. For each later fix, record the commit, reason and affected checks. State why
   visible UI and intended behavior are unchanged.
3. For a versioned package, require `action=complete` from the delivery handoff
   on the approved head before the first fix. After the last fix, refresh the
   affected evidence and require `action=complete` from
   `handoff --phase implement`. The delivery handoff rejects the old report once
   reviewed inputs change, so do not rerun it. Never edit the approved report
   or its digests. If the package has delivery obligations that are still open,
   follow [renewal](renewal.md) instead.
4. If a fix changes visible UI or intended behavior, or you are unsure, follow
   [renewal](renewal.md).

Full CI and required checks must still pass on the final head.

## Publication outcome

Keep local-only work local. For a GitHub PR read `scripts/pr-state --compact <PR>`.
Require `merge_state.state == "OPEN"` and `merge_state.headRefOid` equal to the
approved commit. Missing state or an unknown `merge_state.isDraft` blocks completion.

- If explicitly draft-only, verify `isDraft == true`. Never downgrade an existing
  ready PR without authorization.
- For an authorized draft promotion, respect fork permissions. After approval and
  pre-ready checks, coordinate exclusive access to the branch through promotion,
  including automated writers. GitHub has no conditional head check for
  `gh pr ready`. Stop if exclusive access cannot be established. Immediately
  before promotion, refetch the repository, PR URL, draft state and head SHA.
  Only promote the intended open draft at the approved SHA. Run `gh pr ready <URL>`
  once and immediately recheck the same PR and head. On a race, stop, report
  the changed state and renew approval without automatically reverting to draft.
  If permission is missing or promotion fails, report the PR link and blocker.
  Keep Delivery open.
- After promotion use `--after-ready` with the applicable mode in the
  [post-ready review procedure](../../pr-fixup/references/waiting.md#after-marking-ready).
- Before signaling completion confirm the same approved head is open
  with `isDraft == false` for ready delivery. Renew review on changed inputs.
  A successful package handoff alone cannot establish the remote PR state.
