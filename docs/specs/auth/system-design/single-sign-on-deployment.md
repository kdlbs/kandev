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
and installed package revision to current state. For poller updates, also
require that the installed plugin is active and effectively opted in: an
explicit per-plugin override wins, otherwise use the current instance
default. Disable and both auto-update setters take the same guard even
when neither revision changes. Commit only if all applicable checks pass.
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

Log the non-secret `sso_cutover=committed` diagnostic immediately on commit
or on finding the existing marker, before the next startup step. This is
not a readiness claim. A startup error or failed commit acknowledgement
alone cannot determine cutover status.

Offline inspection uses the auth database from effective host configuration,
not the newest backup or a client default. Connect read-only. For SQLite,
open with `sqlite3 -readonly`; verify `PRAGMA database_list` names the expected
canonical file as `main` before checking its marker in the same connection.
For PostgreSQL, resolve the target with Kandev's actual connection settings:
server, database, login role and session defaults, including any `PGOPTIONS`
used by the service. Before upgrade, open that connection read-only and
record `current_database()`, `session_user`, `current_user` and
`current_schema()` with the protected snapshot. The last value is the first
usable schema on Kandev's effective `search_path`, not a config key. Do not
record credentials. For diagnosis, use the same connection settings without
overriding role or search path. Verify the server target independently and
pass those recorded values as `auth_database`, `auth_user`, `auth_role` and
`auth_schema` to `psql -X -v ON_ERROR_STOP=1`. Run the query via stdin or a
file in a read-only transaction. Do not infer absence if the original
application target or schema cannot be established.

```sql
-- SQLite (sqlite3 -readonly)
SELECT EXISTS (SELECT 1 FROM main.sqlite_schema
  WHERE type = 'table' AND name = 'auth_sso_v2_cutover_completed');
-- PostgreSQL
SELECT CASE
  WHEN current_database()::text IS DISTINCT FROM :'auth_database'
    OR session_user::text IS DISTINCT FROM :'auth_user'
    OR current_user::text IS DISTINCT FROM :'auth_role'
    OR current_schema()::text IS DISTINCT FROM :'auth_schema'
  THEN 'unknown'
  WHEN EXISTS (
    SELECT 1 FROM pg_catalog.pg_tables
    WHERE schemaname = :'auth_schema' AND tablename = 'auth_sso_v2_cutover_completed'
  ) THEN 'committed'
  ELSE 'not_committed'
END;
```

Presence means committed. Absence on the verified target means not committed;
it does not prove that other migrations rolled back. Missing or inaccessible
schema, wrong target, read or connection failure all mean unknown.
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
A trusted host verifier resolves both inputs before either executable runs.
Before staging, the release team approves the planned first Stable
release enabling production assertion-v2 sign-in; ABI support alone
does not count. If the floor changes, stage a fresh unapproved candidate.
For qualification, pin the actual floor and highest supported Stable
predecessor (the pre-v2 smoke host). Only published Stable assets qualify.
Authenticate the manifest with a pinned release-team signing key kept
outside the smoke inputs. Pin each published asset's immutable identity
and archive digest, verify its signed source tag and peeled commit, and
retrieve those exact assets from the approved repository. Verify both
archive and executable digests before running either launcher. Check
the raw launcher stamps against the signed manifest. A signed tag alone
is not byte provenance. Do not accept caller-supplied launchers or
unsigned receipts. A rebuilt asset at the same version and commit is
not interchangeable; any published asset change requires fresh smoke
and approval against the actual published bytes.
Require the normalized `min_kandev_version` to equal the independently
approved first v2 Stable version exactly. Test that release and its
supported predecessor at install; reject candidates setting a different
minimum before promotion.
A maintainer-approved promotion record binds both host provenance receipts,
the verified executable digests and raw stamps, the staged artifact ID and
digest, all three successful results, and the plugin repository, exact
destination tag, tag commit and package version. Before upload, resolve
the destination tag and require the same commit, and match the archive's
manifest version to the approved package version and normalized tag.
An approval is not portable to a different tag at the same commit.
Enforce destination-tag update and deletion protection at the provider
before creation and through finalization. A separate creation rule allows
only the tagger to create the destination ref; the publisher cannot create
it even implicitly via the release API. The release publisher cannot
change or bypass these rules. Repository policy administrators are a
trusted boundary and must hold this protection throughout publication.
If the provider cannot enforce that boundary, require an operation that
atomically enforces the expected ref at publication, or do not publish.
Re-resolve the exact tag before finalizing, abort on any missing, moved or
unprotected ref, and never repair it. Verify the immutable release's tag,
peeled commit and archive digest before listing.
The adapter still refuses operation without v2 metadata.

Replace the template's rebuild-on-release job. Every tag, manual dispatch and
publication job downloads and re-hashes the staged artifact, validates the
approved record and promotes those bytes as an immutable GitHub release.
No rebuild or alternate upload path. Only the release authority may
execute a mutation requested by a verified promotion job.
Require a fresh effective-immutability read from GitHub for every
finalizer, including recovery. A separately provisioned App with
repository Administration read permission and no write access supplies
the repository-scoped policy result to the authority. The release writer
does not administer policy. Policy administrators must keep immutability
enabled from that read through confirmed finalization under the shared
gate. A cached, missing, disabled or unreadable result blocks visibility.
Tag, manual and recovery entry points share one exclusive draft writer
for the repository. Before any provider mutation, use compare-and-set
on the protected authority journal to reserve the approved record digest,
destination, operation kind, archive digest, expected provider IDs where
known, and the requesting job/run/attempt plus the broker sender's
identity and credential epoch. Only that epoch may send or record
acknowledgements. Save the provider request ID when available and persist
draft and asset IDs as each is acknowledged. Before visibility, bind the
approved record to the exact draft and asset IDs durably, fetch that
draft by ID, verify its tag association and re-hash the
uploaded asset by ID. Another asset with the same digest is not a substitute.
Finalize only that draft by ID, without retagging or asset changes.

If an acknowledgement is lost, retain the unresolved operation and
authority across runs. Fence the prior sender at the provider, then
reconcile the exact operation. For create and upload, use provider-backed
request-to-resource evidence identifying the actual new draft or asset ID.
For finalize, resolve the exact draft ID and its terminal visibility,
tag and asset binding. A provider-confirmed terminal rejection must prove
that the request cannot later take effect. A tag, asset name, digest,
timeout, missing response or empty lookup is not request correlation or
proof of non-creation. Without a supported lookup, obtain attempt-specific
GitHub Support evidence; if unavailable, retain the unresolved fence.
Reconcile and change owner by compare-and-set; resume only against the
same IDs or start a new mutation after authoritative non-creation. The
preflight must cover total response loss: use only evidence recorded
before transmission and independently available provider evidence, with
no returned request ID or handle. A simulated response cannot establish
provider correlation.
For both triggers, the broker verifies signed host evidence and its
binding to smoke results. Before upload and again before finalization,
it independently resolves both exact releases as currently published
Stable (neither draft nor prerelease) and verifies the approved asset
IDs and digests against provider state. Rehash current bytes unless the
provider proves the same immutable asset still binds the approved digest.
A missing, withdrawn, untrusted or changed binding blocks publication
even with a valid receipt.
The host release authority must exclude withdrawals, draft/prerelease
changes and asset replacement for both approved hosts from the final
verification through provider-confirmed plugin finalization. Coordinate
these host release mutations and plugin promotion under one durable
cross-repository release-authority gate, not a repository-local Actions
group. All authorized release writers, including normal host workflows,
manual mutation and recovery, must honor the gate. Credential and policy
administrators are trusted to enforce that boundary.
Host release immutability alone does not lock classification or
availability. Do not publish if exclusive authority cannot be established;
do not release it on an ambiguous finalization result.
Task 07 owns the release publisher prerequisite. Put release mutations
behind one broker in the protected release control plane. It alone holds
the release-writing GitHub App installation credentials for both repos;
its clients request scoped operations but never receive a write token.
The broker verifies short-lived GitHub Actions OIDC credentials for its
own audience. Pin the issuer, caller repository IDs, protected refs,
workflow paths and approved workflow revisions, and verify the exact run
and attempt. Each privileged role runs in a distinct pinned reusable
workflow restricted to its approved callers, with `id-token: write`
only on the single admitted role job. Verify the called workflow ref
and SHA as well as the caller's; bind the grant to the role, run,
attempt and operation. A shared environment or sibling job in the same
run cannot prove the role. Run only pinned control-plane code and
actions. Candidate and backfill refs are data, never executable inputs.
No builds or package installs run in the role job. Reject replays without
repeating mutations. Use separately authenticated release-operator
identities with explicit manual and recovery grants for requests outside
Actions. Journal the verified identity, never an asserted caller field.
Map those identities to specific typed operations, repository IDs and
resources; never proxy a caller-supplied API URL or token. The broker
itself verifies the signed promotion and host evidence and enforces the
approved destination, exact draft/asset bindings and recovery state.
No verification performed only by a workflow caller authorizes mutation.
The tagger remains separate and cannot mutate releases outside the gate:
where its Git credential also grants release writes, the broker retains
that credential and alone executes tag creation. Remove direct release
authority from build jobs, repository writers, Apps and manual/recovery
accounts outside that control plane. Replace unavoidable Git write jobs
with read-only requests to a broker operation limited to the required
Git action; do not give their runners general repository-write tokens.
Policy and credential administrators remain the trusted boundary.

All broker mutations use the protected authority journal. Reserve the
typed operation, exact target and input digest before sending; retain the
verified caller, sender and credential epoch and the operation's required
provider evidence until authoritative resolution and safe handoff.

Before changing existing production release admission in either
repository, rehearse on a disposable pair with the actual provider and
production-equivalent credentials. Inventory all displaced writers and
require proof for every replacement mutation. Prove correlation after
total response loss, authoritative
terminal non-creation, predecessor fencing and successful completion.
Reuse proof only where the provider guarantees the same operation and
recovery semantics. Require maintainer authorization of this matrix
before replacing any production workflows or credentials. If a path
lacks proof, keep existing production release authority unchanged and
plugin promotion closed.

Before locking, inventory both production repositories' legacy senders
and attempts, including non-workflow credentials. Reconcile all ended
attempts to authoritative outcomes and confirm evidence will cover
remaining attempts. Missing history or unresolved effects block the lock.
After closing admission, reconcile the delta and drain still-admitted
writers. New uncertainty blocks promotion.

Once the preflight passes, close provider admission to historical
workflow IDs with explicit write grants and prevent their re-enablement
under normal operation. Migrate approved workflows to new read-only
entry points. Narrower default token permissions alone do not fence
historical runs. Disable old entry points, verify GitHub denies
old full and partial reruns before write-token issuance, then verify
previously admitted senders lost write access and reconcile in-flight
mutations. Test real credential grants, including nonpublisher jobs.
No production promotion unless the provider enforces the resulting
topology; if historical admission cannot be fenced, leave promotion closed.

The central curated pointer for `kandev-plugin-oidc` must bind the approved
release tag and archive SHA-256 in a maintainer-reviewed change tied to the
promotion record. Neither the plugin repository's latest release nor its
checksums can grant that approval. Every index build, regardless of trigger,
resolves that exact tag, requires an immutable published release, and matches
the verified archive digest before emitting `package_sha256`. There is no
latest-release fallback if the pointer is absent or invalid. A transient
verification failure may retain only a trusted prior immutable entry matching
the same current approval. A confirmed mismatch never qualifies for retention.

### Registry publication and withdrawal

Before changing production legacy admission, prove routine v2 completion
with the provider contract and a real disposable Pages repository. Two
acknowledged submissions at the same Git SHA with different artifacts must
each yield an authoritative terminal result for that submission and bytes.
Use the actual v2 submitter and independent journal verifier. After the
second deployment the verifier must validate both saved handles under
its own read credentials, including after upload expiry, with exact
artifact binding and terminal outcomes. Neither SHA/latest lookup nor
submitter or operator credentials can substitute for verifier evidence.
Record the provider's documented or confirmed correlation semantics and
the separate incident procedure for a genuinely lost acknowledgement.
GitHub Support is not the routine completion path. If routine correlation
cannot be demonstrated, leave the legacy publisher and registry untouched.
Registry cutover then requires a separately reviewed publication design
using a backend that provides the required semantics.

Before merging any workflow that references `github-pages-registry-v2`,
precreate that environment and verify that neither branches nor tags are
eligible and administrator bypass is disabled. Do not rely on first use
to create the environment: GitHub creates a missing environment without
protection. Keep it closed during the entire legacy drain.

Before permanently locking production legacy admission, run a read-only
preflight against production Actions and Pages evidence. Record the
inventory boundary and reconcile already-ended admitted attempts by
attempt, including gaps in retained history. For still-admitted attempts,
record their identities and confirm the evidence needed to reconcile them
after they end will be available. If any existing outcome or required
evidence is unaccounted for, leave both environment policies unchanged.

Retire the legacy publisher before the first deployment from the new lane.
At repository level, lock the old `github-pages` environment to selected
branches and tags with an empty allowlist and no administrator bypass.
Keep that environment locked; deleting it could let an old run recreate it
without protection. After the lock, wait for every previously admitted
legacy deploy job to end and confirm terminal status for its Pages
deployments, including those created during the drain.
Reconcile the delta since preflight, including attempts admitted or ended
between its inventory and the lock. Do not treat the preflight as the drain.
Account for each admitted attempt with authoritative evidence that it did
not create a deployment or with all correlated Pages deployment IDs and
terminal statuses. Missing logs or retained Actions history, a missing
lookup result, and failed/cancelled jobs do not establish non-creation.
Resolve gaps with attempt-specific GitHub Support evidence or keep v2
closed. A SHA and `succeed` status do not identify a create attempt:
reruns and independent runs of the same SHA may submit different uploads.

In the cutover rehearsal, observe a named legacy run pending behind an
admitted job before applying the lock. Keep v2 closed while the holder
drains. Once the legacy slot is free, confirm GitHub denies that same
pending run at the environment, then submit and verify a separate full
historical rerun. Concurrency cancellation is not policy denial; an empty
deployment list while a job is active is not terminal evidence.

Before locking legacy, add and rehearse a denial-only manual dispatch mode
in the retained default-branch legacy workflow. Its dedicated job targets
the same `github-pages` environment but has no build prerequisite, artifact
upload, Pages write or OIDC permission, or Pages create step. The mode
cannot run the normal publication jobs, even if admitted unexpectedly.
Ordinary legacy runs retain their existing behavior until the lock.
Use a separate workflow-level concurrency key for direct denial-only
dispatches, distinct from both legacy publication and v2. Ordinary runs
keep their existing group; they cannot replace pending evidence runs.

In production, keep v2 closed and retain that dispatch mode while the
legacy environment stays locked. Record its policy and no-bypass setting.
After the drain and delta reconciliation, dispatch the denial-only job and
durably record GitHub's policy denial against the production environment.
Do not depend on legacy package verification or the 30-day historical rerun
window. Unknown deployment status, a skipped job, or concurrency
cancellation does not count. Only after recording both the drain and
denial may maintainers replace the legacy workflow on the default branch,
allow that branch in v2, and start a full reconciliation. Never delete
either environment or reopen the legacy environment on failure.

Keep PR validation and non-default-branch builds out of the Pages publication
group and give them no deploy credentials. Direct, scheduled, star-refresh
and release-poll publications all use one protected-default-branch workflow
lane with `queue: max` and a fresh `plugin-registry-pages-v2` group. Never
reuse the legacy `plugin-registry-pages` group: historical reruns can still
enter it with the old queue policy before reaching the environment lock.
Do not cancel active or replace pending publications. Serialize the full
reconciliation, from reading the deployed catalog to completion of Pages
deployment. After acquiring the slot, resolve the current allowlist from
the protected branch, not the event SHA; each full run reconciles current
state, even if it was triggered by an older revision.

Bind the exact staged artifact to the allowlist digest and its last-change
revision on the default branch, plus the workflow run ID and attempt.
Recheck the current allowlist revision and bytes after environment approval
and immediately before calling Pages. Stop on a read error or mismatch.
A deploy-only rerun cannot publish an earlier attempt's artifact; rerun the
full workflow to reconcile again. A queued or rerun A cannot overwrite B
or a withdrawal already deployed. Pin changes trigger rebuilds; the release
poller skips pinned entries.

#### Publication receipts and recovery

Keep a durable CAS journal separate from the approval source and Pages
artifact. Its service has no GitHub write credential. Only the verified
publisher job or authorized recovery role may request typed transitions,
never raw writes or caller-supplied identities or verdicts. The submitter
has `contents: read` and bounded, job-scoped Pages write access.
CAS checks the expected head, owner and intent. Preserve both snapshots
and their receipt after Actions artifacts expire.
Verify publisher job OIDC claims or separate recovery grants. Use an
independent App with Actions read for run and artifact provenance and
bytes, and Pages read for attempt-specific handle and terminal evidence.

- Reserve before POST: record one bounded submitter's verified job, run,
  attempt, build SHA and recovery epoch if applicable. Resolve the exact
  immutable artifact for that run/attempt, check the approval binding,
  and store the index and allowlist bytes and digests from that artifact.
- Acknowledge: verify the handle belongs to this exact submission and
  artifact. Persist it by CAS on that intent before polling. If the write
  is uncertain, reread the intent. A matching durable handle permits
  lookup; only the same authorized submitter holding the exact response
  may retry persisting it against the unchanged intent and expected head.
  Stop on conflicts. If evidence cannot be saved, leave the intent
  unresolved and use the lost-response procedure, without another POST.
- Resolve: independently verify the exact request's provider evidence
  and terminal result. Only success atomically promotes the stored
  snapshots to the receipt, without needing the original artifact.
  Missing or mismatched proof leaves the intent unresolved.
- Recovery: lock admission, fence every admitted publisher and reconcile
  its requests before taking exclusive recovery ownership. CAS-invalidate
  the baseline before any manual change. Recovery creates use the same
  transitions; fence the recovery sender and reconcile its requests
  before ending ownership by CAS and reopening. The next run needs a new
  verified receipt or the no-retention path. A late receipt cannot restore
  an invalidated baseline. No other Pages writer or source-mode change
  is allowed while using the journal.

Before accepting non-creation, changing owners or reopening, prove job
termination and provider credential expiry or invalidation, or revoke
the predecessor's write authority independently. Then reconcile every
possibly sent request. Retain sender identity even after a terminal
result until handoff is safe. Job conclusion, queue release, a timeout,
non-creation alone or CAS is not a provider fence.

Use a handle only if GitHub documents or confirms that it distinguishes
same-SHA submissions and binds the exact artifact; do not assume
`pages_build_version` does. For a lost response or uncorrelated create,
require GitHub Support evidence of non-creation or attempt-specific
deployment identity and terminal outcome. A SHA lookup, timeout,
cancellation or unknown outcome never clears the fence. Do not send a
new create while an intent remains unresolved.

The baseline is the journal's last Pages-confirmed success under
exclusive publication, with no unresolved later intent and proof that
later resolved outcomes left it in place. The receipt binds deployment
and artifact IDs to both snapshot digests. Verify the terminal provider
result and stored bytes; recheck the journal head and allowlist before
reserving the next create. Historical receipts, cached public responses,
generic Actions success and undelivered artifacts cannot prove currency.

Compare a verified baseline with current approval independently of package
resolution. Remove a delisted or superseded binding even if its
replacement or another package cannot be verified. A confirmed verification
mismatch disqualifies the affected binding. Do not let the normal
fatal-build policy preserve a withdrawn record on Pages. On a needed
withdrawal, publish a safe successor containing only freshly verified
records and independently retainable records from the trusted prior
catalog, filtered by the current allowlist and approvals. If the baseline
cannot be proven current (including the initial legacy cutover), retain
nothing and take the same safe-successor path using only freshly verified
records. With a verified current allowlist, that index may be empty.
This fallback applies only when no earlier create can still take effect;
it is not permission to publish past an unresolved intent.
Use existing fatal-build behavior only when the verified current baseline
shows no mandatory withdrawal. A PR with an invalid pointer still fails.
Withdrawal updates the official index; it does not recall cached copies or
uninstall packages.
