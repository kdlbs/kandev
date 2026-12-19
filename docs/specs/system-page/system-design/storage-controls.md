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

## REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002

Use StoragePolicyCard and useStoragePolicyDraft with the settings save
contributor. Derive a matching preset from the four saved timing fields.
No migration or write on view. Apply only the columns below to the draft.

| Choice | Check interval, hours | Idle, minutes | Orphan grace, hours | Quarantine, hours |
| --- | ---: | ---: | ---: | ---: |
| Conservative | 6 | 30 | 168 | 336 |
| Balanced | 1 | 10 | 72 | 168 |
| Aggressive | 1 | 2 | 24 | 24 |
| Custom | Keep | Keep | Keep | Keep |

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
Use Unknown for stale, incomplete or unsupported estimates. Quarantine moves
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
