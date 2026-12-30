---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-UI-ONLY-001
  - REQ-PLUGINS-UI-ONLY-002
  - REQ-PLUGINS-UI-ONLY-003
---

# Native UI-only package lifecycle

Plugins owns the installed artifact and eligibility. The browser trial
requires explicit operator trust for the exact artifact. An unavailable
contribution falls back to the native view. Managed startup, theme review
and static web app policy each retain their existing admission paths.

## REQ-PLUGINS-UI-ONLY-001 · Format and compatibility

Use a top-level discriminator independent of runtime type. Example template,
with H replaced by a release number before packing.

```yaml
package_kind: ui-only
api_version: 2
id: example-outline
version: 1.0.0
display_name: Outline
min_kandev_version: H
ui:
  bundle: /ui/index.js
```

H is the first stable host shipping the entire profile. Require a normalized
release minimum at least H and at least the floor of every required host API.
Pin H in manifest minimum-version policy from release ownership before enabling
support. Test unreleased builds with explicit injected versions. Unknown build
identity fails closed for this kind. No inferred support from SDK version.

- In manifest.Parse distinguish absence from null, blank and unknown values.
  For this kind require exactly the example keys, optionally description,
  author and validated repo_url. Use one strict YAML mapping, rejecting duplicate
  keys, aliases, merges, extra documents and unknown nested fields. Reuse ID
  validation, require a release version and nonblank name. Validate typed
  inputs too. Reject runtime even empty, executables, endpoints, base_url,
  capabilities including user_state, actions, config, themes, distribution,
  providers, web_apps, styles and other UI declarations. Keep IsManaged false.
  Reject bare registration and alternate import paths lacking archive proof.
- Bundle is one self-contained JS file matching `^/ui/[A-Za-z0-9_-]+[.]js$`.
  Strip exactly the first slash for archive lookup. Require nonempty regular
  bytes and exactly manifest.yaml, that file and checksums.txt. Forbid links,
  special files, path aliases, traversal, duplicate members or digest entries,
  executable payload modes and extra content. Enforce existing archive bounds
  before buffering, including decompressed limits. Require exact SHA-256
  coverage of both files. Follow [integrity](package-integrity.md) and the
  [signing decision](../../../decisions/2026-12-16-remove-unwired-plugin-signing.md).
  The single-file convention does not prevent trusted JS fetching other code.
- In plugin-pack classify before collectPackageFiles filters server files or
  calls hostExecutable. Walk confined regular inputs, reject supplied checksums,
  generate them and validate the resulting profile in both modes. Keep original
  manifest bytes. pkgtar.Inspect supplies metadata only. Verify and Install
  share full validation before extraction, including checks before map insertion.
  Only this explicit branch skips executable resolution for the new format.
  plugin-package-verify reports the kind without claiming marketplace admission.
  Preserve strict verification of every declared binary and installation's
  existing host-only requirement even if a foreign binary is absent.

## REQ-PLUGINS-UI-ONLY-002 · Authority and storage

Use Service.Install and its existing URL, marketplace and upload restrictions.
An explicit Sync of a dropped archive uses the same validation and removes
the drop only on successful staging. bootScan never installs drops. Report
loose UI-only directories as disabled discoveries requiring a verified archive,
never as enableable records. No UI-only poller install, auto-update toggle, config
restart, generic Enable, theme acceptance or legacy register bypass.

Return only an inert staging receipt to legacy install callers (no bundle URL,
active status or enable shortcut). An old client may require a refresh in a
supported build to finish review. A prior host sees neither a managed runtime
nor valid remote endpoints in this manifest and must reject it.

Keep UI-only bytes and records under the plugin root at
`.ui-only/<id>/versions/<version>/` and `.ui-only/<id>/record.json`.
This extra level keeps older root YAML readers and two-level sideload scans
from publishing a bundle without checking trust. Skip this reserved tree in
current Sync. Reuse filesystem store atomic write patterns, confined extraction,
catalog ordering, lifecycle writer per ID and in-flight extraction protection.
Keep the UI-only record separate from runtime dispatch and the generic active
registry. Join inventory for administration, enforce ID exclusivity in both
directions including registration, sideload, theme and update. On return from
an older host, quarantine a collision, preserve both trees, show repair guidance
and never purge shared ID state while ambiguous. One writing host per root.

Record schema version, installation UUID, monotonically increasing revision,
enabled state, current, previous and one pending descriptor. Each descriptor
binds ID, kind, display name, version, sanitized source, archive SHA-256, manifest and entry
hashes, minimum and approval actor/time where applicable. Keep last operation
ID and outcome. Preserve UUID across updates and rollback. Reinstall uses a
new UUID. No domain DB migration, replay, eager preference conversion or task
enumeration. Never store credentials or personal selection in this record.

### Transitions

1. Stage to a unique private directory. Verify and check host compatibility
   before adoption. Under the existing writer recheck ID, current revision and
   caller rights. Reject same version with different bytes, downgrade by normal
   update, or another pending candidate. Identical retries return current state.
   Adopt without overwrite, atomically save the descriptor, then expose pending
   status. First install is disabled. A replacement leaves current untouched.
   Discard removes only pending ownership. On failure reclaim only this attempt's
   files. Reconcile interrupted unreferenced staging by ownership on startup.
2. Add admin-only POST operations under `/api/plugins/:id/ui-only/` for
   trial, promote, discard and rollback selection. Use requireNativeAdmin
   and existing request protections, including local mode. Bind mutations to
   UUID, expected revision, target digest and operation ID. Rollback selects
   the retained descriptor for the same review flow. Re-enable selects current.
   Validate bytes, policy and current actor at each boundary. After explicit
   consent issue a single-use trial handle bound to the session, actor, tuple
   and operation for at most two minutes. Serve the reviewed JS to that session
   only via a private no-store route. Never log handles. No writer held across
   a browser wait. Cancellation, logout, expiration, supersession and restart
   invalidate trial authority. Other clients keep reading current.
3. The operator tab imports and stages registration using host.ts. Require
   a matching plugin ID and module URL in `registerKandevPlugin`, an
   initializer that completes within the host timeout and valid nonempty
   staged contributions. The entry passes `import.meta.url` as its third
   registration argument. Scope the registration to that URL so an import
   that settles after cancellation cannot register in another trial. Fail closed on collisions,
   exceptions or stale generation. On success acknowledge via promote. This
   trusted client report is evidence for one tab only. Under the writer recheck
   the handle and all predicates, consume it and atomically compare and swap
   the record. Move current to previous on replacement, swap on rollback,
   preserve previous on re-enable. Set active and clear pending on update.
   Require pending discard before an unrelated trial. Publish to clients only
   after save. Reject stale requests with conflict and return fresh inventory
   to authorized callers. On disconnect read back UUID, revision, operation
   and digest before retry. A committed result survives cancellation. Never
   repeat an uncertain effect automatically.
4. Only that confirmed promotion permits pruning. Adapt the
   [retention safeguards](../../../decisions/2026-08-22-plugin-version-retention.md)
   in service_prune.go to this separate root. Keep current and one previous
   good revision, pending and all in-flight paths. Validate real directory,
   manifest ID/version and ownership under os.Root. Never follow links, prune
   writable data, or infer success from extraction, boot or process status.
   Warn on cleanup failure and retry after the next confirmed promotion.
   Keep the synced ownership marker until the verified payload is gone, then
   journal it until the empty version directory is removed. Restore a missing
   or incomplete marker only for a tracked revision whose manifest, bundle
   and checksum list match the saved record.
   Unusable previous bytes block rollback. Offer disable and fresh reviewed
   installation. Failed trials never displace current.
5. On restart revalidate record schema, approval binding, hashes, host floor,
   policy and actual files before exposure. Unknown, changed or missing inputs
   are inert with a repair reason. Never substitute another version. To escape
   even a blocked tab, stop the host, create the proposed operator marker
   `.ui-only/DISABLED` in the plugin root, restart and open a fresh client.
   Suppress trials, active listings and serving for this profile while retaining
   admin disable/removal. Fail closed on marker read errors. Disable offending
   entries before removing the marker and restarting. This leaves legacy plugins
   alone. For a completely plugin-free recovery use an isolated empty plugin
   root with the host stopped during the directory swap, preserve the original
   root and restore only under operator control.
6. Disable durably clears eligibility, advances revision and invalidates trials
   before notifying tabs. If the write fails, deny further serving in memory,
   surface the failed persistence and require reconciliation before restart.
   Keep descriptors and private choices. Uninstall first
   persists a disabled removal tombstone, retires delivery and then removes
   owned files and approvals. Reuse applicable Service.Uninstall cleanup for
   all users' plugin state, secrets and best-effort plugin_state deletion.
   Surface failures, retain retry identity until cleanup succeeds, block ID
   reuse in the interim. Do not invoke agent or conversation teardown for this
   kind. Preserve unrelated data and host preferences. A view switch does
   none of this. Audit actor, ID, operation, revision and bounded reason codes
   without source tokens, paths, private settings or bundle content.

## REQ-PLUGINS-UI-ONLY-003 · Client reconciliation

Keep bootActivePlugins, legacy bundle/UI routes and legacy list projections
free of this kind. A compatible bootPlugins client independently requests
`GET /api/plugins/ui-only/v1/active` even with an empty legacy list. Old
server 404 or unsupported schema yields native behavior. Use a matching v1
admin inventory for Settings. Never hand a pending record to loadIfActive.
Serve only authorized active JS at a revision-specific URL including UUID,
revision and digest. Verify the bytes actually returned, use private no-store
and a fresh import identity per attempt to avoid module cache reuse. No
filesystem proxy or generic static fallback. Deny retired URLs.

Reuse host.ts staging, registry.ts commit and host-runtime-resources.ts
disposal. Publish the trial locally after confirmed promotion, deduplicating
its own invalidation event. Reconcile active inventory independently of the
admin Settings inventory. Retire changed or revoked entries and confirm the
exact active installation, revision and digest before publishing. Release
the registration on import timeout or cancellation even if the script is
still suspended. On failure before promotion discard staged handles,
keep a still-authorized predecessor. After promotion a local failure retires
the old revision and returns to native with retry, never silently reverting
the server. Abort tracked work, remove listeners and handles, fence late async
results by account, scope and generation. A fresh client may still be needed
for arbitrary module side effects or a blocked main thread.

Use a content-free inventory invalidation over the authenticated socket.
Refetch on notification, focus, reconnect and identity change. On gaps or lost
authorization retire affected registrations until a fresh snapshot. Ignore
late snapshots. Enforce current permissions on every protected request and
subscription. Instance trust permits browser execution across the instance.
It confers no workspace enablement, resource read, agent control or approval.
Consumers check membership, workspace policy and current grants separately.
Use existing per-user, workspace and provider choice keys where supported.
Clear private caches on logout. Never forward a failed action to native.

In Settings > Plugins > Installed, use the standard plugin row and badge.
Show the manifest display name, installed version and review state. Place
rollback, discard and uninstall in the row menu. The switch shows the
confirmed enabled state and opens review before re-enabling a disabled
revision. Use the same confirmation as managed uninstall. Keep administrative
actions available by touch and keyboard and announce successful local loading
to assistive technology. The review dialog shows the source and complete
fingerprint beside the instance-wide trust disclosure. On phones place the
actions below the row summary and wrap the digest. Localize with
i18next in every supported locale. No new default provider selection.
