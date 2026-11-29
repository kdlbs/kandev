---
status: draft
system: auth
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-002
  - REQ-AUTH-SINGLE-SIGN-ON-005
  - REQ-AUTH-SINGLE-SIGN-ON-006
---

# Single sign-on deployment design

This is the deployment companion to the [sign-in design](single-sign-on.md).
It specifies the instance authority, startup admission, and version cutover
that must hold before enabling the browser flows.

| Requirement | Design section |
| --- | --- |
| `REQ-AUTH-SINGLE-SIGN-ON-002` | [Startup authority](#startup-authority), [Native plugin admission](#native-plugin-admission), [Cutover and downgrade](#cutover-and-downgrade) |
| `REQ-AUTH-SINGLE-SIGN-ON-005` | [First-run staging](#first-run-staging), [Cutover and downgrade](#cutover-and-downgrade) |
| `REQ-AUTH-SINGLE-SIGN-ON-006` | [Artifact promotion](#artifact-promotion) |

## Startup authority

Use the [common SSO authority](single-sign-on.md#sso-authority) in
`runtimeflags.Service.SetOverride` for `features.auth` and
`features.multiTenancy`, including override removal. Authorize a current actor
using the applied mode, not pending values. Do not require an org role of the
instance operator. With both flags off, synthetic authority can stage auth
first and then tenancy before restart. A host operator may instead set both
in local configuration. No synthetic authority once auth is applied.

Decode the unpinned auth/tenancy defaults from the selected profile, YAML and
built-in defaults *without applying either explicit environment key*. Capture
this source snapshot before merging environment values; do not recover it
from an already environment-bound `config.Config` or unset process variables.
Startup and transactional set/clear use the same snapshot and precedence:
explicit environment pins, saved overrides, then unpinned defaults. Validate
both the effective pair and the pair with neither pin; tenancy requires auth.
On a later boot with one pin removed, validate that actual pair too.

If an upgrade finds unproven overrides, require explicit values for both
existing environment keys. Validate the pair then persist both values and
their trusted provenance in one transaction, including when only one legacy
row existed. A failed transaction leaves the legacy rows unchanged for the
next boot to detect; never use them as fallback. During resolution the
early listener serves normal liveness. Validate the final values before
constructing auth, tenancy or plugin services. Invalid configuration reports
the reason and exits through the existing failure lifecycle, without ever
publishing the application router or readiness. See the [startup lifecycle
contract](../../platform/requirements/startup-lifecycle.md).

## Native plugin admission

Native code is instance-trusted regardless of its declared capabilities. Apply
SSO authority to install, activation, configuration, sync, update-source
management and background activation at the shared lifecycle boundary. In
operator-only mode, pause unapproved legacy sources and quarantine unapproved
installed packages before the first app response. Metadata can describe a
quarantine; no bundle, tools, webhook, native process or source fetch may be
served on the strength of a persisted active bit alone.

Approval names the installed package digest and exact update-source revision,
not a mutable path or stored manifest. Parse the manifest, serve UI assets and
start or respawn executables from the same host-owned immutable admitted
package revision. Verify the bytes against the receipt on recovery/restart;
if the revision cannot be verified, unpublish it and refuse use. Never reopen
an unverified mutable install path or substitute persisted manifest data.
Updates publish the new revision only after validation; a revoked revision
loses admission for all consumers. Approval cannot undo previous execution
of untrusted code; restore a known-good host if trust was already lost.

Catalog entries carry the admitted source ID and immutable revision through
fetch and validation. Check the installed and candidate manifests. If either
declares `auth`, require approval of the exact candidate digest for that
source revision. Under the short lifecycle guard that publishes admission,
recheck the applicable approval and compare the expected active source epoch
and installed package revision to current state. Commit only if all match.
For a new install, compare against the expected absence of an installed
revision. No network I/O under this guard. Pause, removal, replacement and
reapproval advance the source epoch without reuse, even for identical
configuration. A stale candidate does not activate or start a worker. Sync
and the poller use the same path.

## First-run staging

The uninitialized instance stages its default-organization target with both
flags off. Installing the adapter under synthetic authority does **not**
approve its bytes for operator-only startup. Before switching both flags on,
a host-local operator records exact package digest approval through startup
configuration. At the first boot, verify that approval before offering SSO;
show no button for an otherwise eligible unapproved adapter. Once an operator
exists, Settings can also approve or reapprove an exact revision. Password
setup leaves the staged policy unavailable until an operator explicitly binds
it; see [setup completion](single-sign-on.md#setup-completion).

## Cutover and downgrade

Stop all old writers and take a verified, identified pre-upgrade database and
plugin-state snapshot. Protect it outside automatic backup rotation; record
engine, snapshot identifier/digest, and v1 binary identity. Rehearse restore.
Do not use the newest auto-backup or a process exit code as cutover evidence.

The auth transaction backfills durable setup completion, purges browser
sessions without recorded provenance, and creates the dedicated commit marker
table `auth_sso_v2_cutover_completed` in that same transaction. Its presence
is the marker; do not create it in general schema initialization. Preserve
PATs and legacy links. The marker is distinct from the general schema version
and readiness.

Before ready, log the non-secret auth cutover state separately from startup
status. On a readable database, operators can check the marker without
launching Kandev through these scalar queries on the configured auth database
and schema, using a read-only connection:

```sql
-- SQLite (sqlite3 -readonly)
SELECT EXISTS (SELECT 1 FROM main.sqlite_schema
  WHERE type = 'table' AND name = 'auth_sso_v2_cutover_completed');
-- PostgreSQL (read-only transaction, configured auth schema as the argument)
SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_tables
  WHERE schemaname = :'auth_schema' AND tablename = 'auth_sso_v2_cutover_completed');
```

Present means the auth cutover committed. Absent means it did not commit, not
that other migrations rolled back. Query failure is unknown, not absent.
If cutover committed but readiness failed, retry with v2; later launches
must not purge new sessions or reopen setup. A binary downgrade requires
stopping writers and restoring the identified pre-upgrade snapshot, including
plugin state, before starting v1. Mixed-version writers are unsupported.
Verify transaction failure, post-commit startup failure, restart, and the
protected snapshot restore on SQLite and PostgreSQL.

## Artifact promotion

Build the release archive once. Candidate CI records its SHA-256 and publishes
the immutable archive to restricted staging without publishing a release or
registry entry. Test those bytes on a compatible stamped host and a supported
stamped pre-v2 host, then smoke the same bytes with a dedicated Authentik app.
A maintainer-approved release record binds the digest, immutable artifact ID,
plugin commit, both host digests and version/commit stamps, and the three
successful results. These checks supplement the version gate; the adapter
still refuses operation without v2 metadata.

Replace the template's rebuild-on-release job. Every tag, manual dispatch and
publication job downloads and re-hashes the staged artifact, validates the
approved record and promotes those bytes as an immutable GitHub release.
No rebuild or alternate upload path. Restrict publisher credentials to the
verified promotion job.

The central curated pointer for `kandev-plugin-oidc` must bind the approved
release tag and archive SHA-256 in a maintainer-reviewed change tied to the
promotion record. Neither the plugin repository's latest release nor its
checksums can grant that approval. Every index build, regardless of trigger,
resolves that exact tag, requires an immutable published release, and matches
the verified archive digest before emitting `package_sha256`. There is no
latest-release fallback if the pointer is absent or invalid. A transient
verification failure may retain only a trusted prior immutable entry matching
the same current approval. A confirmed mismatch never qualifies for retention.
Removal from the allowlist removes the entry; errors must not synthesize a new
record or authorize an upgrade.
PR builds validate candidate approval without deploy credentials. Publish
only from the protected default branch, including for manual and reusable
workflows. Pin updates trigger a rebuild; the release poller skips pinned
entries rather than tracking an unapproved latest release.
