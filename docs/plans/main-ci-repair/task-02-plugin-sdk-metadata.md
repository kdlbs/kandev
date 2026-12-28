---
id: "02-plugin-sdk-metadata"
specification_version: 1
title: Plugin SDK metadata
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-SDK-DISTRIBUTION-001
  - REQ-PLUGINS-SDK-DISTRIBUTION-002
acceptance_criteria:
  - AC-PLUGINS-SDK-DISTRIBUTION-001.3
  - AC-PLUGINS-SDK-DISTRIBUTION-002.1
  - AC-PLUGINS-SDK-DISTRIBUTION-002.3
system_design:
  - ../../specs/plugins/system-design/sdk-distribution.md
---

# Task 02 Plugin SDK metadata

## Summary

Advance the canonical Go SDK record and npm package to one shared version
for the already-merged optional installation form contract. Use the existing
record synchronization and consumer verification.

## In scope

- Set `sdk_version` to `0.12.0` and `change_kind` to `additive` in
  `pluginsdk/sdk-release.json`. Set `host_release` and
  `min_kandev_version` to null because the new surface has yet to ship in a
  Stable host.
- Set the npm package manifest to 0.12.0 and regenerate its release record
  using `node scripts/pluginsdk/sync-record.mjs`. Preserve the generator’s
  exact bytes through the app formatting hook.

## Out of scope

New SDK APIs, contract guard changes, registry publication, and host release
metadata outside the SDK records.

## Acceptance

1. The source SDK records match byte for byte and the npm package version
   is 0.12.0. Existing manifest API versions 1 and 2 are supported.
2. The version guard compares against 0.11.0 and accepts the additive
   progression. An unpublished record leaves the actual host baseline to
   the Stable release workflow.
3. The packed candidate passes the existing standalone consumer smoke.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "pluginsdk/sdk-release.json",
    "apps/.prettierignore",
    "pluginsdk/go.mod",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/lib/plugins/types.ts",
    "scripts/pluginsdk/pack-config.json",
    "scripts/pluginsdk/sync-record.mjs",
    "scripts/pluginsdk/consumer-smoke.mjs",
    "scripts/release/plugin-sdk.mjs",
    "scripts/release/plugin-sdk-contract-inputs.json",
    ".github/workflows/backend-tests.yml"
  ],
  "scenarios": [
    {
      "id": "additive-sdk-release-candidate",
      "ac": [
        "AC-PLUGINS-SDK-DISTRIBUTION-001.3",
        "AC-PLUGINS-SDK-DISTRIBUTION-002.1",
        "AC-PLUGINS-SDK-DISTRIBUTION-002.3"
      ],
      "owner": "02-plugin-sdk-metadata",
      "setup": "Make the trusted previous SDK tag available and use the pinned packaging tool versions.",
      "action": "Run the record checks and install the packed candidate into the clean local consumer.",
      "expected": "Both records and the package report 0.12.0, the version guard recognizes the additive progression against 0.11.0, and the consumer uses the packed Go and npm contracts.",
      "check": "sync-record, plugin-sdk release guard, and local consumer smoke.",
      "surfaces": []
    }
  ]
}
```

## Verification

The existing release guard failed in the local 0.11.0 baseline against the
previous tag. Repeat these checks in the candidate worktree with the
versions specified by `scripts/pluginsdk/pack-config.json`.

```bash
git fetch --no-tags origin tag pluginsdk/v0.11.0
git merge-base --is-ancestor 'pluginsdk/v0.11.0^{commit}' HEAD
(cd apps && pnpm exec prettier --write packages/plugin-sdk/sdk-release.json)
node scripts/pluginsdk/sync-record.mjs --check
node scripts/release/plugin-sdk.mjs --check
node scripts/pluginsdk/consumer-smoke.mjs --mode local
git diff --check
```

The hosted `Plugin SDK packed consumer` runs the same guards and smoke
with the packaging and publication helper tests.

## Files likely touched

- `pluginsdk/sdk-release.json`
- `apps/.prettierignore`
- `apps/packages/plugin-sdk/package.json`
- `apps/packages/plugin-sdk/sdk-release.json`

## Dependencies

None. The previous tag must be available to the version guard.

## Risks

The published host and baseline fields must be stamped by the next genuine
Stable release. A guard pass alone does not establish a successful pack.

## Results

The baseline guard rejected 0.11.0. On the candidate, the formatting hook preserved the generated copy and the packed consumer passed.

```json
[
  {
    "id": "additive-sdk-release-candidate",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "5ad535a7e0b784bc855d60421baa4b5010884ae9e8473e89a046634da082deef",
    "observed": "The record checks and packed Go and npm consumer smoke passed at 0.12.0 with the pinned Node and npm versions.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/sdk.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/sdk.log": "feb4c85a3891042529ac35805ae2f97bfa2b158024fa62ff4e9ac629408d86ff"
    },
    "verdict": "pass"
  },
  {
    "id": "additive-sdk-release-candidate",
    "attempt": 2,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "ec79a1e38e36ff38153a2bb271902782ebf51ecd5bd654f42cac1cb72e2b7ae9",
    "observed": "The formatting hook preserved the canonical copy. Metadata, version progression and packed consumer smoke passed at 0.12.0.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/sdk-formatted.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/sdk-formatted.log": "0e7f5a286d4ae048b01b18c44e48c6748158e9cf751ca830671c8f209cf3d8a0"
    },
    "verdict": "pass",
    "resolution": "Excluded the generated npm SDK record from Prettier to preserve the canonical bytes across future SDK bumps."
  }
]
```
