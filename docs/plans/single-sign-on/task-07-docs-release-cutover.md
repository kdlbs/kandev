---
id: "07-docs-release-cutover"
title: "Documentation, release, and cutover"
status: in_progress
wave: 6
depends_on:
  - "02-provider-sign-in-policy"
  - "03-local-login-restriction"
  - "04-identity-linking"
  - "05-setup-bootstrap"
  - "06-official-oidc-plugin"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-006
  - REQ-AGENTS-RUNTIME-UPDATES-001
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-006.6
  - AC-AUTH-SINGLE-SIGN-ON-006.7
  - AC-AUTH-SINGLE-SIGN-ON-006.8
  - AC-AGENTS-RUNTIME-UPDATES-001.9
  - AC-AGENTS-RUNTIME-UPDATES-001.10
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
  - ../../specs/auth/system-design/single-sign-on-deployment.md
  - ../../specs/agents/system-design/runtime-updates-01.md
---

# Task 07: Documentation, release, and cutover

## Summary

Publish the IdP guides and release the official plugin. Replace stale SSO
statements so that the new requirements are the only authoritative source.

## In scope

- An SSO section in `docs/public/authentication.md`:
  - Preparing SSO while auth is disabled, including explicit host-local
    approval of installed adapter bytes before first operator-only boot.
  - Guides for Authentik, Keycloak, Entra ID, Okta, and Google.
  - Admin rules.
  - Password recovery with `KANDEV_AUTH_LOCAL_LOGIN` and the offline command;
    canonical HTTPS origin and safe removal of an in-use provider.
  - The Authentik `email_verified` mapping.
  - Forced one-time browser re-login; PATs and first-run completion remain.
  - Trust migration for legacy flag overrides, installed bytes and sources.
  - Identify and keep a verified pre-upgrade DB/plugin snapshot outside
    automatic rotation. Publish the exact read-only SQLite/PostgreSQL
    cutover queries from the deployment design. Include the PostgreSQL
    preflight with Kandev's effective login role/search path, and how
    target/read failures differ from marker absence.
    Document separate mitigation for transaction failure, failure after
    commit, and binary downgrade. Task 02 exercises the same queries.
- Updates to `docs/public/plugins-manifest.md` and `plugins-authoring.md` for
  `callback` and assertion v2.
- Amend the existing credential-failure and administration-limit sections
  of `docs/public/authentication.md`, not just the new SSO section. Explain
  the standalone 503 and no-PAT exception on exact canonical SSO start and
  callback; retain the documented fallback and JSON elsewhere. Describe
  the authority change for `features.auth` and `features.multiTenancy`
  set and clear, without implying other flags or shared administration
  moved to the operator tier.
- Amend `docs/public/organizations.md` in place: explain applied-mode
  authority for setting and clearing the two trust flags, including the
  instance-operator prerequisite for turning Organizations off. Document
  tenant-scoped role/status writes separately from any still-unscoped
  listing. Correct the same warning in the Authentication and Team Access
  guides; link Team Access to the updated Organizations limits. Preserve
  warnings for unchanged shared operations and other isolation gaps.
  Check all three guides against Task 02's authority evidence.
- Update the native plugin authority sections in `docs/public/plugins.md`
  and the marketplace design: synthetic authority for pre-auth staging,
  real settings-managing admin when auth is on and Organizations is off,
  and instance operator when Organizations is on. Cover install, activation,
  configuration, sync and update-source management. Pre-auth staging alone
  does not approve native bytes for operator-only startup. Ordinary plugin
  use and workspace preferences retain existing access.
- Amend install and publication sections in `docs/public/plugins-marketplace.md`
  in place. Explain approved pins, polling only unpinned entries, eligible
  prior-record retention, and mandatory withdrawal during a failed build.
  Check public and durable docs against Task 01's browser route matrix,
  Task 02's authority and admission evidence, and Task 07's paired
  ordinary-failure and mandatory-withdrawal publication cases.
- Amend the active auth requirements, credential-lookup design and opt-in
  auth ADR. Replace password-only setup, admin-presence mode derivation,
  and migration-free SSO claims, including the duplicate migrated detail
  in `auth.md`. Link durable setup completion, password or approved SSO
  bootstrap, and the v2 migration and forced browser re-login.
  Amend `AC-AUTH-AUTH-001.11`, `.13` and `.16` and the credential ordering
  design for exact canonical SSO start/callback: localized standalone 503,
  read-only browser cookies, no PAT fallback. Preserve ordinary PAT
  fallback and typed JSON elsewhere. Cite Task 01's route matrix and
  Task 02's dual-engine cutover evidence.
  Amend `AC-AUTH-AUTH-001.4`, `.5` and the public authentication guide:
  `auth.cookieName` is the base namespace, not the exact name of every
  canonical credential slot.
- Replace stale external-login claims in the plugin design and link the
  SSO specifications. Add an amendment note in ADR 0050.
- Amend the marketplace requirements, marketplace and native attribution
  designs, and central release-polling ADR. Describe listing/install/update
  against the approved release for pinned entries, latest release for
  ordinary entries, and the serialized non-replacing publication lane.
  Preserve ordinary all-failed build behavior and attribution of eligible
  retained rows. Mandatory withdrawal removes delisted or superseded
  approvals even when the successor index has no verified replacements.
- The first immutable `kandev-plugin-oidc` release and its curated registry
  entry. Own the registry schema, resolver, fallback and Pages workflow gates.
- Own the Pages environment cutover, including precreating v2 closed
  before any referencing YAML merges and permanently locking the old lane.
- Own the release authority broker and credential cutover before production
  plugin promotion. Migrate Stable publication, backfill, SDK and other
  repository-write workflows in both repositories to scoped broker requests.
  Remove direct release credentials from all other principals. Provision the
  separate GitHub Administration-read policy App and the administrator hold
  procedure; neither workflow callers nor the release writer can change
  effective immutability policy.
- Promoting the requirement and design statuses after verification.

## Out of scope

- Changes to the host runtime and plugin adapter. Own the installed-artifact
  smoke test and registry build/deploy tooling.

## Acceptance

- Before replacing production release workflows or credentials, require
  maintainer authorization and a completed matrix for the disposable
  repository pair using the production workflow and credential topology.
  Derive required rows from the inventory of displaced principals and
  their existing operations, not the replacement catalog alone.
  For each distinct mutation across Stable preparation/publication,
  backfill, SDK, runtime-pin automation, plugin promotion and any other
  displaced writer, show successful completion, provider
  fencing, exact correlation after total response loss and terminal
  non-creation using only pre-send intent and independent provider
  evidence. Stable release preparation includes deletion of the stale
  release branch and closure of its old PR, replacement branch push,
  new PR creation, exact-head PR merge and signed tag creation. Cover
  draft creation, single- and multi-asset uploads, and finalization.
  Share proof only with documented provider-equivalent recovery semantics.
  With the old grant denied, push the dedicated runtime-pin branch and
  create and refresh exactly one grouped PR without merging it. Verify
  all six checks on the exact initial and refreshed head commits and the
  docs check at the trusted `main` commit for that PR. Account for native
  App-generated push/PR runs as well as explicit dispatch; a stale or
  synthetic merge commit and duplicate results cannot satisfy the check set.
  Omit one proof and verify the cutover refuses permission and workflow
  replacement while legacy Stable, backfill and SDK paths remain usable.
- Before any lock or replacement, bind the production receipt to a
  fresh provider-derived snapshot of effective grants, policy and
  credential identities/epochs for both repos. Cover workflows, users,
  manual credentials and Apps. Reconcile ended attempts and confirm
  evidence will remain available for still-admitted writers. Keep
  credential and policy changes frozen through lock and revalidate
  against the receipt immediately before applying it. Afterwards, verify
  the expected successor grant set independently, reconcile the attempt
  delta and drain admitted writers before opening.
  Rehearse an unresolved ended attempt and a newly granted or rotated
  writer after receipt with no new request: both block locking. Rehearse
  new attempt ambiguity or grant drift found after lock: both keep
  promotion closed.
- In the cutover rehearsal, close legacy admission first; prove provider
  denial of historical full and partial reruns before token issuance.
  Verify nonpublisher jobs (including release prep, SDK and runtime-pin
  writes) and unrelated accounts/Apps have no direct release authority.
  Show an already admitted writer keeps plugin promotion closed until its
  provider write access is gone and its actions are reconciled. Verify host
  publication/backfill, withdrawal, reclassification, asset replacement and
  manual/recovery requests through the broker cannot mutate the approved
  host bindings while plugin finalization is unresolved. Record production
  admission policy, credential grants and drain evidence before opening.
  If provider enforcement or reconciliation is unavailable, do not open.
- Rehearse authorized tag/manual/recovery, Stable and SDK requests using
  production-shaped role jobs. In the same approved run and attempt,
  deny npm-only, build and validation siblings even with otherwise valid
  requests. Deny unapproved identities, retired caller or role revisions,
  replays, wrong run/attempt, disallowed operations, wrong destinations
  and forged or mismatched evidence. Require no provider mutation.
  In each role job, contract-check executable provenance: checkout and
  helper revisions and action pins come from the approved control plane.
  Vary candidate/backfill refs including different script/dependency
  bytes; prove the executable inputs do not change. Do build, package and
  npm work outside that identity.
- Verify the broker can read effective immutability on GitHub through the
  separate policy App with its real permissions. Verify neither that App
  nor the callers can mutate releases, and the release App cannot administer
  policy. Record the policy administrator hold and pass the integration
  checks below before opening production publication.
- Exercise both release triggers against a disposable publication target:
  missing evidence, wrong digest, wrong artifact/commit and unapproved
  records refuse upload. With valid evidence, the uploaded bytes equal
  the staged archive, without rebuilding, and the resulting release is
  immutable. Test the promotion entry point used by both triggers.
  For both triggers, absent, untrusted or mismatched host provenance or
  smoke binding must also refuse upload, including a correctly stamped
  launcher lacking verified byte provenance. Verify the signed host
  manifest and both smoke-host receipts in the broker's promotion gate.
  Bind the plugin repository, exact destination tag and tag commit, and
  package version. Resolve the destination tag before upload; its commit,
  normalized version and the verified archive manifest must match approval.
  Both triggers reject with zero uploads when an otherwise valid approval
  is supplied for a different destination tag at the same commit.
  On both triggers, verify live Stable host-release and asset bindings
  before upload and before finalization, not just signed receipts.
  Qualify asset A, then replace it at the same version/commit, withdraw
  the release, or change it to prerelease without changing the receipt.
  Each blocks publication; unchanged A passes. Cover changes both before
  upload and while the release is still draft. Staged hosts never qualify.
  For both triggers, hold finalization after the last host check and
  attempt normal host withdrawal, reclassification and asset replacement
  through the release authority. Assert they cannot overlap a successful
  publish; if exclusive authority is unavailable, no draft becomes public.
  Verify provider-enforced update/delete protection and a separate
  creation rule for the tagger only. The publisher cannot administer or
  bypass either rule. After the last client check, hold finalization and
  attempt tag movement/deletion as the publisher; the provider refuses
  both. Separately make the tag absent behind that barrier and require
  the provider to refuse implicit creation at finalization with the
  publisher identity; the draft never becomes public. Exercise both
  triggers. This test keeps creation protection active; loss of the trusted
  policy boundary requires provider-atomic ref validation or no publish.
  For both triggers, verify the exact draft ID, approved tag and uploaded
  archive bytes before finalizing by ID. Reject a different draft,
  conflicting tag association or different archive bytes with no public
  release. Hold one writer and exercise the other trigger and recovery;
  neither can change the draft before provider-confirmed completion.
  On the disposable GitHub target use the separate Administration-read
  identity for the fresh effective-immutability check, including recovery.
  Require positive publication under that split. Tag, manual and recovered
  drafts with disabled or unreadable policy must stay private. Verify that
  the policy hold lasts through confirmed finalization.
- Journal each operation and writer epoch using compare-and-set. Drop
  create, upload and finalize acknowledgements after provider receipt and
  terminate the sender. Try tag, manual and recovery successors. None may
  mutate while the old sender retains provider authority or its action
  is unresolved. After fencing and authoritative reconciliation, resume
  only the original IDs. Reject a same-digest asset with a different ID.
  Separately prove authoritative terminal failure/non-creation and that
  only then may a new mutation proceed. In both proofs discard the entire
  provider response, including request ID. Use only the durable pre-send
  intent and independently obtained provider evidence to recover the exact
  IDs or prove terminal non-creation. A fault seam verifies blocking, not
  the evidence source. No production release-admission change without that proof.
  Verify the immutable result's tag, peeled commit and asset digest
  before handing off to the registry.
- Before publication, complete sign-in and verify callback URI and label
  on a stamped v2 host using the candidate archive. The stamped pre-v2 host
  must reject it with the version-gate reason and never activate it.
  Own `scripts/verify-sso-smoke-hosts.mjs`. It verifies a release-team
  signed manifest using a pinned trusted key, resolves the exact GitHub
  published Stable assets, verifies signed tags and peeled commits, and checks their
  source identity, archive checksums, extracted executable digests and
  expected launcher stamps as specified in the deployment design.
  Require both archives and extracted binaries to pass byte verification
  before launching either. The verifier extracts to private staging and
  writes `v2/kandev`, `pre-v2/kandev` and `host-evidence.json` there.
  Smoke uses those files and records their genuine raw `vX.Y.Z` stamps.
  Reject unbound executables, wrong asset identity, archive or executable
  mismatch, or invalid signature before launch. Qualify only after the
  first v2 Stable host ships. Use that actual asset and the independently
  pinned highest supported pre-v2 Stable predecessor. Reject a staged
  host or differing published bytes under the same version and commit.
  Changed published bytes require fresh smoke and approval from the actual
  asset. Reject both too-low and too-high manifest minima even if version
  bracketing alone would pass.
  Compare the actual floor with Task 06's staged floor receipt. A mismatch
  rejects that digest; qualify a newly staged candidate with fresh
  receipts instead. Never rebuild a digest already approved for release.
- Smoke that same candidate against a dedicated Authentik application before
  any public release or registry entry. Record the archive SHA-256, staged
  artifact ID, plugin repository, exact destination tag, tag commit,
  manifest version, both host provenance receipts, observed digests/raw
  stamps and outcomes. Approve that bound record and publish the immutable
  release only at that protected destination. After release, verify the
  immutable tag, peeled commit and archive digest, then
  review and merge its exact tag and SHA-256 as `approved_release_tag` and
  `approved_package_sha256` in `plugins.yaml`.
- The common registry builder requires this pair for the official OIDC ID and
  repository. Test exact match, missing or malformed approval, mutable
  release, wrong tag/digest, an unapproved newer release, retention on
  transient verification failure (same approved binding only), and no
  fallback on confirmed mismatch, changed approval or delisting. A bad
  proposed pointer fails PR validation. Other plugins retain the ordinary
  latest-release resolver.
- Use the new `plugin-registry-pages-v2` group with GitHub Actions `queue: max`
  for direct, scheduled, star-refresh and release-poll publication. PR and
  non-default validation and all pre-gate revisions stay out of that group.
  Reconcile the current default branch after acquiring the publication
  slot. Bind staged bytes to allowlist revision, digest, run ID and
  attempt, and check those inputs before
  Pages deploy. Exercise delayed A and deploy-only reruns after B or
  delisting for all entry points; only a full rerun may build again.
- On a disposable GitHub fixture with the production workflow topology,
  hold the publication slot with A served, queue the withdrawal, then
  enqueue a stale v2 rerun and current PR validation. Also rerun the full
  pre-gate workflow from both a historical default-branch run and a
  historical PR run; each uses the original legacy group. Assert the
  withdrawal remains queued in v2. Release the slot. Even with
  replacement verification failing, confirm the withdrawal run completes
  and the served successor excludes A without waiting for a schedule.
  Verify PR validation never joined the publication queue.
- Before retiring the production legacy publisher, record provider
  documentation or confirmation and demonstrate two acknowledged creates
  at the same SHA using different artifacts on disposable GitHub Pages.
  Use the actual submitter and separate journal service. Pass reserve,
  acknowledge and resolve through the service for both artifacts under
  the real OIDC job role and repeat the path with the recovery grant.
  A fresh verifier must look up both saved handles using only its own
  Actions/Pages read identity, prove each artifact binding and terminal
  outcome, and resolve after upload expiry from saved evidence. No caller
  verdicts, SHA/latest lookup or credential borrowing. Record the
  lost-response incident path separately.
  Record production-equivalent evidence that normal sender credentials
  expire or are invalidated at the provider, independent of job conclusion.
  If either routine proof fails, leave legacy production and the registry
  unchanged; require a separately approved supported design before cutover.
- Rehearse the environment cutover in the disposable GitHub fixture with
  the pre-gate workflow on the default branch's history. First precreate
  `github-pages-registry-v2` with no eligible refs and no bypass, and verify
  those settings before landing the new YAML. Hold a legacy deploy job
  after environment admission but before the Pages call. Submit one
  legacy contender and record its run ID and pending status behind the
  holder before locking and retaining `github-pages` with no eligible
  refs or bypass. Do not submit the historical rerun yet. Land the new
  YAML while the holder is active. Verify the
  resulting v2 attempt is denied by its environment and creates no Pages
  deployment. An empty deployment list must not unblock v2. Release the
  holder; confirm its job ended and the deployment it created is terminal.
  Confirm the queued contender reaches the legacy environment and is
  denied by policy after slot release. Only then submit a separate full
  rerun of the pre-gate revision and verify environment denial again.
  Concurrency cancellation does not count for either case. After both
  denials, allow the protected default branch in v2 and run the full
  workflow. It must withdraw A even if replacement verification fails. Record
  environment settings, the contender's pre-lock pending status and run
  ID, both policy denials, job conclusions, Pages deployment IDs and
  terminal statuses, and the served successor before production cutover.
- Before permanently locking production legacy admission, record a read-only
  Actions/Pages inventory, attempt-specific reconciliation for already-ended
  jobs, and available evidence for jobs still admitted. In the fixture,
  an already-ended unresolved legacy attempt must prevent the lock itself.
  Separately introduce a new ambiguity after a successful preflight;
  reconcile the post-lock delta and require v2 to remain closed until the
  new attempt is accounted for. Neither fixture evidence nor preflight
  substitutes for the production drain and denial below.
- Before the production lock, add and rehearse a denial-only manual mode
  in the retained default-branch legacy workflow. Its dedicated job targets
  `github-pages` without requiring a build or possessing publish permission.
  Verify normal legacy publication still works, and deliberately allow
  the evidence job in the disposable fixture to prove it cannot upload
  an artifact, run the normal publisher, or create a Pages deployment.
  Give direct evidence dispatches their own workflow-level concurrency
  key, distinct from both publisher groups. In the locked fixture after
  sender reconciliation, resolve the actual workflow concurrency
  expressions in a contract test: all three evaluated keys must differ.
  In the disposable repository only, stage the unchanged v2 publication
  entry point under a separate workflow path on the same protected
  default branch as the retained legacy workflow. Keep v2 admission
  closed. Dispatch both real entry points and hold their builds before
  environment admission. Record holder run IDs, refs and resolved keys;
  a validation or non-default-branch run does not qualify. Dispatch
  evidence mode, then enqueue another ordinary legacy run. Before either
  holder is released, require actual policy denial for the exact
  protected-default-branch evidence run. Verify no build, upload,
  publisher job or Pages deployment for that dispatch. Do not stage
  parallel entry points in production.
- Separately rehearse production ordering with a post-lock delta delayed
  beyond historical rerun eligibility. After reconciliation, leave legacy
  package verification failing and dispatch the evidence mode without
  reopening legacy. Require actual GitHub environment denial for that job
  and zero Pages creates; skip or cancellation does not count. In production
  require the same evidence and the lock/no-bypass attestation before
  replacing the workflow or opening v2. A fixture result cannot substitute.
- Exercise lost Pages-create acknowledgement in the legacy drain and v2
  publication, with a disposable fixture or a fault seam that accepts the
  create remotely but withholds the response. End the runner attempt with
  the remote result unresolved. Prove v2 cannot open during legacy drain
  and a v2 successor sends no create despite receiving the queue slot.
  Present an earlier successful lookup for the same Git SHA and a different
  artifact, including a full rerun. It must not clear either fence. Resume
  only with attempt-specific evidence accepted by the real recovery path.
  A controlled fault seam may exercise the unresolved state but cannot
  invent a provider handle or substitute for GitHub Support evidence.
  Missing legacy Actions history, failed lookup, timeout, cancellation
  and a deploy-only rerun do not clear the fence.
- Exercise a previously served A, now replaced by B that fails archive
  verification or removed while an unrelated package fails verification.
  Invalid PRs fail; the trusted deploy path publishes a validated successor
  index without A, not merely a resolver result with A omitted. Check
  retention of still-eligible rows and the no-trusted-prior case. Ensure
  all fallback artifacts pass the same branch/attempt freshness check.
  Run a paired regression: an ordinary all-failed rebuild without changes
  to listing approval preserves the last published catalog; a mandatory
  withdrawal with zero verified replacements publishes without A.
  Use the actual journal-backed resolver: deploy A after an older successful
  release without A, then supply the valid older receipt and prove the
  resolver still selects A. With no approval change and all packages failing
  verification, preserve that positively verified A baseline. Next delist
  A and fail every replacement; the served successor must exclude A.
  Separately make the baseline unprovable with no unresolved create and
  require a safe successor with no retained rows. Verify that expired
  Actions artifacts do not erase the journal's catalog and allowlist.
  Verify stale journal writes cannot reserve or resolve an intent and that
  the committed receipt binds the actual upload and Pages deployment to
  both snapshot digests across runs and reruns.
- Pin separate publisher and recovery job identities. Exercise both with
  the real grant; a credentialed sibling from the same caller, ref, run
  and attempt must be denied with no journal mutation.
  Journal and deploy with `contents: read`; prove the journal has neither
  GitHub write credentials nor access to the release App. With the
  authorized role and current CAS head, try to substitute another run,
  attempt, artifact, snapshot or deployment handle, or resolve before
  provider confirmation. Require unchanged state. Reject stale CAS,
  raw writes, other refs, release mutations and PR/build/legacy identities.
- Interrupt v2 after the acknowledged create's correlation evidence is saved
  to the unresolved journal entry but before a terminal receipt is written.
  Let the remote deployment succeed and expire or remove the upload.
  Resolve from the saved provider handle and snapshots without resubmitting
  or escalating an already-acknowledged request as a lost response.
  Verify ordinary all-failed preservation and mandatory withdrawal using
  the recovered baseline.
- Lose the acknowledgement journal write result after receiving the Pages
  response. Exercise a never-committed CAS with the same live submitter
  still holding the exact handle, a committed CAS with its response lost,
  and submitter termination with no durable handle. The first saves the
  identical evidence by CAS; the second uses the matching durable handle;
  the third remains fenced for incident recovery. Conflicting ownership,
  state, or handle must stop the write. Assert no duplicate create.
- Rehearse manual Pages recovery with an admitted v2 job and an unresolved
  create. Closing admission is insufficient: neither manual mutation nor
  baseline invalidation may proceed until jobs end and creates reconcile.
  Then invalidate the baseline under exclusive recovery ownership and
  durably reserve the manual create under that epoch. Hold the tracked
  owner after reservation but before transmission. Even apparent
  non-creation must not permit takeover or reopening while that owner
  can still send. Record job termination and loss of Pages write access
  (or independently revoke that access), then reconcile the request.
  Also interrupt an owner after send but before acknowledgement and
  prove no successor can send or reopen until authoritative reconciliation.
  Confirm terminal state, end recovery ownership, and reopen. Verify a
  late old receipt cannot restore the baseline and the next run uses a
  verified new receipt or publishes without retention.
- Apply the pre-transmission hold to an ordinary v2 sender as well.
  Exercise both a waiting ordinary successor and entry into manual recovery.
  Apparent non-creation and queue release must not permit progress while
  the former sender has Pages write access. Verify provider-side loss of
  that access, then reconcile the exact attempt. If a request was already
  submitted and is still pending, both paths stay blocked until its
  authoritative outcome is known.
- Exercise the real journal and handoff path after intent resolution.
  Record a terminal result and concluded job without proof that its Pages
  credential expired or was revoked. Assert that the sender record remains
  present and that ordinary handoff, entry to manual recovery, and recovery
  handoff/reopen each stay blocked. Supply provider fence evidence for that
  sender and verify each respective path can proceed.
- The poller skips pinned entries. Merging an approved pointer triggers
  the ordinary rebuild.

## Verification

Before changing production admission, the verifier compares signed
evidence against the approved provider-derived writer and existing
operation inventory, replacement operation/role catalog and fresh
effective grant snapshot. Check all expected rows and legacy outcomes;
reject missing, duplicate, stale or failing evidence. Bind maintainer
authorization to that exact receipt. Re-read provider state in both
phases, not just the signed record. The policy administrator verifies
the pre-lock receipt immediately before locking under the freeze, then
runs the post-lock check against the expected successor grants and
drain evidence before opening promotion:

```bash
: "${SSO_RELEASE_PREFLIGHT:?Signed pre-lock receipt}"
: "${SSO_RELEASE_DRAIN:?Signed post-lock reconciliation evidence}"
node scripts/release/verify-release-authority-preflight.mjs --phase post-lock \
  --evidence "$SSO_RELEASE_PREFLIGHT" --drain-evidence "$SSO_RELEASE_DRAIN"
```

```bash
set -e -o pipefail
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test plugin-registry/*.test.mjs
: "${SSO_RELEASE_PREFLIGHT:?Signed operation matrix and production legacy inventory}"
node scripts/release/verify-release-authority-preflight.mjs --phase pre-lock --evidence "$SSO_RELEASE_PREFLIGHT"
: "${OIDC_REPO:?Checkout of kdlbs/kandev-plugin-oidc}"
(cd "$OIDC_REPO" && node --test scripts/promote-release.test.mjs)
: "${OIDC_ARCHIVE:?Absolute path to the verified official plugin archive}"
: "${SSO_HOST_MANIFEST:?Path to the release-team signed smoke-host manifest}"
: "${TMPDIR:?Set TMPDIR to the verified cache-drive temp directory}"
stage=$(mktemp -d "$TMPDIR/sso-smoke.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
node scripts/verify-sso-smoke-hosts.mjs --manifest "$SSO_HOST_MANIFEST" --output "$stage"
export OIDC_ARCHIVE V2_KANDEV="$stage/v2/kandev" PRE_V2_KANDEV="$stage/pre-v2/kandev"
cat "$stage/host-evidence.json"
sha256sum "$OIDC_ARCHIVE" "$V2_KANDEV" "$PRE_V2_KANDEV"
(cd apps && pnpm install --frozen-lockfile)
report="$stage/playwright.json"
export KANDEV_E2E_SSO_OFFICIAL_PACKAGE=1 PLAYWRIGHT_JSON_OUTPUT_FILE="$report"
(cd apps/web && pnpm e2e:run --host --project sso-official-package -- --reporter=json)
jq -e '
  [.suites[] | .. | objects | select(has("tests")) |
    .title as $title | .tests[] |
    {title: $title, status, expectedStatus, final: .results[-1].status}] as $cases |
  ($cases | length == 2 and all(.[]; .status == "expected" and
    .expectedStatus == "passed" and .final == "passed"))
  and ((["stamped v2 sign-in","stamped pre-v2 rejection"] - [$cases[].title]) | length == 0)
' "$report"
git diff --check -- docs
```

## Files likely touched

- `docs/public/{authentication,organizations,team-access,plugins,plugins-marketplace,plugins-manifest,plugins-authoring}.md`
- `docs/specs/auth/requirements/auth.md` and
  `docs/specs/auth/system-design/credential-lookup-failures.md`
- `docs/specs/agents/requirements/runtime-updates.md`,
  `docs/specs/agents/system-design/runtime-updates-01.md` and
  `.github/workflows/update-agent-runtime-pins.yml` for the scoped writer
  and exact-head check contract.
- `docs/specs/plugins/requirements/marketplace.md` and
  `docs/specs/plugins/system-design/{marketplace,native-plugin-attribution,plugins-01}.md`
- Amendment notes in `docs/decisions/0050-plugin-external-auth-capability.md`,
  `docs/decisions/2026-07-24-opt-in-authentication.md` and
  `docs/decisions/2026-08-30-central-curated-plugin-release-polling.md`.
- `apps/web/e2e/tests/auth/sso-official-package.spec.ts` gives the artifact
  tests explicit titles as above, checks the normalized archive minimum
  equals the independently pinned first v2 Stable floor, and proves the
  exact verified hosts and archive bytes actually ran.
  No fallback to default fixtures or skip for missing inputs. Exclude it
  from stock projects; add the `sso-official-package` project only when
  explicitly enabled before discovery. Link the same digest to the manual
  Authentik evidence before publishing.
- `plugin-registry/{plugins.yaml,schema.json,build-index.mjs,check-releases.mjs,README.md}`
  and registry automation tests. Emit the approved `package_sha256` only
  after comparing it to the verified bytes at the release URL.
- `.github/workflows/plugin-registry-{index,release-poll,stars}.yml` and the
  registry workflow/publication contract tests.
- `.github/workflows/release.yml`, `scripts/release/`, provider credential
  policy and the cross-repository authority acceptance tests.
- `scripts/release/verify-release-authority-preflight.mjs` and tests that
  reject omissions, mismatched identities and unresolved production evidence.
- Plugin repository tag/manual promotion workflows and integration tests
  against the broker. Candidate production remains in Task 06.

## Dependencies

Tasks 02 through 06.

## Risks

- The `email_verified` default in Authentik is [INFERENCE]. Confirm it during
  the manual run.

## Parallelism

`sequential`

## Inputs

- `docs/public/README.md` and `/docs-maintainer`.

## Results

The release tooling is in `382dc055607d07719547047a2e72b1a430287bcc` and
`902a097132d72d40b1f2d5d5f178238ad4efab44`. It adds the signed preflight
and Stable-host verifiers, pinned Actions role checks, a SQLite release
operation journal and HTTP promotion broker, a journal-backed Pages
resolver and publisher, and exact immutable registry
pin verification. The legacy workflow gains a manual denial-only job
without build, upload, Pages write, or OIDC permission. The ordinary
legacy publisher and registry allowlist remain in use.

- `python3 scripts/list-docs.py validate` validated 469 decisions and
  2,141 specifications. `python3 scripts/lint-spec-files.py --all`,
  `node scripts/validate-public-docs.mjs` (56 pages), and
  `git diff --check -- docs` passed.
- `node --test plugin-registry/*.test.mjs` passed 66 tests. Together with
  the focused host release checks, 84 tests passed, zero skips. They used
  disposable SQLite journals and controlled provider responses. They do
  not prove GitHub mutation, exact correlation, environment denial,
  authority fencing, or immutability.
- In the separate plugin checkout at
  `fc539a40dde9386ed6ea0f0105a4ace483be978c`,
  `node --test scripts/promote-release.test.mjs` passed six cases, zero
  skips. Tag and manual requests denied mismatched evidence or submitted
  the exact archive to the disposable test authority. No trigger was
  attached to the official repository.
- `pnpm e2e:run --host --project sso-official-package -- --reporter=json`
  rebuilt the fixtures and passed both named checks with zero skips. The
  `jq -e` verdict was `true`; focused TypeScript and web lint passed.
  The run used the real separate adapter archive, SHA-256
  `f7343403b635ab503f8df1ae4dfec2697400f1768fe2e91c854686aca2e9fda5`,
  a local HTTPS OIDC provider and two locally stamped builds of the same
  host source. This proves browser sign-in and version-gate behavior in
  the rehearsal, not independently published Stable provenance or
  dedicated Authentik qualification.

The exact pre-lock and post-lock shell gates stopped at the missing
`SSO_RELEASE_PREFLIGHT` input (exit 127). Invoked separately, both
verifiers exited 1 without independently pinned evidence keys. The
Stable-host verifier also exited 1 without its signed manifest and
trusted key; the Playwright rehearsal did not replace that verification.
The local journals and drivers are not wired to a production provider
adapter or to replacement release, runtime-pin, or Pages v2 workflow jobs.
That wiring remains gated on a real disposable
repository pair and protected identities, provider-derived operation
inventory and writer/fencing evidence, live drain and denial receipts, and
independently confirmed Pages correlation beyond artifact expiry. Official
plugin qualification also requires the protected staged archive, first
published SSO-enabled Stable host, highest supported published pre-v2
predecessor, and dedicated Authentik run. Nothing changed in live
admission, credentials, Pages, tags, artifact publication, or the registry
allowlist.
