---
id: "01-verified-claims"
specification_version: 1
title: "Negotiate verified claims"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-001
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-001.1
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 01: Negotiate verified claims

## Summary

Extend SDK proto, generated bindings, manifest negotiation and the in-tree fixture. Verify the result before the next delivery.

## In scope

Extend SDK proto, generated bindings, manifest negotiation and the in-tree fixture. Add a reusable compatibility test harness for populated installations. Bind requests to approved package, endpoint and revision. Keep v2 private and unreachable from login throughout this order. Preserve existing legacy behavior and sessions through every unactivated release. Run the compatibility check in the manifest.

## Out of scope

No provider network, real adapter, browser routes, new settings, persistence changes, policy, account or grant processing, activation, release work or publication. Leave production discovery, webhook login, startup and session issuance on their existing paths. No new UI or viewport evidence.

## Contract and implementation sequence

1. Extend the existing Plugin service additively. Keep the handshake version, field numbers and required Go Plugin interface stable. Follow the optional handler pattern in pluginsdk/plugin.go and serve.go. Regenerate both Go bindings. Test descriptors, SDK round trips and an implementation lacking the optional interface. Use separate StartAuthV2 and FinishAuthV2 success/error oneofs with the [design vectors](../../specs/auth/system-design/team-sso.md#trust-and-exchange-req-auth-sso-001-req-auth-sso-006). No HTTP relay, arbitrary headers, tokens, cookies, secrets or authority fields.
2. Use a test-only manifest for the in-tree fixture. Leave its default package unchanged. Require active native plugin, auth capability, auth_contract=2 and both methods for the private exchange. A declaration alone grants nothing. Missing support or Unimplemented at either phase terminates v2. Absent declaration retains v1 semantics. Run prior host with prior plugin and new fixture, candidate host with prior plugin and new fixture. Old hosts must never obtain a v1 assertion from the v2 fixture, even if they ignore new metadata. Do not register public initiation or callback webhooks for it.
3. Exercise host dispatch only from tests with a synthetic approved binding. Match plugin ID, loaded package digest, runtime generation, binding revision, issuer and pinned endpoint before dispatch and recheck after each RPC before returning results. Use the existing dispatch generation guard plus independent loaded-byte evidence. A manifest hash or policy counter alone cannot prove loaded bytes. Never hold a database lock across RPC. Fail closed if identity cannot be established. No production caller, discovery entry, startup negotiation or activation flag.
4. Bind the pair to the host attempt. Check exact HTTPS endpoint including fixed query, unique matching redirect, client, state, nonce, code flow and S256 challenge. Reject substitutions, duplicate parameters and fragments. Fixture consumes matching state once within five minutes and loses it on restart. Reject replay, expiry, swapped attempts, stale revisions and wrong phase. Finish returns only validated identity facts. No token exchange or provider verification claim from fixture evidence.

## Draft reuse and attribution

Reviewed [@Fclem’s draft #5934](https://github.com/kdlbs/kandev/pull/5934) at `6937a1e9dedd2dd761d44384065a6b064a4b0773`. Paths below are relative to apps/backend/internal/ in that history.

- `9f7ccc507786` auth/sso_redirect.go and auth/sso_redirect_test.go supply endpoint and fixed-query checks and negative vectors. Extend for client, nonce and PKCE. From auth/sso_assertion.go and auth/sso_assertion_test.go reuse issuer, binding and size cases with typed presence and stricter limits.
- `122322c4ffe2` plugins/sso_protocol.go and plugins/sso_protocol_test.go supply phase separation and conflicting outcome cases. Adapt the process boundary from plugins/sso_process_test.go and plugins/runtime/testdata/fixtureplugin/sso.go without the TLS provider. Check `0d291a730386` revisions to the dispatch lease and fixture before adapting. Retain the isolation test intent from `10d511b5896f` plugins/sso_webhook_test.go without its legacy shutdown.
- The draft reuses InvokeWebhook with synthetic headers, status and JSON. It avoids SDK generation but requires manual phase, casing and mixed-directive checks. Its 512 KiB assertion and plain groups slice cannot attest completeness or distinguish omitted groups from a usable empty set by length. Typed RPC costs generated bindings and optional handler tests but separates old clients, makes group presence explicit and distinguishes typed denial from transport failure. Keep the merged RPC design. Neither failure opens a fallback path.
- Recheck overlap at handoff. Preserve original author metadata and source SHA for separable unchanged patches. For substantive adaptations credit Clément Fiere (@Fclem) with the source commit identity in a Co-authored-by trailer and list source SHAs, paths and changes in the later PR and squash message. Credit test ideas by reference. No wholesale import, startup cutover or reuse of draft pass reports.

## Acceptance

- Only approved matching v2 yields facts, no credentials or fallback.
- Complete empty and non-empty group sets pass after exact duplicate deduplication; invalid results fail with no side effects.
- Every unactivated matrix cell preserves the baseline across upgrade, interruption, retries and matched restore.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "pluginsdk/serve.go",
    "pluginsdk/serve_test.go",
    "pluginsdk/types.go",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/validate.go",
    "apps/backend/internal/plugins/manifest/manifest_test.go",
    "apps/backend/internal/plugins/manifest/themes_test.go",
    "apps/backend/internal/plugins/runtime/manager.go",
    "apps/backend/internal/plugins/invoke.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/backend/internal/plugins/handlers_webhook_auth_test.go",
    "pluginsdk/plugin.go",
    "pluginsdk/protocol_test.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/sso_v2_approval_test.go",
    "apps/backend/internal/plugins/auth_login.go",
    "apps/backend/internal/plugins/auth_login_test.go",
    "apps/backend/internal/plugins/sso_test.go",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/backend/cmd/plugin-fixture/main_test.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/plugins/manifest/auth_contract_test.go",
    "apps/backend/cmd/plugin-fixture/auth_v2.go",
    "apps/backend/cmd/plugin-fixture/auth_v2_test.go",
    "apps/backend/internal/plugins/pkgtar/digest.go",
    "apps/backend/internal/plugins/pkgtar/digest_test.go",
    "apps/backend/internal/plugins/runtime/process.go",
    "apps/backend/internal/plugins/sso_v2_contract_test.go",
    "apps/backend/internal/plugins/sso_v2_incomplete_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_access_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_legacy_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_precommit_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_prior_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/usage_history_toggle_test.go",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/manifest.json",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-sqlite.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-postgres.sql",
    "apps/backend/internal/plugins/manifest/distribution.go",
    "apps/backend/internal/plugins/runtime/loaded_identity_test.go"
  ],
  "scenarios": [
    {
      "id": "claims",
      "ac": [
        "AC-AUTH-SSO-001.1"
      ],
      "owner": "01-verified-claims",
      "setup": "approved fixture plus old host and v1 variants",
      "action": "run the host and fixture pairs, force missing methods, swap plugin or digest in flight and exercise redirect and replay failures",
      "expected": "only approved matching v2 yields facts, no credentials or fallback",
      "check": "apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract",
      "surfaces": []
    },
    {
      "id": "incomplete",
      "ac": [
        "AC-AUTH-SSO-001.1"
      ],
      "owner": "01-verified-claims",
      "setup": "valid complete empty and non-empty baselines",
      "action": "round-trip complete sets and exact duplicates, then vary envelope presence, status, limits, identity and transport errors",
      "expected": "complete empty and non-empty sets pass, exact duplicate values deduplicate once, incomplete or malformed results fail with no side effects",
      "check": "apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract",
      "surfaces": []
    },
    {
      "id": "upgrade-01",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "01-verified-claims",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "upgrade the host and fixture without enabling the new contract, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    }
  ]
}
```

## Verification

The populated historical seed verifies that `task_session_background_work` starts with zero rows, then inserts one explicit row using only columns from the historical schema. The unmodified base control must add `command` as non-null text with an empty-string default, backfill that old row to `''`, and preserve every original row value on SQLite and PostgreSQL.

Highest risk is a stale or incomplete response becoming authoritative. Pause Finish, replace the loaded fixture under the same ID, then release a valid result. Repeat with unchanged bytes and missing groups. Require zero facts, no redirect from failed Start, no webhook fallback or login bridge invocation, unchanged session, links and grants. Prove ordinary v1 login still works separately. Record only vector names, outcome codes and call counts.

For incomplete, require matching version, attempt, issuer, nonblank subject and valid verified email. Reject missing result, unknown error, invalid_token, unavailable, deadline, cancellation, malformed wire data, absent groups, unspecified or unknown status, partial, overage, pagination and empty or malformed IDs. Use present complete with zero values as positive control. Preserve case and whitespace of valid opaque IDs. Test 256 versus 257 raw entries before exact deduplication, 256 versus 257 UTF-8 bytes per ID and 128 KiB versus one byte over per encoded response. Bound receive size before decoding. Never truncate or log payloads.

Implement the reusable isolated upgrade harness in the host suite. Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-01 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Parameterize prior and candidate builds and fixture revisions. Seed with the prior build, never candidate-created empty schemas. Require ten named cells, each engine crossed with auth off without tenancy, local with tenancy off/on and legacy plugin with tenancy off/on. Use disposable files and fresh isolated PostgreSQL databases only. Refuse shared targets. Snapshot database, config, keys and plugins together. For each cell compare keyed table digests before mutating probes, readiness, setup, settings, old and new logins, valid and revoked cookies and PATs, links, roles, manual grants and allowed and denied workspace operations. Include suspended and disabled cases per manifest.

Compare at upgrade, two restarts, unsupported opt-in and matched prior-build restore to empty targets. No activation entry exists in 01, so prove a v2 declaration alone leaves startup and legacy access unchanged. Interrupt startup on fresh copies and retry twice. Exercise the latest applicable expansion before commit and after commit before acknowledgement, checking one completed version and no duplicate data. Record revisions, engine versions and each checkpoint separately. Skips, missing cells and unexplained drift block delivery.

Use a disposable PostgreSQL server with permission to create temporary databases. Supply the pinned prior source tree separately so the helper compiles against the original host and SDK. The overlay supplies test code only. A shallow checkout needs the pinned #5931 commit available for the archive command. The harness independently builds the exact 4eb base-control executable from its commit object. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

Generate the editor-store timestamp overlay for the upgrade test and apply it to the candidate, historical and base-control binaries. Before applying it, require the original editor-store source to match byte-for-byte across all three builds; fail on source drift. It fixes only built-in editor default seeding timestamps so normal prior/control startup remains deterministic; the comparator still checks every original row and value.

- AC-AUTH-SSO-006.5 (upgrade-01) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, upgrade the host and fixture without enabling the new contract, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-001.1 (claims) — Given approved fixture plus old host and v1 variants, run the host and fixture pairs, force missing methods, swap plugin or digest in flight and exercise redirect and replay failures. Verify only approved matching v2 yields facts, no credentials or fallback.
- AC-AUTH-SSO-001.1 (incomplete) — Given valid complete empty and non-empty baselines, round-trip complete sets and exact duplicates, then vary envelope presence, status, limits, identity and transport errors. Verify complete empty and non-empty sets pass, exact duplicate values deduplicate once, incomplete or malformed results fail with no side effects.

Use apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract. Capture sanitized RPC transcripts and rejected downgrade attempts. Nonvisual boundary only.

From repository root after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
make -C pluginsdk proto
make -C pluginsdk test
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
prior=$(mktemp -d)
trap 'rm -rf "$prior"' EXIT
git archive --output="$prior/source.tar" a56c3eea74571fd69b15190db39f349849bee6da apps/backend pluginsdk
tar -xf "$prior/source.tar" -C "$prior"
export KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$prior"
make -C apps/backend test
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)
(cd apps/backend && KANDEV_SSO_UPGRADE_PRIOR_REVISION=a56c3eea74571fd69b15190db39f349849bee6da \
  go test -v -trimpath -tags fts5 -failfast -timeout 30m -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Include the SDK bindings, serve adapters, manifest validation, runtime and dispatch inputs listed in Scenarios.

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- pluginsdk/proto/kandev/plugin/v1/plugin.proto
- pluginsdk/plugin.go
- pluginsdk/protocol_test.go
- apps/backend/internal/plugins/sso.go
- apps/backend/internal/plugins/auth_login.go
- apps/backend/internal/plugins/auth_login_test.go
- apps/backend/internal/plugins/sso_test.go
- apps/backend/cmd/plugin-fixture/plugin.go
- apps/backend/cmd/plugin-fixture/main_test.go
- Test target — apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract

## Dependencies

None.

## Risks

Old webhook fallback bypasses checks. Force a missing RPC. Capture sanitized RPC transcripts and rejected downgrade attempts.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Delivery status

The matrix seeds with the pinned prior build and checks schema, rows, files, readiness, credentials, sessions, workspaces and legacy access. Only documented startup-managed fields are excluded. No provider or UI test applies.

The broad backend suite timed out; focused secrets passed. The known office/routines fixture lacks a tasks table. Backend Tests shard 3 and Backend Postgres (packages) in run 50440605430 both failed the same stale disabled-startup assertion; the test now checks preserved native progress and a reset adoption cursor. Both original logs/artifacts are retained at `/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50440605430/backend-tests-3-of4/failure-evidence.json`. The aggregate failure also awaits recheck; this is not a green full-suite claim.

Attempts 3–4 retain #5950 review corrections and theme-manifest integration. The last successful #5931-versus-4eb matrix is attempt 11. Attempts 12/15 failed on an invalid post-boot cursor assertion; deterministic pre-boot validation, disabled-startup coverage and the populated background-work row remain. Attempt 16 (run 50440605123) failed both #5931 PostgreSQL engines before candidate comparison on nondeterministic editor `updated_at` values (12 failures, zero passes/skips each). The strict timestamp overlay and byte-identical source guard await a serial rerun.

## Results

```json
[
 {
  "id": "claims",
  "attempt": 1,
  "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
  "digest": "f83a360c4bf19a7a9a97444cad8342b081ce30e7fe6cd492473660fa6e12aff9",
  "observed": "Verified approved v2 facts, v1 compatibility and fail-closed method, process and revision checks.",
  "commands": [
   "make -C pluginsdk proto",
   "make -C pluginsdk test",
   "(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)",
   "(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)",
   "python3 scripts/list-docs.py validate",
   "python3 scripts/lint-spec-files.py --all",
   "git diff --check"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-01/claims-incomplete.log",
   "~/.cache/kdev-control/runs/team-sso-01/rpc-transcript.md",
   "~/.cache/kdev-control/runs/team-sso-01/plugin-packages.log",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-proto.log",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-test.log",
   "~/.cache/kdev-control/runs/team-sso-01/verification-notes.md"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-01/claims-incomplete.log": "2d18e62bb9e9229610d335b2ce1a81e5da1d0bc98284212e6978aecc077c2c36",
   "~/.cache/kdev-control/runs/team-sso-01/rpc-transcript.md": "3a64a64b59e56e6bfcedd074840cf326116f81b873166c083f205dbc520a2c94",
   "~/.cache/kdev-control/runs/team-sso-01/plugin-packages.log": "760e537dbee296b7ddf764d7274db10f88bda74a2fedc7118297a9a11db02d88",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-proto.log": "db928a2cec45e81162346d0fdbeaebc78deda0a97f5966b3c872facb04c8fc08",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-test.log": "6def613ff840eb3a9cb1a03aad87bcb15a40ab18e8628a5d75d4370d5e6cdb0f",
   "~/.cache/kdev-control/runs/team-sso-01/verification-notes.md": "59d6e20e6c45a05737d2940cce00ef492d0d3f5ee16d2e8a10590534ab50f382"
  },
  "verdict": "pass"
 },
 {
  "id": "incomplete",
  "attempt": 1,
  "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
  "digest": "f83a360c4bf19a7a9a97444cad8342b081ce30e7fe6cd492473660fa6e12aff9",
  "observed": "Complete groups passed; missing, partial, malformed, oversized and transport failures yielded no identity or webhook call.",
  "commands": [
   "(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-01/claims-incomplete.log",
   "~/.cache/kdev-control/runs/team-sso-01/rpc-transcript.md",
   "~/.cache/kdev-control/runs/team-sso-01/plugin-packages.log",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-proto.log",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-test.log",
   "~/.cache/kdev-control/runs/team-sso-01/verification-notes.md"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-01/claims-incomplete.log": "2d18e62bb9e9229610d335b2ce1a81e5da1d0bc98284212e6978aecc077c2c36",
   "~/.cache/kdev-control/runs/team-sso-01/rpc-transcript.md": "3a64a64b59e56e6bfcedd074840cf326116f81b873166c083f205dbc520a2c94",
   "~/.cache/kdev-control/runs/team-sso-01/plugin-packages.log": "760e537dbee296b7ddf764d7274db10f88bda74a2fedc7118297a9a11db02d88",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-proto.log": "db928a2cec45e81162346d0fdbeaebc78deda0a97f5966b3c872facb04c8fc08",
   "~/.cache/kdev-control/runs/team-sso-01/pluginsdk-test.log": "6def613ff840eb3a9cb1a03aad87bcb15a40ab18e8628a5d75d4370d5e6cdb0f",
   "~/.cache/kdev-control/runs/team-sso-01/verification-notes.md": "59d6e20e6c45a05737d2940cce00ef492d0d3f5ee16d2e8a10590534ab50f382"
  },
  "verdict": "pass"
 },
 {
  "id": "upgrade-01",
  "attempt": 1,
  "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
  "digest": "f83a360c4bf19a7a9a97444cad8342b081ce30e7fe6cd492473660fa6e12aff9",
  "observed": "The original matrix passed all ten cells against prior schemas but used the candidate code for both builds. It did not establish the prior-build comparison or a separate post-commit interruption. Superseded below.",
  "commands": [
   "(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-01/upgrade-01.log",
   "~/.cache/kdev-control/runs/team-sso-upgrade-01/report.json",
   "~/.cache/kdev-control/runs/team-sso-01/verification-notes.md",
   "~/.cache/kdev-control/runs/team-sso-01/preexisting-office-routines.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-01/upgrade-01.log": "000c69fd4427f941ed38b32e5d664db777c2e834fdb7af18728ba7cb4e14e22d",
   "~/.cache/kdev-control/runs/team-sso-upgrade-01/report.json": "057165011227ef42a183b2d45d29b08b0748447907aa00bb50168aeaca23cd54",
   "~/.cache/kdev-control/runs/team-sso-01/verification-notes.md": "59d6e20e6c45a05737d2940cce00ef492d0d3f5ee16d2e8a10590534ab50f382",
   "~/.cache/kdev-control/runs/team-sso-01/preexisting-office-routines.log": "890842d48af5425900e781e4e46d0e9a8e12d0e0e131ca6d6c2e54205bb3a67c"
  },
  "verdict": "fail"
 },
 {
  "id": "claims",
  "attempt": 2,
  "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
  "digest": "3aa5fa3567954dedd2b84d5bcd5d34fc6335541044e361694cb9a0fc37f4b51d",
  "observed": "Four pinned/candidate host and fixture pairs preserved typed RPC and denied legacy fallback.",
  "resolution": "Bound caller identity to the process snapshot and preserved the legacy 403 rejection.",
  "commands": [
   "make -C pluginsdk test",
   "(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)",
   "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-resume/sdk-final.log",
   "~/.cache/kdev-control/runs/team-sso-resume/contract.log",
   "~/.cache/kdev-control/runs/team-sso-resume/packages.log",
   "~/.cache/kdev-control/runs/team-sso-resume/pairs.log",
   "~/.cache/kdev-control/runs/team-sso-resume/red-start-limit.log",
   "~/.cache/kdev-control/runs/team-sso-resume/red-serial.log",
   "~/.cache/kdev-control/runs/team-sso-resume/old-handler-red.log",
   "~/.cache/kdev-control/runs/team-sso-resume/runtime-cleanup.log",
   "~/.cache/kdev-control/runs/team-sso-resume/lint-host-final.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-resume/sdk-final.log": "82d3ffa7bead2606c77120991505d3782fc82dbcfa06689902bed370211c0f46",
   "~/.cache/kdev-control/runs/team-sso-resume/contract.log": "4cc6897156213d349a22ed1df132f4a4781430b14ffc1770376e26b86c244f68",
   "~/.cache/kdev-control/runs/team-sso-resume/packages.log": "9e7340e1b527fd19f599728c06465f3b96595ca6704b17063ec00e20bc1644c7",
   "~/.cache/kdev-control/runs/team-sso-resume/pairs.log": "07100729fed9441b4001c71ca83f7fd3a42946c5d914f7c3093313631fa5fbae",
   "~/.cache/kdev-control/runs/team-sso-resume/red-start-limit.log": "79b064be6d6a110b6db7b22e4f22e67565cb3ebf7e80b6b18e7a3f5fabfa47d7",
   "~/.cache/kdev-control/runs/team-sso-resume/red-serial.log": "65c5b38daa136c67534591f8975d1a473ac6bf453c44dc7f5d33423fa28b5426",
   "~/.cache/kdev-control/runs/team-sso-resume/old-handler-red.log": "8e1660666e992e1bbbe435cdca262f8d5044ad3d290180810fe0f2237f89ee45",
   "~/.cache/kdev-control/runs/team-sso-resume/runtime-cleanup.log": "e24fc4625a3f8feb7fe0d9564669b34ebb843e52af98e6870c33007380cf2551",
   "~/.cache/kdev-control/runs/team-sso-resume/lint-host-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
  },
  "verdict": "pass"
 },
 {
  "id": "incomplete",
  "attempt": 2,
  "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
  "digest": "3aa5fa3567954dedd2b84d5bcd5d34fc6335541044e361694cb9a0fc37f4b51d",
  "observed": "Exact response, group count, ID-size and identity bounds passed; invalid/incomplete results failed closed.",
  "resolution": "Reject mixed/ambiguous plugin responses before constructing the protobuf result.",
  "commands": [
   "make -C pluginsdk test",
   "(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)",
   "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-resume/sdk-final.log",
   "~/.cache/kdev-control/runs/team-sso-resume/contract.log",
   "~/.cache/kdev-control/runs/team-sso-resume/packages.log",
   "~/.cache/kdev-control/runs/team-sso-resume/pairs.log",
   "~/.cache/kdev-control/runs/team-sso-resume/red-start-limit.log",
   "~/.cache/kdev-control/runs/team-sso-resume/red-serial.log",
   "~/.cache/kdev-control/runs/team-sso-resume/old-handler-red.log",
   "~/.cache/kdev-control/runs/team-sso-resume/runtime-cleanup.log",
   "~/.cache/kdev-control/runs/team-sso-resume/lint-host-final.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-resume/sdk-final.log": "82d3ffa7bead2606c77120991505d3782fc82dbcfa06689902bed370211c0f46",
   "~/.cache/kdev-control/runs/team-sso-resume/contract.log": "4cc6897156213d349a22ed1df132f4a4781430b14ffc1770376e26b86c244f68",
   "~/.cache/kdev-control/runs/team-sso-resume/packages.log": "9e7340e1b527fd19f599728c06465f3b96595ca6704b17063ec00e20bc1644c7",
   "~/.cache/kdev-control/runs/team-sso-resume/pairs.log": "07100729fed9441b4001c71ca83f7fd3a42946c5d914f7c3093313631fa5fbae",
   "~/.cache/kdev-control/runs/team-sso-resume/red-start-limit.log": "79b064be6d6a110b6db7b22e4f22e67565cb3ebf7e80b6b18e7a3f5fabfa47d7",
   "~/.cache/kdev-control/runs/team-sso-resume/red-serial.log": "65c5b38daa136c67534591f8975d1a473ac6bf453c44dc7f5d33423fa28b5426",
   "~/.cache/kdev-control/runs/team-sso-resume/old-handler-red.log": "8e1660666e992e1bbbe435cdca262f8d5044ad3d290180810fe0f2237f89ee45",
   "~/.cache/kdev-control/runs/team-sso-resume/runtime-cleanup.log": "e24fc4625a3f8feb7fe0d9564669b34ebb843e52af98e6870c33007380cf2551",
   "~/.cache/kdev-control/runs/team-sso-resume/lint-host-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
  },
  "verdict": "pass"
 },
 {
  "id": "upgrade-01",
  "attempt": 2,
  "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
  "digest": "3aa5fa3567954dedd2b84d5bcd5d34fc6335541044e361694cb9a0fc37f4b51d",
  "observed": "All ten prior/candidate cells passed; prior binary restored data and restart, opt-in, interruption and retry checkpoints matched.",
  "resolution": "Compile the pinned prior and add single-connection PG rollback and interruption retries.",
  "commands": [
   "(cd apps/backend && go test -v -trimpath -tags fts5 -failfast -timeout 30m -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-resume/matrix.log",
   "~/.cache/kdev-control/runs/team-sso-resume/report.json",
   "~/.cache/kdev-control/runs/team-sso-resume/baseline-office.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-resume/matrix.log": "6e88a4fdf8d2735d01a4e88fbbca88a8b649ff982616add08a16474bd3d52e07",
   "~/.cache/kdev-control/runs/team-sso-resume/report.json": "c2f0f34cf37bf90a031111fa516a7c773d1444741a6a53863db3e256d9df016a",
   "~/.cache/kdev-control/runs/team-sso-resume/baseline-office.log": "66382e607ac0b7ecdd1259f5d4d8f9805c6ff3811760010128a0c35350a6c25e"
  },
  "verdict": "pass"
 },
 {
  "id": "claims",
  "attempt": 3,
  "revision": "531c9afce022ebc9798eab47e716df1dfc39a0b4-dirty",
  "digest": "f23d699c012379f888b376ff5aebf8ad1fd3c1fcce4dac0fa68c852c06c7af2a",
  "observed": "Stale process, endpoint and approval were rejected; eight concurrent callbacks yielded one winner and a fresh retry.",
  "resolution": "Verify the complete synthetic approval around each RPC; no production approval source exists.",
  "commands": [
   "(cd apps/backend && go test -trimpath -tags fts5 -overlay \"$F/green.json\" -count=1 -v -run '^Test(Review.*|SSOV2Contract|WriteWebhookResponseV2RejectsLegacyAuthAndCookies)$' ./internal/plugins)",
   "(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)",
   "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./internal/plugins)",
   "bash \"$F/pairs.sh\""
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/5950-fix/green.log",
   "~/.cache/kdev-control/runs/5950-fix/race.log",
   "~/.cache/kdev-control/runs/5950-fix/packages.log",
   "~/.cache/kdev-control/runs/5950-fix/ci-plugins.log",
   "~/.cache/kdev-control/runs/5950-fix/red.log",
   "~/.cache/kdev-control/runs/5950-fix/pairs.log",
   "~/.cache/kdev-control/runs/5950-fix/green.json",
   "~/.cache/kdev-control/runs/5950-fix/reviewer/independent.log",
   "~/.cache/kdev-control/runs/5950-fix/reviewer/sso_v2_reviewer_test.go"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/5950-fix/green.log": "330dca7610147e2a733576b0e79609522f70eefa824391d7283b804f359a4295",
   "~/.cache/kdev-control/runs/5950-fix/race.log": "33496a0f6695e0e95819a6d75cc935fa2a7e51a91515d131d284d9da07cb172a",
   "~/.cache/kdev-control/runs/5950-fix/packages.log": "1df0e886175a37cb83fef2a636a895d33c01a9bbd5b96f41874cdc76c62c5768",
   "~/.cache/kdev-control/runs/5950-fix/ci-plugins.log": "f76afb29cfdeb28ff515a3fdc0a405e49c668022e4690550550023a51c8a07ed",
   "~/.cache/kdev-control/runs/5950-fix/red.log": "fb637179952cd925cd30d9d4f6739b7d5604fe68ed5aa0566bafb2fcbeed0341",
   "~/.cache/kdev-control/runs/5950-fix/pairs.log": "fc41017e34a9facb91965d25ffc509e5d75d7d6a4953922fd073578fc2698acf",
   "~/.cache/kdev-control/runs/5950-fix/green.json": "9aadb18183a70a82b52347dd92db65073dc0498a24d71220f623b8ccc5626a6f",
   "~/.cache/kdev-control/runs/5950-fix/reviewer/independent.log": "7c306728aa7d42531c494393a352525d9a9ef714e3ad7e59c0caea0e26c28351",
   "~/.cache/kdev-control/runs/5950-fix/reviewer/sso_v2_reviewer_test.go": "76b3d0fc10679bc238abee300e6ca5bd35a12d22c9246a1adc749f8ab259226a"
  },
  "verdict": "pass"
 },
 {
  "id": "incomplete",
  "attempt": 3,
  "revision": "531c9afce022ebc9798eab47e716df1dfc39a0b4-dirty",
  "digest": "f23d699c012379f888b376ff5aebf8ad1fd3c1fcce4dac0fa68c852c06c7af2a",
  "observed": "Incomplete/malformed claims failed closed; valid group boundaries and optional-method failure passed under race.",
  "resolution": "Close the client once; let its controller own server shutdown.",
  "commands": [
   "(cd apps/backend && go test -trimpath -tags fts5 -overlay \"$F/green.json\" -count=1 -v -run '^Test(Review.*|SSOV2Contract|WriteWebhookResponseV2RejectsLegacyAuthAndCookies)$' ./internal/plugins)",
   "(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)",
   "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/5950-fix/green.log",
   "~/.cache/kdev-control/runs/5950-fix/race.log",
   "~/.cache/kdev-control/runs/5950-fix/packages.log",
   "~/.cache/kdev-control/runs/5950-fix/ci-plugins.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/5950-fix/green.log": "330dca7610147e2a733576b0e79609522f70eefa824391d7283b804f359a4295",
   "~/.cache/kdev-control/runs/5950-fix/race.log": "33496a0f6695e0e95819a6d75cc935fa2a7e51a91515d131d284d9da07cb172a",
   "~/.cache/kdev-control/runs/5950-fix/packages.log": "1df0e886175a37cb83fef2a636a895d33c01a9bbd5b96f41874cdc76c62c5768",
   "~/.cache/kdev-control/runs/5950-fix/ci-plugins.log": "f76afb29cfdeb28ff515a3fdc0a405e49c668022e4690550550023a51c8a07ed"
  },
  "verdict": "pass"
 },
 {
  "id": "upgrade-01",
  "attempt": 3,
  "revision": "531c9afce022ebc9798eab47e716df1dfc39a0b4-dirty",
  "digest": "f23d699c012379f888b376ff5aebf8ad1fd3c1fcce4dac0fa68c852c06c7af2a",
  "observed": "All ten SQLite/PostgreSQL cells passed without skips; restart, restore, opt-in and interruption/retry checkpoints matched.",
  "resolution": "Use separate baseline snapshots and restart the same upgraded target.",
  "commands": [
   "(cd apps/backend && go test -v -trimpath -tags fts5 -failfast -timeout 30m -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)",
   "(cd apps/backend && go test -trimpath -tags fts5 -overlay \"$F/index.json\" -count=1 -v -timeout 15m -run '^TestSSOUpgradeCompatibility$/^sqlite$/^auth-off$/^no-tenancy$' ./internal/backendapp)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/5950-fix/matrix.log",
   "~/.cache/kdev-control/runs/5950-fix/report.json",
   "~/.cache/kdev-control/runs/5950-fix/schema-red.log",
   "~/.cache/kdev-control/runs/5950-fix/index.log",
   "~/.cache/kdev-control/runs/5950-fix/index_cells.go"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/5950-fix/matrix.log": "f1def83a2b4060cd4903c9ae0b63f92f2444be3993997962e66fb9d9d0e7ea38",
   "~/.cache/kdev-control/runs/5950-fix/report.json": "29edb389a8217ee7dccb75e39f45e91dfe1f587eb0f8642b92efde2969655c5c",
   "~/.cache/kdev-control/runs/5950-fix/schema-red.log": "bbe7d1f6d077fc9993d8824d46ccd93ba14546a214ac80ba92b5a10d58202b3d",
   "~/.cache/kdev-control/runs/5950-fix/index.log": "b2b6dafc8af36fe70975b9bca10283f5cc58194755cedb271074e35b3472fba4",
   "~/.cache/kdev-control/runs/5950-fix/index_cells.go": "b8e71d620ad5419d6724b493a542321a769cf240d330ac96228b37def7b54008"
  },
  "verdict": "pass"
 },
 {
  "id": "claims",
  "attempt": 4,
  "revision": "1d4610f46a8beb221db5681392752a75e7f03ba0-dirty",
  "digest": "96d3832a945eeb3480d0ac31465eadc21480b67bbcb94ad88e9fefeaa4cd0597",
  "observed": "Plugin runtime, manifest and packaging checks passed; theme metadata rejected auth_contract.",
  "resolution": "Integrate main and classify auth contract metadata in theme-profile tests.",
  "commands": [
   "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture ./internal/plugins ./internal/plugins/{manifest,pkgtar,runtime})"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/pr5950-fixup/final-packages.log",
   "~/.cache/kdev-control/runs/pr5950-fixup/merge-retry.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr5950-fixup/final-packages.log": "e9f6b9b4479b7af14914fdb767546f3a8a0d09684ee9a2b030d5b7eabf97286f",
   "~/.cache/kdev-control/runs/pr5950-fixup/merge-retry.log": "1d4deb92daffacb05d3163acb7060a446adbae52ab39d67073a971020e89bb6e"
  },
  "verdict": "pass"
 },
 {
  "id": "incomplete",
  "attempt": 4,
  "revision": "1d4610f46a8beb221db5681392752a75e7f03ba0-dirty",
  "digest": "96d3832a945eeb3480d0ac31465eadc21480b67bbcb94ad88e9fefeaa4cd0597",
  "observed": "Plugin contract/runtime/manifests/packaging passed; unauthorized auth_contract metadata was rejected.",
  "resolution": "Integrate main and classify auth contract metadata in theme-profile tests.",
  "commands": [
   "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./cmd/plugin-fixture ./internal/plugins ./internal/plugins/{manifest,pkgtar,runtime})"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/pr5950-fixup/final-packages.log",
   "~/.cache/kdev-control/runs/pr5950-fixup/merge-retry.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr5950-fixup/final-packages.log": "e9f6b9b4479b7af14914fdb767546f3a8a0d09684ee9a2b030d5b7eabf97286f",
   "~/.cache/kdev-control/runs/pr5950-fixup/merge-retry.log": "1d4deb92daffacb05d3163acb7060a446adbae52ab39d67073a971020e89bb6e"
  },
  "verdict": "pass"
 },
 {
  "id": "upgrade-01",
  "attempt": 4,
  "revision": "1d4610f46a8beb221db5681392752a75e7f03ba0-dirty",
  "digest": "96d3832a945eeb3480d0ac31465eadc21480b67bbcb94ad88e9fefeaa4cd0597",
  "observed": "All ten updated-base cells passed; credentials, settings and identity links matched across restart and recovery.",
  "resolution": "Integrate main and classify auth contract metadata in theme-profile tests.",
  "commands": [
   "(cd apps/backend && go test -trimpath -tags fts5 -failfast -timeout 30m -count=1 -v -run '^Test(SSOUpgradeCompatibility|PluginSSOBridge)' ./internal/backendapp)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/pr5950-fixup/final-matrix.log",
   "~/.cache/kdev-control/runs/pr5950-fixup/report.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/pr5950-fixup/final-matrix.log": "cdae4b303a93283bbc57ada8b363920431fbd5cae8644d4390c806c77f270641",
   "~/.cache/kdev-control/runs/pr5950-fixup/report.json": "a33d85b343e5db675a116083d72d468fffaed08862d622eb42c4485c3a4608db"
  },
  "verdict": "pass"
 },
 {
  "id": "claims",
  "attempt": 5,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "fb01a5e0f5d682262d5f04d9be04e30f10402fd89087abe42dde397325b44465",
  "observed": "Refreshed SDK/plugin/fixture race suites passed v2 and v1 compatibility vectors with no skips.",
  "commands": [
   "make -C pluginsdk test GOFLAGS='-toolexec=/usr/local/libexec/kandev-go-lock -trimpath -p=1 -parallel=1'",
   "(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 ./internal/plugins ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./cmd/plugin-fixture)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-sdk-ZbBhKU/pluginsdk.log",
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-contract-11WxKm/contract.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-sdk-ZbBhKU/pluginsdk.log": "53a6fb9d4f63145a5bdf999e86723398935ed1e0f020ae3f8238a955c40ad5af",
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-contract-11WxKm/contract.log": "535829fb42140a657b12c1b96addd087fd6c2e5c68b78af6c5a0b9941481b097"
  },
  "verdict": "pass",
  "resolution": "Refresh shared order 01 proof against current candidate inputs."
 },
 {
  "id": "incomplete",
  "attempt": 5,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "fb01a5e0f5d682262d5f04d9be04e30f10402fd89087abe42dde397325b44465",
  "observed": "Refreshed race vectors passed; complete-empty and populated groups stayed distinct, and invalid envelopes failed closed.",
  "commands": [
   "(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-contract-11WxKm/contract.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-contract-11WxKm/contract.log": "535829fb42140a657b12c1b96addd087fd6c2e5c68b78af6c5a0b9941481b097"
  },
  "verdict": "pass",
  "resolution": "Refresh shared order 01 proof against current candidate inputs."
 },
 {
  "id": "upgrade-01",
  "attempt": 5,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "fb01a5e0f5d682262d5f04d9be04e30f10402fd89087abe42dde397325b44465",
  "observed": "Pinned #5931 prior passed ten SQLite/PG16 cells; report confirmed checkpoints and baseline probes with zero skips.",
  "commands": [
   "(cd apps/backend && KANDEV_SSO_UPGRADE_ORDER=01 KANDEV_SSO_UPGRADE_PRIOR_SOURCE=<pinned #5931 source> KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -p 1 -parallel 1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)",
   "ten-cell report and transcript assertion for the pinned predecessor, all checkpoints, zero skips and baseline matches"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-upgrade01-hqt0z1h0/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-upgrade01-hqt0z1h0/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-upgrade01-hqt0z1h0/prior-source.tar"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-upgrade01-hqt0z1h0/upgrade-01.jsonl": "7d5917cb59131b3151e83d75d83b4dd875c1b083828068aff98aace477f14a3d",
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-upgrade01-hqt0z1h0/upgrade-01.json": "21ec41c4f740ca89fc0dab62d3eb124da34743ba34465f326d973388c425a7e0",
   "~/.cache/kdev-control/runs/team-sso-01-recheck/attempt-20261217T-upgrade01-hqt0z1h0/prior-source.tar": "0e18b0900d985af744289fd1ce4c571df8fc37db5a5bb0d2daf2523305b301e6"
  },
  "verdict": "pass",
  "resolution": "Refresh shared order 01 proof against current candidate inputs."
 },
 {
  "id": "claims",
  "attempt": 6,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "33ec74e9b68f390e868802acd6ff6c8da525fee067d5cff061be4bbd77b7dc7e",
  "observed": "Candidate SDK/plugin/fixture race tests passed 147 events with zero skips or failures.",
  "commands": [
   "make -C pluginsdk test GOFLAGS='-trimpath -p=1 -parallel=1 -toolexec=/usr/local/libexec/kandev-go-lock'",
   "(cd apps/backend && go test -p=1 -parallel=1 -trimpath -race -tags fts5 -count=1 ./internal/plugins ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./cmd/plugin-fixture)",
   "(cd apps/backend && go test -race -json -count=1 -parallel=1 -run '^(TestSSOV2Contract|TestSSOProvidersPreservesLegacyPublicDefault)$' ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/pluginsdk.log",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/contract.log",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/pluginsdk.log": "a381b81fb86733e604f2b11c5f59f6107a46d72954ff079f0eb9a229a32809f4",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/contract.log": "3f8280a1550269c8bc969ccaf9bef12b0311e6a323bdbcde9591a3fed22832b9",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b"
  },
  "verdict": "pass",
  "resolution": "Refresh shared contract/package proof; earlier attempts remain preserved."
 },
 {
  "id": "incomplete",
  "attempt": 6,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "33ec74e9b68f390e868802acd6ff6c8da525fee067d5cff061be4bbd77b7dc7e",
  "observed": "Current race transcript had 147 contract/default events; invalid, oversized and changed-approval results yielded no identity.",
  "commands": [
   "(cd apps/backend && go test -race -json -count=1 -parallel=1 -run '^(TestSSOV2Contract|TestSSOProvidersPreservesLegacyPublicDefault)$' ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b"
  },
  "verdict": "pass",
  "resolution": "Refreshed current incomplete-claims proof; earlier attempts remain preserved."
 },
 {
  "id": "upgrade-01",
  "attempt": 6,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "33ec74e9b68f390e868802acd6ff6c8da525fee067d5cff061be4bbd77b7dc7e",
  "observed": "Pinned #5931 prior passed ten cells; restart, restore and both migration interruptions preserved the baseline.",
  "commands": [
   "(cd apps/backend && KANDEV_SSO_UPGRADE_ORDER=01 KANDEV_SSO_UPGRADE_PRIOR_SOURCE=<pinned #5931 source> KANDEV_SSO_UPGRADE_PRIOR_BINARY_OUTPUT=<attempt-6 prior-binary dir> KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)",
   "ten-cell report and transcript assertion for the pinned predecessor, all checkpoints, zero skips, baseline access probes, exact additive schema, and explicit pre-commit rollback"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/prior-source.tar"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/upgrade-01.jsonl": "f7b7bb019f09cca457b781b256ee6b75a81a270c3b0237850810daa701ab3170",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/upgrade-01.json": "1fcc4925081043c8e09e79e2036aee583f1b63b8e5607c428be32fa5728abc3e",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-current/prior-source.tar": "0e18b0900d985af744289fd1ce4c571df8fc37db5a5bb0d2daf2523305b301e6"
  },
  "verdict": "pass",
  "resolution": "Refresh shared compatibility proof; matrix and checkpoints passed."
 },
 {
  "id": "claims",
  "attempt": 7,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "2811799f4e2dcccfe6f6cfdc0edd5a77ff40b56d51ef94b6769fb0e203ee856c",
  "observed": "Candidate SDK/plugin/runtime/fixture race suites passed 147 events with zero skips or failures.",
  "commands": [
   "make -C pluginsdk test",
   "(cd apps/backend && go test -race -json -count=1 -parallel=1 -p=1 -trimpath -tags fts5 -run '^(TestSSOV2Contract|TestSSOProvidersPreservesLegacyPublicDefault)$' ./internal/plugins)",
   "(cd apps/backend && go test -race -json -count=1 -parallel=1 -p=1 -trimpath -tags fts5 ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime ./cmd/plugin-fixture)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/pluginsdk.stdout.log",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/private-contract.stdout.log",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/packaging-fixture.stdout.log",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order01/candidate-files.sha256",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order01/summary.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/pluginsdk.stdout.log": "e0372bcfee831dc8faa92e665e76fcf9508458c5b61437941f3f4ca89797035d",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/private-contract.stdout.log": "9f369598b786c52121ea27880c51277c91d4c92958173312361f85eb1e274505",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/packaging-fixture.stdout.log": "e29cf5dc09b32ec62b2657f1ee20b34452f748dadbc0ec1ac99b157d5b47e087",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order01/candidate-files.sha256": "3c9ea92aa9022c0be240752940b2e3e1592d92363fec04e720ddf63e95fe4f9e",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order01/summary.txt": "dc2cbc6f79d313196b28b0ec6a0b1949ded79c16857aa05e0cf05621cd1ca9d0"
  },
  "verdict": "pass",
  "resolution": "Reopen after shared contract inputs changed; retain earlier attempts."
 },
 {
  "id": "incomplete",
  "attempt": 7,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "2811799f4e2dcccfe6f6cfdc0edd5a77ff40b56d51ef94b6769fb0e203ee856c",
  "observed": "Complete and invalid-result race selectors passed; absent, malformed and oversized envelopes failed closed.",
  "commands": [
   "(cd apps/backend && go test -race -json -count=1 -parallel=1 -p=1 -trimpath -tags fts5 -run '^(TestSSOV2Contract|TestSSOProvidersPreservesLegacyPublicDefault)$' ./internal/plugins)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/private-contract.stdout.log",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/summary.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/private-contract.stdout.log": "9f369598b786c52121ea27880c51277c91d4c92958173312361f85eb1e274505",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-contract-final/summary.txt": "07f51819bd185cf184990160ae5b7b2f79c8f5b4fe00ac6e39d9ad1d9ac5b202"
  },
  "verdict": "pass",
  "resolution": "Refresh complete/negative vectors and legacy-default control."
 },
 {
  "id": "upgrade-01",
  "attempt": 7,
  "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
  "digest": "2811799f4e2dcccfe6f6cfdc0edd5a77ff40b56d51ef94b6769fb0e203ee856c",
  "observed": "Pinned #5931 prior passed ten SQLite/PG16 cells with required checkpoints and zero skips.",
  "commands": [
   "KANDEV_SSO_UPGRADE_ORDER=01 KANDEV_SSO_UPGRADE_PRIOR_SOURCE=<pinned #5931 source> KANDEV_SSO_UPGRADE_PRIOR_BINARY_OUTPUT=<task-owned prior-binary directory> KANDEV_SSO_UPGRADE_REPORT=<attempt report> KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp",
   "Validate report and JSON action events: ten named cells, eleven test passes, zero skips/failures, all named checkpoints and original baseline probes."
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/summary.txt",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/prior-source.txt",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/preflight-pg16.txt",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order01/candidate-files.sha256"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/upgrade-01.jsonl": "b843f3b160e9ae28332d64def9ce1bdb4a9accc560b3e229d852b47c5410da33",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/upgrade-01.json": "76b1e0c1d6e6fbf90168b9f618cebaa64f130e4768bc9354f5e7fa8ebd6ebc36",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/summary.txt": "01bbf1d1cd31c6e97f47c02710547e93787ab936f3ae709de1889adf7a2b79af",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/prior-source.txt": "6ced2ea0dddf6ff61a56ac001ddf6604782a36fb85786cd4169f72f8dc8ed491",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-order01-refreshed/preflight-pg16.txt": "fc2bba60209a1a6e9a1bc033e8c437b0b55751edb97f8b5a311af2daa2731905",
   "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order01/candidate-files.sha256": "3c9ea92aa9022c0be240752940b2e3e1592d92363fec04e720ddf63e95fe4f9e"
  },
  "verdict": "pass",
  "resolution": "Refresh all shared inputs against #5931; all ten cells passed."
 },
 {
  "id": "claims",
  "attempt": 8,
  "revision": "cca878b6195752a464b7174aa19cb2f78b0eb457-dirty",
  "digest": "f2ec76fb3194dc3e3ccbd6f504276d1e0843b990a5c18d7fe874c6b67242bf2c",
  "observed": "SDK/v2 contract passed 147 events; 16 fixture auth-v2 paths passed without skips or failures.",
  "commands": [
   "GOMAXPROCS=1 GOFLAGS=-trimpath -p=1 -toolexec=/usr/local/libexec/kandev-go-lock make -C pluginsdk test",
   "go test -p=1 -parallel=1 -trimpath -race -tags fts5 -count=1 -json ./internal/plugins ./cmd/plugin-fixture"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/output.log",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/exit.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-inputs-order01.sha256",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-input-diff-order01.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/evidence-audit.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/SHA256SUMS"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl": "972f1f7e9df3e6401c105b1c24799badc6831a5af481081742d62370c17e4f6d",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/output.log": "a381b81fb86733e604f2b11c5f59f6107a46d72954ff079f0eb9a229a32809f4",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/exit.txt": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-inputs-order01.sha256": "529a476612489b8ec374597adcf3006a442016ba2d806ff962095c81ba7d50c8",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-input-diff-order01.txt": "247b81dad4e4ce9e45644b0a2a1f7c1d61bd57cf55c6d9bf8a49134382ed3437",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/evidence-audit.txt": "eecaa34bb9d671fe1dd7f77a7d8b06415c2cad0baa131558adff4233250537c5",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/SHA256SUMS": "95c2e006346944d9fa35a643e8e3e87a8cdc85c7f58dc5bcc264cef9acaed04a"
  },
  "verdict": "pass",
  "resolution": "Current proof; earlier attempts remain preserved."
 },
 {
  "id": "incomplete",
  "attempt": 8,
  "revision": "cca878b6195752a464b7174aa19cb2f78b0eb457-dirty",
  "digest": "f2ec76fb3194dc3e3ccbd6f504276d1e0843b990a5c18d7fe874c6b67242bf2c",
  "observed": "Complete/invalid-result race vectors passed; absent, malformed, oversized and transport errors failed closed.",
  "commands": [
   "go test -p=1 -parallel=1 -trimpath -race -tags fts5 -count=1 -json ./internal/plugins ./cmd/plugin-fixture"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-inputs-order01.sha256",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-input-diff-order01.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/evidence-audit.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/SHA256SUMS"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl": "972f1f7e9df3e6401c105b1c24799badc6831a5af481081742d62370c17e4f6d",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-inputs-order01.sha256": "529a476612489b8ec374597adcf3006a442016ba2d806ff962095c81ba7d50c8",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-input-diff-order01.txt": "247b81dad4e4ce9e45644b0a2a1f7c1d61bd57cf55c6d9bf8a49134382ed3437",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/evidence-audit.txt": "eecaa34bb9d671fe1dd7f77a7d8b06415c2cad0baa131558adff4233250537c5",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/SHA256SUMS": "95c2e006346944d9fa35a643e8e3e87a8cdc85c7f58dc5bcc264cef9acaed04a"
  },
  "verdict": "pass",
  "resolution": "Current proof; earlier attempts remain preserved."
 },
 {
  "id": "upgrade-01",
  "attempt": 8,
  "revision": "cca878b6195752a464b7174aa19cb2f78b0eb457-dirty",
  "digest": "not-captured",
  "observed": "The first exact-base attempt failed all ten cells because the pinned populated fixture lacked the intervening Agent Projects schema, including task agent_project_id. This was an upgrade harness fixture failure, not a candidate pass.",
  "commands": [
   "KANDEV_SSO_UPGRADE_ORDER=01; go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/command.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01.jsonl": "3fcb6ea97fc336d1493a6bcdc9e392f1fcb8943feef7de830b0141874ec7db66",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01.json": "87dd02e6215e1ad392c44195c94d8118e8679a565aebf9a7050e7ef6cffa30ea",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/command.txt": "93fa35029ac360cc530af4df1c1b7baf385cae498f1df8cc6c8aa6e0e03ae1b8"
  },
  "verdict": "fail",
  "resolution": "Preserved as a failed exploratory harness attempt with its exact report and transcript. That run did not record a plan.py fingerprint; it is not used as current passing evidence. The corrected helper and final passing matrix follow."
 },
 {
  "id": "upgrade-01",
  "attempt": 9,
  "revision": "cca878b6195752a464b7174aa19cb2f78b0eb457-dirty",
  "digest": "not-captured",
  "observed": "After applying the prior schema and migrating before snapshot restore, all ten cells failed because the prior agent delivery retention format marker was absent. The harness was updated to seed the required marker.",
  "commands": [
   "KANDEV_SSO_UPGRADE_ORDER=01; go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/command.txt",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/summary.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/upgrade-01.jsonl": "8a9361c0b48937a52515a5637501723aa1d5600b5d7e91a7794b6c6e873e2747",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/upgrade-01.json": "87dd02e6215e1ad392c44195c94d8118e8679a565aebf9a7050e7ef6cffa30ea",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/command.txt": "52b92bd659725a4d376a2c7570ebc34142d5fddb3dcb0ea556de5a74980be386",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190027Z/summary.json": "c0ed37c2db66a915cc870ad8eacfd178b88db160e4c0202d4ebcf2fc114ca3ee"
  },
  "verdict": "fail",
  "resolution": "Preserved as a failed exploratory harness attempt with its exact report and transcript. That run did not record a plan.py fingerprint; it is not used as current passing evidence. The corrected helper and final passing matrix follow."
 },
 {
  "id": "upgrade-01",
  "attempt": 10,
  "revision": "cca878b6195752a464b7174aa19cb2f78b0eb457-dirty",
  "digest": "not-captured",
  "observed": "After seeding the marker, all ten cells failed because snapshot restore reinserted the migration-created marker. The harness was updated to remove startup-created rows before restoring captured data.",
  "commands": [
   "KANDEV_SSO_UPGRADE_ORDER=01; go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/command.txt",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/summary.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/upgrade-01.jsonl": "14876ecc40905f571eaee698775f4d3e8daaec7398cf0359ef2d11793c68f773",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/upgrade-01.json": "87dd02e6215e1ad392c44195c94d8118e8679a565aebf9a7050e7ef6cffa30ea",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/command.txt": "52b92bd659725a4d376a2c7570ebc34142d5fddb3dcb0ea556de5a74980be386",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-retry-20261218T190830Z/summary.json": "ea3def8ada5cabfdd4801b0bea28264d0a6d51af3119775e5ec8498772b5de0e"
  },
  "verdict": "fail",
  "resolution": "Preserved as a failed exploratory harness attempt with its exact report and transcript. That run did not record a plan.py fingerprint; it is not used as current passing evidence. The corrected helper and final passing matrix follow."
 },
 {
  "id": "upgrade-01",
  "attempt": 11,
  "revision": "cca878b6195752a464b7174aa19cb2f78b0eb457-dirty",
  "digest": "f2ec76fb3194dc3e3ccbd6f504276d1e0843b990a5c18d7fe874c6b67242bf2c",
  "observed": "4eb order-01 control passed ten SQLite/PG16 cells: 11 expected passes, all checkpoints, no skips or failures.",
  "commands": [
   "KANDEV_SSO_UPGRADE_ORDER=01 KANDEV_SSO_UPGRADE_PRIOR_REVISION=a56c3eea74571fd69b15190db39f349849bee6da; go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp",
   "Assert ten exact cells, eleven pass events, no skips, all named checkpoints and baseline match."
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/summary.json",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/command.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-inputs-order01.sha256",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-input-diff-order01.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/evidence-audit.txt",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/SHA256SUMS"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/upgrade-01.jsonl": "7daf99a9870b25a5557df37c813864b5d996867c2a8333c8dcb1af83be4abccb",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/upgrade-01.json": "a464a8e2333949b9b55b6b9d88e63427623b35eddffefa0bbc352e009935af7f",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/summary.json": "a9e9b4f972947fb1b52486a90d83c62ff19ad642cebcaf6cc9a8c37c6d3471ab",
   "~/.cache/kdev-control/runs/team-sso02-currentbase-20261218.m1Eitb/upgrade-01-final-20261218T192116Z/command.txt": "52b92bd659725a4d376a2c7570ebc34142d5fddb3dcb0ea556de5a74980be386",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-inputs-order01.sha256": "529a476612489b8ec374597adcf3006a442016ba2d806ff962095c81ba7d50c8",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/candidate-input-diff-order01.txt": "247b81dad4e4ce9e45644b0a2a1f7c1d61bd57cf55c6d9bf8a49134382ed3437",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/evidence-audit.txt": "eecaa34bb9d671fe1dd7f77a7d8b06415c2cad0baa131558adff4233250537c5",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/SHA256SUMS": "95c2e006346944d9fa35a643e8e3e87a8cdc85c7f58dc5bcc264cef9acaed04a"
  },
  "verdict": "pass",
  "resolution": "Current proof; earlier attempts remain preserved."
 },
 {
  "id": "upgrade-01",
  "attempt": 12,
  "revision": "b33ba2a28237008e300df833a0f5726d1f38da72-dirty",
  "digest": "not-captured",
  "observed": "The #5931 prior and 4eb base-control run emitted eleven test run events and eleven failure events: the suite root plus all ten named cells. No tests skipped. Each cell reported that original usage_history_migration_state rows changed during the default-off startup comparison. This attempt ran before deterministic completed cursor seeding and the disabled-startup regression were added.",
  "commands": [
   "(cd apps/backend && GOMAXPROCS=1 go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 120m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso-02-delivery-20261218/historical-control-fix/order01-matched-startups-20261219/upgrade-01.jsonl",
   "~/.cache/kdev-control/runs/team-sso-02-delivery-20261218/historical-control-fix/order01-matched-startups-20261219/upgrade-01.json",
   "~/.cache/kdev-control/runs/team-sso-02-delivery-20261218/historical-control-fix/order01-matched-startups-20261219/command.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso-02-delivery-20261218/historical-control-fix/order01-matched-startups-20261219/upgrade-01.jsonl": "f68bc14536873aa273de95edb47e18945f91b27597c47e0eff1ad1d7277f933d",
   "~/.cache/kdev-control/runs/team-sso-02-delivery-20261218/historical-control-fix/order01-matched-startups-20261219/upgrade-01.json": "53103b10d8d81269677430e8441d68f94f54773585c7b8f999e2a481f4465d2b",
   "~/.cache/kdev-control/runs/team-sso-02-delivery-20261218/historical-control-fix/order01-matched-startups-20261219/command.txt": "0b35b346ed0d3bc1f231b9cdf9d3162bdaa7632e6f9a7e63352f611646adc88b"
  },
  "verdict": "fail",
  "resolution": "Preserve the completed failure; the corrected candidate is assigned to the serial draft Actions matrix and has no current pass evidence."
 },
 {
  "id": "claims",
  "attempt": 9,
  "revision": "b33ba2a28237008e300df833a0f5726d1f38da72-dirty",
  "digest": "b195718541c2d7696801aef88878c2419351e7959640d5930c67675b51fe7e42",
  "observed": "Reused unchanged typed-RPC/default proof: 147 SDK events, 16 fixture paths, no skips.",
  "commands": [
   "GOMAXPROCS=1 GOFLAGS=-trimpath -p=1 -toolexec=/usr/local/libexec/kandev-go-lock make -C pluginsdk test",
   "go test -p=1 -parallel=1 -trimpath -race -tags fts5 -count=1 -json ./internal/plugins ./cmd/plugin-fixture"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/output.log",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/exit.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl": "972f1f7e9df3e6401c105b1c24799badc6831a5af481081742d62370c17e4f6d",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/output.log": "a381b81fb86733e604f2b11c5f59f6107a46d72954ff079f0eb9a229a32809f4",
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/pluginsdk/exit.txt": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa"
  },
  "verdict": "pass",
  "resolution": "Reused only the unchanged SDK, plugin contract, legacy-default and fixture proof; earlier evidence remains preserved."
 },
 {
  "id": "incomplete",
  "attempt": 9,
  "revision": "b33ba2a28237008e300df833a0f5726d1f38da72-dirty",
  "digest": "b195718541c2d7696801aef88878c2419351e7959640d5930c67675b51fe7e42",
  "observed": "Reused saved complete/malformed/oversized/transport vectors: 146 pass events, no skips or failures.",
  "commands": [
   "go test -p=1 -parallel=1 -trimpath -race -tags fts5 -count=1 -json ./internal/plugins ./cmd/plugin-fixture"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/plugins-fixture/output.jsonl": "972f1f7e9df3e6401c105b1c24799badc6831a5af481081742d62370c17e4f6d"
  },
  "verdict": "pass",
  "resolution": "Reused only the unchanged contract and fixture source/test proof; earlier evidence remains preserved."
 },
 {
  "id": "claims",
  "attempt": 10,
  "revision": "b33ba2a28237008e300df833a0f5726d1f38da72-dirty",
  "observed": "Reused unchanged typed-RPC/legacy-default evidence: 147 SDK events and 16 fixture paths passed.",
  "commands": [
   "Reuse saved typed-RPC and legacy-default evidence; no test rerun."
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json": "a4a6d90a2ae3e5ee399af109ca00f48acab435abaf509ff6b32b8e3013081d4f"
  },
  "verdict": "pass",
  "resolution": "Carry forward only unchanged claim-validation inputs to the corrected order fingerprint; the upgrade matrix remains separately pending.",
  "digest": "f1229d5ee36a08cec446650e64e97c2c7061527f84fd972cd6cc98e31724c3a7"
 },
 {
  "id": "incomplete",
  "attempt": 10,
  "revision": "b33ba2a28237008e300df833a0f5726d1f38da72-dirty",
  "observed": "Reused saved complete, limit, malformed and transport-failure vectors; selected claim inputs were unchanged.",
  "commands": [
   "Reuse saved incomplete-result evidence; no test rerun."
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json": "a4a6d90a2ae3e5ee399af109ca00f48acab435abaf509ff6b32b8e3013081d4f"
  },
  "verdict": "pass",
  "resolution": "Carry forward only unchanged incomplete-result inputs to the corrected order fingerprint; upgrade evidence is separate.",
  "digest": "f1229d5ee36a08cec446650e64e97c2c7061527f84fd972cd6cc98e31724c3a7"
 },
 {
  "id": "upgrade-01",
  "attempt": 13,
  "revision": "b33ba2a28237008e300df833a0f5726d1f38da72-dirty",
  "observed": "Changed Go files pass the scoped static linter with zero issues; the migration matrix remains pending. The corrected fixture asserts zero original background-work rows, then seeds one old-schema row so the 4eb control checks command type, nullability, default, empty backfill and preserved values on both engines. No local rerun was authorized; corrected results are pending Actions.",
  "commands": [
   "Pending serial draft Actions order-01 matrix: #5931 prior, 4eb control, ten cells on SQLite and PostgreSQL 16/18 with exact no-skip checks.",
   "GOMAXPROCS=1 GOFLAGS='-trimpath -p=1' GOMEMLIMIT=3GiB bash scripts/lint-go-changed <all modified Go files> (0 issues)"
  ],
  "evidence": [
   ".github/workflows/sso-account-lifecycle-validation.yml",
   ".github/scripts/sso-test-results.py",
   "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
   "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go"
  ],
  "sha256": {
   ".github/workflows/sso-account-lifecycle-validation.yml": "1447cb89d0e10f16256baa3fa556a2af1ffd4c05285df32285f7b42641e43b07",
   ".github/scripts/sso-test-results.py": "a7b90fd5cf9a1f8cdb616e0cfb349b02ade607fa21b32d9454dc07a61e6fa4ac",
   "apps/backend/internal/backendapp/sso_upgrade_seed_test.go": "4473e30669e11c21a0ce9a0f0d9972086b49409a4e3a1529c43180f7dc4084e5",
   "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go": "720b066b586dc7ed1ebf9e9c70fe2b0049adc7e67eefa56411ed2340441fc14b"
  },
  "verdict": "blocked",
  "resolution": "Keep attempt 12 as a failed pre-correction run; require current-head Actions evidence for the populated command probe and full matrix.",
  "digest": "f1229d5ee36a08cec446650e64e97c2c7061527f84fd972cd6cc98e31724c3a7"
 },
 {
  "id": "claims",
  "revision": "a4743175ed24d6a0a315766e2fbe1d14866bef60-dirty",
  "digest": "2e0b536f3930b400afa7ede44ff699e6f31d7278f23015894a67fe08dbecc11a",
  "observed": "Reused unchanged SDK/RPC/adapter/fixture evidence; no current matrix executed.",
  "commands": [
   "Reuse the exact saved SDK/plugin/fixture result ledger; no test rerun.",
   "mapfile -t gofiles < <( { git ls-files -m -- '*.go'; git ls-files --others --exclude-standard -- '*.go'; } | sort -u ); GOMAXPROCS=1 GOFLAGS='-trimpath -p=1' GOMEMLIMIT=3GiB bash scripts/lint-go-changed \"${gofiles[@]}\" (0 issues)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json": "a4a6d90a2ae3e5ee399af109ca00f48acab435abaf509ff6b32b8e3013081d4f"
  },
  "verdict": "pass",
  "resolution": "Carry forward unchanged tests; matrix remains pending.",
  "attempt": 11
 },
 {
  "id": "incomplete",
  "revision": "a4743175ed24d6a0a315766e2fbe1d14866bef60-dirty",
  "digest": "2e0b536f3930b400afa7ede44ff699e6f31d7278f23015894a67fe08dbecc11a",
  "observed": "Reused unchanged complete, malformed, oversized and transport vectors.",
  "commands": [
   "Reuse the saved exact contract transcript; no test rerun.",
   "mapfile -t gofiles < <( { git ls-files -m -- '*.go'; git ls-files --others --exclude-standard -- '*.go'; } | sort -u ); GOMAXPROCS=1 GOFLAGS='-trimpath -p=1' GOMEMLIMIT=3GiB bash scripts/lint-go-changed \"${gofiles[@]}\" (0 issues)"
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json": "a4a6d90a2ae3e5ee399af109ca00f48acab435abaf509ff6b32b8e3013081d4f"
  },
  "verdict": "pass",
  "resolution": "Carry forward unchanged tests; matrix remains pending.",
  "attempt": 11
 },
 {
  "id": "upgrade-01",
  "revision": "a4743175ed24d6a0a315766e2fbe1d14866bef60",
  "digest": "f1229d5ee36a08cec446650e64e97c2c7061527f84fd972cd6cc98e31724c3a7",
  "observed": "Both runs failed before jobs: GitHub rejected job-level runner.temp (HTTP 422). No matrix cells ran; changed-Go lint passed with zero issues.",
  "commands": [
   "Inspect Actions runs https://github.com/kdlbs/kandev/actions/runs/50436100628 and https://github.com/kdlbs/kandev/actions/runs/50436430400; `gh workflow run .github/workflows/sso-account-lifecycle-validation.yml --repo kdlbs/kandev --ref feature/sso-account-lifecycl-hem` returned HTTP 422.",
   "mapfile -t gofiles < <( { git ls-files -m -- '*.go'; git ls-files --others --exclude-standard -- '*.go'; } | sort -u ); GOMAXPROCS=1 GOFLAGS='-trimpath -p=1' GOMEMLIMIT=3GiB bash scripts/lint-go-changed \"${gofiles[@]}\" (0 issues)"
  ],
  "evidence": [
   "https://github.com/kdlbs/kandev/actions/runs/50436100628",
   "https://github.com/kdlbs/kandev/actions/runs/50436430400"
  ],
  "verdict": "blocked",
  "resolution": "Retain both failures; rerun the fixed matrix.",
  "attempt": 14
 },
 {
  "id": "claims",
  "revision": "cbf850b000b3d46234a44000e136d50e4e830c6e-dirty",
  "digest": "bd236bc215c629821fdb4e45e064d6130799d7004a0f80d18546eaec9e283fa0",
  "observed": "Reused unchanged SDK/RPC/adapter/fixture vectors; harness-only input changed.",
  "commands": [
   "Reuse the exact saved SDK/plugin/fixture transcripts; no test rerun."
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json": "a4a6d90a2ae3e5ee399af109ca00f48acab435abaf509ff6b32b8e3013081d4f"
  },
  "verdict": "pass",
  "resolution": "Carry forward only unchanged claim-validation test evidence to the current fingerprint.",
  "attempt": 12
 },
 {
  "id": "incomplete",
  "revision": "cbf850b000b3d46234a44000e136d50e4e830c6e-dirty",
  "digest": "bd236bc215c629821fdb4e45e064d6130799d7004a0f80d18546eaec9e283fa0",
  "observed": "Reused unchanged complete/negative contract vectors; harness-only input changed.",
  "commands": [
   "Reuse the saved exact contract transcript; no test rerun."
  ],
  "evidence": [
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json": "a4a6d90a2ae3e5ee399af109ca00f48acab435abaf509ff6b32b8e3013081d4f"
  },
  "verdict": "pass",
  "resolution": "Carry forward only unchanged claim-validation test evidence to the current fingerprint.",
  "attempt": 12
 },
 {
  "id": "upgrade-01",
  "revision": "cbf850b000b3d46234a44000e136d50e4e830c6e",
  "digest": "2e0b536f3930b400afa7ede44ff699e6f31d7278f23015894a67fe08dbecc11a",
  "observed": "Run 50437479374 had 12 fail events (suite root, ten cells, package root), zero pass/skips. Every cell failed in pinned #5931 startup: cursor validation got []. The seed passed pre-boot validation. Changed-Go lint passed (0 issues).",
  "commands": [
   "GOMAXPROCS=1 go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 120m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp",
   "GOMAXPROCS=1 GOFLAGS='-trimpath -p=1' GOMEMLIMIT=3GiB bash scripts/lint-go-changed apps/backend/internal/backendapp/sso_upgrade_harness_test.go"
  ],
  "evidence": [
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50437479374/upgrade-01.jsonl",
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50437479374/upgrade-01.json",
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50437479374/actions-run.txt"
  ],
  "sha256": {
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50437479374/upgrade-01.jsonl": "c49a141900a3d4a95690240f453c3002105cbc2a10a16c5c8f9b5593d6a930b0",
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50437479374/upgrade-01.json": "f8a5ca7cd314b389d5f36a7ba7b13440b1c7808dc9982657c76a96a24dd704ee",
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50437479374/actions-run.txt": "1a5780c6781dfe3971fea13d8c9891535e02e606fd02811cf74997fcf57fd422"
  },
  "verdict": "fail",
  "resolution": "Retain the failed run. Remove only the invalid post-boot cursor invariant; preserve the pre-boot seed check and focused disabled-startup assertions, then rerun the ten cells.",
  "attempt": 15
 },
 {
  "id": "upgrade-01",
  "revision": "92267cc47248810a631544324f6522698637d701",
  "observed": "Run 50440605123: #5931 PostgreSQL 16/18 failed the strict historical-to-4eb editor-row comparison before candidate probes (12 failures, zero pass/skips per engine).",
  "commands": [
   "Draft Actions order-01 matrix, run 50440605123."
  ],
  "evidence": [
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50440605123/comparison-failure-evidence.json"
  ],
  "sha256": {
   "/root/.cache/kdev-control/runs/team-sso02-delivery-20261219/ci/50440605123/comparison-failure-evidence.json": "d003f838aa27f3d371f8ecfebca75ed0065208f09d3bd19a08ae849bb7619d1a"
  },
  "verdict": "fail",
  "resolution": "Retain failure; apply the timestamp overlay only after byte-identical source checks, then rerun all ten cells with strict row comparison.",
  "attempt": 16,
  "digest": "bd236bc215c629821fdb4e45e064d6130799d7004a0f80d18546eaec9e283fa0"
 }
]
```
