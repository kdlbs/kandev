---
id: "01-ownership-policy"
title: "Ownership, policy, and persistence"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.1
  - AC-WORKSPACES-ORG-SECRETS-001.2
  - AC-WORKSPACES-ORG-SECRETS-001.3
  - AC-WORKSPACES-ORG-SECRETS-001.4
  - AC-WORKSPACES-ORG-SECRETS-006.1
  - AC-WORKSPACES-ORG-SECRETS-006.2
  - AC-WORKSPACES-ORG-SECRETS-006.3
  - AC-WORKSPACES-ORG-SECRETS-006.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 01: Ownership, policy, and persistence

## Summary and scope

Extend the existing secrets store/service with org CRUD authority, policy evaluation, atomic workspace eligibility, tenant ownership/default assignment, and durable use ownership. This is the prerequisite for every consumer. Read the design's authority and persistence sections and the [plan histories](plan.md#reachable-histories-and-decisive-evidence).

Implement fresh initialization and existing-row preservation separately. Add replayable SQLite/PostgreSQL migrations, tenant-scoped org methods, ownership checks, user-visible-store forwarding/internal-ID rejection, atomic value/policy/allowlist updates, and policy-aware metadata checks. Add a narrow default-org startup assignment at the existing org initialization owner. Preserve inaccessible selections during visible edits; reject newly targeted inaccessible workspaces. Include workspace/tenant deletion ownership and org copy/move rejection. Extend required-store descriptors, conformance, and tagged upgrade fixtures as required.

Exclude native profile/MCP/repo UI integration, runtime delivery wiring, new encryption/tenant infrastructure, and live database changes.

## Acceptance

1. Real service CRUD uses the matrix, denies missing/foreign/operator/synthetic authority, and atomically preserves all fields on rejection. Personal and Shared query behavior remains unchanged.
2. Fresh DB, legacy upgrade, same-DB replay, and Organizations off -> on -> replay -> off preserve assigned ownership/value/timestamps while assigning only previously unassigned org rows. No empty-tenant wildcard or cross-tenant default leak exists.
3. Stored org use ownership survives value deletion; workspace cleanup preserves org values in other workspaces. Concurrent allowed-workspace edits preserve inaccessible entries in PostgreSQL as well as SQLite.

## Likely files and risks

`internal/secrets/{models,service,sqlite_store,shared_store,user_visible_store,store}.go` plus focused new org files/tests; `internal/org/service.go`; backend startup wiring; `internal/persistence/{requiredstores,storeconformance}`; existing upgrade fixtures/manifests. Paths are under `apps/backend/`. Existing org identity is implemented but the current secrets table has no tenant column. Required migration ordering is a behavioral prerequisite, not established by documentation alone.

## Verification

Run from repository root after adding proposed `TestOrgSecretCreationAndReplay`, `TestOrgSecretDefaultOrgTransition`, `TestOrgSecretPolicyMatrix`, and `TestOrgSecretAtomicEligibilityUpdate` cases in existing package harnesses. Do not manually initialize new fields in a readback fixture to claim the creation writer initialized them.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/secrets ./internal/org ./internal/authz ./internal/persistence/storeconformance -run 'OrgSecret|SharedSecret|PersonalQueries|DefaultOrg|Tenan|Replay|Conformance|Upgrade' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The `Upgrade` selection includes existing `TestUpgradeFixtureManifest` and `TestPreviousStableUpgrade` plus their fixtures. Repeat the same relevant tests with an isolated `KANDEV_TEST_POSTGRES_DSN` supplied through the environment; confirm they execute instead of skip. Include a real multi-connection eligibility update/rollback test where transactional read-modify-write is introduced. Do not run production migration experiments.

## Dependencies and decision boundary

None. Before task 02, the normal org initialization -> assignment commit -> tenant-scoped read history must pass. If startup dependency ordering cannot support it, revisit the narrow adapter here before consumer work. Do not widen all secret access or implement the full draft multi-tenancy design to bypass the problem.

## Results

Implemented under the December 8 explicit Ship request. No commit, push, pull request, deployment, live database migration, or live credential was used.

- Added organization ownership, exact tenant matching, separate policy and selected-workspace metadata, encrypted atomic writes, and replayable SQLite/PostgreSQL migrations. Ordinary personal store queries remain restricted to personal rows. New organization IDs use the native `org-secret:` namespace so missing direct references remain distinguishable without a second persistence owner.
- Added central administrator CRUD/reveal, current-account refresh, current-tenant metadata/reference checks, workspace-aware policy evaluation, profile-default metadata validation, and validation-only readability without value release or ledger writes. Authentication-disabled optional picker listings preserve personal behavior.
- Merged visible replacement selections with hidden existing eligibility inside the transaction; newly targeted workspaces require current reach. PostgreSQL serializes secret revisions and coordinates eligibility writes with existing workspace lifecycle locks. A rejected value/eligibility request preserves version and plaintext. A real competing tenant deletion cannot make a stale update resurrect eligibility.
- Added the narrow `org.Service.SetSecretLifecycle` adapter. Normal default-org initialization commits assignment of only unassigned organization rows before returning; replay/toggle histories preserve IDs, values, policies, foreign tenants, and timestamps. Parent-owned backend startup wiring installs this adapter before initialization.
- Extended the existing exposure ledger with durable ownership, preserving the organization marker after value deletion. Workspace cleanup removes that workspace's eligibility and Shared uses while retaining central values and conservative org exposure evidence, including surviving tasks transferred elsewhere. Central usage metadata redacts inaccessible workspace/task/account/input context. Tenant cleanup remains within the existing organization lifecycle; already admitted calls may finish, and this does not claim immediate cancellation or a redesign of tenant deletion admission.
- Updated required-store inventory, owning API conformance actions, and additive post-upgrade manifest expectations. Historical explicit-tag SQL fixtures and checksums remain unchanged.

### RED and GREEN evidence

Behavioral RED was observed before the corresponding changes: organization creation rejected ownership; initialized tenant lookup could not find unassigned rows; generic management did not route organization references; unreadable validation and invalid allowlist-policy updates were accepted; the optional auth-disabled picker failed; new IDs lacked stable organization classification; and a real PostgreSQL update racing tenant deletion reported success and restored orphan eligibility. Focused regressions passed after each correction.

Final verification uses isolated synthetic SQLite and PostgreSQL fixtures. PostgreSQL tests ran, rather than skipped. The concurrency regression uses four pooled connections and observes the exact pending PostgreSQL advisory lock before releasing the first transaction; it then proves both updates survive. Another real multi-connection regression proves rollback when tenant cleanup wins after the update snapshot.

Commands completed from the repository root, with the isolated PostgreSQL DSN supplied through the environment:

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/secrets ./internal/org ./internal/authz -count=1)
(cd apps/backend && go test -v -trimpath -race -tags fts5 ./internal/persistence/storeconformance -run '^TestStoreConformance$/(sqlite3|pgx)/secrets$|^TestUpgradeFixtureManifest$|^TestPreviousStableUpgrade$' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --check
```

The anchored tagged upgrade check passed SQLite and PostgreSQL, including all current owning API upgrade scenarios and schema replay (95.77 seconds). Secret adapter fresh/replay/CRUD/timestamp/conflict/transaction checks passed both engines; they were rerun after the final storage guard. Changed-Go lint passed with zero issues using `bash scripts/lint-go-changed` on the owned Go files. The earlier broad-match diagnostic run was interrupted before completion; no pass is claimed for that attempt or the unrelated additional backfill regression.

The complete secrets and authorization packages passed under `-race` with the keyword-form PostgreSQL DSN (4.409 and 3.491 seconds; `org` has no package-local tests and is exercised by the cross-owner transition history). Documentation inventory validation and specification lint also passed at this checkpoint. The full catalog-wide conformance sweep and final shared integration checks remain primary-session work. The parent owns HTTP integration, runtime consumers/admission, full startup wiring, and shared plan/specification results. Native organization use does not itself establish provider acceptance or deployment.

### Verification environment note

The existing PostgreSQL transfer fixtures append keyword connection options. Their full-package checks require a keyword-form `KANDEV_TEST_POSTGRES_DSN`; a URL-form DSN caused fixture setup failures before behavior ran. The new organization fixtures and standard conformance fixtures support either form through `testutil.OpenIsolatedPostgres`.


### Review remediation

Three focused regressions reproduced the reviewed defects before their fixes:

- A task delivered an org value in workspace A, then moved through the real task repository transfer writer to B. An A-only administrator incorrectly received the current B title/task/session metadata, and cleanup of A erased the surviving task's exposure. Current audit projections authorize both historical workspace reach and the current task workspace from one canonical task/title snapshot. Current B access restores visible title metadata; inaccessible task context remains redacted. Workspace cleanup preserves org exposure and keeps existing Shared cleanup behavior.
- The real transfer history also exposed an existing transfer relation-inventory rejection for `shared_secret_uses`. The primary session added its captured-workspace preservation classification; audit attribution remains A after the transfer.
- A real PostgreSQL update prevalidated a newly selected workspace, blocked at its lifecycle lock, and then accepted it after a concurrent transaction deleted it. Submitted IDs are now revalidated within the locked merge before any value/policy/eligibility write. The regression verifies unchanged version/value/eligibility and a denied request.

The production wiring adds only `SetOrgSecretTaskMetadataResolver` in `backendapp/main.go`, beside existing secret authority/enrichment setup. The resolver supplies workspace and title from the same task lookup; authorization never precedes a second mutable title lookup. Missing/unavailable task metadata is conservatively redacted. No task-specific ledger purge existed in the prior owner, and this remediation adds none.

Targeted final race-enabled SQLite/real PostgreSQL regressions passed:

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/secrets -run '^TestOrgSecret(TransferredTaskUsagePrivacyAndWorkspaceCleanup|PostgresRevalidatesSubmittedWorkspaceAfterDeletion|UsesAndWorkspaceCleanup|AtomicEligibilityUpdate)$' -count=1)
```

Result: passed in 3.980 seconds after the final merge-helper refactor. The focused `backendapp` organization lifecycle test also compiled the new audit resolver wiring and passed in 1.699 seconds. The primary session owns the final integrated review and broader verification.

Final cleanup refinement: task exposure must outlive an individually deleted value, while tenant deletion must still identify that history. The existing ledger therefore retains a private tenant discriminator on org rows; no parallel ledger or new lifecycle owner is introduced. Default-org initialization assigns unscoped org history as well as remaining values, preserving timestamps and foreign/Shared rows. The owning cleanup regression covers deliver -> force-delete -> tenant-delete.

### Retained-history tenant cleanup

A final lifecycle review identified a concrete cleanup consumer for private tenant attribution on the existing exposure ledger: after force-deleting the source value, organization cleanup could no longer derive the history's tenant by joining the absent secret. The native service regression reproduced retained own-tenant rows after cleanup on SQLite and PostgreSQL before the fix.

`SharedSecretUse.OrgID` is now private (`json:"-"`) and persisted through a required, replayable `shared_secret_uses.org_id` migration. Runtime org delivery records the refreshed account's exact tenant; Shared delivery keeps its existing behavior. All ledger read projections preserve attribution. Tenant cleanup matches the ledger's own tenant and ownership, so force-deleted sources no longer orphan cleanup while foreign-org and Shared histories survive.

Default-org assignment updates unassigned org values and all unassigned org histories in one transaction, including histories whose source value was previously deleted. Assigned foreign tenants, IDs, values, and timestamps remain unchanged across initialization, replay, and Organizations toggles. SQLite trigger and PostgreSQL constraint failure injection at the ledger update prove that failed history assignment also rolls back the value row's tenant assignment.

The explicit-tag upgrade manifest now requires the ledger tenant column; the historical SQL fixtures/checksums and schema-owner inventory are unchanged. Focused SQLite/PostgreSQL race tests cover native delivery, refreshed-tenant attribution, force deletion, tenant cleanup, implicit default-org transition, replay, and failed-assignment rollback. The primary session owns the final catalog-wide conformance run after this schema addition.

Final focused command (isolated keyword-form PostgreSQL DSN supplied through the environment):

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/secrets -run 'OrgSecret|SharedSecret|Replay' -count=1)
```

Passed in 5.040 seconds with PostgreSQL cases executed. Owned changed-Go lint passed with zero issues; `git diff --check` passed. No broad conformance sweep was repeated in this subtask.

### PostgreSQL CI fixup

Org creation returns the timestamps stored by the transaction. PostgreSQL stores
microseconds, so the response must use the stored values. The legacy upgrade test
compares personal and Shared timestamps from reads before and after the migration.

The SQLite health test checks one confirmation cycle and its two warnings in
order. The test no longer depends on when the background loop sees cancellation.

From `apps/backend`, with an isolated PostgreSQL 16 `KANDEV_TEST_POSTGRES_DSN`:

```bash
GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/secrets ./internal/persistence/requiredstores -count=1 -timeout=5m
GOMAXPROCS=4 go run -trimpath ./cmd/sqlguard ./internal
GOMAXPROCS=4 go test -trimpath -race -p 2 -tags fts5 ./internal/persistence/storeconformance -count=1 -timeout=10m
```

Both packages passed, including the SQLite and PostgreSQL creation and upgrade
cases that failed in CI. SQLguard and the full storage conformance suite also
passed.
