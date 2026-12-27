---
id: "01-menu-contract"
specification_version: 1
title: "Publish the menu contract to the SDK candidate"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-UI-KIT-001
system_design:
  - ../../specs/plugins/system-design/ui-kit.md
acceptance_criteria:
  - AC-PLUGINS-UI-KIT-001.1
---

# Task 01 Publish the menu contract to the SDK candidate

## Summary

Define optional ActionMenu and its public props. Document the compatibility boundary before a host consumes it.

## In scope

Extend the SDK and host type re-export, exact packed consumer and API reference.
List every current export by support class. Document tokens, private imports,
legacy behavior and deprecation. Test a typed props variable and invalid
shape explicitly because host.jsx accepts arbitrary arguments.

## Out of scope

No new host permissions, release stamping, marketplace publication or audit.

## Acceptance

- Bundler and NodeNext consumers compile with feature detection and reject missing labels.
- Existing exports stay compatible and the documented inventory matches the host.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "scripts/pluginsdk/pack-candidate.mjs",
    "scripts/pluginsdk/pack-config.json",
    "apps/web/lib/plugins/types.ts",
    "apps/web/lib/plugins/sdk-contract.test.ts",
    "docs/plans/plugins/PLUGIN-API.md"
  ],
  "scenarios": [
    {
      "id": "menu-sdk",
      "owner": "01-menu-contract",
      "ac": [
        "AC-PLUGINS-UI-KIT-001.1"
      ],
      "setup": "Pack the SDK and retain a legacy host shape without ActionMenu.",
      "action": "Compile valid, invalid and legacy use. Compare SDK and PLUGIN_UI keys with the inventory.",
      "expected": "Typed props reject invalid items, legacy Button remains available, no undocumented key or private dependency.",
      "check": "Run pack-candidate and sdk-contract below. Inspect package imports and reconcile every key by group.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the root after the fresh workspace bootstrap in order 01.
Retain the compiler diagnostics and package hashes. Check the baseline host map before wiring the new optional key.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kdlbs/plugin-sdk typecheck && pnpm --filter @kdlbs/plugin-sdk test)
npm exec --yes --package=npm@11.21.0 -- node --test scripts/pluginsdk/pack-candidate.test.mjs
(cd apps/web && pnpm exec vitest run lib/plugins/sdk-contract.test.ts)
(cd apps/web && pnpm exec oxlint lib/plugins/{types,sdk-contract.test}.ts)
git diff --check
```

## Files likely touched

SDK index.ts, packed-consumer.node.mjs, pack-candidate.test.mjs, host types.ts, sdk-contract.test.ts and PLUGIN-API.md as listed above.

## Dependencies

None.

## Risks

An optional mapped property can collapse to unknown. Require a callable signature after narrowing and verify the negative compile case. No UI changes.

## Parallelism

Sequential.

## Inputs

Use the linked design and the paths in Scenarios. Keep new runtime inputs
in sync with the manifest before collecting proof.

## Results

The packed consumer first failed on missing ActionMenu and PluginActionMenuProps. After the SDK change all five pack tests passed, including NodeNext and Bundler positive and negative checks. SDK typecheck, three SDK tests, seven host contract tests, Oxlint and diff checks passed. All 136 existing host names match SDK keys. ActionMenu is optional.
The published #6240 base raised the packed SDK candidate floor to 0.111.0. On merged host commit `18d634fa8f5cfd9cce0d309194949c32a18fa346`, the refreshed 0.11.0 candidate passed all five pack tests, SDK typecheck, three SDK tests, seven host contract tests, focused Oxlint and diff checks. Its archive SHA-256 is `4f99b77feddaa893e8a27a375685773248eb44f13a437fdc6b77d35796c9e071`. This remains local candidate proof.

```json
[
  {
    "id": "menu-sdk",
    "attempt": 1,
    "revision": "221989b450fb5a8beee18971a2b0b8082d8e7e22 + working tree",
    "digest": "5624e7b06920afbf2e07965328526601ece02011b081221ccd042659e783e258",
    "observed": "The packed consumer first failed on missing ActionMenu and PluginActionMenuProps. After the SDK change all five pack tests passed, including NodeNext and Bundler positive and negative checks. SDK typecheck, three SDK tests, seven host contract tests, Oxlint and diff checks passed. All 136 existing host names match SDK keys. ActionMenu is optional.",
    "evidence": [
      "/root/.cache/kdev-control/runs/r02/bootstrap",
      "/root/.cache/kdev-control/runs/r02/red",
      "/root/.cache/kdev-control/runs/r02/one"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/r02/bootstrap": "1697a76c2c71f9c34588d5e482c52636d223275b709139dad2c2ff34979a7ace",
      "/root/.cache/kdev-control/runs/r02/red": "940f46dd17cb2af1c4956e51b2f1526f9f1a6fbabb1ad7ba04b01a6db8a7fd23",
      "/root/.cache/kdev-control/runs/r02/one": "e2759bd3a266e905787c68dc1ce83a3e85cf2ddac84766077d7ee7cfa8e3f05e"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "menu-sdk",
    "attempt": 2,
    "revision": "18d634fa8f5cfd9cce0d309194949c32a18fa346",
    "digest": "e782ef3cee166098f7270b8a707f48cc31d06523cb8aee0e1d9365eb1b94f864",
    "observed": "On the merged #6240 base, the 0.11.0 packed candidate passed all five pack tests, SDK typecheck, three SDK tests, seven host contract tests, focused Oxlint and diff checks. The candidate declares host floor 0.111.0; this is local candidate proof only.",
    "resolution": "The published #6240 base changed apps/packages/plugin-sdk/sdk-release.json, which is an input to these work orders. Refreshed the packed candidate and affected checks on merged commit 18d634fa8f5cfd9cce0d309194949c32a18fa346; no UI rendering input changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-candidate.json",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk/kdlbs-plugin-sdk-0.11.0.tgz",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-pack-tests.log",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-typecheck.log",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-tests.log",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract.log",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract-oxlint.log",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-candidate.json": "eef9cbb788b62fc5b9c95f8f691bfdfb81d9ef1b8409236cbad856a4baa155b9",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk/kdlbs-plugin-sdk-0.11.0.tgz": "4f99b77feddaa893e8a27a375685773248eb44f13a437fdc6b77d35796c9e071",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-pack-tests.log": "93c94aa2856e5f93e251ac0d242116b6c06d9dc97ec9724a1b7f54966c2b9f25",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-typecheck.log": "39a98e61667a14d7f8160565e41ff23010938584ce80fba9af6cd6d42a32e772",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-tests.log": "845fbbe8f3ab8eee956860bf39b0134453c9bb1a542426392e843173aa07f94f",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract.log": "8cd39b931aaca17d88f37ecd01d6c24262930c62186023c310155c1c6355c8ea",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract-oxlint.log": "401ed30ee49fc5465c628716f604f192d77839b7f98b9c77a975b2f8bde927c6",
      "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/diff-check.log": "85b9d2bc89b838ddfdf9bb76c37b82a2d7c9b84765277d0947acde3fc3fe6532"
    },
    "verdict": "pass",
    "review": {}
  }
]
```
