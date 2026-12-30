# Task 02 review corrections

## Workspace persistence and authorization

- `TestWorkspaceAppsCreateVersionAndInheritedPreferences` passed on SQLite and
  PostgreSQL. The initial version used microsecond precision, matched the
  persisted read and supported the first conditional save. The insert retained
  inherited disabled and unknown preference entries.
- `TestWorkspaceCloneAppPreferencesResponseEventAndReadback` compared the clone
  HTTP response, `workspace.created` event and repository readback. All carried
  the inherited preferences and version.
- `TestWorkspaceAppsFirstSaveFromWorkspaceUpdated` saved preferences with the
  RFC 3339 timestamp from the preceding workspace event.
- `TestWorkspaceAppsHTTPConditionalAdmission` received HTTP 400 for malformed
  or unknown preferences and for a disabled preference on an Office-bound
  workspace with Office enabled. It received 403 for a viewer, 404 for an
  outsider and 409 for a stale version, and checked that rejected writes left
  stored preferences unchanged. The owner could save with the timestamp from
  workspace creation.
- `TestWorkspaceAppsCombinedUnitMove` verified that a denied move and preference
  patch wrote neither field. An administrator could apply both together.
- `TestWorkspaceAppsLegacyAndStoredValues` also passed on both database adapters.

## Cold boot and plugin creation

`TestWorkspaceAppsBootOmitsDisabledListings` preserved both Kanban snapshots
on cold Threads, plugin and unknown routes with explicit On and with a never-set
preference. Off omitted board snapshots and supplied authorized creation steps
through independent workflow metadata.

The Chromium and mobile plugin journey read the fixture's actual
`getTaskCreationContext` result for never-set, On and Off. It then removed the
steps projection from a test Home response, followed the actual plugin link
without reloading the document and verified an authorized workflow-steps read.
The fixture created a task with the returned workflow and step, retried with the
same result and read the persisted task. The plugin host unit regression
confirmed that Off metadata leaves both board stores intact and that the getter
returns to board steps on re-enable.

The coordinator's isolated negative controls failed as expected with the old
event timestamp and with the old never-set boot guard. Earlier local regressions
also reproduced missing plugin steps, lost clone preferences and mismatched
fresh workspace timestamp precision before the fixes.

## Save conflict replay

The first managed replay passed plugin creation, all startup cases and the
other workspace journeys. Both layout checks reproduced a dirty form after a
successful retry when another caller renamed the workspace. The focused
`rebases pristine settings on a Kanban conflict and keeps newer local edits`
case reproduced the stale name before the fix. On retry the form now uses the
latest server name for the untouched field, retains an executor edit made
while the first request was pending and saves only the two local changes.

## UI capture

The final managed Host run passed all 24 cases (13 Chromium, 10 mobile and
one authorization case). The 67 focused web cases, typecheck, scoped Go
regressions, changed-file lint and SQL guard also passed.

The managed Host captured On, Off, saving, conflict and empty Home at
1440 × 900, 1024 × 768 and 390 × 844 CSS pixels in light and dark. The
desktop Home images show the filtered sidebar. Desktop palette, phone menu
top and Settings row, pseudo-localized settings and Home, and read-only settings
have separate captures. An external index records the absolute path and SHA-256
of every PNG. The scenario receipts identify the sampled captures.

The 44-image index is `/root/.cache/kdev-control/runs/workspace-apps-1b/review-corrections/visual-index-r11.txt`. Its SHA-256 is
`fa8acc9a54df09bfe5d03fbb7211e3166b62dfbd156530737bb62f7478b486f3`.
