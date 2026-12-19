# Delivery

The existing session assigned to delivery owns commit, push, PR creation
and fixup. Use the user-started primary conversation by default.

For a pre-review draft follow [draft publication](ci.md#draft-pr-before-final-review).
For final delivery, reuse that PR and verify [live CI evidence](ci.md#exact-github-actions-evidence)
before marking it ready. Use the same candidate and approval after the wait.

Check the active workflow step, assigned reviewer and outstanding requests
on entry. For any change to reviewed inputs, follow [renewal](renewal.md).
When authorized, send the request to the reviewer before yielding. On a
matching verdict resume the interrupted action. Keep PR open during renewal.

Use `python3 scripts/plan.py context <package> --phase delivery --json`
to locate obligations before checking the approved report. Reuse unchanged
evidence. Wait for CI completion and inspect failures selectively. Return
material corrections to Review before delivery.

Use [bounded waits](evidence-handoff.md#waiting-for-verification) for
builds and CI. Collect the existing waiter before launching another.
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

Before publishing a versioned package, run the delivery handoff with the
approved report. Require exit zero and `action=complete`; this rechecks the
reviewed identity and every carried delivery obligation. Return stale reviewed
inputs or missing proof to the assigned reviewer.

1. Confirm publishing authorization. Follow [commit](../../commit/SKILL.md),
   [push](../../push/SKILL.md) and [PR](../../pr/SKILL.md). Preserve any
   requested post-creation wait. Report only verified results.
2. Follow [PR fixup](../../pr-fixup/SKILL.md) for authorized monitoring and
   remediation. Rerun affected checks after corrections. If a fix changes
   reviewed behavior, pause before pushing. Return the affected scope and
   fresh evidence to the assigned reviewer. Push only after that reviewer
   passes the corrected inputs.
3. Report the PR link, current head, checks, review threads and any remaining
   limitations. Keep delivery open for failed or pending required checks,
   unresolved blocking findings or stale approval. A clean PR grants no
   permission to merge.
