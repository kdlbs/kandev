---
id: "03-binaries"
specification_version: 1
title: "Released binary continuity"
status: done
wave: 3
depends_on: ["02-prepare"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLLBACK-001
acceptance_criteria:
  - AC-AUTH-ROLLBACK-001.3
system_design:
  - ../../specs/auth/system-design/sso-binary-rollback.md
---

# Task 03: Released binary continuity

## Summary

Prove both binary switches and return to candidate with intervening writes. Preserve the existing release regression.

## In scope

Reuse the isolated Go process probe from 01 with a verified release bundle and local build. Use __backend with the matching assets and identical database settings per leg as in upgrade-backend.ts. Keep the existing personal-token test title and assertions, append the fourth start and continuity assertions. Require the title in run.mjs assertComplete and test omission. Leave Actions guards in place.

Repeat the exact baseline protocol from 01 on fresh targets with the final candidate after all integrated changes. Compare the early failing third start to both successful final return legs. Keep the two attempts separate. Recheck after any binary change.

## Out of scope

Activation, deployment, external adapter work and uncoordinated edits to shared Team SSO contracts.

## Acceptance criteria

1. All four starts pass on each engine using the same two binary digests.
2. Original independent credentials and committed writes survive both directions.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6270.json",
    "apps/backend/internal/launcher/maintenance_sso.go",
    "apps/backend/internal/launcher/maintenance_sso_identity_unix.go",
    "apps/backend/internal/launcher/maintenance_sso_identity_windows.go",
    "apps/backend/internal/launcher/maintenance_sso_identity_test.go",
    "apps/backend/internal/launcher/maintenance_sso_backup.go",
    "apps/backend/internal/launcher/maintenance_sso_digest.go",
    "apps/backend/internal/launcher/maintenance_sso_postgres.go",
    "apps/backend/internal/auth/service_sso_access.go",
    "apps/backend/internal/auth/offline_recovery.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/store/store.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/orgunits.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/unit_member_access.go",
    "apps/backend/internal/auth/store/sso_schema_validation.go",
    "apps/backend/internal/db/schema.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/db/schema_checks.go",
    "apps/backend/internal/orgunit/sso_grants_checks.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/sso_binary_process_test.go",
    "apps/backend/internal/backendapp/sso_binary_rollback_test.go",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/web/e2e/tests/upgrade/release-upgrade.spec.ts",
    "apps/web/e2e/fixtures/upgrade-backend.ts",
    "scripts/upgrade/run.mjs",
    "scripts/upgrade/run.test.mjs"
  ],
  "scenarios": [
    {
      "id": "roundtrip",
      "ac": [
        "AC-AUTH-ROLLBACK-001.3"
      ],
      "setup": "Verified official v0.110.0 distribution and one built candidate with corresponding assets. One isolated SQLite file and one disposable PostgreSQL database.",
      "action": "Run release, candidate, release, candidate serially per engine. Seed user, workspace, task, session and PAT once on release. Add distinct tasks on first candidate and returned release. Edit the last on final candidate.",
      "expected": "Before each write read all preceding IDs, content and ownership with original cookie-only and bearer-only clients. Cookie lists original token ID. Invalid credentials fail. Final read sees every write, same principal and 1/1 shapes.",
      "check": "TestSSOBinaryRollback/{sqlite,postgres}",
      "owner": "03-binaries",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root with private disposable databases. Require named cases on both engines without skips. Keep per-scenario logs, input hashes and sanitized observations under ~/.cache/kdev-control/runs/. Compare expected outcomes above and retain first failure and retry separately.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
test -x "$KANDEV_RELEASE_BIN"
test -n "$KANDEV_RELEASE_SHA256"
printf '%s  %s\n' "$KANDEV_RELEASE_SHA256" "$KANDEV_RELEASE_BIN" | sha256sum -c -
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build-dev
make build-web-e2e
export KANDEV_CANDIDATE_BIN="$PWD/apps/backend/bin/kandev"
mkdir -p "$HOME/.cache/kdev-control/runs"
KANDEV_SSO_ROLLBACK_EVIDENCE_DIR=$(mktemp -d "$HOME/.cache/kdev-control/runs/sso-rollback-03-XXXXXX")
export KANDEV_SSO_ROLLBACK_EVIDENCE_DIR
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout 30m -v -run '^TestSSOBinaryRollback$' ./internal/backendapp)
node --test scripts/upgrade/run.test.mjs
git diff --check
```

## Files likely touched

- `apps/backend/internal/backendapp/sso_binary_rollback_test.go`
- `apps/backend/internal/auth/store/sso_schema.go`
- `apps/backend/internal/orgunit/sso_grants_schema.go`
- `apps/web/e2e/tests/upgrade/release-upgrade.spec.ts`
- `apps/web/e2e/fixtures/upgrade-backend.ts`
- `scripts/upgrade/run.mjs`
- `scripts/upgrade/run.test.mjs`

## Dependencies

02-prepare

## Risks

A fresh database or re-login can mask failure. Record trusted release checksum provenance, candidate diff and hashes, process readiness, file identity or database OID, marker and schema snapshots, stable session and user IDs and write receipts per leg. Never record secrets. No backup restore, clone, reseed, rebuild, shared cookies in bearer client or retry masking. Fail if bundle, assets or engine absent. Require each release executable to resolve to the pinned official artifact for a7cdfb9b4da941f5ae7008bbde3943a733da85f0, with its matching helpers. Verify PID exit before restarting and reject skipped or duplicate phases. The Actions-only scripts/upgrade/run.sh --baseline v0.110.0 --engine sqlite --project upgrade-desktop and equivalent --engine postgres remain separate main-only coverage. No dispatch in Analysis.

## Parallelism

sequential

## Inputs

Use the linked design, the plan's pinned revisions and the scenario inputs above.

## Results

```json
[
  {
    "id": "roundtrip",
    "attempt": 1,
    "verdict": "pass",
    "observed": "Official v0.110.0 and the rebuilt candidate each started twice on the same live target per engine. Original cookie and bearer, stable database and session identities, owner, invalid credential denials and intervening task writes passed at 1/1.",
    "revision": "2d07ee808dc921f337e3140f275a9f67c0155d0a-dirty",
    "digest": "95a41920439a8dca8e23f403839ad520fbcd4754371d389ac3060a5ef400d06c",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-01EJhW/log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-01EJhW/log": "edf69e495370b9e61afa1a8e1b635e8986f66c7a500f3a2251efba2adda22361",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node.log": "962872d7c5ee66afd705083f3bdca761a147f637fc278923abd8a70d15d700ac"
    }
  },
  {
    "id": "roundtrip",
    "attempt": 2,
    "verdict": "pass",
    "observed": "Official v0.110.0 and the rebuilt candidate each started twice on the same live target per engine. Original cookie and bearer, stable database and session identities, owner, invalid credential denials and intervening task writes passed at 1/1.",
    "revision": "fedbd45f8240cf0d0848416fc023b13adb502b79-dirty",
    "digest": "e85db020c34ea420478c2eb6edeb63268384306d256ae8bdc34fcd3ddac46d60",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-pr-7Hv2Oa/log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node-pr.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-pr-7Hv2Oa/log": "78387078a1857819fe323d0a314a9faf532632b656f84efcd1a7b926c42504ca",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node-pr.log": "9d18cd458bb87f1eba5569b9c35c28d2eae7021b62eca2112c7579391645f86f"
    },
    "resolution": "Added the PR 6270 upgrade warning to the verified inputs. Repeated the four-start check on both engines and the runner tests with unchanged binaries."
  },
  {
    "id": "roundtrip",
    "attempt": 3,
    "verdict": "pass",
    "observed": "Official v0.110.0 and the rebuilt candidate each started twice on the same live target per engine. Original cookie and bearer, stable database and session identities, owner, invalid credential denials and intervening task writes passed at 1/1.",
    "revision": "d303b030c8fc44e290f4be01eae84179865a856c-dirty",
    "digest": "ff4960be94981971dc171394d196cd5501b63ece2e139760cbf75385d6d62207",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-repair-ChUl6P/log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node-batch.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-repair-ChUl6P/log": "7b9ce6e803873e577d53b1a721a102f610256ecb38855cf09e16d784c7b376b2",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node-batch.log": "7cd076f41b91622a17dfcb5c7632a2cb98e2841e0af94980f35eafe7b542c1c4"
    },
    "resolution": "Rebuilt the repaired candidate and repeated all four starts on each engine. Retained the pinned original failure."
  },
  {
    "id": "roundtrip",
    "attempt": 4,
    "verdict": "pass",
    "observed": "Official v0.110.0 and the rebuilt candidate each started twice on the same live target per engine. Original cookie and bearer, stable database and session identities, owner, invalid credential denials and intervening task writes passed at 1/1.",
    "revision": "34d8424ca1c9d68acb26d07c5c265d3a8dad3062-dirty",
    "digest": "703f80810448fa93f28b04a86495d7a6f3217b88eda3ea8eebcb4ad5b1fbd985",
    "evidence": [
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-rabbit-yRnaLM/log",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node-rabbit.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/baseline-attempt-03/go-test.log": "1ae62a352096316417f3aa23793bfaed0dcdec1a7d378d29b823d34315d27f80",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/green-rabbit-yRnaLM/log": "8b37bba6537545c71c6c7ee56742fe8d205c51ed84f9ff84c02332b91cc3e104",
      "~/.cache/kdev-control/runs/sso-binary-rollback-20261226/node-rabbit.log": "02a3f40cdf905bd749904efca63754776313ed11418fe1f86c92abcc6032147c"
    },
    "resolution": "Rebuilt the repaired candidate and repeated all four starts on each engine. Retained the pinned original failure."
  }
]
```
