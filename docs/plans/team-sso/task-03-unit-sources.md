---
id: "03-unit-sources"
specification_version: 1
title: "Preserve independent membership sources"
status: done
wave: 3
depends_on: ["02-account-lifecycle"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-003.1
  - AC-AUTH-SSO-003.2
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 03: Preserve independent membership sources

## Summary

Add separately attributable managed unit grants, effective access reads and scoped deletion guards. Deliver the schema in legacy-default mode and verify existing installations on populated databases.

## In scope

- Apply the additive orgunit-owned grant, link snapshot and user-generation schema after the user, auth, organization and base unit tables. Validate version, types, keys, references and indexes inside the serialized migration. Preserve legacy rows and credential behavior. Use the existing auth writer transaction for cross-store operations exercised in seeded tests.
- Store typed source and snapshot references and evaluate validity on every managed read. Match scope, deadline and generations before combining manual and managed candidates. Use the existing workspace resolver to add direct grants and ownership. Exercise the ordinary unit and workspace access paths with isolated seeded authority.
- Keep manual membership writes addressed to `unit_members`. Constrain managed sources by binding, link and rule. Guard referenced unit and tenant deletion before manual rows or tenant data are removed.
- Extend the hosted lifecycle workflow, checker and its Python tests with `verify unit-grants` and `verify upgrade --order 03`. Bind exact engine and scenario selectors and the order 03 pin, control, matrix and checkpoint expectations. Cover missing, duplicate, skipped, failed or mismatched results with negative tests.

## Out of scope

[Order 04](task-04-refresh.md) owns login reconciliation, claims-to-unit policy evaluation, revocation mutations, mapped-admin projection, protected write fencing, socket lifetime, and the durable deletion fence and scoped operator cleanup API for future grant and rule-target writers. Order 05 owns operator and membership UI. The adapter track owns provider work and integration at 06. Order 07 owns activation, rollout and production restore commands.

## Acceptance

- A valid managed role reaches current and future same-scope shared descendants, including ordinary workspace APIs, assignment and reader audiences. Moving out removes that inherited path. Existing role and owner checks govern protected writes and ownership.
- Each effective unit read resolves the strongest eligible source and preserves independent manual, direct and managed sources through downgrade, expiry, revocation and removal. Referenced deletion fails before effects and ignores unrelated tenants.
- A populated supported installation boots, restarts and recovers from interrupted migration or matched restore on SQLite and PostgreSQL with its previous login, sessions, settings, identities and access.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orgunit/models.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/service.go",
    "apps/backend/internal/orgunit/controller.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/backend/internal/orgunit/sso_grants_test.go",
    "apps/backend/internal/orgunit/sso_grants_projection_test.go",
    "apps/backend/internal/orgunit/maintainer_test.go",
    "apps/backend/internal/orgunit/store_test.go",
    "apps/backend/internal/authz/resolve.go",
    "apps/backend/internal/authz/roles.go",
    "apps/backend/internal/authz/maintainer_test.go",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/auth/store/sso_links.go",
    "apps/backend/internal/auth/store/sso_bindings.go",
    "apps/backend/internal/auth/store/mutation.go",
    "apps/backend/internal/org/controller.go",
    "apps/backend/internal/org/service.go",
    "apps/backend/internal/org/store.go",
    "apps/backend/internal/db/schema.go",
    "apps/backend/internal/task/service/service_access.go",
    "apps/backend/internal/task/service/service_members.go",
    "apps/backend/internal/task/service/service_unit_reach.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/orgunits.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/sso_unit_grants_test.go",
    "apps/backend/internal/backendapp/org_secret_postgres_test.go",
    "apps/backend/internal/backendapp/sso_account_lifecycle_test.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/adapters.go",
    "apps/backend/internal/persistence/storeconformance/owner_actions.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_access_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_legacy_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_precommit_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_prior_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-sqlite.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-postgres.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-03/manifest.json",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/scripts/sso_editor_clock_overlay.py"
  ],
  "scenarios": [
    {
      "id": "inherit",
      "ac": [
        "AC-AUTH-SSO-003.1"
      ],
      "setup": "SQLite and PostgreSQL host service fixtures with a same-tenant standard parent, existing and future descendants, a sibling, root, personal unit, standard unit beneath personal, suspended and foreign tenants, a maintainer and an independent mapped-admin-only account.",
      "action": "Seed a complete valid managed snapshot. Compare workspace detail, list, scope projection, unit list, eligible assignees and event reader IDs. Author a team workflow, attempt protected writes and ownership actions, move a workspace and subtree out, and re-read. Test forged or mismatched workspace placement and both binding scopes.",
      "expected": "Only same-scope shared descendants gain the maintainer role. New descendants inherit. Move-out and personal branches remove managed reach. Foreign and related negative entries stay out of list, assignment and reader results, and unreadable detail is 404. Protected owner-only changes have zero effects. Org admin alone supplies no workspace reach.",
      "check": "apps/backend/internal/backendapp/sso_unit_grants_test.go#TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points",
      "owner": "03-unit-sources",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL 16/18 services"
      ]
    },
    {
      "id": "overlap",
      "ac": [
        "AC-AUTH-SSO-003.2"
      ],
      "setup": "Manual unit viewer with provenance fields, direct workspace collaborator, two managed rules at one unit, a lower ancestor source, and independent grants for a different link, user and tenant.",
      "action": "Apply scoped test-fixture downgrade and removal of the strongest source. Repeat removal, remove the remaining current source, and exercise a separate manual SetMember and RemoveMember. Include tied roles and reversed source insertion order.",
      "expected": "Every effective read converges on the same maximum after each change. Direct collaborator and manual viewer survive the loss of managed sources. The other rule, link, user and tenant rows remain byte-equivalent, manual metadata survives managed mutations, and manual removal leaves managed rights intact.",
      "check": "apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/sources plus the source-loss assertions in TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points",
      "owner": "03-unit-sources",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL 16/18 services"
      ]
    },
    {
      "id": "validity-03",
      "ac": [
        "AC-AUTH-SSO-003.2"
      ],
      "setup": "An injected UTC clock, a valid shared snapshot and unrelated manual and managed rows. Isolated variants cover missing authority, inverted or over-eight-hour deadlines, disabled user, inactive tenant, binding revision mismatch, link and user generation mismatch, legacy mode and auth disabled.",
      "action": "Read just before, at and after expiry. Retain rows while advancing revision or generation. Test link revocation and disabling and re-enabling a user or binding with a retained old snapshot. Re-read all unit projections.",
      "expected": "Only a current in-scope source contributes before the deadline. Invalid, stale or non-active authority contributes zero managed reach even when rows remain. Re-enable restores ordinary eligibility and cannot revive old managed authority. Independent valid sources continue to rank.",
      "check": "apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/authority",
      "owner": "03-unit-sources",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL 16/18 services"
      ]
    },
    {
      "id": "delete-03",
      "ac": [
        "AC-AUTH-SSO-003.2"
      ],
      "setup": "Empty standard units in separate organizations with manual and managed rows, including expired and revoked sources. Place unrelated workspace, account and secret data in the referenced tenant.",
      "action": "Race one scoped unit delete against a managed reference insert in independent transactions. Attempt unit and tenant deletion with references. Use the fixture to clear only the matching managed references and retry. Exercise an unrelated empty unit and unreferenced tenant.",
      "expected": "A successful insert retains its target, or the competing insert fails when the target is gone. Both authorized refusals return HTTP 409 with scoped cleanup guidance and preserve manual rows. Tenant refusal occurs before workspace, user or secret cleanup. Fixture cleanup removes only the chosen sources. Existing deletion succeeds for unreferenced resources.",
      "check": "apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/unit-delete and apps/backend/internal/backendapp/sso_unit_grants_test.go#TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/tenant-delete",
      "owner": "03-unit-sources",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL 16/18 services"
      ]
    },
    {
      "id": "upgrade-03",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "setup": "Boot and populate the pinned #6012 historical host. Build the unchanged approved main control and exact order 03 candidate separately. Use isolated SQLite and PostgreSQL 16/18 fixtures and all five supported auth/tenancy modes on each engine.",
      "action": "Compare baseline with upgrade and two restarts. Fault DDL before the grant-schema commit and interrupt after that commit but before the outer version acknowledgement. Retry each checkpoint on the same database. Restore the matched pre-upgrade data, config, keys and legacy fixture with the historical binary on an isolated target.",
      "expected": "The candidate adds only the verified grant schema and one marker. The precommit failure leaves neither partial schema nor data changes. Postcommit replay keeps the exact committed shape and creates zero duplicate rows. At equal boot counts, data and credential and access probes agree with the controls, including current v1 login and sessions. Matched restore recovers the full prior behavior.",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility (order 03 in SSO Account Lifecycle Validation, jobs 03 / PostgreSQL 16 and 03 / PostgreSQL 18)",
      "owner": "03-unit-sources",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL 16/18 services",
        "pinned prior and unmodified control sources"
      ]
    },
    {
      "id": "upgrade-negative-03",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "setup": "Exact prior and candidate schema reports, a populated DB and a synthetic staged v2 adapter on a separate copy. A valid comparator input and equivalent checkpoint evidence are available.",
      "action": "Exercise unsupported preparation in the normal legacy boot. Replay a deliberately mismatched grant table, key or index. Run valid comparator input and mutations of an existing manual role, credential/access result, mode, grant emptiness, unexpected schema and a missing or skipped CI result.",
      "expected": "Legacy logins and credentials remain usable after the staged adapter case. Broken schema fails validation without advancing the marker. The comparator and Actions checker reject each corruption or absent observation, including a green process exit with a skipped case.",
      "check": "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go#TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03, apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/migration-replay and .github/scripts/sso_test_results_test.py",
      "owner": "03-unit-sources",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL 16/18 services",
        "pinned prior and unmodified control sources"
      ]
    }
  ]
}
```

## Verification

The highest-risk failure is stale or cross-tenant maintainer authority surviving in a bulk result, assignment lookup or event audience after it disappears from a direct read. Seed a strong managed source overlapping weaker independent sources and compare the ordinary entry points at an exact expiry boundary, after generation changes and after a subtree move. Write/read back team and protected resource checks. Keep this early checkpoint and the compatibility matrix at Implement. Proof is hosted on the authorized exact candidate. Keep a check pending if its runner, input or proof is missing.

| Scenario | Boundary | Required evidence |
| --- | --- | --- |
| inherit | 03 grant boundary and current/future placements | Unit and host role results plus denied requests and after-write resource state. |
| overlap | separate provenance and source loss | Per-step effective roles and before/after keyed manual, direct and managed row digests. |
| validity-03 | use-time eligibility | Controlled clock boundary and per-revision/generation readback for each projection. |
| delete-03 | deletion atomicity and locality | Both transaction outcomes and scoped row/tenant state before and after each refusal. |
| upgrade-03 | runtime compatibility and recovery | Five modes per engine, both PostgreSQL majors, version, shape, restore and redacted access probes. |
| upgrade-negative-03 | proof sensitivity | Usable legacy mode after unsupported preparation, separate named Go verdicts for the comparator and migration replay, and the Python checker's negative-fixture log. |

Use the full [compatibility release gate](plan.md#compatibility-release-gate). The new hosted jobs are `03 / PostgreSQL 16` and `03 / PostgreSQL 18` in the existing `SSO Account Lifecycle Validation` workflow. Each runs ten engine/mode cells, with five SQLite and five PostgreSQL cells on its configured major. On each engine cover auth off without tenancy, local authentication with tenancy off and on, and legacy plugin SSO with tenancy off and on. Seed local and legacy identity links, current and revoked sessions/PATs, ordinary and suspended tenants, disabled users, manual and direct grants, owned/personal/shared/foreign workspaces, settings, boards, tasks and messages. Include existing order 02 rows. Compare before probes mutate timestamps or account for each expected probe write at identical boot counts.

Set the historical pin to `79fe054cfb9111e0585be78526c5fd16822efee6` and record it in `upgrade-03/manifest.json` with fixture digests. The initial proposed control is unmodified `2414ef406edbf9efdad0f32394a96f1385e61e52`. Classify intervening mainline changes explicitly if the parent approves a newer control. Boot independent historical, control and candidate binaries. Keep order 01 and 02 selectors and historical pins intact. Extend the comparator with a strict order 03 delta over those contracts. Compare every preexisting table, schema definition and row on the control basis. Allow `sso_unit_grant_schema_version`, the three new empty orgunit tables `sso_unit_grants`, `sso_unit_link_authority` and `sso_unit_user_grant_generations` with their declared keys and indexes, and the outer binary-version marker after successful boot. A shape mismatch or missing evidence must fail validation. Use the existing source-guarded editor clock overlay only where its input identity matches. Probe readiness, setup, settings, old and new credentials, login discovery, actual legacy fixture login, account IDs, manual and direct roles, workspace operations and denied access. For restore use a fresh isolated database and the matched historical binary/configuration, with SQLite's supported backup path or a consistent PostgreSQL copy. Keep old processes fenced from the candidate DB.

Reuse the read-only `pull_request` workflow for `main`, with explicit order 03 paths for orgunit, task access, org deletion, persistence, the Team SSO docs and checker. Keep exact PR-head checkout and `persist-credentials: false`. Retain job names, engine versions, workflow and checkout SHA, both pinned inputs, Go JSONL, redacted comparisons, each explicit interruption/restore checkpoint and archive checksum. A service, successful exit, or green aggregate is insufficient. Verify exact test/subtest names, pass counts, no relevant skips and artifact contents. Keep required publication and pre-ready approvals with the parent. The earlier order 02 draft permission applied to that order. Obtain authorized hosted execution before relying on order 03 proof. Use the normal Backend Tests and Architecture Lint jobs for broad builds, race, conformance and SQL guard. Required branch checks and prior evidence still apply.

The new `unit-grants` profile checks exact package and test names. Require passing package results and one run and terminal pass for each selected root, both engine subtrees, every named grant and workspace scenario in the table, `migration-replay`, and the comparator's order 03 negative cases. The upgrade profile must verify its separate order 03 identity and outcome checks. Include a passing fixture and malformed, missing, duplicate, skipped and failed result controls in the Python checker suite. Order 01 and 02 controls and profiles retain their own expectations.

The `upgrade-negative-03` receipt has one verdict. Record its comparator and migration-replay selectors and their individual verdicts from `unit-grants.jsonl`, and record the Python test command and separate log. Keep each evidence file and hash in that receipt. Any unproved target keeps the scenario pending. Planned inputs can be absent during Analysis, and every declared file is required for implementation evidence.

Run on the authorized hosted candidate after adding the named tests and checker profiles. The order 03 workflow jobs prepare the isolated DSN, historical source tree and deterministic overlay before invoking the block from repository root.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
test "$KANDEV_SSO_UPGRADE_ORDER" = "03"
test "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" = "79fe054cfb9111e0585be78526c5fd16822efee6"
test -d "$KANDEV_SSO_UPGRADE_PRIOR_SOURCE"
test -f "$KANDEV_SSO_EDITOR_OVERLAY_FILE"
test -n "$KANDEV_SSO_UPGRADE_REPORT"
test -d "$SSO_EVIDENCE_DIR"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -race -count=1 -json -run '^(TestSSOGrantSources|TestSSOUnitGrantWorkspaceAccess|TestSSOUpgradeComparatorRejectsUnapprovedDifferences|TestSSOUpgradeManifestPinsHistoricalRevision)$' ./internal/orgunit ./internal/backendapp) > "$SSO_EVIDENCE_DIR/unit-grants.jsonl"
python3 .github/scripts/sso-test-results.py verify unit-grants --jsonl "$SSO_EVIDENCE_DIR/unit-grants.jsonl"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -overlay="$KANDEV_SSO_EDITOR_OVERLAY_FILE" -timeout 120m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$SSO_EVIDENCE_DIR/upgrade-03.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade --jsonl "$SSO_EVIDENCE_DIR/upgrade-03.jsonl" --report "$KANDEV_SSO_UPGRADE_REPORT" --order 03 --prior "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" --candidate "$(git rev-parse HEAD)"
python3 .github/scripts/sso_test_results_test.py -v > "$SSO_EVIDENCE_DIR/checker-negative-03.log" 2>&1
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- Authorization and storage — `apps/backend/internal/orgunit/{store,service,controller,models,sso_grants,sso_grants_schema}.go`, `apps/backend/internal/authz/roles.go` for canonical ranking if needed, `apps/backend/internal/org/{service,controller}.go` for the early tenant guard and refusal, and the task service's `service_unit_reach.go` and `service_members.go` if needed to carry trusted placement scope across read paths.
- Startup and conformance — `apps/backend/internal/backendapp/orgunits.go`, `apps/backend/internal/persistence/requiredstores/catalog.go` and the existing `organization-units` conformance adapter. Initialize the user and auth owners and the organization schema before the orgunit expansion on the same writer.
- Evidence — `sso_grants_test.go`, `sso_unit_grants_test.go`, the existing `sso_upgrade_*_test.go` harness with an order 03 profile, `testdata/team-sso/upgrade-03/manifest.json`, `.github/workflows/sso-account-lifecycle-validation.yml`, `.github/scripts/sso-test-results.py` and `.github/scripts/sso_test_results_test.py` for the new profiles and their negative cases.
- Planning — this work order, the Team SSO manifest and auth requirement/design pair, and the dependency handoff in order 04.

## Dependencies

Order 02. Before 03 starts, the parent coordinates the [bounded reconciliation of orders 01 and 02](plan.md#prerequisite-for-order-03). Require fresh hosted order 02 matrices on PostgreSQL 16 and 18 with their SQLite cells, plus the affected startup selectors. Require hosted claims/incomplete and missing browser and legacy selectors unless exact equivalent evidence is verified. Preserve earlier attempts and require a passing package plan handoff showing 03 eligible. Order 04 consumes the typed grant/snapshot contract after 03 proof is accepted. Standalone adapter work proceeds under its own authority. Core owns the archive-backed upgrade-06 workflow, historical controls and checker after 05. That work remains in integrated 06 and gates 07.

## Risks

- One effective role per unit can discard an independent source. Filter each source and apply the maximum after context checks.
- A tenant guard at the final unit deletion step allows partial tenant cleanup. Refuse referenced tenant deletion before its first mutation. The [order 04 deletion-fence scenario](task-04-refresh.md#verification) must pass before enabling grant or mapping writers.
- An empty or overly permissive fixture can hide migration regressions. Use matched historical and control boots, named checks for both engines and deliberate negative snapshots.

## Parallelism

Sequential within the host core track.

## Inputs

[Team SSO requirements](../../specs/auth/requirements/team-sso.md), [system design](../../specs/auth/system-design/team-sso.md) and [host-owned team SSO ADR](../../decisions/2026-12-15-host-owned-team-sso.md).

## Contributor input

@Fclem's closed draft #5934 is the source of the two-engine scoped rollback/readback pattern in `sso_repin_rollback_test.go`. The draft's workspace change supports setup-time ownership claiming. Its host authority and cutover code belong to earlier proposals. Use the landed #5950 and #6012 boundaries and upgrade harness for order 03. If the implementation adapts a contribution, record its source commit and adapted assertions, preserve authorship where carrying a commit, and credit Clément Fiere in the eventual PR. @SanderKnape supplied the descendant-access use case and account-ownership migration feedback. [Draft #5934](https://github.com/kdlbs/kandev/pull/5934) · [Rollback test at 229d6974](https://github.com/kdlbs/kandev/blob/229d697434c1225f73582bf9a48539a7be097c66/apps/backend/internal/backendapp/sso_repin_rollback_test.go) · [Issue #5929 discussion](https://github.com/kdlbs/kandev/issues/5929)

## Results

```json
[
{"id":"inherit","attempt":1,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"cde5443e89f10088430cd6b723d2c0b38b768114e698636e896f9385dfff918f","observed":"Order 03 PG16/PG18 jobs in run 50542409703 failed in the preceding upgrade matrix; the Run order 03 grant sources and negative controls step was skipped, no unit-grants.jsonl was produced, and no fresh inherit scenario proof exists.","proof_kind":"hosted","verdict":"blocked","resolution":"Blocked by order 03 PostgreSQL grant-index schema validation failure; rerun unit-grants after correction.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt":"ca9e358068b8b560e83dceabfc386de62d68f72ed53b49f7170412617d47e200","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt":"2f6fc4b44f5b28d8605cd848ccaf1e560085cc435faae340a7523868c357043f"}},
{"id":"overlap","attempt":1,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"cde5443e89f10088430cd6b723d2c0b38b768114e698636e896f9385dfff918f","observed":"Order 03 PG16/PG18 jobs in run 50542409703 skipped the unit-grants step after the upgrade matrix failed; no fresh TestSSOGrantSources or workspace-entry-points proof exists on current inputs.","proof_kind":"hosted","verdict":"blocked","resolution":"Blocked by order 03 PostgreSQL grant-index schema validation failure; rerun unit-grants after correction.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt":"ca9e358068b8b560e83dceabfc386de62d68f72ed53b49f7170412617d47e200","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt":"2f6fc4b44f5b28d8605cd848ccaf1e560085cc435faae340a7523868c357043f"}},
{"id":"validity-03","attempt":1,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"cde5443e89f10088430cd6b723d2c0b38b768114e698636e896f9385dfff918f","observed":"Order 03 PG16/PG18 jobs in run 50542409703 skipped the unit-grants step after the upgrade matrix failed; no fresh authority eligibility proof exists on current inputs.","proof_kind":"hosted","verdict":"blocked","resolution":"Blocked by order 03 PostgreSQL grant-index schema validation failure; rerun unit-grants after correction.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt":"ca9e358068b8b560e83dceabfc386de62d68f72ed53b49f7170412617d47e200","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt":"2f6fc4b44f5b28d8605cd848ccaf1e560085cc435faae340a7523868c357043f"}},
{"id":"delete-03","attempt":1,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"cde5443e89f10088430cd6b723d2c0b38b768114e698636e896f9385dfff918f","observed":"Order 03 PG16/PG18 jobs in run 50542409703 skipped the unit-grants step after the upgrade matrix failed; no fresh unit-delete or tenant-delete proof exists on current inputs.","proof_kind":"hosted","verdict":"blocked","resolution":"Blocked by order 03 PostgreSQL grant-index schema validation failure; rerun unit-grants after correction.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt":"ca9e358068b8b560e83dceabfc386de62d68f72ed53b49f7170412617d47e200","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt":"2f6fc4b44f5b28d8605cd848ccaf1e560085cc435faae340a7523868c357043f"}},
{"id":"upgrade-03","attempt":1,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"cde5443e89f10088430cd6b723d2c0b38b768114e698636e896f9385dfff918f","observed":"Run 50542409703 attempt 1 on 354e392e93f3e51fc0c5e8cd9848570de671bf7a: order 03 PG16 and PG18 jobs each passed all five SQLite cells with full order 03 checkpoints (only expected interrupt-before-commit false), but all five PostgreSQL cells failed at candidate boot with org unit service: SSO unit grant index idx_sso_unit_grants_user/unit has incompatible definition. Reports have ten cell keys; PostgreSQL cells only contain baseline/base-control checkpoints; checker rejected. Root cause: unitGrantIndexMatches checks usingbtree before whitespace removal, so PostgreSQL pg_indexes USING btree definitions are rejected; no complete ten-cell proof.","proof_kind":"hosted","verdict":"fail","resolution":"Retain failure; correct PostgreSQL indexdef normalization in sso_grants_schema.go and rerun hosted order 03 matrix under new authorization.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt":"ca9e358068b8b560e83dceabfc386de62d68f72ed53b49f7170412617d47e200","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.json":"c3a9be7218ebb0c407e8b6d7a761ac72eca42bdab1b6c4824509ff605e8f10ac","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.jsonl":"4500295bb49dd8dc2b6eb1bbce807d55d68f9065d672d38d596e83d2cb369a4b","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt":"2f6fc4b44f5b28d8605cd848ccaf1e560085cc435faae340a7523868c357043f","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.json":"1aa524867f94524bb8cd394acbe8db369d24425df6439b8b2c9791eb1490d772","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.jsonl":"8e4de23c9d97e853bb6a19960b38f94cb3164c935e761f0bea0963d87b03e9e9"}},
{"id":"upgrade-negative-03","attempt":1,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"cde5443e89f10088430cd6b723d2c0b38b768114e698636e896f9385dfff918f","observed":"Order 03 PG16/PG18 jobs in run 50542409703 skipped the unit-grants step after the upgrade matrix failed: no unit-grants.jsonl, comparator/migration-replay verdicts or order 03 checker-negative-03.log exist. Focused job ran the Python checker suite separately: 30 tests passed (checker-negative.log).","commands":["Order 03 step skipped; focused job ran: python3 .github/scripts/sso_test_results_test.py -v (30 tests passed, focused/extracted/checker-negative.log)"],"proof_kind":"hosted","verdict":"blocked","resolution":"Blocked by order 03 upgrade matrix failure; rerun unit-grants and record comparator, migration-replay and separate checker-negative-03.log under new authorization.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker-negative.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/identity.txt":"4098b9d6ef4e664e4f0b8bf7342ec1fcb4fe4b58a1eb26df87c73bd8a08284cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker-negative.log":"7f798bb9f54387942b77dea7e59534a2389c229256165b1a2f5a5ea85dce126e"}},
{"id":"inherit","attempt":2,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"868a63bfbe248509da8e1ed8c1d57fa4619cbc504467b82b3723f43cd6fff6eb","observed":"Order 03 jobs passed TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points; Run 50554876318 attempt 1 order 03 PG16/PG18 jobs on cf8511ef6a4c6a5d3103ab30f889db8bdad7f911 passed TestSSOGrantSources and TestSSOUnitGrantWorkspaceAccess with both engine subtrees; each unit-grants JSONL had 209 events/50 test passes with zero skips/failures; checker verify unit-grants passed; artifacts 17340311455/17338806733 and identities verified.","proof_kind":"hosted","verdict":"pass","resolution":"Corrected index matching; fresh hosted pass; prior block retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json":"30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl":"d7e6294da6fd1be137156809deb5cec6408f36b88a617fa36010478eaa13d2cd","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl":"c4ed0e52b90ea6ecdf9ea7c0020b68dc608d97c6463905c0e3ada45aa44d0f5f"}},
{"id":"overlap","attempt":2,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"868a63bfbe248509da8e1ed8c1d57fa4619cbc504467b82b3723f43cd6fff6eb","observed":"Order 03 jobs passed TestSSOGrantSources/{sqlite,postgres}/sources and workspace-entry-points source-loss assertions; Run 50554876318 attempt 1 order 03 PG16/PG18 jobs on cf8511ef6a4c6a5d3103ab30f889db8bdad7f911 passed TestSSOGrantSources and TestSSOUnitGrantWorkspaceAccess with both engine subtrees; each unit-grants JSONL had 209 events/50 test passes with zero skips/failures; checker verify unit-grants passed; artifacts 17340311455/17338806733 and identities verified.","proof_kind":"hosted","verdict":"pass","resolution":"Corrected index matching; fresh hosted pass; prior block retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json":"30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl":"d7e6294da6fd1be137156809deb5cec6408f36b88a617fa36010478eaa13d2cd","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl":"c4ed0e52b90ea6ecdf9ea7c0020b68dc608d97c6463905c0e3ada45aa44d0f5f"}},
{"id":"validity-03","attempt":2,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"868a63bfbe248509da8e1ed8c1d57fa4619cbc504467b82b3723f43cd6fff6eb","observed":"Order 03 jobs passed TestSSOGrantSources/{sqlite,postgres}/authority; Run 50554876318 attempt 1 order 03 PG16/PG18 jobs on cf8511ef6a4c6a5d3103ab30f889db8bdad7f911 passed TestSSOGrantSources and TestSSOUnitGrantWorkspaceAccess with both engine subtrees; each unit-grants JSONL had 209 events/50 test passes with zero skips/failures; checker verify unit-grants passed; artifacts 17340311455/17338806733 and identities verified.","proof_kind":"hosted","verdict":"pass","resolution":"Corrected index matching; fresh hosted pass; prior block retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json":"30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl":"d7e6294da6fd1be137156809deb5cec6408f36b88a617fa36010478eaa13d2cd","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl":"c4ed0e52b90ea6ecdf9ea7c0020b68dc608d97c6463905c0e3ada45aa44d0f5f"}},
{"id":"delete-03","attempt":2,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"868a63bfbe248509da8e1ed8c1d57fa4619cbc504467b82b3723f43cd6fff6eb","observed":"Order 03 jobs passed TestSSOGrantSources/{sqlite,postgres}/unit-delete and TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/tenant-delete; Run 50554876318 attempt 1 order 03 PG16/PG18 jobs on cf8511ef6a4c6a5d3103ab30f889db8bdad7f911 passed TestSSOGrantSources and TestSSOUnitGrantWorkspaceAccess with both engine subtrees; each unit-grants JSONL had 209 events/50 test passes with zero skips/failures; checker verify unit-grants passed; artifacts 17340311455/17338806733 and identities verified.","proof_kind":"hosted","verdict":"pass","resolution":"Corrected index matching; fresh hosted pass; prior block retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json":"30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl":"d7e6294da6fd1be137156809deb5cec6408f36b88a617fa36010478eaa13d2cd","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl":"c4ed0e52b90ea6ecdf9ea7c0020b68dc608d97c6463905c0e3ada45aa44d0f5f"}},
{"id":"upgrade-03","attempt":2,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"868a63bfbe248509da8e1ed8c1d57fa4619cbc504467b82b3723f43cd6fff6eb","observed":"Run 50554876318 attempt 1 order 03 PG16/PG18 jobs on cf8511ef6a4c6a5d3103ab30f889db8bdad7f911 passed ten cells each on SQLite 3.51.1 and PostgreSQL 16.16/18.7 against prior 79fe054cfb9111e0585be78526c5fd16822efee6 and control 2414ef406edbf9efdad0f32394a96f1385e61e52; only expected interrupt-before-commit false; 11 test passes per job, zero skips/failures; checker and identities verified.","proof_kind":"hosted","verdict":"pass","resolution":"Corrected index matching; fresh hosted pass; prior failure retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json":"30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/identity.txt":"5b3fb4e6c859beda1ba8e549c3a88ac1d90600f0d0394883ac26adecafdbd1c4","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.json":"85c886b3acb576dfd0f9b15bad7558e0cb0d6b449f9f857f5ba8760bbb6aaaa4","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/upgrade-03.jsonl":"7494a288647a0ab954d6e41addf7f8fc9655c31ef65cd0c94a657c1f6edfda3c","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/identity.txt":"9a8de480472da341f4bc4fc3daef90763602ba5d68ee831768c21626c7a42fdf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.json":"b0eb7a8904ed46e392344e6dddcfd698d8f976a93d5554269f83f7de1bce1562","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/upgrade-03.jsonl":"328c564f158362ea81737c9c10104853326c80927e8109849def967cc1cd97c8"}},
{"id":"upgrade-negative-03","attempt":2,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"868a63bfbe248509da8e1ed8c1d57fa4619cbc504467b82b3723f43cd6fff6eb","observed":"Run 50554876318 attempt 1 PG16/PG18 unit-grants JSONL each had 209 events/50 test passes with zero skips/failures: TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03 and all pinned order03 subtests passed; TestSSOGrantSources/sqlite/migration-replay and TestSSOGrantSources/postgres/migration-replay passed; TestSSOUpgradeManifestPinsHistoricalRevision/03 passed; separate checker-negative-03.log in each job ran 30 tests OK.","commands":["python3 .github/scripts/sso_test_results_test.py -v > \"$SSO_EVIDENCE_DIR/checker-negative-03.log\" 2>&1"],"proof_kind":"hosted","verdict":"pass","resolution":"Corrected index matching; fresh hosted pass; prior block retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/checker-negative-03.log","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/checker-negative-03.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json":"30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/unit-grants.jsonl":"d7e6294da6fd1be137156809deb5cec6408f36b88a617fa36010478eaa13d2cd","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/unit-grants.jsonl":"c4ed0e52b90ea6ecdf9ea7c0020b68dc608d97c6463905c0e3ada45aa44d0f5f","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-16/extracted/checker-negative-03.log":"3903855f9ed4c803ea9f82081b579b886781935c6ec99f4007b06225a349f15a","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-03-postgres-18/extracted/checker-negative-03.log":"c9e20f1e5f6048a1d0c909d69be5af47b1175357692a91aa114d57e693bb39c4"}},
{"id":"inherit","attempt":3,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"d7b39aecab283ee3f5afb4bf0e6d95e2249b0353bf83b89b9cacfc6de1c6e135","observed":"Run 50923967218 attempt 1 order 03 PG16/PG18 (artifacts 17494450327/17495910245) passed TestSSOUnitGrantWorkspaceAccess workspace-entry-points; each unit-grants JSONL had 50 test/2 package passes, zero skips/failures; checker verified.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl":"f4dd72e6e2d53f6a95efd318a6cd3c08a9e0edc65d8b3fdbe154d79f93620aa3","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl":"afbb23d59f57474f52dbfe15153ee12e13abec3cdc76cf4736313c99dc94b974"},"proof_kind":"hosted"},
{"id":"overlap","attempt":3,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"d7b39aecab283ee3f5afb4bf0e6d95e2249b0353bf83b89b9cacfc6de1c6e135","observed":"Run 50923967218 attempt 1 order 03 PG16/PG18 (artifacts 17494450327/17495910245) passed TestSSOGrantSources sources and workspace-entry-points source-loss assertions; each unit-grants JSONL had 50 test/2 package passes, zero skips/failures; checker verified.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl":"f4dd72e6e2d53f6a95efd318a6cd3c08a9e0edc65d8b3fdbe154d79f93620aa3","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl":"afbb23d59f57474f52dbfe15153ee12e13abec3cdc76cf4736313c99dc94b974"},"proof_kind":"hosted"},
{"id":"validity-03","attempt":3,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"d7b39aecab283ee3f5afb4bf0e6d95e2249b0353bf83b89b9cacfc6de1c6e135","observed":"Run 50923967218 attempt 1 order 03 PG16/PG18 (artifacts 17494450327/17495910245) passed TestSSOGrantSources authority; each unit-grants JSONL had 50 test/2 package passes, zero skips/failures; checker verified.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl":"f4dd72e6e2d53f6a95efd318a6cd3c08a9e0edc65d8b3fdbe154d79f93620aa3","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl":"afbb23d59f57474f52dbfe15153ee12e13abec3cdc76cf4736313c99dc94b974"},"proof_kind":"hosted"},
{"id":"delete-03","attempt":3,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"d7b39aecab283ee3f5afb4bf0e6d95e2249b0353bf83b89b9cacfc6de1c6e135","observed":"Run 50923967218 attempt 1 order 03 PG16/PG18 (artifacts 17494450327/17495910245) passed TestSSOGrantSources unit-delete and TestSSOUnitGrantWorkspaceAccess tenant-delete; each unit-grants JSONL had 50 test/2 package passes, zero skips/failures; checker verified.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl":"f4dd72e6e2d53f6a95efd318a6cd3c08a9e0edc65d8b3fdbe154d79f93620aa3","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl":"afbb23d59f57474f52dbfe15153ee12e13abec3cdc76cf4736313c99dc94b974"},"proof_kind":"hosted"},
{"id":"upgrade-03","attempt":3,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"d7b39aecab283ee3f5afb4bf0e6d95e2249b0353bf83b89b9cacfc6de1c6e135","observed":"Run 50923967218 attempt 1 order 03 PG16/PG18 on af7fb2fb passed ten cells each on SQLite 3.51.1 and PostgreSQL 16.16/18.7 against prior 79fe054c and control 2414ef40; only interrupt-before-commit false; 11 passes/job, zero skips/failures; checker and identities verified.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/identity.txt","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/upgrade-03.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/upgrade-03.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/identity.txt","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/upgrade-03.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/upgrade-03.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/identity.txt":"8cd2897079722f69b1b34b5c4a9476cfb6938bb471e090fc3f0d2dc81adc4d12","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/upgrade-03.json":"9dd2a55c7b0a1882d5ebff7fdb0d2f2387a9ad0ba304734d74b1a2095901dcbd","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/upgrade-03.jsonl":"4a8def945756e1ff94859409b32ab4fe18c30dd738db4e43352378d0f8ef293c","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/identity.txt":"02657f83c54bffc09c2f028650d874c5078d30c96affeb703bdcd654180f1b8d","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/upgrade-03.json":"372820be0199e466d536f7d65637ab6838a33faf6b76ebea9990432e31cbd1f4","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/upgrade-03.jsonl":"06d3621bbad67eb72f1ce775207da40bd3a6f0460bdaa85eea04298a31566d95"},"proof_kind":"hosted"},
{"id":"upgrade-negative-03","attempt":3,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"d7b39aecab283ee3f5afb4bf0e6d95e2249b0353bf83b89b9cacfc6de1c6e135","observed":"Run 50923967218 attempt 1 order 03 unit-grants JSONLs (50 test/2 package passes each, zero skips/failures) passed comparator order03, both migration-replay subtrees and manifest pin; separate checker-negative-03.log ran 30 tests OK in each job.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/checker-negative-03.log","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/checker-negative-03.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/unit-grants.jsonl":"f4dd72e6e2d53f6a95efd318a6cd3c08a9e0edc65d8b3fdbe154d79f93620aa3","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/unit-grants.jsonl":"afbb23d59f57474f52dbfe15153ee12e13abec3cdc76cf4736313c99dc94b974","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-16/checker-negative-03.log":"1c003b6fb2150c740b3cc3a8e7e5b44f1731f2711f4f164c36f34ab053001844","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-03-postgres-18/checker-negative-03.log":"7f798bb9f54387942b77dea7e59534a2389c229256165b1a2f5a5ea85dce126e"},"proof_kind":"hosted"}
]
```
