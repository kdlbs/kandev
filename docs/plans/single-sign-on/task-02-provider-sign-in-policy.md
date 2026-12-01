---
id: "02-provider-sign-in-policy"
title: "Provider sign-in policy"
status: done
wave: 2
depends_on:
  - "01-bound-sign-in-transaction"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-002
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-002.2
  - AC-AUTH-SINGLE-SIGN-ON-002.3
  - AC-AUTH-SINGLE-SIGN-ON-002.4
  - AC-AUTH-SINGLE-SIGN-ON-002.5
  - AC-AUTH-SINGLE-SIGN-ON-002.6
  - AC-AUTH-SINGLE-SIGN-ON-002.7
  - AC-AUTH-SINGLE-SIGN-ON-002.8
  - AC-AUTH-SINGLE-SIGN-ON-002.10
  - AC-AUTH-SINGLE-SIGN-ON-002.11
  - AC-AUTH-SINGLE-SIGN-ON-002.12
  - AC-AUTH-SINGLE-SIGN-ON-002.13
  - AC-AUTH-SINGLE-SIGN-ON-002.14
  - AC-AUTH-SINGLE-SIGN-ON-002.15
  - AC-AUTH-SINGLE-SIGN-ON-002.16
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
  - ../../specs/auth/system-design/single-sign-on-deployment.md
---

# Task 02: Provider sign-in policy

## Summary

The SSO authority configures each provider's policy. The host enforces that
policy, pins the provider's issuer, and protects the last admin atomically. The
same authority governs all privileged plugin admission and update sources.

## In scope

- Provider approval before discovery, canonical redirect URI projection,
  atomic re-pin/link removal with generation checks, and tenant fencing.
- Shared lifecycle admission: immutable package revisions for manifest, UI
  and native execution. Compare the source epoch and expected installed
  revision in the same guard that publishes admission. Quarantine or pause
  unapproved entries before the router opens.
- Authorize trust flags at `runtimeflags.Service.SetOverride`; resolve
  unpinned defaults independently of environment decoding. Validate applied
  startup and set/clear. Commit both confirmed legacy overrides and their
  provenance together or neither.
- Common auth mutation transaction and tenant-authorized last-admin rules.
  Preserve user status on sync and serialize session revocation with link
  commits when Task 04 adopts the guard.
- Backfill durable setup completion; move password setup to the shared
  transaction. Purge pre-v2 browser sessions once, preserving PATs and
  legacy links. Write the independent cutover marker in the auth
  transaction and report its state separately from readiness. Task 05
  adds SSO setup.
- Implement boot provider filtering and labels. Production discovery and
  direct v2 dispatch remain closed until Task 04 has migrated all
  competing issuers. Provider approval and trust settings remain usable.
- The `/settings/system/single-sign-on` provider cards, the sidebar entry, and
  locales.

## Out of scope

- The local-login section, which Task 03 owns.
- Connect, which Task 04 owns.
- The setup offer filter, which Task 05 owns.

## Acceptance

- `TestSSOApprovedPins` exercises the host policy API and dispatcher via
  the isolated adapter harness while production dispatch is still closed.
  Reject ordinary PUT changes or clears for either approved pin, preserving
  policy revision, links and attempts. In `EndpointRepinReplacesPair`, seed
  links for the target pair, the same plugin with a different provider ID,
  a different plugin with the same provider ID, and a legacy v1 row.
  Missing confirmation or stale revision must leave the pair, links,
  revision and fence unchanged.
  A confirmed endpoint-only change persists the new pair, removes only this
  provider's links, and rejects the earlier valid attempt before adapter I/O.
  Assert both one-field neighbors and the v1 row survive unchanged.
  In `EndpointRepinFencesReservedCallback`, reserve valid callbacks for
  the target and both one-field neighbors on separate browser bindings.
  Hold all adapter responses, then replace only the target endpoint
  while keeping it enabled. Release valid responses. Only the target
  expires without auth writes; both neighbors retain their fences and
  complete successfully through the same path.
  Run `TestSQLiteSSORepinRollback/AfterLinkDeletion` and its PostgreSQL
  counterpart using the production store. Force an error after a real
  link deletion but before commit. Read the original pair, revision,
  fence, and links back from storage and verify the previous attempt still
  completes. Pre-write rejection is not rollback evidence.
  Also execute `BeforeCommitAfterAllWrites` on both engines. Hold an
  already-reserved valid target callback at the adapter. Inside the re-pin
  transaction prove the new pair, advanced revision/fence and link
  deletion are all staged, then inject failure immediately before commit.
  A fresh transaction must read the complete original state. Release the
  held callback; verify it completes through the actual completion path
  using the original fence rather than an eagerly published fence.
  For a fresh attempt after replacement, `StartAndCallbackUseApprovedPair`
  verifies both dispatches use the new pair despite conflicting case-varied
  inbound headers. Use the replacement policy, not a new initial approval.
- Validate re-pin fencing and tenant/role writes. Exercise production startup
  migration on a fresh DB, initialized DB with disabled bootstrap user and
  legacy link/session/PAT, transaction rollback, failure after the cutover
  commit, restart and protected pre-upgrade snapshot restore on both engines.
  Run the deployment design's read-only marker check on each engine before
  commit, after rollback, after failure just beyond the commit boundary
  and before the next startup step, after restart, and after restore.
  Assert `not_committed` before commit and after rollback/restore,
  `committed` after commit even without readiness, and `unknown` on wrong
  target or read failure. On PostgreSQL use the documented application
  role/search-path preflight. Commit the marker in the app's nondefault
  schema; test a missing schema and a wrong existing accessible schema on
  the correct server/database, neither of which can report `not_committed`.
  Capture the committed diagnostic before releasing the post-commit
  startup barrier; repeat for the existing-marker path.
- Verify independently unpinned fallback, mixed sources, pin removal, and
  the production startup boundary: liveness during resolution; diagnostic
  exit without app readiness for invalid values. With one initial legacy
  row, interrupt after the first confirmed write, restart with both pins
  to commit both values, then remove a pin. Assert complete before/after
  provenance and the intended operator-only authority.
- Under a held after-ready worker, verify first-response quarantine and
  fence package use and respawn when approval changes. In sync and poller
  barrier tests, pause/reapprove or replace the source after candidate
  validation but before publish; separately change the installed revision
  before publish. In the poller also disable the plugin or opt it out of
  auto-update without changing its installed bytes, source or approval.
  After validation, change the instance default from true to false with a
  nil override. Assert the admitted revision is unchanged and no candidate
  worker starts. The same default flip with an explicit true override
  must publish and start the candidate. In all other rejection cases,
  likewise assert no stale admission or worker start.
- In normal production wiring, configure and approve a valid v2 provider
  before issuer migration. Verify no offer in the boot payload and no
  adapter dispatch, attempt creation or sessions from direct start or
  callback. Repeat after restart; no operator setting can open the gate.
- Use the isolated harness for desktop/phone login policy and callback
  checks; verify canonical URI from an alternate origin and disabled or
  quarantined settings. Check disable/re-enable after reload, callback
  after replacement or removal with the session intact, and disable
  alone versus replacement followed by disable both before dispatch and
  after an in-flight adapter returns. Task 04 repeats the actual offer
  check using production wiring.

## ASCII UI preview

UI-02 provider card, from [plan](plan.md#ui-02-settings--system--single-sign-on-tasks-02-03).
AC-002.2, AC-002.11 and AC-002.12. One scrolling column on phone.
`mobile-sso-settings.spec.ts` verifies Save containment, tap target and
persistence. Task 03 adds the local-login section.
AC-002.14 and AC-002.15: reuse current Feature Toggles rows and the mobile
Plugins list/card. An org admin sees the authority requirement; an operator
can open quarantined package/source details and confirm the exact approval.
Cover the inline controls in the same desktop and mobile settings specs.

```text
+-- kandev-plugin-oidc / oidc                 [x] Enabled ----+
| Button label  [Authentik]   Redirect URI  .../callback [Copy] |
| Approved issuer / authorization endpoint          [Re-pin...] |
| Group rules  [kandev-admins] -> [Admin v] ! grants admin [x]|
| Everyone else [Member v]  [x] Update role on every sign-in  |
|                                              [ Save ]       |
| Organizations       [Locked: instance operator only]        |
| Legacy native plugin [Quarantined] [ Review approval ]       |
+-------------------------------------------------------------+
```

## Verification

```bash
set -e -o pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/user/... ./internal/plugins/... ./internal/runtimeflags ./internal/backendapp -run 'SSO|Boot|RuntimeFlag|Override' -count=1)
(cd apps/backend && go test -tags fts5 -json -run '^TestSSOApprovedPins$' ./internal/backendapp -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestSSOApprovedPins/OrdinarySaveRejectsPinChanges","TestSSOApprovedPins/EndpointRepinReplacesPair",
    "TestSSOApprovedPins/EndpointRepinFencesReservedCallback",
    "TestSSOApprovedPins/StartAndCallbackUseApprovedPair"] - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
: "${KANDEV_TEST_POSTGRES_DSN:?Set and export a disposable PostgreSQL test DSN}"
(cd apps/backend && go test -tags fts5 -json -run '^(TestPostgresSSORoleGuard|Test(Postgres|SQLite)SSO(Cutover|RepinRollback)|TestSSOStartupAuthority)$' ./internal/user/store ./internal/backendapp -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestPostgresSSORoleGuard/ConcurrentDemotions","TestPostgresSSORoleGuard/ConcurrentDisable"] +
   ["TestPostgresSSORepinRollback/AfterLinkDeletion","TestSQLiteSSORepinRollback/AfterLinkDeletion"] +
   ["TestPostgresSSORepinRollback/BeforeCommitAfterAllWrites","TestSQLiteSSORepinRollback/BeforeCommitAfterAllWrites"] +
   (["FreshDatabase","InitializedDatabase","MigrationRollback","PostCommitStartupFailure",
     "RepeatStartup","ProtectedRestore","OfflineUnknownTarget"] |
    map(. as $case | ["TestPostgresSSOCutover/","TestSQLiteSSOCutover/"] | map(. + $case)) | flatten) +
   ["TestPostgresSSOCutover/OfflineSchemaMismatch"] +
   (["MaskedInvalidFallback","ValidMixedSources","ActualPinRemoval",
     "InterruptedLegacyConfirmation","LivenessThenInvalidExit"] |
    map("TestSSOStartupAuthority/" + .)) - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/backend && go test -tags fts5 -json -run '^TestSSOAdmissionPublishGuard$' ./internal/plugins -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  ((["PausedAndReapprovedSource","ReplacedSource","ChangedInstalledRevision"] |
   map(. as $case | ["Sync","Poller"] | map("TestSSOAdmissionPublishGuard/" + . + "/" + $case)) |
   flatten) + ["TestSSOAdmissionPublishGuard/Poller/Disabled",
               "TestSSOAdmissionPublishGuard/Poller/OptedOut",
               "TestSSOAdmissionPublishGuard/Poller/InheritedDefaultOff",
               "TestSSOAdmissionPublishGuard/Poller/ExplicitOptInWins"] - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/web && pnpm vitest run components/settings/system/single-sign-on-settings.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-settings.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-settings.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/store/{schema.go,store.go,models.go}`
- `apps/backend/internal/user/store/{store.go,sqlite.go}` and the new
  `role_guard_test.go`
- `apps/backend/internal/auth/{sso_policy.go,sso_authority.go,service_sso.go,service_users.go}`
  and tests
- `apps/backend/internal/auth/httpapi/handlers_sso.go` and tests
- `apps/backend/internal/plugins/{handlers,marketplace_handlers,autoupdate}.go`
  and the shared admission service and tests
- `apps/backend/internal/backendapp/{boot_state.go,helpers.go}`
- `apps/backend/internal/runtimeflags/{service,handlers}.go` and override
  persistence/migration, Feature Toggles and plugin management settings.
- `apps/web/components/settings/system/single-sign-on-settings.tsx` and its
  test, `apps/web/src/settings-routes.tsx`, `settings-tree.tsx`,
  `apps/web/lib/api/domains/auth-api.ts`, and locale files
- `apps/web/e2e/tests/auth/{sso-settings,mobile-sso-settings}.spec.ts`

## Dependencies

Task 01.

## Risks

- The PostgreSQL helper defaults to one connection; use it only if the test
  raises the pool limits and proves both writers held distinct connections.
- An authority-only transition affects org admins' instance plugin controls.

## Parallelism

`sequential`

## Inputs

- Design sections: Provider policy, SSO authority, Persistence, and HTTP API.
- The `users-self-actions.spec.ts` patterns.

## Results

Implemented provider pin persistence, authority-guarded management API,
re-pin and compatibility fences, admission rules, and the shared tenant
role/status mutation guard. The startup flag guard checks both the applied
pair and the unpinned fallback; legacy confirmation writes both choices and
their provenance in one transaction. Password setup now commits its profile,
ownership claims, tenant placement, local identity, first session and durable
setup completion together. Cutover storage recognizes the committed bootstrap
account even if inactive, refuses ambiguous local identities, purges unproven
browser sessions and writes its independent marker. Auth service startup
commits or observes the marker before continuing and logs
`sso_cutover=committed` independently of readiness. Production SSO offers
and dispatch remain closed until the competing browser issuers adopt v2.

The four `TestSSOApprovedPins`, five `TestSSOStartupAuthority`, four
`Test{SQLite,Postgres}SSORepinRollback`, and two PostgreSQL role-guard cases
passed without skips. The re-pin tests fault after link deletion and before
commit after all writes; the original callback succeeds in both cases.
SQLite and PostgreSQL cutover storage race tests passed for fresh, initialized,
and ambiguous v1 states. Password setup tests passed for failed placement,
failed session writes, and restart without reopening setup.

Plugin management HTTP mutations use the applied authority tier. Marketplace
source revisions require operator review before fetch; legacy sources start
paused and stale approval returns a conflict. Operator-only startup derives
the manifest, bundle path and executable from the admitted archive receipt
and digest-addressed tree; absent approvals and invalid trees quarantine the
installation. Operator review can admit a particular installed revision or
catalog artifact and source epoch. Native startup, stale approval, recovery,
and active replacement checks passed in the plugin suite.

The exact pin gate, combined rollback/cutover gate and admission publish
gate each returned `true` without skips. The cutover gate included both
engines, protected snapshot restore, read-only wrong-target and schema
checks, and the marker diagnostic observed before releasing the held
startup boundary. The admission gate exercised ten named Sync/poller
cases after candidate validation: stale source and installation cases
started no new worker, and the explicit opt-in case did.

The exact desktop `auth` and phone `mobile-chrome` Playwright commands each
passed two scenarios after building the host and web artifacts. Each ran
provider pin approval/replacement and native package/source approval
against disposable HTTPS fixtures.
Marketplace source review Vitest passed (3); scoped web lint passed.
The settings and plugin-action Vitest run passed 47 tests across 4 files.
The final Settings refactor was rebuilt and both browser projects passed
again. The changed-package commit hooks passed for `84e6a4663577bd4c4f791f8797e368cd6b145bb7`.
