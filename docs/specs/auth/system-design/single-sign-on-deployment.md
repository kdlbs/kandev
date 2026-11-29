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
existing environment keys, persist the confirmed valid pair as trusted
rows, and never use the unproven values as fallback. During resolution the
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

Catalog entries carry the admitted source ID and immutable configuration
revision through fetch, candidate validation and activation. A changed or
paused source invalidates outstanding candidates, including between download
and activation. Check installed and candidate manifests. If either declares
`auth`, require approval of the exact candidate artifact digest under that
source revision before activation, including sync and poller paths.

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
sessions without recorded provenance, and commits `sso_v2_cutover_completed`
with the changes. Preserve PATs and legacy links. This marker is distinct from
the general schema version and readiness. Emit a bounded, non-secret startup
diagnostic for committed cutover (also on restart); an offline read-only
inspection can report the marker when startup fails after commit. An absent
marker means the auth transaction did not commit, not that all other upgrade
migrations were rolled back. If cutover committed but readiness failed, retry
with v2; later launches must not purge new sessions or reopen setup. A binary
downgrade requires stopping writers and restoring the identified pre-upgrade
snapshot, including plugin state, before starting v1. Mixed-version writers
are unsupported. Verify transaction failure, post-commit startup failure,
restart, and the protected snapshot restore on SQLite and PostgreSQL.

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
approved record and promotes those bytes. No rebuild or alternate upload
path. Publication and curated registry updates fail closed on missing,
mismatched or untrusted evidence; the entry refers to the released digest.
Restrict publisher credentials to the verified promotion job.
