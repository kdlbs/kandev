---
created: 2026-12-15
status: draft
requirements:
  - REQ-AUTH-SSO-001
  - REQ-AUTH-SSO-002
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-004
  - REQ-AUTH-SSO-005
  - REQ-AUTH-SSO-006
system_design:
  - ../../specs/auth/system-design/team-sso.md
legacy_specs: []
---

# Shared sign-in and team access

## Overview

[Issue 5570](https://github.com/kdlbs/kandev/issues/5570) supplies the sign-in proposal. [Issue 5929](https://github.com/kdlbs/kandev/issues/5929) adds descendants. Follow the [maintainer split](https://github.com/kdlbs/kandev/issues/5929#issuecomment-7747201927). Orders 01 through 07 correspond to parent items 2 through 8. The core track proceeds serially through 03, 04 and 05. Each core order needs separate authorization, review and a base containing its verified predecessor. The approved parallel track permits early standalone OIDC work in the separate adapter repository, after its review, repository authority and a consumable pinned SDK from 01. The Kandev order 06 remains the integrated host and packaged-adapter gate after 05. Order 07 requires accepted integrated 06 and both tracks' compatibility evidence. Keep at most two active tracks and check contributor overlap before each handoff.

## Scope

### In scope

Host trust, admission, explicit linking, recovery, provenance, login refresh, responsive settings, separate adapter and rollout proof.

### Out of scope

No release broker, Pages queue, publisher migration, general updater redesign, first-run SSO, mandatory SSO, immediate IdP revocation or support promise for untested providers.

## Technical approach

Use the [auth design](../../specs/auth/system-design/team-sso.md) and [ADR](../../decisions/2026-12-15-host-owned-team-sso.md). Extend pluginsdk/proto/kandev/plugin/v1/plugin.proto first so apps/backend/cmd/plugin-fixture can drive all host paths. In activated mode bypass AuthenticateExternal email resolution in apps/backend/internal/auth/service_sso.go and gate SSOProviders in apps/backend/internal/plugins/sso.go. Order 02 supplies the auth-owned binding, attempt, link and legacy-mode storage and the isolated v2 fixture path. Order 03 adds the orgunit-owned grant, link snapshot and user-generation tables in one additive schema version. Reuse `ResolveWorkspace`, boot state and unit settings, using current unit placement for effective roles. Order 04 uses those tables for atomic refresh, ordered revocation and the shared eight-hour deadline across credentials and sockets. It owns the tenant deletion fence, scoped operator cleanup and suspension before bound configuration or secret writes. Order 05 exposes staged settings and owns approval of the sorted, deduplicated exact admission, administrator and unit-rule group IDs. The separate adapter track may prepare its immutable candidate early. Integrated 06 checks the packaged candidate with the host after 05. Only the operator-controlled order 07 procedure can switch modes.

Order 07 alone delivers the proposed offline activation command and migration-only enrollment. Block until every affected active user proves local login, an independent local authority exists and a matched rehearsal including restore passes. Atomically replace v1 admission and invalidate old browser sessions once. Operator notice and approval precede any live switch. Running the orders never authorizes switching a deployment.

| Adapter | Transport and identity | Outcome | Proof |
|---|---|---|---|
| Fixture | private v2 RPC, issuer and subject with complete groups | host policy | claims, replace |
| Official OIDC | code and PKCE to v2 RPC | verified identity and group claims, conditional Okta support | protocol, package-06, protocol-old-host, settings-06 and upgrade-06 (planned order 06), okta (order 07) |
| Unactivated | existing v1 webhook | retain current login and sessions | upgrade-01 through upgrade-07 |
| Activated legacy or unsupported | v1 header, missing RPC or partial claims | deny and offer local path | incomplete, restore |

## ASCII UI preview

UI-01 Desktop, Access Control > Single sign-on, AC-AUTH-SSO-005.1

```text
Access Control | Provider [Okta]  Issuer [https://id.example]
  Sign-on      | Callback [Copy]  Secret [Replace]
  Units        | Admission [team] Admin [platform-admin]
               | Group    Unit      Role
               | team     Shared    maintainer  [Edit]
               | Recovery [Test local login]  [Save draft]
               | Conflict - edits retained     [Reload]
Units > Shared | A  Managed maintainer  Manual viewer [Edit]
               | Effective viewer   Managed expired
```

UI-02 Phone, same settings and full-page rule editor, AC-AUTH-SSO-005.1

```text
< Access Control         < Rules
Sign-on                  Edit rule
Provider and callback    Group [team]
Admission and admin      Unit [Shared]
Rules (0) [+ Add]        Role [maintainer]
Recovery [Test]          [Apply]
[Save draft]             [Cancel]
```

UI-03 Login and Account > Security, both sizes, AC-AUTH-SSO-005.2

```text
Sign in                   Security
[Continue with Okta]      [Connect Okta]
Unavailable [Retry]       Confirm password [Continue]
[Use password]            Connected / Refresh on SSO login
```

Keep back navigation visible. Scroll the form, stack member details on phone and show one UI-03 column per route. Drafts never enable login. Show a separate operator action to revoke a live snapshot, expiry on both layouts and a warning before applying changes to an active binding. Require recovery proof before activation, disable duplicate submissions while loading and focus the first error. Labels and spacing are illustrative. Compare keyboard navigation and localized states in policy and connection checks at 1440x900 and 390x844.

UI-OIDC-01 covers the generated OpenID Connect installation form for AC-AUTH-SSO-006.1. The form offers optional Extra scopes, requires an explicit Group source selection, and asks the operator to confirm that the chosen claim covers every group used by the binding. The `settings-06` smoke checks persistence, secret masking and correction after a failed attempt at 1440x900 and 390x844. Saving an unactivated draft preserves existing sign-in behavior. Changing the installation settings of an active binding suspends its SSO sign-in until the operator explicitly approves the new revision. [Order 06](task-06-official-oidc.md)

## Compatibility release gate

AC-AUTH-SSO-006.5 is a shipping condition for each order, including 07 before activation. Order 01 owns the reusable upgrade fixture. Each order owns a separate run against its candidate. Order 07 also owns AC-AUTH-SSO-006.6 and repeats both stepwise upgrades and a direct upgrade from the supported pre-initiative release. Use only disposable populated copies with synthetic credentials and isolated provider fixtures. Never point tests at a live installation.

1. For **each** SQLite and PostgreSQL baseline exercise auth off without tenancy, local authentication with tenancy off and on, and legacy plugin login with tenancy off and on. Include multiple tenants, disabled users and a suspended tenant where supported. Seed nondefault settings, users, identity links, manual roles, memberships, owners, protected resources, personal and shared workspaces, boards, tasks and messages. Include working and revoked credentials.
2. Start the prior build. Record readiness, setup and settings, legacy provider list, old cookie and PAT outcomes, new login results and a user-by-workspace matrix of allowed and denied reads and writes. Take consistent isolated backups of database, configuration, keys and plugin bytes. Compare keyed counts and content digests for every existing application table, including identity links and manual grants. Keep secrets out of evidence. Compare before probes that change timestamps, or account individually for expected probe writes.
3. Upgrade with no SSO configuration, restart twice, and compare the baseline after each step. On fresh copies interrupt each applicable expansion before commit and after commit before acknowledgement, restart and retry twice. Verify one completed version per step, no duplicate rows, no forced setup or logout, identical settings, data, credential behavior and access, and no new provider requirement. For candidates without schema changes exercise interruption at startup and retry against the most recent expansion where present. Restore backups into separate empty targets, start the matching prior build and repeat comparisons.
4. Attempt unsupported opt-in. Check normal startup and legacy access continue. In 07 also inject pre-commit failure and post-commit readiness failure, verify actionable diagnostics, safe restart or matched restore and both existing and new sign-in. Test lost confirmation separately from rollback. No automatic v1 fallback after activation.

Retain per-order build and baseline revisions, database versions, mode, sanitized comparison reports, interruption point, restore evidence, access results and test output in Results. Missing matrix cells, unexplained differences or skipped checks block shipping. Any unavoidable incompatibility requires explicit maintainer review before proceeding. Capture the impact, recovery and decision. The proposed explicit activation remains a separate decision.

### Prerequisite for order 03

The parent coordinates a bounded refresh of the three order 01 and seven order 02 receipts before production edits for 03. Freeze the reviewed documentation and source inputs first. `scripts/plan.py` fingerprints the declared files and executable modes, the order and manifest text, and the linked requirements and design bodies. Compare the proposed documents and observed behavior along with the Go trees, test selectors, workflow, fixtures, binaries and runner conditions. A docs-only change still requires a new validation record for the current inputs. Keep each prior attempt, verdict, digest and evidence hash.

The [final #6012 workflow](https://github.com/kdlbs/kandev/actions/runs/50491738426) tested `8a42385ffe1bfcf857184acea1507ae9f4a52c13` with the #5931 and #5950 historical pins and independent control `b5d683e292bd3982a079a3bc94d930c2961cdced`. Its checked report and JSONL members provide the historical evidence below. The earlier attempts using `4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f` retain that control. Across the tested head, squash and current main, no declared 01 input or linked document differs. The declared 02 inputs include `apps/backend/internal/backendapp/main.go`, which differs at the squash. The broader tree also changes task service and metrics code. Review the transitive inputs of each executed selector. Matching SSO file contents alone do not prove equivalence for startup or integration checks.

The labels `01/16`, `01/18`, `02/16` and `02/18` identify the four order and PostgreSQL versions and their corresponding artifacts. The two 01 jobs provide the `auth-*` logs. The 01/16 job also provides `backendapp-integration.jsonl` and `usage-history-disabled.jsonl`.

| Receipt | Exact selector or previous artifact | Minimum refresh |
| --- | --- | --- |
| 01 `claims` | `TestSSOV2Contract/claims` in `internal/plugins`. The historical workflow lacks this selector. | Run the claims and incomplete subtests together in the focused hosted job if approved exact-input proof is unavailable. |
| 01 `incomplete` | `TestSSOV2Contract/incomplete` in `internal/plugins`. The historical workflow lacks this selector. | Use the same focused run and check this case's own pass. |
| 01 `upgrade-01` | `TestSSOUpgradeCompatibility` and ten cells in the 01/16 and 01/18 `upgrade-01.jsonl` and `upgrade-01.json`. | Verify an equivalence record for the changed documents and retained #5931 inputs. Rerun the two historical jobs if the equivalence or checkpoint evidence is incomplete. |
| 02 `identity` | 01/16 `backendapp-integration.jsonl` has `TestSSOAccountLifecycle` including `{sqlite,postgres}/identity/first-private-workspace`. `auth-*` has `TestSSOV2ProvisioningLinksSubjectAndPreservesStoredEmail`. | Qualify both selectors with the current input diff and lifecycle cases. Rerun the affected selectors if the full scenario is unproved. |
| 02 `ownership` | `TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership`, `TestSSOBrowserCallbackDeliveryUsesNewestGeneration` and `TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding`. These selectors are absent from the archived SSO logs. | Require all three in the focused hosted job unless exact equivalent evidence is verified for the affected selector. |
| 02 `recovery` | `auth-*` has `TestOfflineRecoveryRotatesOnlySelectedLocalAuthority`. `recovery-16.jsonl` and `recovery-18.jsonl` cover `TestOfflineRecoveryPostgresFence`. `recovery-dsn-only-*.jsonl` proves the ordinary invocation remains gated. | Review the cleanup and offline writer inputs. Rerun the affected recovery tests and their deliberate gating control if equivalence is unproved. |
| 02 `legacy` | `TestSSOV2Contract`, `TestSSOProvidersForBootUsesSeededHostBinding` and `TestProductionSSOModeAcceptsLegacyAndRefusesActive`. The historical login observations cover only part of this receipt. | Run the two affected boot/mode selectors fresh. Require hosted proof for the claims root and any other legacy gap unless exact equivalent evidence is verified. |
| 02 `operator` | `auth-*` contains `TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority` and `TestSSOControlMutationRequiresFreshLocalPasswordSession`. | Qualify the exact auth guards and transitive inputs. Add these selectors to the focused job if the evidence cannot establish equivalence. |
| 02 `intermediate` | `auth-*` has `TestServiceLoadsDurableSSOMode`. `TestSSOProvidersForBootGuards` and `TestSSOProvidersPreservesLegacyPublicDefault` are absent from the archived SSO logs. | Run all three startup/discovery controls fresh on the reviewed prerequisite inputs. Use the two fresh upgrade-02 jobs for populated startup evidence. |
| 02 `upgrade-02` | `TestSSOUpgradeCompatibility` and ten cells in the 02/16 and 02/18 `upgrade-02.jsonl` and `upgrade-02.json`. | Require new hosted order 02 matrices with PostgreSQL 16 and 18, including the SQLite cells in each job, on the reviewed prerequisite inputs. Keep the #5950 prior pin and verify ten cells and the required checkpoints in each job. |

Order 02 evidence reconciliation owns the prerequisite harness patch. After Analysis and separate authorization, prepare a review ref containing the reviewed docs and the focused job in `.github/workflows/sso-account-lifecycle-validation.yml`, with its `prerequisite-focused` profile in `.github/scripts/sso-test-results.py` and cases in `.github/scripts/sso_test_results_test.py`. The parent reviews the workflow and checker diff, the exact selector and artifact contract, and positive and negative controls before permitting hosted execution. The patch is limited to documentation and CI proof tooling. Order 03 later owns its separate `unit-grants` and upgrade-03 checker and workflow extensions.

The existing `workflow_dispatch` has no matrix selector and runs all four historical jobs. The proposed prerequisite ref adds one focused job alongside those four, preserving exact-head checkout, read-only permissions, the #5931 and #5950 pins and the reviewed `b5d683e2` control. Both fresh order 02 matrix jobs and the affected startup tests are mandatory because `backendapp/main.go` changed. Use the fresh order 01 and recovery artifacts for their mapped receipts. The workflow and checker are declared inputs for both orders, so reconcile their changes before refreshing any receipt. Keep the earlier `4eb25bce` attempts distinct. Record the workflow revision, checkout revision, job and attempt IDs, exact test output, negative controls and artifact hashes.

The focused job runs ten roots in five packages. In `internal/plugins`, `TestSSOV2Contract` covers verified claims and incomplete results. The three browser ownership and origin roots are in `internal/auth/httpapi` and `internal/auth/httpmw`. Two legacy and seeded boot/mode roots are in `internal/backendapp`. The intermediate startup controls are `TestSSOProvidersForBootGuards` in backendapp, `TestSSOProvidersPreservesLegacyPublicDefault` in plugins and `TestServiceLoadsDurableSSOMode` in auth. The final root is the disabled-usage-history startup regression in backendapp. Use the block below on the authorized exact ref after the focused checker and artifact upload are available.

```bash
set -euo pipefail
test -d "$SSO_EVIDENCE_DIR"
test_filter='^(TestSSOV2Contract|TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership'
test_filter+='|TestSSOBrowserCallbackDeliveryUsesNewestGeneration|TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding'
test_filter+='|TestSSOProvidersForBootUsesSeededHostBinding|TestProductionSSOModeAcceptsLegacyAndRefusesActive'
test_filter+='|TestSSOProvidersForBootGuards|TestSSOProvidersPreservesLegacyPublicDefault'
test_filter+='|TestServiceLoadsDurableSSOMode|TestUsageHistoryDisabledStartupReopensCompletedCursors)$'
(cd apps/backend && go test -p=1 -trimpath -tags fts5 -count=1 -json -run "$test_filter" ./internal/plugins ./internal/auth ./internal/auth/httpapi ./internal/auth/httpmw ./internal/backendapp) > "$SSO_EVIDENCE_DIR/prerequisite-focused.jsonl"
python3 .github/scripts/sso-test-results.py verify prerequisite-focused --jsonl "$SSO_EVIDENCE_DIR/prerequisite-focused.jsonl"
```

### Focused prerequisite result gate

A passing hosted job requires both a zero Go exit status and a passing JSONL checker verdict. The checker verifies the exact `Package` and `Test` names. It requires a passing package result and exactly one `run` followed by one terminal `pass` for all ten selected roots and the required subtests, including `TestSSOV2Contract/claims` and `TestSSOV2Contract/incomplete`. Pin the expected names from the reviewed checkout before parsing the observed results.

| Test path | Required named children |
| --- | --- |
| `TestSSOV2Contract/claims` | `approved_fixture_yields_validated_facts`, `current_approval`, `compatibility_variants`, `start_rejects_stale_redirect_after_RPC`, `in-flight_replacement_fails_closed` and `failed_start_and_finish_leave_no_fallback`. Include the pinned cases beneath these groups in `sso_v2_contract_test.go` and `sso_v2_approval_test.go`. |
| `TestSSOV2Contract/incomplete` | `valid_boundaries`, `finish_response_matrix`, `start_response_matrix` and `binding_and_pre-dispatch_rejections`. Include the pinned tables in `sso_v2_incomplete_test.go`, including complete empty, absent, partial, paginated and over-limit group results. |
| `TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding` | `untrusted_host`, `ambiguous_proto` and `ambiguous_host`. |
| `TestSSOProvidersForBootGuards` | `no_auth_service`, `auth_disabled_short-circuits_before_the_plugin_lookup`, `auth_enabled_but_no_services`, `auth_enabled_but_no_plugin_service` and `auth_enabled,_plugin_service_present,_no_auth-capable_plugin`. |

Fail the hosted job on malformed JSONL, missing required names, duplicate or incomplete entries, or any skipped or failed result in the selected packages. Include a passing fixture and negative controls for an empty selection and for a missing, duplicate, skipped or failed named case. Retain the JSONL, exact selector list, Go and checker outcomes and negative-control log even on a failed job. Verify the retained artifacts before refreshing a receipt.

Append a numbered receipt only when its required outcome has verified proof on the actual inputs, or has a fresh equivalence report that binds the tested revision and verified artifacts to the approved current inputs. Preserve the tested revision in that report. A current digest on an unchanged older receipt supplies no evidence. Keep the existing blocking phase if hosted proof metadata needs to be recorded. Require `python3 scripts/plan.py validate docs/plans/team-sso --json` and `python3 scripts/plan.py handoff docs/plans/team-sso --phase plan --json` to pass on the recognized prerequisite inputs, with `03-unit-sources` eligible before the parent releases it. Carry the reviewed harness inputs forward to the candidate so its package fingerprints bind the tested code.

Before order 03 handoff, compare the prerequisite snapshot with the exact final candidate again. Recompute the manifest, linked spec and declared-input fingerprints. Recheck any changed shared authorization, bootstrap, fixture, workflow or test input against its owning 01/02 scenarios. Rerun affected selectors and historical profiles in hosted CI, with their original pins and a separately verified order 03 schema delta where applicable. Append results using the final inputs and keep the prior attempts readable. Require the complete Implement handoff on the final candidate along with order 03's own six scenarios.

### Prerequisite for order 04

The child Analysis began on live main `ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6`, with #6041 `d644dac4783aa387ff09727083d3bda8cbc083aa`, #6012 `79fe054cfb9111e0585be78526c5fd16822efee6`, #5950 `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713` and #5931 `a56c3eea74571fd69b15190db39f349849bee6da` verified as ancestors. All 16 inherited Results are stale on that clean checkout. The latest stored passes name `cf8511ef6a4c6a5d3103ab30f889db8bdad7f911` from run 50554876318, and their private evidence paths are absent here. Keep the merged order statuses as delivery history and freeze these Results until an approved refresh can append new attempts.

The [final #6041 run](https://github.com/kdlbs/kandev/actions/runs/50849719237) attempt 1 used workflow revision `ec9d9c6483a205a2c4eed77cc1482ac058b588fd` and checkout `a923a90340afed950b07b245a2a5a7572bd50048`. The workflow blob matches that checkout and current main. No declared 01–03 source or shared package document differs between the run checkout, squash and clean main. Relative to the stored receipt revision, 8, 17 and 16 declared paths respectively differ, including comparison fixtures and shared plan text. The run is newer historical proof. After the squash, the plugins package's `goleak_test.go` changed its package-wide check, and transitive task repository, orchestrator and GitHub code used by the full host changed. The plan checker changed too. The Analysis patches the shared requirements, design and plan, which are inputs for all three orders. A matching SSO selector or green run cannot prove those changed inputs.

| Hosted evidence in 50849719237 | Job / artifact | Checked at the run checkout |
|---|---|---|
| Focused | `156943221202 / 17459202449` | 163 exact test passes across five packages, 30 checker tests and three overlay tests. |
| 01 PG16, PG18 | `156943221623 / 17461529121`, `156943221692 / 17461596633` | Ten upgrade cells apiece plus three 50-pass auth transcripts. The PG16 job also contains six host integration passes and the disabled usage-history startup check. |
| 02 PG16, PG18 | `156943222290 / 17463105815`, `156943222095 / 17461532734` | Ten upgrade cells apiece, seven real recovery fence passes per major and the deliberate DSN-only root skip per major. |
| 03 PG16, PG18 | `156943221812 / 17462776393`, `156943222402 / 17462662878` | Ten upgrade cells, 50 grant/comparator/migration test passes and 30 checker tests per job. |

The six report/JSONL pairs prove SQLite 3.51.1 and PostgreSQL 16.16 or 18.7, with eleven passes and zero skips in each matrix. They retain the expected pre-commit failures and post-commit retries. Analysis checked the selected archive members against their retained `SHA256SUMS` and ran the repository checker over them. It verified the complete focused ZIP digest and recorded the six published matrix ZIP digests. The matrix downloads verified selected members only.

| Inherited receipts | Coverage from the checked artifacts and refresh decision |
|---|---|
| 01 `claims`, `incomplete` | Focused JSONL proves the two `TestSSOV2Contract` subtrees. Rerun the focused job on the approved ref because the package's TestMain changed. |
| 01 `upgrade-01` | 01 report and JSONL prove the #5931 historical executable and `b5d683e2` control. Refresh both majors on the approved full-startup inputs. |
| 02 `identity` | 01 auth and host integration JSONL prove provisioning, stored email and first private workspace with both engines. Refresh both selectors and engine observations. |
| 02 `ownership` | Focused JSONL proves browser attempt ownership, newest-generation delivery and origin checks. Rerun in the shared focused job. |
| 02 `recovery`, `operator` | 01 auth JSONL proves local authority paths. The 02 jobs prove both launcher fences and their DSN-only control. Carry those exact checks into the shared rerun. |
| 02 `legacy`, `intermediate` | Focused JSONL proves claim negotiation, seeded boot discovery, production mode refusal, durable mode and legacy defaults. Retain the disabled usage-history startup result and both populated startup profiles on the approved ref. |
| 02 `upgrade-02` | 02 report and JSONL prove the independent #5950 pin against `b5d683e2`. Refresh both majors on the approved full-startup inputs. |
| 03 `inherit`, `overlap`, `validity-03`, `delete-03` | The two `unit-grants.jsonl` members cover both engines, sources and workspace entry points, authority and deletion. Refresh both jobs for the current host and task access dependencies. |
| 03 `upgrade-03`, `upgrade-negative-03` | The 03 jobs prove the #6012 pin with separate `2414ef406` control, the order 03 comparator and manifest pin, both migration replay subtrees and the checker negatives. Refresh those along with the full-startup matrices. |

After parent approval and before production changes, freeze the reviewed documents and current source. Use one exact-ref hosted batch of the existing `SSO Account Lifecycle Validation` workflow. Its `main` PR trigger includes impacted paths, and its manual trigger has no order selector. Select an authorized execution method with the parent. Verify the running workflow ref and SHA, exact checkout SHA, both service majors, all seven jobs, required named cases and artifact hashes. Keep the original three historical executables and their distinct controls. Keep the earlier `4eb25bce` attempts, missing or failed cells, exact schema deltas, and strict row, value, index and file comparisons. Check the original editor source guard before any timestamp overlay. Keep the certified order 03 comparator overlays test-only and compare populated fixtures at matched startup counts. An unexplained difference or a missing control leaves that receipt blocked.

The prerequisite owner records the tested and receipt input identities, appends numbered receipts in 01–03 on verified inputs, and reruns `plan.py validate` and `handoff --phase plan`. Require `04-refresh` eligible before starting it. If code or shared workflow inputs change again, compare them after order 04 coding and rerun only the affected inherited verification where the workflow can select it. Require the current 04 checks and full Implement handoff before transition. Preserve earlier outcomes and the original evidence locations. The Analysis child requests review of this plan, with execution authorization still pending.

### Archive-backed core integration in order 06

After separate execution authorization and verified repository and SDK inputs, the standalone adapter track can prove `protocol` and `package-06` alongside core 03 → 04 → 05. It supplies the reviewed validation archive and producer provenance. Once 05 is accepted, integrated 06 proves `protocol-old-host`, `settings-06` and `upgrade-06` with those exact bytes. Core integration owns the `upgrade-06` GitHub Actions workflow, historical controls and checker. Order `06-official-oidc` depends on `05-access-ui` and finishes after both checkpoints pass. Order `07-deployment` depends on accepted integrated 06. [Order 06](task-06-official-oidc.md)

Extend `.github/workflows/sso-account-lifecycle-validation.yml` and its `.github/scripts/sso-test-results.py` checker with an order 06 profile. Use the exact reviewed core checkout and digest-bound archive from the separately authorized adapter run. Record the approved external repository and full plugin commit, producer workflow/run/attempt/job and artifact ID, the published artifact digest where provided, and the SHA-256 of the exact native adapter archive after retrieval. Record the installed manifest/package identity, released SDK pin and stamped compatible and prior host versions. Verify the archive before installation and prove those exact bytes reached the host installation path. Use approved read-only artifact access on a disposable runner. A missing archive or unavailable access blocks the scenario.

Pin the accepted post-05 host and a separately built, unmodified integration base/control at review time. Carry forward the manifest's historical fixture pins and prior probes. Exercise disposable populated SQLite and PostgreSQL on the supported auth/tenancy modes. Compare matched boots with and without the exact archive under legacy-default mode. Cover restart, applicable startup or migration interruption and retry, matched restore, readiness, credentials, actual legacy login, identity/manual-grant/access snapshots and no new provider requirement. Classify only the expected installation metadata and archive differences. Retain the checkout, workflow, archive, historical and control identities, exact test/subtest actions, case checkpoints and artifact hashes in Results.

Require negative cases for missing, altered or wrong-source archives, an unsupported stamped host, a report that omits actual install evidence, and missing, skipped or mismatched comparison cells. The checker must reject unexplained changes to legacy mode, data, credentials or grants, by comparing the outcomes as well as checkpoint names. The verified archive test supplements the independent signed protocol and provider evidence. Order 06 ships its compatibility proof through the existing gates. Production activation and publication remain separately authorized.

## Tests

Planned file and method targets follow. Extend existing suites before adding cases.

- AC-AUTH-SSO-001.1 / claims → apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract
- AC-AUTH-SSO-001.1 / incomplete → apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract
- AC-AUTH-SSO-006.5 / upgrade-01 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-002.1 / identity → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-002.1 / ownership → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-002.2 / recovery → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-001.1 / legacy → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-002.3 / operator → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-006.3 / intermediate → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-006.5 / upgrade-02 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-003.1 / inherit → apps/backend/internal/backendapp/sso_unit_grants_test.go#TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points
- AC-AUTH-SSO-003.2 / overlap → apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/sources plus the source-loss assertions in TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points
- AC-AUTH-SSO-003.2 / validity-03 → apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/authority
- AC-AUTH-SSO-003.2 / delete-03 → apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/unit-delete and apps/backend/internal/backendapp/sso_unit_grants_test.go#TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/tenant-delete
- AC-AUTH-SSO-006.5 / upgrade-03 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility (order 03 in SSO Account Lifecycle Validation, jobs 03 / PostgreSQL 16 and 03 / PostgreSQL 18)
- AC-AUTH-SSO-006.5 / upgrade-negative-03 → apps/backend/internal/backendapp/sso_upgrade_comparison_test.go#TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03, apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/migration-replay and .github/scripts/sso_test_results_test.py
- AC-AUTH-SSO-004.1 / replace → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.1 / rollback → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.2 / revoke → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.3 / deadline → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.3 / invalidation → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-003.2 / tenant-delete-fence-04 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh/{sqlite,postgres}/tenant-delete-fence (pre-writer exclusion, interruption, scoped cleanup and retry)
- AC-AUTH-SSO-006.5 / upgrade-04 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-005.1 / policy → apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection
- AC-AUTH-SSO-005.2 / connection → apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection
- AC-AUTH-SSO-006.5 / upgrade-05 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility and apps/web/e2e/tests/auth/team-sso.spec.ts#unactivated upgrade

### Planned order 06 checks

The adapter work-order draft supplies these planned checks. The core 03 scope uses its own grant and compatibility scenarios.

- AC-AUTH-SSO-006.1 / protocol → external `server/oidc_test.go#TestOIDCExchange`, with the SDK check and `scripts/verify-oidc-results.mjs` asserting the Go JSONL root and all required case paths and their parents in the order 06 protocol result gate. The checker rejects the no-match control. [Order 06](task-06-official-oidc.md)
- AC-AUTH-SSO-006.1 / package-06 → external `make verify-test-package` and Kandev `cmd/plugin-package-verify`, with the validation artifact ID and read-back archive SHA-256.
- AC-AUTH-SSO-006.1 / protocol-old-host → post-05 disposable package-install and typed-exchange smoke with the exact archive SHA-256, using stamped pre-v2, unstamped legacy, compatible unactivated and seeded v2 controls.
- AC-AUTH-SSO-006.1 / settings-06 → post-05 settings smoke at 1440x900 and 390x844 and the protocol fixture's invalid-scope case, covering the controls in the planned UI-OIDC-01 preview. [Order 06](task-06-official-oidc.md)
- AC-AUTH-SSO-006.5 / upgrade-06 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility (core integration after 05, archive-backed order 06 profile and strict evidence checker)

### Rollout checks

- AC-AUTH-SSO-006.2 / restore → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- AC-AUTH-SSO-006.2 / okta → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#team rollout
- AC-AUTH-SSO-006.3 / switch → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- AC-AUTH-SSO-006.4 / accounts → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#legacy accounts
- AC-AUTH-SSO-006.5 / upgrade-07 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-006.6 / opt-in-failure → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#failed opt-in

## E2E tests

Use apps/web/e2e/tests/auth/team-sso.spec.ts in project auth for AC-AUTH-SSO-005.1, AC-AUTH-SSO-005.2 and the unactivated UI check in AC-AUTH-SSO-006.5. Use team-sso-rollout.spec.ts alongside it for AC-AUTH-SSO-006.2, AC-AUTH-SSO-006.4 and AC-AUTH-SSO-006.6. Exercise login, denial, recovery, inheritance and removal at both sizes. Keep real provider proof separate from deterministic CI.

Integrated 06 plans the `settings-06` installation-form smoke on the post-05 host with the exact validated archive. Keep the desktop and phone captures and the persistence, secret masking and invalid-scope recovery result with AC-AUTH-SSO-006.1. [Order 06](task-06-official-oidc.md)

## Work orders

- [x] [Task 01: Negotiate verified claims](task-01-verified-claims.md)
- [x] [Task 02: Enforce admission, linking and recovery](task-02-account-lifecycle.md)
- [x] [Task 03: Preserve independent membership sources](task-03-unit-sources.md)
- [x] [Task 04: Reconcile each successful login atomically](task-04-refresh.md)
- [ ] [Task 05: Configure and inspect team access](task-05-access-ui.md)
- [ ] [Task 06: Deliver the separate OIDC adapter](task-06-official-oidc.md)
- [ ] [Task 07: Gate activation and rehearse recovery](task-07-deployment.md)

## Verification results

Earlier 01/#5931 and 02/#5950 matrices used control `4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f`. A later order 01 attempt ran ten cells without skips and failed on changed default-off `usage_history_migration_state` rows. The order 01 and 02 Results retain those attempts and their original controls.

On checked main `2414ef406edbf9efdad0f32394a96f1385e61e52`, 01 and 02 are merged through #5950 and #6012. [Run 50491738426](https://github.com/kdlbs/kandev/actions/runs/50491738426) attempt 1 on reviewed head `8a42385ffe1bfcf857184acea1507ae9f4a52c13` passed all four historical jobs. A bounded inspection verified the selected report and JSONL member hashes and checked the recorded ten cells per job. The control was `b5d683e292bd3982a079a3bc94d930c2961cdced`. A matching run result is historical evidence for the documented inputs.

On prerequisite ref `ci/sso-prerequisite-94bc3f66` at exact head `ecb209722493497a2ceedbb3146848e0596d0bec` (base `2414ef406edbf9efdad0f32394a96f1385e61e52`, five reviewed docs plus three CI proof-tooling files), [run 50517969146](https://github.com/kdlbs/kandev/actions/runs/50517969146) attempt 1 completed successfully across the focused job and all four historical jobs. Focused artifact `17323020737` passed the exact ten-root/five-package gate with 163 test passes, five package passes, zero skips or failures, 19 checker negative controls and three overlay tests. Order 01 artifacts `17324117046` and `17323822018` passed ten cells each against #5931 prior `a56c3eea74571fd69b15190db39f349849bee6da` and control `b5d683e292bd3982a079a3bc94d930c2961cdced` on SQLite 3.51.1 and PostgreSQL 16.16/18.7. Order 02 artifacts `17324566473` and `17323303301` passed ten cells each against #5950 prior `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713` and the same control, plus the PostgreSQL 16/18 offline recovery fences and DSN-only gates. Published ZIP digests and every retained SHA256SUMS entry were verified. All ten 01/02 receipts were appended on the current input digests and the planning gate now reports `03-unit-sources` eligible with no errors. The pre-reconciliation task-01 Results block is archived verbatim at `~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/task-01-results-before-prereq.json` (SHA-256 `478d0e71319c14c4c94ec922b3eebec4b654188e0104bab28e08d29d5a102587`); commands were omitted from the compacted prior task-01 entries to stay within the plan loader's 64 KiB Results limit while retaining every attempt, verdict, digest, evidence path and hash. The full omitted command history is preserved durably in the [pre-reconciliation task-01 Results](https://github.com/kdlbs/kandev/blob/2414ef406edbf9efdad0f32394a96f1385e61e52/docs/plans/team-sso/task-01-verified-claims.md#results), verified identical to the archived JSON. Orders 03 through 07 remain pending.

On verification ref `ci/sso-unit-grants-c70fa8c0` at exact head `354e392e93f3e51fc0c5e8cd9848570de671bf7a` (parent `2414ef406edbf9efdad0f32394a96f1385e61e52`, exactly the reviewed 36 paths, manifest `c70fa8c05bc74d2024dcd07440918511307121b5b0836e84ab3e0df780fd2a3d`, tracked diff `d2e06dec2878297fb8fe75fe9597aa989f8e464ba02d203db11e30b79fa06b73`), [run 50542409703](https://github.com/kdlbs/kandev/actions/runs/50542409703) attempt 1 ran once via `workflow_dispatch`. The focused job passed artifact `17333150884` with 163 test passes, five package passes, zero skips/failures, 30 checker negative tests and three overlay tests. All six matrix jobs failed in the pinned historical upgrade matrix: every job passed its five SQLite cells with full checkpoints, but all five PostgreSQL cells failed at candidate boot with `org unit service: SSO unit grant index idx_sso_unit_grants_user/unit has incompatible definition`. The reports retain ten cell keys each, with PostgreSQL cells containing only baseline/base-control checkpoints; the checker rejected every matrix. Root cause is `unitGrantIndexMatches` in `apps/backend/internal/orgunit/sso_grants_schema.go` matching `usingbtree` before whitespace removal, so PostgreSQL `pg_indexes` `USING btree` definitions never match. The order 03 unit-grants step was skipped on both jobs, producing no `unit-grants.jsonl`, comparator/migration-replay verdicts or `checker-negative-03.log`. All seven artifact ZIP digests, identities and retained `SHA256SUMS` entries were verified; the full run summary is retained at `~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json` (SHA-256 `2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522`), with job logs and step outcomes retained beside it. Only supported Results were refreshed: focused passes for 01 `claims`/`incomplete` and 02 `ownership`/`legacy`; failures or blocked entries for the remaining scenarios. The pre-refresh task-01 and task-02 Results JSON are archived verbatim at `~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/task-01-results-before-refresh.json` (SHA-256 `bcb7c3e088ed29e08acee95334944029074bdd08495e270ed16b180cc1108b2f`) and `task-02-results-before-refresh.json` (SHA-256 `d6dc89ce2cb224fd24b6a060637e85fd9fa49bceadc13695c42cb96ed314fca8`); commands were omitted from compacted earlier entries to stay within the plan loader's 64 KiB Results limit. Order 03 remains pending; no second commit, push, dispatch, PR, merge or activation occurred.

On fast-forward remediation commit `cf8511ef6a4c6a5d3103ab30f889db8bdad7f911` (parent `354e392e93f3e51fc0c5e8cd9848570de671bf7a`, seven paths: both index matchers, their focused regression tests, and retained failure plan/evidence updates), normal hooks passed and the same `ci/sso-unit-grants-c70fa8c0` ref was pushed fast-forward with remote SHA verified. The single rerun [50554876318](https://github.com/kdlbs/kandev/actions/runs/50554876318) attempt 1 completed successfully across all six matrix jobs and the prerequisite-focused job. Focused artifact `17338088043` passed 163 test passes, five package passes, zero skips/failures, 30 checker negative tests and three overlay tests. Order 01, 02 and 03 PostgreSQL 16 and 18 jobs each passed ten cells on SQLite 3.51.1 and PostgreSQL 16.16/18.7 with the original historical prior/control pins; only the expected rollback checkpoints were false (`expansion-before-commit` and `interrupt-before-commit` for order 01, `interrupt-before-commit` for orders 02 and 03), and each job recorded 11 test passes. Order 03 unit-grants artifacts `17340311455` and `17338806733` each passed 209 events and 50 exact test passes with zero skips/failures, including comparator `order03`, both migration-replay subtrees and the manifest pin; separate `checker-negative-03.log` in each job ran 30 tests OK. Order 01/02 auth, backendapp, usage-history, recovery and DSN-only gates passed. All seven ZIP digests, identities and retained `SHA256SUMS` entries were verified; the independent verification summary is at `~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json` (SHA-256 `30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf`), with run metadata in `run-summary.json` (SHA-256 `c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40`). All order 01/02/03 Results were refreshed with the passing revised-candidate proof while retaining every earlier attempt and failure; task-03 is marked done and checked in the manifest. The pre-success task-01 and task-02 Results JSON are archived verbatim at `~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/task-01-results-before-success.json` (SHA-256 `0120a761aee935b6c2920298d5fe0a16ddca9ec64744923bfec22141e73dd6d3`) and `task-02-results-before-success.json` (SHA-256 `7222832a2b4d674481668e280f089c645d600db7dd7e69bf9fa66ac2aaf9393c`); earlier observed/resolution prose was compacted only to satisfy the plan loader's 64 KiB Results limit while retaining every attempt, verdict, digest, evidence path and hash. No further push, PR, merge or activation occurred.

On order 04 verification ref `ci/sso04-refresh-a6eb9be6` at exact head `1001f29b366021f1a77232ecdd8f9904be146ee1` (parent `343997c184fcb2a4d9f62fb6cf3319b3e63ce3aa`, base `ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6`), [run 51028755612](https://github.com/kdlbs/kandev/actions/runs/51028755612) attempt 1 completed successfully across the focused job and all eight PostgreSQL 16/18 order jobs. Order 04 refresh artifacts `17535739286` and `17537123005` each passed 135 test passes with zero skips/failures across all seven seeded scenarios on SQLite and PostgreSQL, including comparator and manifest pins; `checker-negative-04.log` ran 34 tests OK in each job. Order 04 upgrade artifacts passed ten cells each on SQLite 3.51.1 and PostgreSQL 16.16/18.7 against prior `d644dac4` and control `ce1d68a2`, with only the expected auth/orgunit interrupt-before-commit checkpoints false, 11 passes per job and zero skips/failures. PostgreSQL 16 job `157547071006` passed `sqlguard` and `storeconformance` persistence guards (`ok ... 211.080s`); PostgreSQL 18 skipped that step by workflow condition. All nine artifact ZIP digests, identities and retained `SHA256SUMS` entries were verified; the independent verification summary is at `~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json` (SHA-256 `477d3d168a76021df0c141b73e2d06737ba80d6841ab2b3b858aa940ae0843e9`). Task 04 is marked done and checked in the manifest. Order-scoped completion via `python3 scripts/plan.py next docs/plans/team-sso --only 04-refresh --json` reports done with no evidence gaps; package-wide `handoff --phase implement` still includes future orders 05-07 and remains blocked by them. No PR, merge or activation occurred in Implement.

## Decisions

### 2026-12-21, order 04 Analysis handoff

The parent assignment for #5929 confirms the eight-hour deadline and the order 04 host-side configuration fence. AC-AUTH-SSO-003.2 now explicitly covers zero-match rule references and interrupted tenant deletion. AC-AUTH-SSO-004.1–3 specify complete-empty reconciliation, cross-browser ordering, session and audit commit, and suspension before bound writes. Verify `replace`, `rollback`, `revoke`, `deadline`, `invalidation`, `tenant-delete-fence-04` and `binding-config-04` on seeded v2. Retain AC-AUTH-SSO-006.5 and prove `upgrade-04` against the proposed #6041 historical executable and independent reviewed-main control. The parent reviews those pins and the exact schema comparison before hosted execution.

The standalone OIDC handoff places `binding-config-04` here and `binding-coverage-05` under AC-AUTH-SSO-005.1 in order 05. Review that handoff before 05 starts. Exercise a changed group set, stale Start and Finish, reapproval and an unchanged-set policy edit that retains coverage but revokes managed grants. Keep the adapter repository and packaged integration under their existing owners.

### 2026-12-19, order 03 Analysis review

The documentation review traced the existing scoped deletion promise in `AC-AUTH-SSO-003.2` to unit and tenant refusals and to the retry path in `tenant-delete-fence-04`. The orgunit store owns the three new tables under one marker. The order 04 writer consumes this contract and owns explicit cleanup and durable exclusion. The shell review also exposed a quoting error and clarified the separate checker additions for order 02 evidence reconciliation and order 03. Hosted checks follow their planned owners and review gates.

### 2026-12-19, order 02 prerequisite evidence

In reviewing Analysis version `53144bff`, the parent accepted the prerequisite approach and required fresh order 02 matrices on PostgreSQL 16 and 18 and affected startup tests because the declared `backendapp/main.go` input changed. This replaces conditional reuse for those checks. Claims/incomplete and missing browser and legacy selectors require hosted proof unless exact equivalent evidence is verified. The historical controls and failed attempts retain their original identities. This is a planning decision. Order 03 remains pending on current proof and separate implementation authorization.

### 2026-12-19, early standalone OIDC work

The coordinating parent recorded the user's two-track approval in its current execution policy. The original host implementation sequence remains the package dependency graph. Standalone adapter preparation and verification in the separate repository can start before host 05. Integrated `06-official-oidc` still depends on `05-access-ui` and gates `07-deployment`. Core integration owns the archive-backed workflow, historical controls and checker defined above. The applicable evidence for `AC-AUTH-SSO-006.1` and `AC-AUTH-SSO-006.5` remains due at integrated 06. Each intermediate order carries its compatibility release gate. Release, catalog, provider support and activation decisions retain their existing prerequisites and authority. The parent reviews the split before either approved scope advances.

## Risks

A denied former member can retain managed authority for the remainder of eight hours. Operators can revoke a snapshot immediately. Applying any policy edit requires fresh SSO for managed rights even for unaffected groups. Require a tested disable procedure. A tenant-controlled native package would invalidate host policy. Block activation until operator exclusivity is proven. Snapshot restoration loses intervening writes. Keep writes closed through migration checks.

## Open questions

- Order 01 keeps the existing SDK handshake. Require explicit contract 2, native auth capability and optional RPC support irrespective of the host version string. Determine the distributable adapter’s minimum stamped host in 06 before publication.
- Before 02, confirm single binding, independent local authority and group limits. Order 04 uses the eight-hour deadline across credentials and sockets. Before 07 approve or revise the proposed attended enrollment, v1 retirement and one-time browser reauthentication. Preserve current deployment until explicit activation.
- Before 06, verify external repository ownership, SDK distribution and publication authority. Contributor participation is unconfirmed. No publication is authorized here.
- Before rollout, prove Okta group completeness and approve any additional provider matrix, including Authentik. Do not infer support from fixture results.
