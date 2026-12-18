# Delivery

The existing session assigned to delivery owns commit, push, PR creation
and fixup. Use the user-started primary conversation by default.

Use `python3 scripts/plan.py context <package> --phase delivery --json`
to locate obligations before checking the approved report. Reuse unchanged
evidence. Wait for CI completion and inspect failures selectively. Return
material corrections to Review before delivery.

Compare the [handoff](evidence-handoff.md) and reviewer verdict with the
changes being published. If review is required, pause on missing approval,
unresolved blockers or changed behavior pending a fresh verdict. Check
the [individual judgments](review.md#verdict-and-correction-loop) and
independent probe before accepting an overall pass. Use the saved [approved report](review-report.md).
After appending delivery proof, validate the original reviewed prefix with
the delivery handoff. Rerunning standalone Review would treat the appended
attempts as new review inputs.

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
