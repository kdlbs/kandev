---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
---

# GitHub PR CI Bubble System Design

## Ownership and existing contracts

The integrations system owns check interpretation and its task presentation.
This design extends the existing task summary projection and PR glyph, rather than adding another provider reader.

Dependencies:

- [Workflow attention](github-workflow-attention.md): current-head eligibility, unavailable observations, and retained stale evidence.
- [Selected check results](github-pr-check-results.md): current workflow attempts and cancellation semantics.
- [Task disclosure](../../ui/system-design/pr-task-status-summary.md): existing desktop and phone disclosure structure.
- [Bounded task delivery](../../platform/system-design/bounded-task-status-delivery.md): bounded persisted task projections.
- [Replayable migrations](../../../decisions/0027-replayable-schema-migrations.md).

The original CI-bubble package completed on November 10. Its completed work orders and results remain historical evidence.
The November 11 corner-badge amendment is implemented in its linked fix work order.
The [combined CI badge package](../../../plans/github-pr-mixed-ci-badge/plan.md)
extends the selected display evidence and uses the same corner. Base icon
color, review precedence, and merge permissions use their own inputs.

## Requirement mapping

All suffixes reference `AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001`.

| Criteria | Design section |
| --- | --- |
| .1-.4, .7-.8, .14, .17, .19 | CI classification |
| .5-.6, .13, .17, .20-.21 | Selected check summary |
| .8, .12-.14, .19-.21, .24-.25 | Compact projection and freshness |
| .9-.12, .15-.16, .18-.20, .22-.26 | Shared presentation, Desktop and phone composition |

## CI classification

The display-only `PRCIState` union in `lib/types/github-checks.ts` includes
`none`, `failed`, `failed_in_progress`, `approval_required`, `attention`, and
`in_progress`.
`none` means no CI bubble. It does not certify successful checks.
The classification table selects a CI state independently of conflict presentation. A conflict replaces the stationary symbol while retaining progress on that PR.

A pure `components/github/pr-ci-state.ts` helper derives and aggregates this value from full `TaskPR` records.
The backend summary projector uses the same ordered decision table, covered by equivalent fixtures.
Both read the [current-head display observation](github-pr-check-results.md#display-reconciliation).
If the display observation is absent, use the existing `checks_state` field.

| Priority | Evidence on an open PR | State | Upper-right marker |
| --- | --- | --- | --- |
| 1 | Selected display state `failure` with `has_active_checks` on the same head | `failed_in_progress` | Open red progress ring |
| 2 | Display state `failure` | `failed` | Red cross |
| 3 | Eligible current-head `approval_required` workflow observation | `approval_required` | Amber filled lock |
| 4 | Eligible `action_required` observation, or display state `unstable` | `attention` | Amber warning triangle |
| 5 | Display state `pending` | `in_progress` | Amber progress ring |
| 6 | Success, empty, unavailable, or unsupported check state | `none` | None |

Classify each open PR before aggregation. Select the highest-priority state
and its PR identity. Separate PRs can each contribute a detail row. The
combined state requires both conditions on the selected PR. Break remaining
ties with the existing deterministic repository/PR identity ordering.
Do not infer CI from review state, draft status, queue membership, mergeability, or `checks_total - checks_passing`.
In particular, count differences do not establish running jobs.
Preserve the selected-check reducer's active-workflow signal when jobs have not appeared yet.

Reuse `getTaskPRWorkflowAttention` and `isWorkflowApprovalRequired` for workflow eligibility.
An approval-only workflow does not become a failed check.
Without conflicts, real failure takes priority over approval. Details retain both explanations regardless of the visible corner badge.
Unexplained provider attention remains attention, rather than an invented approval gate.
Same-head stale workflow positives retain the existing qualified explanation.

This display reducer never calls or replaces `isPRReadyToMerge`, `canAttemptPRMerge`, or automatic repair predicates.

## Selected check summary

`computeOverallCheckStatus` and `countCheckResults` already ignore completed skipped checks.
Keep those action and pass-rate semantics. Existing frontend bucket totals also continue to exclude skipped checks.

`TaskPR` currently retains only check rollup and counted totals. Those values cannot distinguish all-skipped checks from an empty observation.
Add one optional `check_summary` object to `PRStatus` and `TaskPR`:

```text
check_summary: null | {
  head_sha: string,
  observed: nonnegative integer,
  skipped: nonnegative integer
}
```

`observed` counts the selected check records, including neutral, cancelled, and stale records.
`skipped` counts only records with `status === completed` and `conclusion === skipped`.
Reject or ignore malformed summaries, including `skipped > observed` or a head mismatch.
A nonempty snapshot is all-skipped only when `skipped === observed`. Mixed skipped/cancelled or skipped/neutral observations are not all-skipped.

Populate this summary from the same selected checks passed to `newPRStatusWithCheckState`.
Do not recount unselected runs or add GitHub requests. A populated empty snapshot is `{observed: 0, skipped: 0}`.
Missing metadata remains `null`, rather than an assumed empty snapshot.

`SyncTaskPR` carries the metadata through its existing sync-state resolution, change detection, update, and event paths.
Detailed observations replace it, including an explicit zero-skipped observation.
Lightweight rollup-only updates preserve the last detailed observation only for the same head.
A head change clears unavailable old-head metadata. Provider errors preserve the existing same-head baseline.
The feedback persistence path must preserve its existing ordering guard and must not restamp cached feedback as a new provider observation.

The metadata describes the last selected detailed snapshot. It cannot override a newer explicit failure, pending rollup, or workflow attention.
Fallback text always qualifies persisted skipped counts as the last detailed observation.
This qualification must not imply that an old skipped snapshot describes a newer rerun.
Use existing refresh paths to replace it when detailed results become available.

Persist the object as bounded JSON in an additive nullable `github_task_prs.check_summary` column.
Use the existing `workflow_attention` JSON storage pattern for encoding and decoding.
Update migration replay, `taskPRColumns`, qualified reads, inserts, updates, and table-rebuild copies.
Cover fresh SQLite, migrated SQLite, same-database replay, and environment-gated PostgreSQL replay.
No historical backfill or startup provider scan is needed. Legacy rows remain unknown until a detailed observation arrives.

Map the optional object into `lib/types/github.ts` and preserve it through existing API/WS task-PR adapters.
Raw check arrays remain outside task summaries.

### Failure with active checks

Extend the existing `CheckDisplayObservation` in `check_summary.display`
with optional `has_active_checks`. A positive value describes queued or
running records in the same selected snapshot as the display state
`failure`. Only a validated observation with `source: selected` can set
that value. Legacy and rollup-only observations use the single-state
classification.

Derive the value from the selected records passed to
`newPRStatusWithCheckState` by status and feedback. Use the existing
active check-run and status-context classes. Workflow-only pending evidence
retains its existing progress behavior for an empty selection. The combined
state requires a concrete active check.

`resolveTaskPRCheckSummary` and the store write guard compare the display
observation as one value. A newer selected observation can clear the activity
value while the state remains `failure`. Include the value in semantic
equality so `github.task_pr.updated` publishes that change.

The [check refresh design](github-pr-check-results.md#revalidation-of-check-activity)
defines when a batch can confirm or clear activity. A head change discards the
previous head's display observation. The existing JSON column stores the field
without a schema migration.

## Compact projection and freshness

Extend `statussummary.PullRequestSummary` and the matching web summary type with:

| Field | Meaning |
| --- | --- |
| `ci_state` | Explicit `PRCIState`, including `none` for clearing |
| `ci_pr_number` | One representative open PR for a visible CI state |
| `ci_repository` | Its bounded `owner/repo` identity |
| `ci_stale` | Selected workflow attention is retained stale evidence |
| `ci_has_active_checks` | Optional true value for the same selected PR when `ci_state` is `failed` |

The existing `PullRequestInput` already carries check state and workflow evidence.
Derive the new aggregate independently from `aggregate_state`, which intentionally mutes draft PRs.
Read the activity value in `githubTaskStatusSummaryPRReader` and
`Projector.applyPREventLocked` with the same head and source rules. The summary
emits the value only for the chosen failing PR. A replacement payload with an
omitted value clears a previous positive.
If a source cannot be read, retain the existing baseline policy.
Serialize `ci_state: none` for current payloads that have no bubble, including all-terminal associations.
Omitted fields from old payloads remain unknown.

Map these fields through `taskPRInfoFromSummary` to `TaskPRInfo`. Translate
the wire pair `failed` and true `ci_has_active_checks` into
`failed_in_progress`. Retaining the wire state `failed` lets existing readers
show the failure.
Use the compact/full freshness selection in `pr-task-workflow-projection.ts`
for the glyph, accessible name, and disclosure.
A compact summary can supersede full records only when its valid timestamp is strictly newer than every full sync and workflow observation.
For CI, also consider the full current-head display observation time. A
feedback write can update that time without advancing `last_synced_at`.
Missing or malformed required timestamps keep full-record authority.
Never combine an old compact positive with a newer full negative, or vice versa.

Legacy compact data can retain the existing explicit workflow approval fallback. It cannot derive CI from aggregate icon color.
Compact disclosure uses the selected CI identity before full details load. An unavailable hydration result retains that reason.
Preserve existing negative-projection behavior for terminal and non-approval details.

For combined corners, derive activity independently of the stationary symbol.
Use an explicit current-head pending display result or the existing validated
failure-with-activity signal. Never infer activity from workflow attention,
review wait, aggregate color, mergeability or check counts. A held workflow
with no jobs contributes no activity by itself.

Project one optional display boolean `corner_has_progress` on the existing
compact PR summary when the selected conflict or workflow has concurrent
activity. Compute it from the conflict representative if present, otherwise
from the chosen CI observation. In the full reducer, select the same conflict
representative using the projector's deterministic ordering. Apply the
same rule before combining a symbol and progress on that PR. Never borrow
activity from another PR, including a sibling with mixed failure and progress.
On replacement, omission clears this extra flag. Existing progress-only and
mixed failure states remain sufficient when no conflict takes priority.
Legacy summaries with a conflict and no flag keep a static triangle until
refresh. Preserve the failure-specific meaning of `ci_has_active_checks`.

Pass the winning compact or full observation as a unit through the task,
top-bar, picker, subtask and draft glyph paths. Expose activity in the
accessible label and disclosure using existing localized running text,
without duplicating a mixed failure row. Preserve all hidden reasons.

No new subscription, poller, batch size, or provider endpoint is introduced.
The new task summary fields are additive and remain bounded to one CI identity per task.

## Shared presentation

The [alignment plan](../../../plans/pr-status-alignment/plan.md) replaces the
larger combined ring and per-state margins. Keep the existing 14px task and
16px top-bar branch SVGs. PRStatusGlyph owns a nonshrinking 21px or 23px
slot respectively, including 7px of right clearance even when empty.
Anchor all marks to the base SVG. Remove caller compensation and keep
at least 2px from the slot to external labels, top-bar counts and button edges.
Preserve control heights and chevron spacing.

Pass the compact trigger's display count through PRStatusGlyph to
PRStatusCorner. Remove the trailing number and gap from both trigger paths.
Position a 9px tabular digit absolutely within the reserved right edge,
aligned to the ring axis. Use the upper position when empty and the lower
position when exactly one mark is present. Use the existing running and
symbol decisions. Keep inherited status color independent of the symbol.
A count alone must never create a CI marker. When both positions are used
or the number exceeds nine, retain the exact total in the trigger name and
disclosure. Keep data-pr-count, hit areas and the separate top-bar label.

PRStatusCorner uses one open 8px ring with a 1.5px stroke in a 10px
background halo, top -4px and right -7px relative to the branch box.
Use motion-safe rotation on the ring only. Retain the opening at rest.
The [speed adjustment](../../../plans/pr-ci-spinner-speed/plan.md) sets a local
1.39s animation duration on `CIProgressRing` while keeping the linear spin.
This covers amber and red rings, including the larger mixed composer mark.
Keep the ordinary composer loader and global spin defaults unchanged.
Use red-500 for active failures, otherwise #D97706 in light mode and
#FBBF24 in dark mode. Never derive ring color from the branch color.
PRCIMixedMark uses the same red arc without a cross in its existing
14px standalone composer box.

Idle symbols occupy the upper slot. During activity put a conflict triangle
or eligible workflow symbol directly below the ring on the same axis.
Use an 8px background with a stationary 6px symbol, leaving space between
halos. Keep the red cross only for idle failure without conflict. Preserve
the conflict test hook and existing accessible descriptions. Keep the 4px
auto-fix dot upper left and shift the 4px auto-merge dot along the bottom
toward the center for every state. Verify clearance from both branch
endpoints, the lower symbol and clipping ancestors at both sizes.

For a conflict use the selected conflict PR's own validated mixed evidence.
The global CI winner can be another PR even if both have mixed checks.
Carry an optional true-only `corner_has_failure` alongside
`corner_has_progress` for an active conflict with hasMixedCI(). Clear it
on replacement by omission. Older summaries can establish red only with
matching repository and PR number for a mixed CI winner and active conflict.
Otherwise keep active conflicts amber. Full records use selectConflictPR
and its current-head evidence. Without conflict use the existing selected
mixed state. Use the same compact/full authority for color and progress.
No storage migration, additional request or change to action predicates.

Badge priority is presentation-only: conflict, then the existing ordered CI state.
Do not clear or replace `ciState` upstream to hide its marker.
Existing accessible-name builders and disclosure projections continue to receive both conflict and CI evidence.
For multi-PR glyphs, any eligible open-PR conflict wins the corner, even when CI belongs to another open sibling.
Details retain each condition's repository and PR identity. Terminal siblings contribute neither condition.
After conflict resolution, the next render uses the already selected CI state. No new fetch or local recovery timer is needed.

Consumers:

- `PRTaskIcon` and its disclosure props: sidebar, cards, lists, task pickers, and graph rows.
- `TaskContributionIcons`: static compact fallback.
- `PRTopbarButton`: single, multi-PR, and per-PR entries.
- `SubtaskCIGlyph`: reuse the presentational glyph without nesting disclosure roots.
- `PRStatusChip`: use the same combined mark in the existing inline failure
  glyph position. Share the mark between its single and multi-PR triggers.
  When the chip uses the shared draft glyph, apply the corner's existing
  conflict and CI priority.

There is one status interpretation across these consumers. Generic PR links and dashboard type icons remain outside this task-status contract.

Add a muted `all_skipped` status and skipped-count detail to the shared summary row vocabulary.
GitHub supplies the new rows. Other providers do not change behavior.
`derivePRTaskStatusSummary` uses valid selected metadata for all-skipped and mixed skipped explanations.
Detailed check popovers also derive skipped counts directly from loaded selected feedback, which takes priority over fallback metadata.
Retain authoritative loaded-empty behavior in `PRChecksSection`.
All-skipped copy replaces the misleading unstarted empty message. Cancelled-only results retain their existing explanation.

Use `t()` and count-based plural keys for every new label, accessible name, and fallback.
Update English, Portuguese, Simplified Chinese, Japanese, and Korean catalogs.
Generate Traditional Chinese catalogs through `pnpm run i18n:zh-hant`.
Keep complete status, conflict, automation, and per-PR meaning in the existing accessible name and disclosure.
Use the localized sentence “Checks failed. CI is still in progress.” in the
control's accessible name and in the compact or hydrated summary row. Keep this
row in the check-outcome group so a fresh single-state observation replaces
it. Composer and topbar disclosures use the selected failed and in-progress
buckets when details load. A fallback can show the combined sentence without
inventing a count.

## Desktop and phone composition

The nearest shipped exemplars are `PRTaskIconDrawer`, `PRStatusChipDrawer`, and `PRTopbarButton`'s touch disclosure.
Reuse `useTouchDrawer`. A compact CI explanation fits the existing temporary drawer.
No new route, sheet, badge button, or independent scroll owner is needed.

Desktop hover/focus retains the current details. Phone tap opens the existing drawer without selecting the task.
The existing drawer body owns scrolling, dynamic viewport bounds, and safe-area clearance.
The whole PR control owns the touch target. Preserve its effective 44px minimum on phones and coarse pointers despite the smaller visual group.
Fine-pointer desktop controls retain their existing density.
Measure containment at the canonical phone viewport and just below/above 768px, including a narrow fine-pointer phone viewport.
Verify focus return, reduced motion, light/dark status meaning, and no document horizontal overflow.
Rendered checks measure the badge and its symbol against both main PR SVG
sizes. Compare the allocated width and check clearance from the topbar border
and PR number. Measure the automation dot positions in the task row and picker.

## Delivery and compatibility

The [plan](../../../plans/github-pr-ci-bubble/plan.md) sequences additive metadata/projection, presentation, then browser evidence and documentation.
The [corner-badge fix](../../../plans/pr-conflict-corner-badge/plan.md) amends presentation and its regression coverage without reopening that completed delivery.
The [combined CI badge package](../../../plans/github-pr-mixed-ci-badge/plan.md)
sequences display evidence and projection before the shared presentation.
Existing sync logs and the projected API state provide diagnostic evidence.
