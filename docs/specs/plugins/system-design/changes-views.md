---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-CHANGES-VIEWS-001
---

# Replaceable Changes views

## Boundaries and mapping

Plugins owns the contribution, eligibility and fallback contract. Changes
owns the working tree and the existing Git actions. See the [replacement
decision](../../../decisions/2026-12-25-replaceable-changes-views.md).

| Requirement | Criteria | Design |
| --- | --- | --- |
| REQ-PLUGINS-CHANGES-VIEWS-001 | .1, .2 | Registration and default |
| REQ-PLUGINS-CHANGES-VIEWS-001 | .3, .5 | Working tree controller |
| REQ-PLUGINS-CHANGES-VIEWS-001 | .4, .6 | Choice and recovery |

## Registration and default

Extend `@kdlbs/plugin-sdk` with optional `PluginRegistry.registerChangesView`
for the single semantic target `core.changes.workingFiles`. A v1 registration
has `version: 1`, a nonempty local ID, a display label and a synchronous pure
`render(input)`. Document feature detection, an author example and the
[SDK release policy](../../../decisions/2026-10-09-published-plugin-sdk.md).
Keep the registry owner implicit in `forPlugin`. Reject invalid IDs, unsupported
versions, empty labels, missing callbacks and duplicate IDs within one owner
before publication. Different owners may use the same local ID. Reserve the
official identity outside the plugin namespace.

Use `PluginRegistryStore` ownership, atomic snapshot/restore, unregister,
counts and reactive reads. The built-in descriptor is always first and
returns the native layout instruction. Resolve it through the same rendering
contract without adding a fake installed plugin. Sort alternatives by owner
and local ID. Use the [existing generation lifecycle](../../../decisions/2026-08-04-plugin-contribution-lifecycle-authority.md)
and the committed registrations only. Staged entries never reach consumers.
A failed candidate leaves its predecessor published. Successful replacement
runs the new function for the same selected identity, even with unchanged
Git data. Disable or removal drops the contribution. No timers or parallel
loader.

## Working tree controller

At `ChangesWorkingTreeContext` in `apps/web/components/task/changes-timeline-working-tree.tsx`,
project the filtered, current working files before deriving range-selection
order. Make one call per nonempty repository and staged/unstaged section.
Pass readonly copies of section, repository name and files containing opaque
ID, relative path and status. Reuse `changesFileSelectionKey` identity including
change layer. Keep a private mapping to current originals. No active store,
history, file bodies, operation handles or credentials enter this contract.

The v1 result is either `{kind:"native"}` or `{kind:"groups", groups:[{id,
label, fileIds}]}` with ordered, nonempty groups. Validate synchronously and
copy into host data inside the exception boundary. Require unique group IDs,
plain nonempty labels and an exact partition of that call's input IDs. Reject
unknown, duplicate, missing, foreign, async or malformed results. Bound group
and member counts by input size and stop on invalid output. If any call fails,
discard the entire projection for that snapshot. Never render partial success.
Use maps and sets for linear validation. Avoid calling plugins on scroll or
selection-only changes. Invalidate memoization on input, context or provider
publication changes. A trusted non-returning JS callback cannot be isolated here.

Feed the validated projection into `buildChangesTimelineRows` inside the
existing repository and section boundaries. Keep the native flat/tree path
including compact inline rows unchanged. Grouped sections use plain heading
rows and regular flat file rows with original identities. Key headings by
provider, repository, section and group. Include them in measurement and
group containment, skip them for file focus and range selection. Derive
`useMultiSelect` items from the same grouped order, retaining the native
selection logic on default. Reuse existing file, pending, diff, edit,
stage, unstage, discard and bulk handlers against originals. [Ignored
entries](../../ui/system-design/ignored-files-visibility.md) are not working
files: exclude them from the provider input and partition check, and keep them
as host rows after the Unstaged section's groups, without a heading. Retain the
existing context key, viewport, filter, history, layout and session owners.
A provider switch never remounts the task or starts a subscription to Git.

## Choice and recovery

Provide a host-owned chooser in the shared `ChangesPanelBody` above the
existing scroll owner. Share a panel-scoped selection and status between it
and the working tree. Keep the chooser reachable during empty filters and
fallback. Hide the entire row when there is no candidate and no saved override.
Desktop uses a compact keyboard-accessible radio menu. Phone uses
`useResponsiveBreakpoint` and the existing `MobilePickerSheet` pattern from
`mobile/plugin-panel-picker.tsx` for one temporary choice. Keep 44px touch
targets, an inset safe area, a single scrolling options list and focus return.
Localize host copy across all locales. Show label and owner, disambiguate
collisions with the ID, and make Default available even if a plugin fails.

Store only the v1 (plugin ID, view ID) pair in browser local storage keyed by
the authenticated user and the task's resolved workspace. Use an explicit
local identity only in disabled-auth mode. Skip reading, writing and executing
custom views for unresolved or mismatched context. Read synchronously on scope
change, never render the previous scope's projection. Handle storage events
and same-tab updates. Default removes only that preference. On storage failure
keep an in-memory choice for the current scope and announce that it was not
saved. No server migration or cross-device synchronization.

During initial loading show the native list until the exact provider appears.
Retain the previous committed provider during an update. For an unresolved
saved reference or invalid output, show Default and a localized status with
restore. Retain the preference until explicit change so a compatible provider
can recover. No automatic alternative selection. Record a bounded diagnostic
per failing provider generation and reason without paths or payloads. Treat
provider labels as text. Use existing plugin enablement and access decisions.
The descriptor constrains supported behavior, never the browser authority of
trusted same-origin code. No new backend, executor, or approval API.
