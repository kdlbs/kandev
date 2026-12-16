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

Highest risk is a stale or incomplete response becoming authoritative. Pause Finish, replace the loaded fixture under the same ID, then release a valid result. Repeat with unchanged bytes and missing groups. Require zero facts, no redirect from failed Start, no webhook fallback or login bridge invocation, unchanged session, links and grants. Prove ordinary v1 login still works separately. Record only vector names, outcome codes and call counts.

For incomplete, require matching version, attempt, issuer, nonblank subject and valid verified email. Reject missing result, unknown error, invalid_token, unavailable, deadline, cancellation, malformed wire data, absent groups, unspecified or unknown status, partial, overage, pagination and empty or malformed IDs. Use present complete with zero values as positive control. Preserve case and whitespace of valid opaque IDs. Test 256 versus 257 raw entries before exact deduplication, 256 versus 257 UTF-8 bytes per ID and 128 KiB versus one byte over per encoded response. Bound receive size before decoding. Never truncate or log payloads.

Implement the reusable isolated upgrade harness in the host suite. Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-01 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Parameterize prior and candidate builds and fixture revisions. Seed with the prior build, never candidate-created empty schemas. Require ten named cells, each engine crossed with auth off without tenancy, local with tenancy off/on and legacy plugin with tenancy off/on. Use disposable files and fresh isolated PostgreSQL databases only. Refuse shared targets. Snapshot database, config, keys and plugins together. For each cell compare keyed table digests before mutating probes, readiness, setup, settings, old and new logins, valid and revoked cookies and PATs, links, roles, manual grants and allowed and denied workspace operations. Include suspended and disabled cases per manifest.

Compare at upgrade, two restarts, unsupported opt-in and matched prior-build restore to empty targets. No activation entry exists in 01, so prove a v2 declaration alone leaves startup and legacy access unchanged. Interrupt startup on fresh copies and retry twice. Exercise the latest applicable expansion before commit and after commit before acknowledgement, checking one completed version and no duplicate data. Record revisions, engine versions and each checkpoint separately. Skips, missing cells and unexplained drift block delivery.

Use a disposable PostgreSQL server with permission to create temporary databases. Supply the pinned prior source tree separately so the helper compiles against the original host and SDK. The overlay supplies test code only. A shallow checkout needs the pinned commit available for the archive command. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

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
(cd apps/backend && go test -v -trimpath -tags fts5 -failfast -timeout 30m -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)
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

## Results

The second attempts supersede the interrupted implementation. After the matrix passed, lint required an explicit discard of the disposable database close result. The close call is unchanged. Baseline and candidate use separate binaries. The harness compares the version marker independently and excludes only startup-maintained editor and migration timestamps and the SSH lock revision from content hashes. The service probes check the auth stores and setup state, known revoked sessions and tokens, workspace reads and writes, and legacy webhook login through a restored executable running the pinned SDK in a subprocess. They exercise the production readiness handler with the auth dependency stores. The full HTTP server and unrelated services are outside the harness. SQLite retries wait for the next backup timestamp because same-second retries can collide with an existing backup. Production startup is unchanged. A separate process check exercises the four host/fixture pairs. No real provider or visual surface is involved.

The earlier full backend suite timed out in backendapp and reported PostgreSQL failures in secrets and office/routines. The secrets rerun passed with a keyword DSN. The office fixture still fails on the unchanged prior revision because its schema references a missing tasks table. The focused results below do not claim a green full suite.

Attempt 3 covers the review corrections to PR #5950. The independent probes and local logs use `F=$HOME/.cache/kdev-control/runs/5950-fix`. The host checks a separate approval snapshot on each side of both RPCs. The restart tests reopen the upgraded database without reconstructing its schema. The earlier full-suite limitations remain recorded above.

Attempt 4 rechecks the contract and upgrade after integrating the theme manifest changes from main. The PR adds an explicit test decision that theme packages cannot declare the native auth contract.

```json
[
  {
    "id": "claims",
    "attempt": 1,
    "revision": "a56c3eea74571fd69b15190db39f349849bee6da-dirty",
    "digest": "f83a360c4bf19a7a9a97444cad8342b081ce30e7fe6cd492473660fa6e12aff9",
    "observed": "TestSSOV2Contract claims passed (exit 0, 3.512s): only the approved matching v2 fixture returned validated facts; legacy v1 discovery stayed available and the v2 fixture never emitted a legacy login directive or discovery entry. Missing or unimplemented optional methods returned unavailable with zero facts; in-flight loaded-byte, runtime-generation and remote-process replacement failed closed with zero facts; failed Start left an empty URL; failed Finish returned zero identity, zero webhook calls and zero login-bridge calls. Sanitized vector names, outcome codes and call counts are in rpc-transcript.md. SDK bound tests and changed plugin/fixture packages passed.",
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
    "observed": "TestSSOV2Contract incomplete passed (exit 0, 3.512s): present complete empty and non-empty sets, exact duplicate deduplication preserving case and whitespace, 256 raw groups, 256-byte UTF-8 group IDs and exact 128 KiB encoded responses passed. Missing result, typed and transport errors, wrong version/attempt/issuer/email/subject, absent, partial, overage, pagination and unknown group statuses, empty or malformed group IDs, 257 raw groups or UTF-8 bytes and one-byte-over responses failed closed with zero identity and zero webhook calls. The SDK rejected the over-bound response before decode.",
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
    "observed": "All four combinations of pinned and candidate hosts and fixture binaries handled webhooks without exposing a v2 provider or login header. Valid private exchanges returned facts. Stale process, package and remote changes, unsupported methods and legacy fallback attempts failed closed.",
    "resolution": "Bind the remote and loaded identity in a single process snapshot. Limit hashing to v2 and guard legacy webhook login. The old handler returned 302 on the new rejection test. The fixed handler returns 403.",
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
    "observed": "Complete empty and populated group sets passed. Missing or partial envelopes, invalid identities, mixed outcomes, timeouts and oversized responses yielded no usable result. Both raw RPCs accepted 128 KiB and rejected one byte over.",
    "resolution": "Reject ambiguous plugin responses before constructing the protobuf oneof. The initial mixed outcome succeeded unexpectedly. A test overlay removing only the Start receive limit also reproduced an unexpected success.",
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
    "observed": "All ten cells passed against separate pinned and candidate builds without skips. The prior binary seeded and reopened the restored data. Startup and authentication probes, application data, configuration and access matched through upgrade, two restarts, unsupported opt-in, both interruption points and retries. The version marker was checked separately.",
    "resolution": "Compile the previous host using only test overlays on the pinned source. Roll back the real auth store expansion after confirming its schema inside the transaction. Preserve the test transaction on a single disposable PostgreSQL connection. Also stop after repository expansion and before version acknowledgement. Retry both twice.",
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
    "observed": "Changed endpoints, revoked or missing approval and stale revisions returned neither a redirect nor facts. The original endpoint remained usable. Exactly one of eight concurrent callbacks succeeded, followed by a fresh login. All four prior/current host and fixture pairs retained legacy behavior.",
    "resolution": "The reviewer reproduced acceptance of a changed endpoint and a superseded revision on 531c9afce022. Independently read the synthetic approval before and after each RPC and compare the entire binding. Production has no approval source.",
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
    "observed": "Incomplete and malformed claims still failed closed. Both valid group boundaries and the optional-method failure case passed under the race detector.",
    "resolution": "The previous CI shard reported concurrent gRPC server shutdowns in the test harness. Close the client once and let its controller own server shutdown.",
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
    "observed": "All ten SQLite and PostgreSQL cells passed without skips, including two restarts, prior restore, unsupported opt-in and both recovery sequences. Newly issued sessions resolved to the expected owners. Seeded credential, login, settings and identity-link outcomes matched explicit expectations. A separate SQLite probe confirmed that an index added on the first candidate boot survived one and two restarts.",
    "resolution": "The former restart setup lost a candidate-only index when restoring rows onto the prior schema. Use a separate baseline per sequence and restart the same upgraded target before running mutating probes.",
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
    "observed": "The plugin contract, runtime, manifest, packaging and fixture suites passed on the updated base. The theme manifest rejects auth_contract and classifies it explicitly as disallowed.",
    "resolution": "Integrate main at b02f59c5860893541797ed01186a762a78c3f128 and classify the native auth field in the theme profile tests. Prior race and independent approval checks are recorded in attempt 3.",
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
    "observed": "The plugin contract, runtime, manifest, packaging and fixture suites passed on the updated base. The theme manifest rejects auth_contract and classifies it explicitly as disallowed.",
    "resolution": "Integrate main at b02f59c5860893541797ed01186a762a78c3f128 and classify the native auth field in the theme profile tests. Prior race and independent approval checks are recorded in attempt 3.",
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
    "observed": "All ten prior-build and candidate compatibility cells passed on the updated base. The upgraded targets preserved the expected credentials, settings and identity links across restart and recovery.",
    "resolution": "Integrate main at b02f59c5860893541797ed01186a762a78c3f128 and classify the native auth field in the theme profile tests. Prior race and independent approval checks are recorded in attempt 3.",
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
  }
]
```
