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

The local SDK 0.12.0 candidate passed typechecking, three SDK tests, five pack tests and the web contract suite within the 61 focused plugin tests. The 136 existing host keys still match the SDK inventory. ActionMenu is the only additional host key. The host minimum is unset.

On the standalone main-based candidate the SDK typecheck, three SDK tests, five packed consumer tests with npm 11.21.0, focused lint and 74 web tests passed. The host has all 136 mapped SDK names and the optional ActionMenu. The local package includes the new type on top of 0.12.0 and is not the published artifact.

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
  },
  {
    "id": "menu-sdk",
    "attempt": 3,
    "revision": "f9db980b59da1c89a805b28229e3eefd67fa3725 + e1cc9cd94c50e38adcf888ee6a434890c80014d7 (local merge)",
    "digest": "dbf96309a9e6dd3e2e49d7d587c875da5e5c50c7681d7b84baf0d225bf57968c",
    "observed": "The local SDK 0.12.0 candidate passed typechecking, three SDK tests, five pack tests and the web contract suite within the 61 focused plugin tests. The 136 existing host keys still match the SDK inventory. ActionMenu is the only additional host key. The host minimum is unset.",
    "resolution": "Rechecked the merged SDK and host contracts with the incoming SDK 0.12.0 metadata. Earlier evidence used SDK 0.11.0.",
    "evidence": [
      "/root/.cache/kdev-control/runs/r02/dec28-2323/candidate.json",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/sdk/kdlbs-plugin-sdk-0.12.0.tgz",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/sdk.log",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/sdktest.log",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/pack.log",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/vitest.log",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/contracts-lint",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/inventory",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/diff-check"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/r02/dec28-2323/candidate.json": "89a1e213b137596eb04baeb0aeac02913076d779c25f9ff90cdb521dcdb8d27e",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/sdk/kdlbs-plugin-sdk-0.12.0.tgz": "b4d06835bb15688d943c6ad8d70ab187f0883d01d47434fd7df6125ef3211f7d",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/sdk.log": "6717cc6fcc202d38d24c8d8376968c81cef830cd95dceeefe232e33ff9c1f629",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/sdktest.log": "32091e0d17181ca6a946b82c4964333c1d9682a57700e98fb4ed47f78391e3d7",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/pack.log": "d886f68b13f76b3bfc1a7f7b5be45f2f6a2879b038ad12525534b6d71a463f15",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/vitest.log": "3ea30a0bc87cf36ec63f7a4e9ebc1c27a9150ee0a3664a1de0e9c89a2ea94aed",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/contracts-lint": "c789c3bb5fbb1b041f7d74ca66d02dde39b3664e3cb406c4151cee2a11afde7e",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/inventory": "23c2ef8b52e4d7a1fccfa9fb9190f8f80e65680c096564b2124f23d04a94c853",
      "/root/.cache/kdev-control/runs/r02/dec28-2323/diff-check": "2f30c8bccda136084366c1630556c298570f1a2890a7490b5bb43752c14cdca5"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "menu-sdk",
    "attempt": 4,
    "revision": "d113f531924e89cf656c714fb88fd47a2ac63149",
    "digest": "e60b4ded8205244d401f449933b4f9d12368dbd03480f533509c7a841bb186a2",
    "observed": "On the standalone main-based candidate the SDK typecheck, three SDK tests, five packed consumer tests with npm 11.21.0, focused lint and 74 web tests passed. The host has all 136 mapped SDK names and the optional ActionMenu. The local package includes the new type on top of 0.12.0 and is not the published artifact.",
    "resolution": "Rechecked on main without the Changes extension or audit ADR. The host now validates JavaScript input before rendering choices.",
    "evidence": [
      "/root/.cache/kdev-control/runs/r02/dec30/sdk.log",
      "/root/.cache/kdev-control/runs/r02/dec30/sdktest.log",
      "/root/.cache/kdev-control/runs/r02/dec30/pack.log",
      "/root/.cache/kdev-control/runs/r02/dec30/vitest.log",
      "/root/.cache/kdev-control/runs/r02/dec30/lint.exit",
      "/root/.cache/kdev-control/runs/r02/dec30/inventory",
      "/root/.cache/kdev-control/runs/r02/dec30/diff-check",
      "/root/.cache/kdev-control/runs/r02/dec30/sdk/kdlbs-plugin-sdk-0.12.0.tgz"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/r02/dec30/sdk.log": "6717cc6fcc202d38d24c8d8376968c81cef830cd95dceeefe232e33ff9c1f629",
      "/root/.cache/kdev-control/runs/r02/dec30/sdktest.log": "c02eb2d0a1a5ebafc0c0317a61730e0af54a1b76495a589aacc631af7484cc28",
      "/root/.cache/kdev-control/runs/r02/dec30/pack.log": "a3dcb638026a32fd954b5786d1f2acc79d78990398bbc603a0539173b0a48bc4",
      "/root/.cache/kdev-control/runs/r02/dec30/vitest.log": "e7fed7847142207b82416775833d7c4b5a113a4f42240eef7bcaff0e59dbe46d",
      "/root/.cache/kdev-control/runs/r02/dec30/lint.exit": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
      "/root/.cache/kdev-control/runs/r02/dec30/inventory": "23c2ef8b52e4d7a1fccfa9fb9190f8f80e65680c096564b2124f23d04a94c853",
      "/root/.cache/kdev-control/runs/r02/dec30/diff-check": "8296514b3c00ff4bc23f169b57c8a3b6726ba870cc1731c3cb623ead16080c83",
      "/root/.cache/kdev-control/runs/r02/dec30/sdk/kdlbs-plugin-sdk-0.12.0.tgz": "a641931d73e2078bc30364137dede043aa1aa381af2db07ec4bcbe75605cf800"
    },
    "verdict": "pass",
    "review": {}
  }
]
```
