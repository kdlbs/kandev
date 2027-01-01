---
status: draft
system: system-page
requirements:
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003
---

# Host storage controls design

Implement the [operator contract](../requirements/storage-controls.md) in the
existing Storage route. [Reference layouts](../../../plans/go-build-capacity/plan.md#ascii-ui-preview)
use synthetic figures. Preserve [direct deletion and busy admission](../../../decisions/2026-10-02-direct-go-cache-reclamation.md).
Keep existing settings JSON, permissions, jobs and server validation.

## REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001

StorageSettings keeps the Host route and Office tab mapping. Suppress the
single Host selector and Office copy when Office is unavailable. Keep the
Settings shell and its one vertical scroll owner. StorageMaintenanceSettings
composes existing independent controller states. Place read-only Analyze and
primary Review cleanup beside the heading, full width side by side below it on
phones. Use the existing button progress and disabled reasons.

Condense StorageDiskCapacityCard into two meters in one group. Stack on phone.
Keep numeric free/total and percent used with text warning at 80 percent and
critical at 90 percent or zero free. Collapse known aliases. Label uncertain
relationships and preserve access to paths, timestamps, warnings and largest
temporary entries. Use additional rows for extra volumes. The strip below
uses the latest cleanup from StorageRunHistory and storage-run-summary,
excluding analysis. Show the real outcome and measured removal if available.
Only promise continuation with confirmed scheduler evidence. History expands
and focuses the matching run. No runs, pending and failed loads differ.

All disk usage expands StorageOverviewCard with existing breakdown, overlap
caveats, unknowns, detail links and progress. Failure in one source leaves
others interactive. Keep history and quarantine accessible below the rules.
Preserve existing discovery IDs. Open target ancestors before scrolling and
focusing. Restore focus on collapse. Avoid duplicate hidden focus targets.

Extend StorageGoCacheOutcome with nullable bytesBefore and a bytesBeforeComplete
flag. Derive one optional comparison in storageRunSummary using the run's
own settings_snapshot.go_cache.max_bytes. Require a succeeded run without
provider failures and all of the following Go result evidence.

- reclaimed_bytes === 0, bytes_before_complete === true, non-null bytes_after,
  and bytes_before === bytes_after. Both measurements must be finite and
  nonnegative. A zero bytes_before alone can be an unmeasured Go default.
- bytes_before is at or below the finite positive snapshot trigger.
- No skip, partial result, nonempty reason, errors or malformed evidence.
  Reject skipped === true, partial === true and provider errors.

Display bytes_before and that trigger via formatGigabytes. A carriedGoal
in planRetentionDeletion can continue work below the trigger. State the
measurements without attributing the result to the limit. Missing comparison
evidence still permits a measured zero. Missing reclaimed_bytes never does.

StorageCleanupOutcome uses neutral wording without a green check for a
successful Go-only zero. Preserve overall status for mixed runs and scope
Go facts explicitly. Pass the same derived comparison to StorageGoCacheResult
in History and StorageOverviewCard using each row's run and latestGoCacheRun
respectively. Keep the existing removed and remaining facts. Never use live
policy or newer analysis. In use-storage-review.ts, completedRunResult has
an empty settings_snapshot and only classifies job completion. Keep the
review free of comparisons and show them after persisted runs refresh.

## REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002

Use StoragePolicyCard and useStoragePolicyDraft with the settings save
contributor. Derive a matching preset from the four saved timing fields.
No migration or write on view. Apply only the columns below to the draft.

| Choice       | Check interval, hours | Idle, minutes | Orphan grace, hours | Quarantine, hours |
| ------------ | --------------------: | ------------: | ------------------: | ----------------: |
| Conservative |                     6 |            30 |                 168 |               336 |
| Balanced     |                     1 |            10 |                  72 |               168 |
| Aggressive   |                     1 |             2 |                  24 |                24 |
| Custom       |                  Keep |          Keep |                Keep |              Keep |

One hour is the backend minimum. Show exact localized days when divisible
by 24, otherwise hours. Summarize all changed periods before saving, especially
shorter retention. Custom reveals interval and idle fields. Resource rows
own grace and retention. Manual timing edits select Custom and keep it selected
until reset or reload, even when edited values match a named preset. Show off
state without dropping saved rules. Scheduling and manual
permissions stay separate. Do not silently enable dependencies, Docker,
temporary cleanup, external adoption or Go cleanup while busy. Preserve
non-timing fields and existing confirmations. Separate adoption from draft
saving. Announce failed saves and keep inputs for correction.

Use a segmented radio group on desktop, two columns on phone. Render the six
ordered disclosure buttons from UI-02 with status and measured size when known.
Keep Kandev containers distinct from daemon-wide Docker rules under Docker.
Keep the dependency allowlist behind its own disclosure. Keep one temporary
file explanation and the existing quarantine recovery list. Keep force-clear
secondary with typed confirmation. Derive the Go goal from the same 75 percent
rule as [retention](go-cache-retention.md). Use eligible bytes for the trigger,
label physical usage separately and explain any protected corpus. Preserve a
custom byte value through unrelated edits. Use existing SettingsRow, focusable
help and mobile disclosure patterns. Reuse i18next for every locale, including
plural durations and generated variants.

Apply border-s, theme border color and responsive inline-start padding
(ps-3 md:ps-4) to the mounted body of RuleDisclosure. Keep the header,
focus behavior, minimum width safeguards and parent form state unchanged.
Allow long localized rule summaries to wrap within the available header width
on narrow screens while leaving short summaries on one line.

Use one switch treatment in expanded SettingRow controls. Prefer the
existing SETTINGS_SWITCH_CLASS_NAME in settings-control.ts. Remove
GoCacheBusyRow's local SWITCH_TOUCH_CLASS. It paints an offset second
track on fine pointers. Check for one 28px visible track in either state,
aligned thumbs, and at least 44px active targets on phones and coarse
pointers. Avoid stacking multiple invisible hit areas over adjacent controls.
Keep the build risk directly under its explanation. Wrap long paths with
overflow-wrap anywhere. Leave the Go busy permission independent of
scheduled cache management.

Use a compact trailing input in NumberField inside disclosures only.
Allow labels and error text to wrap and stack fields when the value
would clip. Keep schedule fields unchanged. In GoCacheManagement omit
the goal while the threshold has a validation issue. Keep Advanced options
and Review cleanup on one row when closed and space permits, otherwise
stack in reading order. Never hide the adoption form or its confirmation.
In StorageWorkspaceDependencySettings place the existing directory list
in a disclosure with its count derived from DEPENDENCY_DIRECTORIES.
Keep the opt-in, scope, help and cleanup action outside it.

## REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003

Replace direct runNow entry points with one local review state in
StorageMaintenanceSettings. Open from a clean saved policy only. The global
review lists applicable providers. A row action preselects only its resource.
Honor explicit manual Go and temporary cleanup even when scheduling is off.
Surface unavailable reasons. Keep destructive opt-ins separate. Show distinct
providers for workspaces, workspace_dependencies, kandev_containers,
docker_build_cache, docker_unused_images, go_cache and temporary_artifacts.
Account for additional full-run providers such as archived_managed_branches
and quarantine explicitly where supported. Never silently attach them.
Preserve the existing confirmations for dependency, temporary and force paths.
Keep the accepted cleanup job tracked across policy or capability invalidation;
a succeeded job envelope does not close the review when any selected provider
was skipped, and instead keeps the partial outcome and recovery actions visible.

Use the current analysis for read-only estimates. Never equate usage with
reclaimable bytes or sum overlapping categories. For 84 GB eligible and a
60 GB trigger, 39 GB is an illustrative target reduction to 45 GB. Prefer
“Estimated” over the mockup's “Up to” because whole entries can overshoot.
Use Not measured for stale or incomplete estimates and No estimate for unsupported ones. Quarantine moves
may release no space. Revalidate permission, selection and saved policy on
submit. Invalidate the review on observed policy or capability changes.

Block empty selections both in the button and dispatch handler. The existing
runStorageMaintenance client omits empty arrays and Operations.RunNow then
selects all providers. Send a deduplicated nonempty allowlist to runNow.
Keep the immutable selection through busy confirmation and explicit force.
Prevent double submission. Follow accepted job identity through the controller,
refresh history and usage, distinguish partial from failed and never replay
an ambiguous write automatically. Keep the server authoritative for eligibility.

Reuse the confirmation dialog pattern on desktop and a bottom Drawer on
phones. Keep title and actions fixed around one scrollable list with safe-area
padding. Escape, Cancel and dismissal restore focus without submitting. Trap
focus while open and announce errors. Maintain 44px phone hit areas, keyboard
access, visible labels and contrast in both themes. Use existing compact
desktop settings sizing. The same selection model drives both surfaces.

StorageMaintenanceSettings already routes global review, the Go rule and
the enabled All disk usage Go action through reviewState.openReview.
Keep the overview's separate admission checks. initialReviewSelection and
submission filter unavailableReason. Preserve these guards through refresh.
Each overview refresh reconciles the editable selection with the refreshed
options and removes newly unavailable scopes. If no eligible scope remains,
disable confirmation and block dispatch. Revalidate regular and busy-force
submissions against current options; a fresh ownership denial clears the busy
approval. Keep accepted jobs tracked while refreshed options change.

Extend goCacheReviewState in storage-review-options.ts. It already checks
fresh ownership denial first, compares cleanup_eligible_size_bytes (legacy
size_bytes fallback) to saved max_bytes using <= and estimates above it.
Keep freshSummary for stale or missing data and show the
[typed estimate](storage-cleanup-reliability.md#review-state). It describes confidence. Retain existing selection and
confirmation so the server can check current eligibility without requiring
a successful analysis. A zero result is covered by the outcome above.

Pass a typed within-limit status through buildStorageReviewOptions to
StorageCleanupReview. Keep unavailableReason as the selection guard. Replace
storageGoCacheBelowLimit in review with a localized comparison of eligible
size and trigger. Retain that key for the overview action with equality-safe
wording. Keep storageCleanAbove for the rule summary. Neither existing key
expresses both measurements. Compare raw bytes, format only for display and
never branch on translated copy. Keep disabled text legible in both layouts.
