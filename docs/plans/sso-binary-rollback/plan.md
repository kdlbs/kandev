---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AUTH-ROLLBACK-001
  - REQ-AUTH-ROLLBACK-002
system_design:
  - ../../specs/auth/system-design/sso-binary-rollback.md
legacy_specs: []
---

# Preserve binary rollback before Team SSO preparation

## Overview

Implement [ordinary compatibility](../../specs/auth/requirements/sso-binary-rollback.md) first, reuse the validated storage profiles for offline preparation, and exercise both released processes against the completed candidate. Capture the failure on unmodified main before production edits in 01. Repeat from a new seed on the final candidate in 03.

## Scope

Implementation of work orders 01–03 is authorized in this task. Keep publication, CI dispatch, provider work, the separate Order 06 branch, deployment, activation and release work outside this scope. Publication remains deferred to the assigned PR step.

## Evidence and technical approach

Verified main 2d07ee808dc921f337e3140f275a9f67c0155d0a and v0.110.0 a7cdfb9b4da941f5ae7008bbde3943a733da85f0. In [run 51933748311](https://github.com/kdlbs/kandev/actions/runs/51933748311), read baseline-process.log in SQLite artifact 17907033684 (job 160572550552) and PostgreSQL artifact 17906374788 (160572550554). Both report required auth store migration failure on unsupported SSO schema version 3 during PAT rollback. The second rejection is source-derived. Stable caps both versions at 1 and compares grant column counts exactly.

5292bb9219da (#6084) and 2fa6783a19bb (#6132) made auth/store/sso_schema.go migrateSSOSchema reach 2 then 3. orgunit/sso_grants_schema.go initGrantSchema reaches 2 independently. Keep v1 DDL on ordinary startup. Reuse higher steps only through the offline transaction. Changing markers alone leaves mapped_org_admin on link authority and fails validation. Simply skipping DDL leaves invalid SQL in manual access and deletion paths. Compare all required stores on real boot. Catalog changes to task and GitHub tables are outside the SSO delta and need separate investigation if they block return.

## Decisions

2026-12-26. The user explicitly authorized implementation of the reviewed six-document package at 2d07ee808dc9. This supersedes the prior Analysis-only stop. Implement orders 01–03 sequentially in this workspace, preserve the design and historical evidence, and keep publication separate. No acceptance criterion changed.

2026-12-26. Parent design disposition from [SSO coordination](/t/d32f7354-759a-4641-b3da-d8355778e9a1), Analysis only. Supersedes the original outage and active-mode proposals. AC-AUTH-ROLLBACK-002.2 now preserves ordinary 2/2 service from #6084 (5292bb9219da4b7b86107cfe478bbc5736319ca3) alongside legacy 3/2. Neither pair is eligible for v0.110.0 rollback. Production refuses active on every profile. Repeat expanded, recovery, controls and draft checks. AC-AUTH-ROLLBACK-002.1 requires verified backup restore and operator/target checks before irreversible writes (backup and atomic). AC-AUTH-ROLLBACK-001.3 requires early baseline failure and final fresh roundtrip. No previous implementation attempts exist.

Parent accepts prepared-only 005.1, ordinary 006.3/.5 and separate preparation and activation recovery under 006.6. Orders 01 and 02 below own coordinated host changes after authorization. The parent retains 06 and shared contract disposition. No historical receipts or shared files change in Analysis.

2026-12-26. User prioritizes AC-AUTH-ROLLBACK-001.1 through 002.3 before Team SSO ships. Proposed boundary is explicit storage commit, earlier than activation. No shared requirement or historical result changed. Parent coordination required before changing shared assertions or draft availability. Recheck all scenarios below after reconciliation.

- [Team SSO](../team-sso/plan.md) AC-AUTH-SSO-006.3/.5/.6 require login continuity, default upgrade and recovery. Add the rollback promise before preparation and distinguish forward recovery from cutover restore. Keep 003.2 deletion protections and 005.1 draft readback, conditioned on preparation. Keep active 001–004 behavior isolated to test fixtures.
- 01 preserves prior plugin negotiation and outer version checks. Limit ordinary additions in sso_upgrade_cells_test.go to missing v1 structures. 02 currently reports auth 3, 03 grants 2. Require 1 and 1 on ordinary initialization, interruption retry and replay. Preserve pinned prior snapshots and fault tests.
- 04 historically expands 1/1 to 2/2, current runner expects 3/2 and separately staged commits. Test unchanged 1/1 by default and atomic 3/2 only in preparation. 05 starts at 2/2 and expects auth 3 plus coverage and staged draft. Preserve 2/2 on ordinary startup and exercise the delta via explicit preparation, retain strict schema and draft probes. Also test already expanded 3/2. Keep historical evidence immutable. The 04 grant-only fault runner also creates 1/2 outside normal startup order. Reject it on boot and test explicit forward repair. Replace marker-zero injection for new profiles with transaction faults after real DDL so strict preflight cannot produce a false pass.
- 06 inactive packaged adapter must leave input markers unchanged and old plugin login working. Do not silently use a prepared fixture for default upgrade. Parent owns 06 and external adapter evidence. Coordinate Go comparators, runners, fixtures and .github/scripts/sso-test-results.py with its negative tests together. Never accept either marker indiscriminately or remove wrong-version, row, file, index, mode and outer marker checks.

## ASCII UI preview

UI-01. Settings on desktop and phone, eligible local operator in legacy mode.
Reuse existing layouts, labels and focus behavior. No new preparation control.

```text
Unprepared                     Prepared
Settings                       Settings > Single sign-on
  Security                       [Create draft]
  (no SSO entry)                 Policy  [Save draft]
Direct link > Access denied      Reload > Draft (disabled)
  [Back to settings]             Failed save > Error + edits
```

Phone uses the existing settings list then a single scrolling page with wrapped fields and a reachable back action. Desktop retains its sidebar. Never flash the editor on denied or loading states.

## Tests

- AC-AUTH-ROLLBACK-001.1/.2 and 002.3 map to TestSSOUpgradeCompatibility, TestOrdinarySSOStartupPreservesSupportedAuthVersions, TestOrdinaryUnitGrantStartupKeepsVersionOne, TestSSOUnitGrantWorkspaceAccess and TestSSOControlsStayDeniedUntilPrepared. TestProductionSSOModeAcceptsLegacyAndRefusesActive covers 002.2.
- AC-AUTH-ROLLBACK-002.1/.2 map to launcher/maintenance_sso_test.go TestSSOPrepareBackup, TestSSOPrepareAtomic and TestSSOPrepareRecovery.
- AC-AUTH-ROLLBACK-001.3 maps to backendapp/sso_binary_rollback_test.go TestSSOBinaryRollbackBaseline on pinned main and TestSSOBinaryRollback on the final candidate. Use private redacted per-engine evidence. Reject skips and missing cells.

## E2E tests

AC-AUTH-ROLLBACK-002.3 uses auth/team-sso.spec.ts (auth) and auth/mobile-team-sso.spec.ts (mobile-chrome). AC-AUTH-ROLLBACK-001.3 retains upgrade/release-upgrade.spec.ts (upgrade-desktop). The main-only workflow cannot establish local proof. No hosted substitution or approval assumed.

## Work orders

- [x] [01 Ordinary startup and access](task-01-ordinary.md)
- [x] [02 Offline preparation and recovery](task-02-prepare.md)
- [x] [03 Released binary continuity](task-03-binaries.md)
- [x] [04 Autovacuum is not a recovery peer](task-04-autovacuum-peers.md)

## Verification results

Local Linux amd64 verification on 2026-12-26 used SQLite and disposable PostgreSQL 16. The original 2d07ee808dc9 build reproduced the third-start rejection. The final candidate passed the same-database four-start test with official v0.110.0. All five historical reports passed the strict selector checks. The work orders link private evidence and desktop and phone captures.

Order 04 initially rejected the independent org_deletions table. The corrected comparator requires its exact schema without accepting grant v2. The first shared PostgreSQL historical import lacked session replication privileges. The isolated matrix used a disposable maintenance cluster. Backup and restore used a separate unprivileged application owner and maintenance login. An earlier shared database cleanup timed out and a test role initially lacked schema creation in the default database. The qualified race and package checks passed with isolated targets. Preflight, browser and harness development failures are retained in the private run directory. No hosted dispatch, publication, activation or Order 06 change.

### Review repairs on d303b030c8fc

The ordinary recovery case reproduced the missing audit column on SQLite and PostgreSQL. Failure injection now requires the audit trigger to fire, and the success and rollback paths check the persisted 1/1, 2/2 and 3/2 pairs. The misplaced-index case first reproduced acceptance by both engines, then exposed an earlier base schema write. Both checks now run before migrations. The private evidence directory retains recovery-red-*.log, idx-red.log and idx-startup-red.log.

The Linux file identity test checks reopen and replacement. The Windows test cross-compiled for amd64. Native Windows execution remains unverified. The first historical rerun lost its disposable PostgreSQL cluster during Order 05. Its logs remain separate from the replacement run. The PR contains sanitized desktop and phone examples. Hosted checks remain separate from local evidence.

## Risks

Shared SSO checks encode automatic expansion. Use the approved per-order profiles above. A mixed fleet cannot safely cross the preparation boundary. Treat unverified binary identity, unavailable engines and incomplete coverage as blockers.
