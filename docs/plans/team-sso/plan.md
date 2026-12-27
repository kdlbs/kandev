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

**UI-01** · Desktop at Access Control → Single sign-on
(`policy`, AC-AUTH-SSO-005.1, AC-AUTH-SSO-005.3).

```text
Access Control | Single sign-on                     Draft / Inactive
  Single sign-on
  Units        | Provider  Team IdP         [Open provider settings]
               | Callback  https://team.example/.../callback [Copy]
               | Admit     example.org and team
               | Org admin platform-admin
               | Unit mappings                         [Add rule]
               | team      Shared      Maintainer          [Edit]
               | Recovery  Local password          [Check access]
               |                                         [Save draft]

Live binding after a group-set edit:
    Sign-in suspended. Managed access was revoked.
    Groups to approve: team, release-admin
    Check claim coverage  [ ]                 [Review and approve]
```

**UI-02** · Phone at Access Control → Single sign-on → Edit rule
(`policy`, `accessible-05`, AC-AUTH-SSO-005.1, AC-AUTH-SSO-005.3,
AC-AUTH-SSO-005.5).

```text
< Settings
Single sign-on
Team IdP / Draft
[Provider and callback]
Admission and administrators
Unit mappings (1)
[Shared / Maintainer  >]
[Add rule]
Recovery [Check access]
[Save draft]

< Single sign-on
Edit rule
Exact group ID [team       ]
Unit           [Choose unit]
Role           [Maintainer ]
Choose a shared unit.
[Done]              [Cancel]

< Single sign-on
Review policy change
Adds release-admin
Removes platform-admin
Pauses sign-in and revokes managed access for this binding.
[Save and suspend]  [Cancel]

Single sign-on
Sign-in suspended
[Review coverage >]
team, release-admin
[ ] This claim source covers these groups
[Approve coverage]
```

**UI-03** · Sign-in and Account → Security with connected and retry states
(`connection`, `upgrade-05`, AC-AUTH-SSO-005.2, AC-AUTH-SSO-006.5).

```text
Sign in                        Account / Security
Email    [                 ]   Team IdP                [Connect]
Password [                 ]     Confirm local password [       ]
[Sign in with password]          [Continue]              [Cancel]
Team IdP is unavailable.
[Try again]                    Connected
                               Sign in with Team IdP to refresh access.

Phone, the sign-in card during provider outage:
Sign in
Email    [                 ]
Password [                 ]
[Sign in with password]
Team IdP unavailable. [Try again]

Phone, from Account Security:
< Security
Connect Team IdP
Confirm local password
[                     ]
[Continue to Team IdP]
[Cancel]
```

**UI-04** · Access Control → Units → Members and Single sign-on → Linked accounts
(`managed-05`, AC-AUTH-SSO-005.4).

```text
Shared / Members              Effective     Manual             Managed
Alex                          Viewer        Viewer [Edit]      Maintainer
                                                               Expired 16:00

< Shared
Members
Alex / Effective Viewer
Manual   Viewer       [Edit]
Team IdP Maintainer   Expired at 16:00
                      Last sign-in 08:00

Operator / Linked accounts
Alex    Managed access ends at 16:00          [Revoke managed access]
Revoke Alex's managed access now? Manual access is kept.
```

In UI-01 and UI-02 the editor shows loading, an empty adapter or rules state,
field errors and revision conflict with edits retained. One scoped primary
action follows the form. Approving suspended coverage is a separate action
with fresh local proof. An active edit with the same set warns about binding-wide
revocation and fresh sign-in. UI-03 keeps password sign-in in the same card
in failure states. UI-04 shows status in text and keeps manual controls with
their source. Every phone view uses one vertical scroll owner with a named
back path and safe-area clearance. Group IDs and callback values can wrap.
The [order 05 verification](task-05-access-ui.md#verification) specifies the
empty, invalid, conflict, inactive, suspended, expired, revoked and recovered
captures and keyboard checks. Labels and spacing are illustrative.

### UI-OIDC-01

Settings > Plugins > OpenID Connect > Installation settings. AC-AUTH-SSO-006.1,
`settings-06`. Reuse PluginConfigForm and existing navigation.

```text
Desktop 1440x900 | saved draft
Settings         | OpenID Connect > Installation settings
> Plugins        | Issuer URL           [https://id.example]
                 | Client ID            [team-app]
                 | Client secret        [********]
                 | Extra scopes         [groups]
                 | Group source         [id_token v]
                 | [x] Confirm group coverage
                 | [Save]

Phone 390x844 | new draft
< Plugins
OpenID Connect
Installation settings
Issuer URL
[https://id.example]
Client ID
[team-app]
Client secret
[Enter secret]
Extra scopes
[groups]
Group source
[Select source v]
Choose a source
[ ] Confirm group coverage
[Save]
```

Keep one field per row, field order, explicit id_token or userinfo selection, masked
replacement and a reachable Save. Keep desktop navigation separate. Phone
scrolls vertically in one pane with back navigation. Preserve nonsecret
input on failure, announce errors, focus the invalid field, prevent duplicate
saves while busy and confirm persistence on reload. Use localized host
feedback. Labels and spacing are illustrative.

```text
Saving... [Save disabled]       Failed to save [Retry]
Sign-in unavailable [Retry]    Access Control > Coverage
After correction: [Save]       Added: team   Removed: old
                               Suspended [Review and approve]
```

Access Control owns callback, claim name, exact policy group IDs and approval.
The checkbox describes source coverage only. No sign-in change on draft save.

[Order 06 checks](task-06-official-oidc.md#verification)

## Compatibility release gate

AC-AUTH-SSO-006.5 continues to govern compatibility throughout the
initiative. Order 01 owns the reusable upgrade fixture. Current historical
matrix receipts are required for Orders 01, 04 and 05 on SQLite and
PostgreSQL 19. Order 06 has its own archive-backed matrix. Order 07 retains
its separate activation and recovery checks, including stepwise and direct
upgrades under AC-AUTH-SSO-006.6. Use disposable populated copies with
synthetic credentials and isolated provider fixtures.

The #6296 CI decision retires only the Order 02 and 03 historical matrices
as active gates. Keep their [original receipts](retired-upgrade-receipts-6296.json)
and the [earlier receipt archive](results-archive-51607485025.json).
Earlier source and nightly builds that passed only through the 02 or 03
historical baseline lose candidate-specific end-to-end migration, matched
restore and runtime comparison proof. Targeted coverage remains for
account and credential behavior, the pinned recovery helper and writer
fences, grant migration replay and strict comparison failures. A pass on
PostgreSQL 19 proves only the actual major in the report. Earlier PostgreSQL
16 and 18 receipts keep their original provenance. The separate
[same-database binary rollback gate](../sso-binary-rollback/plan.md)
and the packaged Order 06 proof remain required.

1. For **each** SQLite and PostgreSQL baseline exercise auth off without tenancy, local authentication with tenancy off and on, and legacy plugin login with tenancy off and on. Include multiple tenants, disabled users and a suspended tenant where supported. Seed nondefault settings, users, identity links, manual roles, memberships, owners, protected resources, personal and shared workspaces, boards, tasks and messages. Include working and revoked credentials.
2. Start the prior build. Record readiness, setup and settings, legacy provider list, old cookie and PAT outcomes, new login results and a user-by-workspace matrix of allowed and denied reads and writes. Take consistent isolated backups of database, configuration, keys and plugin bytes. Compare keyed counts and content digests for every existing application table, including identity links and manual grants. Keep secrets out of evidence. Compare before probes that change timestamps, or account individually for expected probe writes.
3. Upgrade with no SSO configuration, restart twice, and compare the baseline after each step. On fresh copies interrupt each applicable expansion before commit and after commit before acknowledgement, restart and retry twice. Verify one completed version per step, no duplicate rows, no forced setup or logout, identical settings, data, credential behavior and access, and no new provider requirement. For candidates without schema changes exercise interruption at startup and retry against the most recent expansion where present. Restore backups into separate empty targets, start the matching prior build and repeat comparisons.
4. Attempt unsupported opt-in. Check normal startup and legacy access continue. In 07 also inject pre-commit failure and post-commit readiness failure, verify actionable diagnostics, safe restart or matched restore and both existing and new sign-in. Test lost confirmation separately from rollback. No automatic v1 fallback after activation.

Retain per-order build and baseline revisions, database versions, mode, sanitized comparison reports, interruption point, restore evidence, access results and test output in Results. Missing matrix cells, unexplained differences or skipped checks block shipping. Any unavoidable incompatibility requires explicit maintainer review before proceeding. Capture the impact, recovery and decision. The proposed explicit activation remains a separate decision.

### Prerequisite for order 03

Historical reconciliation record. The current refresh follows the [Order 06 prerequisite contract](#prerequisite-for-order-06).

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

Historical reconciliation record. The current refresh follows the [Order 06 prerequisite contract](#prerequisite-for-order-06).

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

### Prerequisite for order 05

Historical reconciliation record. The current refresh follows the [Order 06 prerequisite contract](#prerequisite-for-order-06).

The clean Analysis checkout, local main, `origin/main` and live remote main
agreed at [#6084](https://github.com/kdlbs/kandev/pull/6084),
`5292bb9219da4b7b86107cfe478bbc5736319ca3`. Both
`plan.py next --json` and `handoff --phase plan --json` returned exit 1.
Order 02 has seven stale Results. Order 04 has eight. Order 03's six
receipts match their declared inputs and its start dependency on 02 is
open. Order 01 has three current receipts at this baseline. The merged
checkmarks remain delivery history.

The latest 02–04 receipts cite [run 51192408373](https://github.com/kdlbs/kandev/actions/runs/51192408373)
attempt 1, checkout `7bca80075cb17c81ef70c3da11897b378095d79e`. Read-only
API lookup confirmed the nine successful jobs and nine unexpired artifacts
on 2026-12-23. Analysis checked metadata. The latest
01 receipts cite run 51058026558, checkout
`a58cdf8d2c479603ac344326e9cd739bb58d09a4`. Compare the receipt's tested
inputs before reuse. #6113 (`815bdaf36cb3a61a234d67b004199816a2577422`)
replaced the ACP SDK pin from `f922c82f5a27` to `6e5770a2bfe2`.
Between the recorded 02/04 test head and merged main, 02 declares the
changed `apps/backend/go.mod` and 04 declares both it and `go.sum`.
The declared 01/03 files match their respective tested heads. Compare both
module files and transitive host source changes for builds and startup.
The historical workflow, checker and editor overlay source match #6084.

| Order | Latest receipt digest at merged main | Merged-main computed digest |
|---|---|---|
| 01 | `bf0594e36741d6793b73d0709f80c905bfe29f5ed4d7df84d8e8f55c926d2bb3` | Same |
| 02 | `3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9` | `0f135d771986dc34568a6a52b40f382863082e4dc70add8a159560d9b11a7396` |
| 03 | `322d7f6240085d5374cef7d74f2331f9524119aa837d376caf3e94ac780f28f1` | Same |
| 04 | `befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b` | `c7dd33414fbfcc8e3a0240f87d9009c7a626bd3b450b4bfbe4ed6854ac6a02a4` |

The new requirements, design and manifest change all four fingerprints.
Refresh the following 24 receipts on the frozen package. The artifact IDs
identify historical job outputs from run 51192408373 for comparison.
Each pair is PostgreSQL 16, then 18.

| Job or order | Historical artifact ID(s) | Exact retained inputs for refresh |
|---|---|---|
| Focused | `17604078950` | `prerequisite-focused.jsonl`, exact ten roots across five packages, checker and overlay controls. |
| 01 | `17608531214`, `17606686552` | `upgrade-01.json{,l}`, `auth-*.jsonl`, PG16 `backendapp-integration.jsonl` and `usage-history-disabled.jsonl`. |
| 02 | `17606008304`, `17606062600` | `upgrade-02.json{,l}`, `recovery-*.jsonl` and the separate `recovery-dsn-only-*.jsonl`. |
| 03 | `17608735034`, `17608175599` | `upgrade-03.json{,l}`, `unit-grants.jsonl` and `checker-negative-03.log`. |
| 04 | `17607457982`, `17608345664` | `upgrade-04.json{,l}`, `refresh-04.jsonl`, `checker-negative-04.log` and PG16 persistence-guard job steps. |

| Receipt | Required refresh on the combined hosted batch |
|---|---|
| 01 `claims`, `incomplete` | `TestSSOV2Contract/claims` and `/incomplete`, pinned child names and package terminals in the focused check. |
| 01 `upgrade-01` | Both 01 upgrade jobs, prior `a56c3eea74571fd69b15190db39f349849bee6da`, control `b5d683e292bd3982a079a3bc94d930c2961cdced`. |
| 02 `identity` | 01 auth runs for SQLite and both PostgreSQL majors, including `TestSSOV2ProvisioningLinksSubjectAndPreservesStoredEmail`. PG16 host integration also proves `TestSSOAccountLifecycle/{sqlite,postgres}/identity/first-private-workspace`. |
| 02 `ownership` | Focused `TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership`, `TestSSOBrowserCallbackDeliveryUsesNewestGeneration` and `TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding` with pinned children. |
| 02 `recovery` | 01 auth `TestOfflineRecoveryRotatesOnlySelectedLocalAuthority` and recovery guard cases. 02 PG16/18 `TestOfflineRecoveryPostgresFence` with required children, plus one deliberate DSN-only root skip per major. |
| 02 `legacy` | Focused `TestSSOV2Contract`, `TestSSOProvidersForBootUsesSeededHostBinding` and `TestProductionSSOModeAcceptsLegacyAndRefusesActive`. Include legacy-provider matrix probes. |
| 02 `operator` | 01 auth `TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority`, `TestSSOControlMutationRequiresFreshLocalPasswordSession` and the pinned mapped, PAT and operator controls. |
| 02 `intermediate` | Focused `TestServiceLoadsDurableSSOMode`, `TestSSOProvidersForBootGuards`, `TestSSOProvidersPreservesLegacyPublicDefault` and `TestUsageHistoryDisabledStartupReopensCompletedCursors`. Include 01 PG16 usage-history and 02 populated startup probes. |
| 02 `upgrade-02` | Both 02 upgrade jobs, prior `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`, control `b5d683e292bd3982a079a3bc94d930c2961cdced`. |
| 03 `inherit`, `overlap` | Both 03 jobs. `TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points` including source loss, and `TestSSOGrantSources/{sqlite,postgres}/sources`. |
| 03 `validity-03`, `delete-03` | Both 03 jobs. `TestSSOGrantSources/{sqlite,postgres}/{authority,unit-delete}` and `TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/tenant-delete`. |
| 03 `upgrade-03`, `upgrade-negative-03` | Both 03 upgrade jobs, prior `79fe054cfb9111e0585be78526c5fd16822efee6`, control `2414ef406edbf9efdad0f32394a96f1385e61e52`. Include comparator `order03`, manifest pin, both migration-replay subtrees and checker negatives. |
| 04 `replace`, `rollback`, `revoke`, `deadline`, `invalidation`, `tenant-delete-fence-04`, `binding-config-04` | Both 04 jobs run `TestSSORefresh/{sqlite,postgres}/<receipt-id>`. Keep every `REFRESH_SCENARIOS` child pinned in the checker, including failure, replay, restart, queued subscription and held-RPC controls. |
| 04 `upgrade-04` | Both 04 upgrade jobs, prior `d644dac4783aa387ff09727083d3bda8cbc083aa`, control `ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6`. Include comparator `order04`, manifest pin, checker/overlay negatives and PG16 SQL/persistence guards. |

After parent clearance and before coding, use one authorized exact-ref
GitHub Actions run of `sso-account-lifecycle-validation.yml` on #6084 plus
the frozen reviewed planning files. The current manual trigger runs all
eight order/engine combinations and one focused job, with a 180-minute
matrix job cap and a 60-minute focused cap. A green headline cannot
replace a named job, checker, execution log or missing member. Verify
workflow definition SHA and checkout SHA separately, both database
majors, run and attempt IDs, job/artifact IDs, ZIP and member hashes,
and Go exit status and exact package, root and subtest verdicts.
Require ten populated cells per matrix job, all named checkpoints,
and only the planned interruption failures and DSN-only negative skip.
Keep the historical fixture, prior/control pins, timestamp overlay source
guard, exact schema deltas, matched boot counts and strict row, value,
index, file and credential comparisons. A proof failure ends the batch
with its artifact intact. Reconfirm scope with the parent before any rerun.

Retain every existing attempt and hash. The current Results JSON blocks
are near the 64 KiB cap. Before appending, archive their exact bytes with
SHA-256 and a Git revision reference. If needed, compact repeated command
and observation prose as in the earlier reconciliation, preserving inline
scenario, attempt, verdict, digest, resolution, source revision and proof
hashes. Record the original command and observation in the verified archive.
Record a new hosted attempt only from verified current evidence. Keep
fresh Results and the immutable shared scenario inputs separate. Record
raw run details privately and use only redacted reports in the package.

Run `plan.py validate`, `handoff --phase plan` and `next --only 05-access-ui`
on the refreshed inputs and require 05 eligible before production or
permanent test edits. Keep `04-refresh` as a start dependency because 05
uses its policy writers, approval fence and seeded access projections.
Recompute receipts after 05 changes shared inputs. Recheck affected cases
on the reviewed candidate with the same controls. Where a prior profile
includes the 05 schema, review the separately enumerated cumulative 05
delta against the original control. Keep the prior comparator and its
negative cases strict. A missing proof remains an open gate.

### Archive-backed core integration in order 06

[Order 06](task-06-official-oidc.md) consumes the standalone `protocol`
and `package-06` reports from plugin PR #2. The adapter owner retains source,
packaging and protocol responsibility. Core first proves `managed-slot-06` with the production live reader and an isolated typed fixture, independently of archive transport and the issuer. Core revalidates the frozen artifacts
before `protocol-old-host`, `settings-06` and `upgrade-06`. Require the actual
installed package for each. The 05 fixture plugin cannot establish this.
Preserve 05 → 06 → 07. Publication, provider qualification and activation
remain closed.

#### Prerequisite for order 06

The 05 owner supplies original Results and Resume, input digests, reviewed
head and tested checkout, job and artifact inventories, redacted comparisons,
browser captures and SHA-256 maps. Match [run 51607485025](https://github.com/kdlbs/kandev/actions/runs/51607485025)
(12 reported passes at PR head `395851b36f1aad89656dfd980de7ace8d8935ce2`)
to its actual checkout, squash and current files. Check each attempt and
artifact independently. Import verified history once through the owner,
including failures. Do not copy a new digest onto historical proof.
Merged checkboxes and existing Results record past conclusions. Recompute
active receipt gaps on the current inputs before integration.

Before scheduling anything, the 05 owner inventories each original attempt,
tested revision, private location, SHA-256 and uncovered assertion. Compare
the transfer against PR head, squash and current checkout in order. Verify
the artifact inventories against the uploader's visible files and inspect
both 05 layouts. The parent reviews the reconciled history and exact gap
list before authorizing a single refresh. Do not edit the owner's records
in parallel. Missing history stays explicitly blocked until disposition.

Freeze the shared specs, manifest, workflow, checker, fixture and harness
inputs before spending CI. Compare each `plan.py context` digest. Shared
specs invalidate all five orders even if the transfer was valid on #6132.
Reopen affected orders with the owner, preserve earlier attempts and rerun
only missing or stale scenarios. Expected scope on this proposal:

- 01 claims, incomplete, upgrade-01.
- 02 identity, ownership, recovery, legacy, operator, intermediate.
- 03 inherit, overlap, validity-03, delete-03, upgrade-negative-03.
- 04 replace, rollback, revoke, deadline, invalidation, tenant-delete-fence-04,
  binding-config-04, upgrade-04.
- 05 policy, binding-coverage-05, managed-05, connection, accessible-05, upgrade-05.

Propose one separately authorized exact-head run of
`.github/workflows/sso-account-lifecycle-validation.yml` for these gaps.
Use one exact-ref dispatch with no inputs after authorization. The current
workflow has five PostgreSQL 19 validation jobs. Only 01, 04 and 05 run
historical matrices, each with five SQLite and five PostgreSQL cells.
02 runs its pinned recovery helper and strict recovery checker, including
the #6306 autovacuum-worker case and the separate DSN-only refusal.
03 retains both engines' grant, workspace, replay and negative cases.
The focused prerequisite job supplies its other exact selectors, Order 06
managed-slot and comparator controls and persistence guards. The 05 browser
job supplies both layouts and the workflow verdict covers these jobs.
Document edits alone do not match the narrowed SSO trigger.
Retain attempt-specific evidence privately and append Results in dependency
order. A missing capture, stale input, skipped test or failed comparator
keeps the gate shut. Require fresh plan handoff ready, 05 scoped closure
and 06 eligibility via next before integrated execution. If later shared
edits invalidate proof, stop for parent reassessment of the run budget.
Keep the archive-backed Order 06 matrix and live provider exchange separately gated.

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
- AC-AUTH-SSO-003.1 / inherit → apps/backend/internal/backendapp/sso_unit_grants_test.go#TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points
- AC-AUTH-SSO-003.2 / overlap → apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/sources plus the source-loss assertions in TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/workspace-entry-points
- AC-AUTH-SSO-003.2 / validity-03 → apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/authority
- AC-AUTH-SSO-003.2 / delete-03 → apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/unit-delete and apps/backend/internal/backendapp/sso_unit_grants_test.go#TestSSOUnitGrantWorkspaceAccess/{sqlite,postgres}/tenant-delete
- AC-AUTH-SSO-006.5 / upgrade-negative-03 → apps/backend/internal/backendapp/sso_upgrade_comparison_test.go#TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order03, apps/backend/internal/orgunit/sso_grants_test.go#TestSSOGrantSources/{sqlite,postgres}/migration-replay and .github/scripts/sso_test_results_test.py
- AC-AUTH-SSO-004.1 / replace → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.1 / rollback → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.2 / revoke → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.3 / deadline → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.3 / invalidation → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-003.2 / tenant-delete-fence-04 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh/{sqlite,postgres}/tenant-delete-fence (pre-writer exclusion, interruption, scoped cleanup and retry)
- AC-AUTH-SSO-006.5 / upgrade-04 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
### Planned order 05 checks

- AC-AUTH-SSO-005.1 and AC-AUTH-SSO-005.3 / `policy` and `binding-coverage-05` → `TestSSOAccessUI/{sqlite,postgres}/{policy,binding-coverage-05}` and `@sso05-policy`.
- AC-AUTH-SSO-005.4 / `managed-05` → `TestSSOAccessUI/{sqlite,postgres}/managed-05` and `@sso05-managed`.
- AC-AUTH-SSO-005.2 / `connection` → `TestSSOAccessUI/{sqlite,postgres}/connection` and `@sso05-connection`.
- AC-AUTH-SSO-005.5 / `accessible-05` → `@sso05-accessible`, locale key parity and reviewed keyboard and geometry captures.
- AC-AUTH-SSO-006.5 / `upgrade-05` → `TestSSOUpgradeCompatibility` with the 05 prior/control profile, `TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order05`, `TestSSOUpgradeManifestPinsHistoricalRevision/05` and `@sso05-upgrade`.

The [work order](task-05-access-ui.md#verification) specifies the child
selectors, browser projects, hosted jobs, fixture boundaries, evidence
capture and comparison rules. These are Implement gates for 05.

### Planned order 06 checks

Core owns the focused managed read, installed host, settings and upgrade checks.
Protocol and package checks consume producer evidence.

- AC-AUTH-SSO-003.2, AC-AUTH-SSO-004.3 and AC-AUTH-SSO-006.1 / managed-slot-06 → `apps/backend/internal/backendapp/sso_live_config_test.go#TestSSOManagedSlot06` on SQLite and PostgreSQL. Prove matching-slot reach through the real approval projection, managed-only loss on slot drift, manual preservation and recovery only after new sign-in. Require the [exact checker cases](task-06-official-oidc.md#managed-slot-06).

- AC-AUTH-SSO-006.1 / protocol → external `server/oidc_test.go#TestOIDCExchange`, with the SDK check and `scripts/verify-oidc-results.mjs` asserting the Go JSONL root and all required case paths and their parents in the order 06 protocol result gate. The checker rejects the no-match control. [Order 06](task-06-official-oidc.md)
- AC-AUTH-SSO-006.1 / package-06 → external `make verify-test-package` and Kandev `cmd/plugin-package-verify`, with the validation artifact ID and read-back archive SHA-256.
- AC-AUTH-SSO-006.1 / protocol-old-host → backendapp TestSSOOIDC06, post-05 disposable package-install and typed-exchange smoke with the exact archive SHA-256, using stamped pre-v2, unstamped legacy, compatible unactivated and seeded v2 controls.
- AC-AUTH-SSO-006.1 / settings-06 → TestSSOOIDC06/settings and @sso06-settings in auth/team-sso.spec.ts (auth) and auth/mobile-team-sso.spec.ts (mobile-chrome), post-05 settings smoke at 1440x900 and 390x844 and the protocol fixture's invalid-scope case, covering the controls in the planned UI-OIDC-01 preview. [Order 06](task-06-official-oidc.md)
- AC-AUTH-SSO-006.5 / upgrade-06 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility (core integration after 05, archive-backed order 06 profile and strict evidence checker)

### Rollout checks

- AC-AUTH-SSO-006.2 / restore → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- AC-AUTH-SSO-006.2 / okta → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#team rollout
- AC-AUTH-SSO-006.3 / switch → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- AC-AUTH-SSO-006.4 / accounts → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#legacy accounts
- AC-AUTH-SSO-006.5 / upgrade-07 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-006.6 / opt-in-failure → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#failed opt-in

## E2E tests

Order 05 plans `apps/web/e2e/tests/auth/team-sso.spec.ts` in `auth` and
`apps/web/e2e/tests/auth/mobile-team-sso.spec.ts` in `mobile-chrome`. Each
project exercises policy, access inspection, connection, accessibility and
the unactivated login UI with deterministic fixtures. Capture both layouts.
Order 07 uses `team-sso-rollout.spec.ts` for AC-AUTH-SSO-006.2,
AC-AUTH-SSO-006.4 and AC-AUTH-SSO-006.6. Real provider proof remains part
of integrated 06 and rollout where those orders require it.

Integrated 06 plans the `settings-06` installation-form smoke on the post-05 host with the exact validated archive. Keep the desktop and phone captures and the persistence, secret masking and invalid-scope recovery result with AC-AUTH-SSO-006.1. [Order 06](task-06-official-oidc.md)

## Work orders

- [x] [Task 01: Negotiate verified claims](task-01-verified-claims.md)
- [x] [Task 02: Enforce admission, linking and recovery](task-02-account-lifecycle.md)
- [x] [Task 03: Preserve independent membership sources](task-03-unit-sources.md)
- [x] [Task 04: Reconcile each successful login atomically](task-04-refresh.md)
- [x] [Task 05: Configure and inspect team access](task-05-access-ui.md)
- [ ] [Task 06: Verify the packaged OIDC adapter on the host](task-06-official-oidc.md)
- [ ] [Task 07: Gate activation and rehearse recovery](task-07-deployment.md)

## Verification results

[Run 51644449423](https://github.com/kdlbs/kandev/actions/runs/51644449423) attempt 1 passed all 12 prerequisite jobs on `245c6b1e876befd899f90ad88812773e3892fbb8`. The focused selectors, ten populated PostgreSQL 16/18 matrices with SQLite controls, and both five-journey browser projects passed. All 30 prerequisite receipts were current for that tested snapshot at the time, and order 05 was complete; later shared planning edits changed the fingerprints. The [evidence ledger](/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json) has SHA-256 `b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb`. Earlier attempts and tested input digests are retained.

On the parent-authorized exact-ref refresh branch `ci/sso06-managed-c572a332`, commit `7d7d7d94cdea3061ce5fa5a6635acfa833cd9bd2` has tree `c572a3327a54fafe0d18b1aa1dbce22e9359279f`. [Run 51711581871](https://github.com/kdlbs/kandev/actions/runs/51711581871) attempt 1 completed all 12 order 01–05 prerequisite jobs and both Order 06 managed-slot PostgreSQL jobs successfully. All 14 artifact ZIP sizes and digests matched GitHub; every retained `SHA256SUMS` entry passed, and the exact committed checker passed 34 profile and negative-control invocations. The two managed-slot artifacts each passed all 19 leaves. The Browser artifact passed both projects; 11 of the 18 required captures are byte-identical to the prior reviewed run, and the 7 changed captures were opened and passed the visual delta recheck. The private [evidence ledger](/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/evidence-ledger.json) SHA-256 is `7e90b358abcc78a8cbc83ddb063dc1011da5373b15a3ec672fd35cd82a257eaa`; the [visual delta report](/root/.cache/kdev-control/runs/team-sso-06-hosted-51711581871/browser-visual-delta.md) SHA-256 is `9ac5c9f605851d4e07b9667e3e77adc8e3e07d818587edd7ca846b72e1c51ffd`. Order 01–05 receipts now record the verified run against the c572 fingerprints. The current feature checkout has different fingerprints, so these hosted receipts remain historical for this checkout and do not clear its stale prerequisite gate. No integrated Order 06 upgrade or external OIDC exchange ran.

Order 05 Analysis on #6084 passed catalog validation, the 36 specification
linter tests, specification lint, the documentation reference preflight and
the scoped diff check. The checked-out package includes 3, 7, 6 and 8 stale
receipts for orders 01–04 respectively after the shared planning edits.
`handoff --phase plan` remains blocked by those receipts. The prerequisite
section records the exact rerun scope and retains the historical proof.
Order 05 runtime checks and `upgrade-05` are pending.

Earlier 01/#5931 and 02/#5950 matrices used control `4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f`. A later order 01 attempt ran ten cells without skips and failed on changed default-off `usage_history_migration_state` rows. The order 01 and 02 Results retain those attempts and their original controls.

On checked main `2414ef406edbf9efdad0f32394a96f1385e61e52`, 01 and 02 are merged through #5950 and #6012. [Run 50491738426](https://github.com/kdlbs/kandev/actions/runs/50491738426) attempt 1 on reviewed head `8a42385ffe1bfcf857184acea1507ae9f4a52c13` passed all four historical jobs. A bounded inspection verified the selected report and JSONL member hashes and checked the recorded ten cells per job. The control was `b5d683e292bd3982a079a3bc94d930c2961cdced`. A matching run result is historical evidence for the documented inputs.

On prerequisite ref `ci/sso-prerequisite-94bc3f66` at exact head `ecb209722493497a2ceedbb3146848e0596d0bec` (base `2414ef406edbf9efdad0f32394a96f1385e61e52`, five reviewed docs plus three CI proof-tooling files), [run 50517969146](https://github.com/kdlbs/kandev/actions/runs/50517969146) attempt 1 completed successfully across the focused job and all four historical jobs. Focused artifact `17323020737` passed the exact ten-root/five-package gate with 163 test passes, five package passes, zero skips or failures, 19 checker negative controls and three overlay tests. Order 01 artifacts `17324117046` and `17323822018` passed ten cells each against #5931 prior `a56c3eea74571fd69b15190db39f349849bee6da` and control `b5d683e292bd3982a079a3bc94d930c2961cdced` on SQLite 3.51.1 and PostgreSQL 16.16/18.7. Order 02 artifacts `17324566473` and `17323303301` passed ten cells each against #5950 prior `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713` and the same control, plus the PostgreSQL 16/18 offline recovery fences and DSN-only gates. Published ZIP digests and every retained SHA256SUMS entry were verified. All ten 01/02 receipts were appended on the current input digests and the planning gate now reports `03-unit-sources` eligible with no errors. The pre-reconciliation task-01 Results block is archived verbatim at `~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/task-01-results-before-prereq.json` (SHA-256 `478d0e71319c14c4c94ec922b3eebec4b654188e0104bab28e08d29d5a102587`); commands were omitted from the compacted prior task-01 entries to stay within the plan loader's 64 KiB Results limit while retaining every attempt, verdict, digest, evidence path and hash. The full omitted command history is preserved durably in the [pre-reconciliation task-01 Results](https://github.com/kdlbs/kandev/blob/2414ef406edbf9efdad0f32394a96f1385e61e52/docs/plans/team-sso/task-01-verified-claims.md#results), verified identical to the archived JSON. Orders 03 through 07 remain pending.

On verification ref `ci/sso-unit-grants-c70fa8c0` at exact head `354e392e93f3e51fc0c5e8cd9848570de671bf7a` (parent `2414ef406edbf9efdad0f32394a96f1385e61e52`, exactly the reviewed 36 paths, manifest `c70fa8c05bc74d2024dcd07440918511307121b5b0836e84ab3e0df780fd2a3d`, tracked diff `d2e06dec2878297fb8fe75fe9597aa989f8e464ba02d203db11e30b79fa06b73`), [run 50542409703](https://github.com/kdlbs/kandev/actions/runs/50542409703) attempt 1 ran once via `workflow_dispatch`. The focused job passed artifact `17333150884` with 163 test passes, five package passes, zero skips/failures, 30 checker negative tests and three overlay tests. All six matrix jobs failed in the pinned historical upgrade matrix: every job passed its five SQLite cells with full checkpoints, but all five PostgreSQL cells failed at candidate boot with `org unit service: SSO unit grant index idx_sso_unit_grants_user/unit has incompatible definition`. The reports retain ten cell keys each, with PostgreSQL cells containing only baseline/base-control checkpoints; the checker rejected every matrix. Root cause is `unitGrantIndexMatches` in `apps/backend/internal/orgunit/sso_grants_schema.go` matching `usingbtree` before whitespace removal, so PostgreSQL `pg_indexes` `USING btree` definitions never match. The order 03 unit-grants step was skipped on both jobs, producing no `unit-grants.jsonl`, comparator/migration-replay verdicts or `checker-negative-03.log`. All seven artifact ZIP digests, identities and retained `SHA256SUMS` entries were verified; the full run summary is retained at `~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json` (SHA-256 `2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522`), with job logs and step outcomes retained beside it. Only supported Results were refreshed: focused passes for 01 `claims`/`incomplete` and 02 `ownership`/`legacy`; failures or blocked entries for the remaining scenarios. The pre-refresh task-01 and task-02 Results JSON are archived verbatim at `~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/task-01-results-before-refresh.json` (SHA-256 `bcb7c3e088ed29e08acee95334944029074bdd08495e270ed16b180cc1108b2f`) and `task-02-results-before-refresh.json` (SHA-256 `d6dc89ce2cb224fd24b6a060637e85fd9fa49bceadc13695c42cb96ed314fca8`); commands were omitted from compacted earlier entries to stay within the plan loader's 64 KiB Results limit. Order 03 remains pending; no second commit, push, dispatch, PR, merge or activation occurred.

On fast-forward remediation commit `cf8511ef6a4c6a5d3103ab30f889db8bdad7f911` (parent `354e392e93f3e51fc0c5e8cd9848570de671bf7a`, seven paths: both index matchers, their focused regression tests, and retained failure plan/evidence updates), normal hooks passed and the same `ci/sso-unit-grants-c70fa8c0` ref was pushed fast-forward with remote SHA verified. The single rerun [50554876318](https://github.com/kdlbs/kandev/actions/runs/50554876318) attempt 1 completed successfully across all six matrix jobs and the prerequisite-focused job. Focused artifact `17338088043` passed 163 test passes, five package passes, zero skips/failures, 30 checker negative tests and three overlay tests. Order 01, 02 and 03 PostgreSQL 16 and 18 jobs each passed ten cells on SQLite 3.51.1 and PostgreSQL 16.16/18.7 with the original historical prior/control pins; only the expected rollback checkpoints were false (`expansion-before-commit` and `interrupt-before-commit` for order 01, `interrupt-before-commit` for orders 02 and 03), and each job recorded 11 test passes. Order 03 unit-grants artifacts `17340311455` and `17338806733` each passed 209 events and 50 exact test passes with zero skips/failures, including comparator `order03`, both migration-replay subtrees and the manifest pin; separate `checker-negative-03.log` in each job ran 30 tests OK. Order 01/02 auth, backendapp, usage-history, recovery and DSN-only gates passed. All seven ZIP digests, identities and retained `SHA256SUMS` entries were verified; the independent verification summary is at `~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/verification-summary.json` (SHA-256 `30dbacaa2db999e25f65c702281b40ab9e38b37db63b558316e235b7439f52bf`), with run metadata in `run-summary.json` (SHA-256 `c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40`). All order 01/02/03 Results were refreshed with the passing revised-candidate proof while retaining every earlier attempt and failure; task-03 is marked done and checked in the manifest. The pre-success task-01 and task-02 Results JSON are archived verbatim at `~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/task-01-results-before-success.json` (SHA-256 `0120a761aee935b6c2920298d5fe0a16ddca9ec64744923bfec22141e73dd6d3`) and `task-02-results-before-success.json` (SHA-256 `7222832a2b4d674481668e280f089c645d600db7dd7e69bf9fa66ac2aaf9393c`); earlier observed/resolution prose was compacted only to satisfy the plan loader's 64 KiB Results limit while retaining every attempt, verdict, digest, evidence path and hash. No further push, PR, merge or activation occurred.

On order 04 verification ref `ci/sso04-refresh-a6eb9be6` at exact head `1001f29b366021f1a77232ecdd8f9904be146ee1` (parent `343997c184fcb2a4d9f62fb6cf3319b3e63ce3aa`, base `ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6`), [run 51028755612](https://github.com/kdlbs/kandev/actions/runs/51028755612) attempt 1 completed successfully across the focused job and all eight PostgreSQL 16/18 order jobs. Order 04 refresh artifacts `17535739286` and `17537123005` each passed 135 test passes with zero skips/failures across all seven seeded scenarios on SQLite and PostgreSQL, including comparator and manifest pins; `checker-negative-04.log` ran 34 tests OK in each job. Order 04 upgrade artifacts passed ten cells each on SQLite 3.51.1 and PostgreSQL 16.16/18.7 against prior `d644dac4` and control `ce1d68a2`, with only the expected auth/orgunit interrupt-before-commit checkpoints false, 11 passes per job and zero skips/failures. PostgreSQL 16 job `157547071006` passed `sqlguard` and `storeconformance` persistence guards (`ok ... 211.080s`); PostgreSQL 18 skipped that step by workflow condition. All nine artifact ZIP digests, identities and retained `SHA256SUMS` entries were verified; the independent verification summary is at `~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json` (SHA-256 `477d3d168a76021df0c141b73e2d06737ba80d6841ab2b3b858aa940ae0843e9`). Task 04 is marked done and checked in the manifest. Order-scoped completion via `python3 scripts/plan.py next docs/plans/team-sso --only 04-refresh --json` reports done with no evidence gaps; package-wide `handoff --phase implement` still includes future orders 05-07 and remains blocked by them. No PR, merge or activation occurred in Implement.

## Decisions

### 2026-12-26, binary rollback compatibility

Implement the reviewed six-document SSO binary rollback package. Ordinary
startup initializes only missing SSO structures at version 1 and preserves
existing 1/1 and 2/2 profiles, including the 05 coverage state. Auth 3/grants
2 remains a prepared legacy profile and is created only by the explicit
offline preparation command after stopped-writer confirmation and a verified
matching recovery backup. Preparation preserves mode and credentials;
official v0.110.0 cannot start the prepared database. Production startup
refuses active mode for every profile. Update the 01–05 ordinary and prepared
comparisons together and keep order 06 with its parent. Historical receipts
and artifacts remain immutable.
### 2026-12-24, managed grant read review

The parent confirmed the plugin reviewer's two source findings on cabaad17
and requested a focused amendment to `9616df67`. AC-AUTH-SSO-003.2,
AC-AUTH-SSO-004.3 and AC-AUTH-SSO-006.1 now have a separate early
`managed-slot-06` check. A populated unrelated slot can satisfy a revision
lookup, while the managed read drops the correct reference. Preserve the
authoritative reference through the joined read and reject unrelated slots
using existing configuration APIs. Require positive reach before testing loss
and recovery in `settings-06` and `protocol-old-host`. Keep 05 as the start
dependency. The new focused proof needs neither external artifact transport
nor an issuer. No integrated results exist. Recompute the 01–05 input
manifest on the revised proposal and reconcile the transferred history before
the single proposed refresh. Later changes to shared reader, workflow or
checker inputs require fresh evidence for affected scenarios.

### 2026-12-24, order 06 pre-freeze review

Parent review of proposal `5e687cd5` accepts the independent prior and
control, both layouts and the raw slot distinction. For 006.1 require
separate output roots and individual review of 14 settings-06 states,
exact host subcases and a verified producer reader and HTTPS issuer.
For 006.5 require the exact comparator children and negative controls.
Repeat all affected checks after the shared edits. No prior attempts for
06 exist. The [verification contract](task-06-official-oidc.md#verification)
records the open infrastructure decisions. Keep existing configuration
APIs and limit any proposed slot correction to the adapter's declared
credential. No implementation or dispatch authorization follows.

### 2026-12-24, order 06 Analysis

The #5929 core assignment expands AC-AUTH-SSO-006.1 from generic v2
compatibility to explicit source selection, coverage, rotation and recovery
with the actual package. Replace the unattempted protocol-only stub with
external protocol/package checks and integrated host and settings checks.
Keep AC-AUTH-SSO-006.5 and require installed-byte evidence throughout
upgrade-06. Repeat affected checks per [prerequisites](#prerequisite-for-order-06).
Propose #6132 squash as prior and fresh main as separate control. Use public
SDK v0.10.0 and stamped minimum 0.110.0. This supersedes development
workspace assumptions. Review the pins and runner access before execution.


### 2026-12-23, order 05 Analysis

The #5929 assignment gives order 05 the host policy and access experience
from merged #6084. Keep v2 fixtures isolated and leave the production mode
writer with 07. The order distinguishes persisted inactive drafts, saved
live revisions that invalidate managed grants, and suspended approvals that
require explicit reapproval. AC-AUTH-SSO-005.3 makes the existing
`binding-coverage-05` handoff explicit. AC-AUTH-SSO-005.4 and
AC-AUTH-SSO-005.5 carry provenance, expiry, revocation and responsive
accessibility into explicit checks. AC-AUTH-SSO-006.5 retains all rollout
compatibility requirements.

The Analysis proposal uses an additive approval field and the existing
binding rows, policy/recovery guards and generated plugin settings. It
proposes #6084 as both the prior source and the unmodified control source
for 05. Build the two roles independently and compare separate matched
copies. Use the existing exact-delta comparison for the single new column
and auth marker. The parent reviews the pins, comparison and early
prerequisite batch before execution. The adapter settings snapshot came
from the [standalone OIDC task](/t/9a5445b5-e04b-4d8a-be89-61b81454d8ba)
and [its manifest at the observed head](https://github.com/kdlbs/kandev-plugin-oidc/blob/ae42e722aba2e5f6dc99318d3f5a73b22b1f0f73/manifest.yaml).
Core and adapter ownership stay as recorded in the early standalone decision.

Use the order-scoped `next --only 05-access-ui --json` result to report 05
verification and its prerequisite status. Full `handoff --phase implement`
still includes independent order 06 package evidence and order 07 rollout
and activation rehearsal. A completed 05 gives the parent scoped handoff
evidence for integrated 06. It does not certify the full package, authorize
an external action, or satisfy a workflow completion signal that requires
the full handoff. The Analysis task remains parked for parent review.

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

- Order 01 keeps the existing SDK handshake. Require explicit contract 2, native auth capability and optional RPC support irrespective of the host version string. The stamped floor is 0.110.0.
- Before 02, confirm single binding, independent local authority and group limits. Order 04 uses the eight-hour deadline across credentials and sockets. Before 07 approve or revise the proposed attended enrollment, v1 retirement and one-time browser reauthentication. Preserve current deployment until explicit activation.
- Confirm read-only cross-repository artifact transport and an approved HTTPS fixture before 06. No publication is authorized here.
- Before rollout, prove Okta group completeness and approve any additional provider matrix, including Authentik. Do not infer support from fixture results.
