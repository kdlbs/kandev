# Delivery

The existing session assigned to delivery owns commit, push, PR creation
and fixup. Use the user-started primary conversation by default.

Compare the [handoff](evidence-handoff.md) and reviewer verdict with the
changes being published. If review is required, pause on missing approval,
unresolved blockers or changed behavior pending a fresh verdict. Check
the [individual judgments](review.md#verdict-and-correction-loop) and
independent probe before accepting an overall pass. For a versioned
package with assigned review, rerun the [review check](review-report.md)
on the delivery checkout before publication. Return changed inputs or
missing proof to the reviewer.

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
