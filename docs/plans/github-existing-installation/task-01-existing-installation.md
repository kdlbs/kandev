---
id: "01-existing-installation"
specification_version: 1
title: "Connect a known existing GitHub App installation through OAuth"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-003
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.5
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7
system_design:
  - ../../specs/integrations/system-design/github-existing-installation.md
---

# Task 01: Existing-installation OAuth onboarding

## Summary

Deliver one supported API-first path from known installation selection through OAuth to a persisted workspace connection. Extend native state and verification owners, retaining the current installation path. This order includes its own migration, authorization, callback and integrated journey evidence.

## In scope

The start request's optional installation ID; independent persisted target; host-specific policy/PKCE and client-ID wiring; existing callback's two server-state-controlled modes; native actor-aware replacement; migration compatibility and focused fixture regressions; public integration guide procedure.

## Out of scope

Installation discovery or picker, new rendered UI, automatic reuse/copy API, registration bootstrap, broker redesign, external management contract changes, reconciler/deployment edits, live settings, schedules and production credentials. Publication belongs to a later separately authorized step.

## Acceptance

- The integrated registered HTTP journey connects two independently configured workspaces to one existing installation without requiring a callback installation query or changing the provider grant; independent readback and disconnect behavior meet requirement 003.
- The exact persisted target, state/policy/registration binding and final current-actor/generation checks reject all documented invalid/stale histories while retaining legacy/new/personal paths.
- SQLite/PostgreSQL upgrade and replay preserve old pending attempts and new persisted state; the operator procedure accurately states per-workspace authorization and remaining deployment/worker acceptance.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/store.go",
    "apps/backend/internal/github/store_connections.go",
    "apps/backend/internal/github/store_enterprise_auth.go",
    "apps/backend/internal/github/oauth_flow.go",
    "apps/backend/internal/github/app_installation_service.go",
    "apps/backend/internal/github/service_app_auth.go",
    "apps/backend/internal/github/controller_auth.go",
    "apps/backend/internal/github/service_app_auth_connection_store.go",
    "apps/backend/internal/github/service_connections.go",
    "apps/backend/internal/github/service_management.go",
    "apps/backend/internal/github/app_client.go",
    "apps/backend/internal/github/auth_resolver.go",
    "apps/backend/internal/github/personal_auth_service.go",
    "apps/backend/internal/github/app_installation_service_test.go",
    "apps/backend/internal/github/oauth_flow_test.go",
    "apps/backend/internal/github/oauth_installation_access_integration_test.go",
    "apps/backend/internal/github/controller_app_registration_test.go",
    "apps/backend/internal/github/service_management_test.go",
    "apps/backend/internal/github/store_postgres_test.go",
    "apps/backend/internal/github/existing_installation_test.go",
    "apps/backend/internal/github/existing_installation_http_test.go",
    "apps/backend/internal/github/existing_installation_store_test.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/sqlite.sql",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/postgres.sql",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "docs/public/integrations.md",
    ".github/workflows/backend-tests.yml",
    "apps/backend/internal/github/controller.go",
    "apps/backend/internal/github/service_connections_test.go",
    "apps/backend/internal/github/store_multi_repo_test.go",
    "apps/backend/internal/github/app_client_test.go",
    "apps/backend/internal/github/deployment_app_config.go",
    "docs/specs/integrations/system-design/github-authentication-01.md"
  ],
  "scenarios": [
    {
      "id": "persisted-target",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4"
      ],
      "owner": "01-existing-installation",
      "setup": "Old destination installation 41 and target 77; real auth-flow store with distinct ID sentinels; reconstruct service/store before completion.",
      "action": "Persist a target-bound flow and retrieve/consume it after reconstruction; exercise public/GHE PKCE and GHES confidential policy.",
      "expected": "Target 77, old expectation 41, verifier, host, expiry and policy remain distinct; only hashed state is persisted; start alone changes no connection.",
      "check": "TestExistingAppInstallationPersistence and TestExistingAppInstallationStartHostPolicy in existing_installation_store_test.go/existing_installation_test.go; focused Go command below.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "association-and-state",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7"
      ],
      "owner": "01-existing-installation",
      "setup": "Prior working connection plus local GitHub token/user/paginated-installations/App-installation endpoints.",
      "action": "Complete with code/state; then cover wrong route/App, conflicting target, replay/expiry, missing user membership, provider denial/HTTP/decode error and failed exchange.",
      "expected": "Exact stored target is selected only after all checks; all negative cases perform no replacement; retry requires fresh start; no secret/code/state leaks into redirect.",
      "check": "TestExistingAppInstallationVerification in existing_installation_test.go plus registered HTTP negative cases; grouped focused command below.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "stale-and-revoked",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.3"
      ],
      "owner": "01-existing-installation",
      "setup": "Native serviceAppConnectionStore and real destination row; block a fixture provider response after flow start.",
      "action": "Save a different connection while pending; repeat away-and-back, initially-empty connect/disconnect and delete/recreate; separately revoke initiating management authority during held verification; release callback.",
      "expected": "Final generation, retained-flow and management checks reject stale/unauthorized completion; latest row and credentials survive, including remaining disconnected; no authority comes from callback visitor.",
      "check": "TestExistingAppInstallationStaleAndRevoked in existing_installation_http_test.go with current actor resolver and native commit adapter; focused command below.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "upgrade-replay",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6"
      ],
      "owner": "01-existing-installation",
      "setup": "Fresh and pre-column SQLite/PostgreSQL stores containing unconsumed legacy installation/personal flow rows.",
      "action": "Initialize owner twice, round-trip target state, upgrade old schemas and replay any relevant table rebuild; execute required-store historical upgrade conformance.",
      "expected": "New nullable column exists; legacy target stays null; old hashes/expiry/verifiers/expectations/consumption values survive; new targets survive restart and consume once.",
      "check": "TestExistingAppInstallationPersistence SQLite/PostgreSQL plus required storeconformance and sqlguard commands below. PostgreSQL subtest must execute with isolated DSN, not skip.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "legacy-and-host-policy",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7"
      ],
      "owner": "01-existing-installation",
      "setup": "Omitted/null target, invalid supplied IDs, existing new-installation and personal fixtures, and each supported host policy.",
      "action": "Start and complete legacy/new/personal flows; attempt missing installation on legacy callback and malformed explicit target; simulate suspended target.",
      "expected": "Legacy URL/exchange and personal behavior remain; legacy missing installation fails; invalid supplied target creates no flow; selected host/policy does not downgrade; suspended target is stored suspended.",
      "check": "Existing TestAppInstallation*, TestOAuthFlow*, TestPersonalAuth* plus new TestExistingAppInstallationCompatibility; combined command below.",
      "surfaces": []
    },
    {
      "id": "independent-workspaces",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.5",
        "AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6"
      ],
      "owner": "01-existing-installation",
      "setup": "Two independent workspace rows with distinct settings and an imported App fixture; real registered routes, OAuth HTTP client and native writer.",
      "action": "POST start for each target; simulate provider redirect with only code/state; reconstruct service for one before callback; read both connections; disconnect first; read second again.",
      "expected": "Both connection rows were produced by callbacks for the same registration/installation; settings/task policy stay as prescribed by native host rules; separate generations; disconnect leaves second connection and provider installation untouched; no provider mutation requests.",
      "check": "TestExistingAppInstallationHTTPJourney in existing_installation_http_test.go. Assert HTTP/SQL readbacks and provider request trace, not just redirects. Operator example matches request contract.",
      "surfaces": [],
      "cadence": "focused"
    }
  ]
}
```

## Verification

The added tests use the `TestExistingAppInstallation` prefix. Reuse existing fixtures and add only distinct cases. Keep early checkpoints ahead of depending implementation: first persist/restore the separate target and policy; then prove the real commit adapter's authority/generation check. All six scenarios above are mandatory Implement checks. Evidence must identify the tested revision, dirty inputs, actual subtests and independent readbacks.

The critical wrong result is a late callback replacing a newly selected connection or binding an installation other than the operator's target. Hold the provider response, change destination state/authority using native operations, release it and observe failure plus unchanged latest row. For away-and-back, retain the visible identity but require the changed generation to reject the old flow. Do not make a fake store implement the missing protection on behalf of production code.

For integrated evidence, start with ordinary workspace rows and seed only App credentials/provider responses. The public HTTP start writes the flow; code/state callback writes the connection; GET connection reads it; DELETE first workspace plus GET second establishes independent disconnect. Assert exact outbound provider endpoint/method traces so the test cannot silently install or update a grant. No rendered surfaces change; browser screenshots and new Playwright infrastructure are unnecessary.

From the repository root, after trusting the local mise.toml, use a Python interpreter with PyYAML for plan commands. Run focused regressions during development, then the combined block once on stable inputs:

```bash
(cd apps/backend && mise exec -- go test -trimpath -tags fts5 ./internal/github -run '^TestExistingAppInstallation' -count=1 -timeout=5m)
(cd apps/backend && mise exec -- go test -trimpath -tags fts5 ./internal/github -run '^Test(AppInstallation|OAuthFlow|PersonalAuth|ExistingAppInstallation)' -count=1 -timeout=10m)
```

The first command is the early/new-behavior selection; do not repeat it separately at final verification if the combined run covers unchanged inputs. Required persistence checks, sequentially, with KANDEV_TEST_POSTGRES_DSN pointing only to a disposable isolated PostgreSQL test database:

```bash
set -euo pipefail
: "${KANDEV_TEST_POSTGRES_DSN:?KANDEV_TEST_POSTGRES_DSN must point to a disposable PostgreSQL database}"
export KANDEV_TEST_POSTGRES_DSN
(cd apps/backend && mise exec -- go test -trimpath -race -tags fts5 ./internal/github -run '^Test(ExistingAppInstallationPersistence|PostgresStoreSchemaReplay|PostgresTeamManagedSchemaUpgradeAndReplay)$' -count=1 -timeout=10m)
(cd apps/backend && mise exec -- go run ./cmd/sqlguard ./internal)
(cd apps/backend && mise exec -- go test -trimpath -race -tags fts5 ./internal/persistence/storeconformance -count=1 -timeout=20m)
mise exec -- make -C apps/backend build-kandev
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
mise exec -- node scripts/validate-public-docs.mjs
mise exec -- node --test scripts/validate-public-docs.test.mjs
python3 scripts/plan.py handoff docs/plans/github-existing-installation --phase implement --base origin/main --json
```

Run gofmt on changed Go files. Backend Static Checks owns routine broad lint; inspect actual registration at the eventual PR head and use scripts/lint-go-changed only for a gap or actionable failure. Current Backend Postgres (packages) also includes the changed package and storeconformance. A held/missing hosted run is unknown; source workflow presence is not executed proof. If the isolated local PostgreSQL prerequisite is unavailable, preserve the blocker; do not report its skipped tests as complete or move the gate without authorization.

The last handoff runs after actual Results receipts are captured. Add all actually affected files to scenario inputs before using proof. The listed v0.93.0 SQL files are conditional fixture inputs: preserve their historical schema and provenance; extend legacy rows only if needed to prove migration, with matching manifest hashes. Extend post_upgrade_required_columns for target_installation_id. Inspect every table-rebuild path in store.go rather than assuming the additive migration covers it.

## Files likely touched

- `apps/backend/internal/github/{models,store,store_connections,oauth_flow,app_installation_service,service_app_auth,controller_auth}.go` and migration/rebuild paths owned by those files.
- `existing_installation_test.go`, `existing_installation_http_test.go`, `existing_installation_store_test.go` alongside existing GitHub tests. Use new files to avoid increasing already oversized test files.
- Historical persistence upgrade manifest and conditional fixture rows; all existing required-store ownership remains unchanged.
- `docs/public/integrations.md`, with a placeholder-only API procedure and no live installation identifiers or secrets.

## Dependencies

None. Run sequentially. Refresh origin/main and inspect any owning-source drift before implementation. No new packages or tools are required beyond the repository's existing toolchain and isolated database fixtures.

## Risks

The callback must not weaken legacy validation when accepting absent installation IDs for the new mode. Capture target and PKCE through all persistence/rebuild paths. Keep ExpectedInstallationID unchanged. Native commit/cleanup code remains the owner of compensation, personal identity and host transitions; do not introduce a second writer to simplify tests.

Real GitHub OAuth/callback delivery and managed task credentials remain unverified by these fixtures. A future live rollout requires its own authorization and acceptance; it must not enable automations during development.

## Parallelism

`sequential`

## Inputs

- [Requirement 003](../../specs/integrations/requirements/github-authentication.md#req-integrations-github-authentication-003-connect-a-known-existing-installation).
- [System design](../../specs/integrations/system-design/github-existing-installation.md).
- Existing AppInstallation, OAuthFlow, controller registration, management and PostgreSQL replay tests.
- Root/scoped AGENTS.md, VERIFICATION.md and backend persistence guidance.

## Results

The original results below are historical pre-publication evidence. PR #6092 is now published. The one AI-review correction batch refreshed the six scenario results using review-race.log (4.857s, real PostgreSQL, no skips); unchanged schema/store conformance and SQL-guard evidence is reused. See Task 02 for correction-specific results. Hosted checks and live acceptance remain separate.

Implemented and locally verified on the task-owned dirty candidate against origin/main `8d164879`. All commands ran through mise where applicable. PostgreSQL ran in the task-owned disposable postgres:16 container with isolated per-test schemas; no live database was used. See verification-summary.json for exact commands/results and raw-log pointers.

TDD: before production edits, the explicit-zero HTTP regression returned 200 and the legacy installation URL (red.log); the same case passed after validation was added (first-green.log). A fixture-only PostgreSQL placeholder issue was corrected before focused-2.log passed. Independent correctness review then identified disconnect lifetime reuse: both held empty-delete/delete-recreate cases incorrectly returned app_connected (disconnect-red.log). The fix retains the flow identity, atomically invalidates target flows on disconnect, and checks existence at final native commit. The held provider fixture snapshots the incoming exchange before disconnect rather than requiring invalidated backend state afterward. final-race.log proves both repaired histories and surrounding controls. Original failed logs remain private; final acceptance receipts below bind the integrated candidate.

The affected race suite passed in 5.440s with PostgreSQL cases executing and no skips. Required persistence conformance passed in 287.350s; build, SQL guard, scoped lint, formatting, specs, public docs (63 tests) and actual-change documentation coverage passed. Correctness/integration and plan/evidence reviewers accepted targeted corrections and reported no remaining actionable findings. No new runtime, dependency, flow kind, callback route, table or UI was introduced. The single added nullable target uses the native state owner; disconnect fencing reuses its existing row.

No commit, push, PR publication, deployment or live configuration mutation was performed. Real GitHub delivery, hosted CI and worker use remain separate unverified states.

```json
[
  {
    "id": "persisted-target",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26+task-owned-unstaged-and-untracked-diff",
    "digest": "d2103af1ad50fc72cb42ab92a900b921681f3ae7bf4e31a57f1a3b170675aceb",
    "observed": "Host-policy URL generation and persisted target 77 versus prior installation 41 passed; SQLite and PostgreSQL restore/consume passed; registered HTTP journey completed after service reconstruction.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log": "ccc5f70b4d1f4130ff83ce97d294ff7ac578074462baf85504c94715ed1262e7",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass"
  },
  {
    "id": "association-and-state",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26+task-owned-unstaged-and-untracked-diff",
    "digest": "d2103af1ad50fc72cb42ab92a900b921681f3ae7bf4e31a57f1a3b170675aceb",
    "observed": "Stored-target verification, callback code/state, conflicting target, wrong configured registration, expired/replayed state, provider errors/denial and suspended status passed. Wrong-registration made no provider calls and did not consume the original state.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log": "ccc5f70b4d1f4130ff83ce97d294ff7ac578074462baf85504c94715ed1262e7",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass"
  },
  {
    "id": "stale-and-revoked",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26+task-owned-unstaged-and-untracked-diff",
    "digest": "d2103af1ad50fc72cb42ab92a900b921681f3ae7bf4e31a57f1a3b170675aceb",
    "observed": "Held native callbacks failed after replacement, away-and-back, empty-connect-disconnect, delete/recreate and authority revocation, preserving the latest row/absence. Both disconnect histories failed before the flow-row fence and passed after it.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log": "ccc5f70b4d1f4130ff83ce97d294ff7ac578074462baf85504c94715ed1262e7",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass"
  },
  {
    "id": "upgrade-replay",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26+task-owned-unstaged-and-untracked-diff",
    "digest": "d2103af1ad50fc72cb42ab92a900b921681f3ae7bf4e31a57f1a3b170675aceb",
    "observed": "SQLite and PostgreSQL fresh/old-column/double-init and new target consume passed, preserving legacy/personal rows; native disconnect removed consumed target state and preserved legacy null-target state. Full required-store conformance passed with real isolated PostgreSQL.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log": "ccc5f70b4d1f4130ff83ce97d294ff7ac578074462baf85504c94715ed1262e7",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d"
    },
    "verdict": "pass"
  },
  {
    "id": "legacy-and-host-policy",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26+task-owned-unstaged-and-untracked-diff",
    "digest": "d2103af1ad50fc72cb42ab92a900b921681f3ae7bf4e31a57f1a3b170675aceb",
    "observed": "Legacy installation, personal, PKCE host and confidential GHES policy controls passed. Legacy missing installation and invalid existing selection were rejected; suspended installation remained suspended.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log": "ccc5f70b4d1f4130ff83ce97d294ff7ac578074462baf85504c94715ed1262e7",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass"
  },
  {
    "id": "independent-workspaces",
    "attempt": 1,
    "revision": "8d164879629a7424c5796ffc984b2edafde81a26+task-owned-unstaged-and-untracked-diff",
    "digest": "d2103af1ad50fc72cb42ab92a900b921681f3ae7bf4e31a57f1a3b170675aceb",
    "observed": "Two independent workspaces connected through real registered HTTP callbacks with only code/state, one across service reconstruction. Native API/SQL/settings readback matched and disconnect left the other workspace unchanged. Provider trace contained no installation/grant mutations.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/final-race.log": "ccc5f70b4d1f4130ff83ce97d294ff7ac578074462baf85504c94715ed1262e7",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass"
  },
  {
    "id": "persisted-target",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "d943b7e64dcec3703a1b0e4ef69a485dd3ee74f9a29534a66c0aae48d53fb80f",
    "observed": "Affected native GitHub race suite passed with real PostgreSQL/no skips; old scenario behavior retained. Unchanged persistence conformance and SQL guard reused.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass",
    "resolution": "Refreshed affected race evidence after one consolidated AI-review correction; reused unchanged persistence/SQL evidence. Historical digests remain intact."
  },
  {
    "id": "association-and-state",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "d943b7e64dcec3703a1b0e4ef69a485dd3ee74f9a29534a66c0aae48d53fb80f",
    "observed": "Affected native GitHub race suite passed with real PostgreSQL/no skips; old scenario behavior retained. Unchanged persistence conformance and SQL guard reused.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass",
    "resolution": "Refreshed affected race evidence after one consolidated AI-review correction; reused unchanged persistence/SQL evidence. Historical digests remain intact."
  },
  {
    "id": "stale-and-revoked",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "d943b7e64dcec3703a1b0e4ef69a485dd3ee74f9a29534a66c0aae48d53fb80f",
    "observed": "Affected native GitHub race suite passed with real PostgreSQL/no skips; old scenario behavior retained. Unchanged persistence conformance and SQL guard reused.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass",
    "resolution": "Refreshed affected race evidence after one consolidated AI-review correction; reused unchanged persistence/SQL evidence. Historical digests remain intact."
  },
  {
    "id": "upgrade-replay",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "d943b7e64dcec3703a1b0e4ef69a485dd3ee74f9a29534a66c0aae48d53fb80f",
    "observed": "Affected native GitHub race suite passed with real PostgreSQL/no skips; old scenario behavior retained. Unchanged persistence conformance and SQL guard reused.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass",
    "resolution": "Refreshed affected race evidence after one consolidated AI-review correction; reused unchanged persistence/SQL evidence. Historical digests remain intact."
  },
  {
    "id": "legacy-and-host-policy",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "d943b7e64dcec3703a1b0e4ef69a485dd3ee74f9a29534a66c0aae48d53fb80f",
    "observed": "Affected native GitHub race suite passed with real PostgreSQL/no skips; old scenario behavior retained. Unchanged persistence conformance and SQL guard reused.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass",
    "resolution": "Refreshed affected race evidence after one consolidated AI-review correction; reused unchanged persistence/SQL evidence. Historical digests remain intact."
  },
  {
    "id": "independent-workspaces",
    "attempt": 2,
    "revision": "08d3288f0046e1c2a545dd47668e31ef5d4a0639+task-owned-correction-diff",
    "digest": "d943b7e64dcec3703a1b0e4ef69a485dd3ee74f9a29534a66c0aae48d53fb80f",
    "observed": "Affected native GitHub race suite passed with real PostgreSQL/no skips; old scenario behavior retained. Unchanged persistence conformance and SQL guard reused.",
    "evidence": [
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json"
    ],
    "sha256": {
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-race.log": "f37643062896b3de15aca0b77c8d7c985e8b9d9fd14a2df24954ee438a987ffd",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/review-verification-summary.json": "a46bb71b08900f57850f46517f515f7243fbd68c7f04198537d18119ba15646f",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/conformance.log": "c9adbd600e6429712dcfd7a005aca3631aef7f7ebfd688dc96ceda40cc66860d",
      "/Users/sknape/.cache/kdev-control/runs/github-existing-installation/verification-summary.json": "3c0bf909ce8187db64d36955ab7f67c52a6ee58df28f767c8d282c7fb82f5898"
    },
    "verdict": "pass",
    "resolution": "Refreshed affected race evidence after one consolidated AI-review correction; reused unchanged persistence/SQL evidence. Historical digests remain intact."
  }
]
```
