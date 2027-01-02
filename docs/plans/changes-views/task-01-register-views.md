---
id: "01-register-views"
specification_version: 1
title: "Register versioned Changes views"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CHANGES-VIEWS-001
acceptance_criteria:
  - AC-PLUGINS-CHANGES-VIEWS-001.1
system_design:
  - ../../specs/plugins/system-design/changes-views.md
---

# Task 01: Register versioned Changes views

## Summary

Provide the optional public SDK contract and owner-bound registration. Prove compatibility with an independently compiled consumer and a failed replacement.

## In scope

- Add the v1 descriptor and readonly input/output union in the SDK. Alias it from host types. Show a feature-detected example for a plugin maintained in a separate repository in the API guide and public authoring guide.
- Follow the task-list facet registration pattern. Cover snapshot rollback, owner removal, notifications, counts and duplicate rejection. Use the existing staged loader unchanged where possible.
- Extend the exact consumer in pack-candidate.test.mjs and its expected inventory of consumer files. Follow docs-maintainer for public instructions.

## Out of scope

Timeline rendering, preference storage, release version stamping, new backend protocols and publishing.

## Acceptance

- A standalone package consumer compiles in both supported module modes without private imports.
- Rejected replacements preserve committed views. Successful replacements and unload leave exactly the expected registrations.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "scripts/pluginsdk/pack-candidate.mjs",
    "scripts/pluginsdk/pack-config.json",
    "apps/web/lib/plugins/types.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/registry-registration-types.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/host-lifecycle.test.ts",
    "apps/web/lib/plugins/sdk-contract.test.ts",
    "apps/web/lib/plugins/registry.test.ts",
    "apps/web/lib/plugins/registry-changes-views.test.ts",
    "docs/plans/plugins/PLUGIN-API.md",
    "docs/public/plugins-authoring.md"
  ],
  "scenarios": [
    {
      "id": "view-generation",
      "owner": "01-register-views",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.1"
      ],
      "setup": "Load two owners with matching local IDs and stage a replacement.",
      "action": "Reject wrong version and duplicate, then commit a valid update and unload.",
      "expected": "No transient publication or lost predecessor. Owner count, notification and removal are exact.",
      "check": "Vitest registry, SDK and host lifecycle tests below. Inspect committed owner IDs and function identity.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "view-sdk",
      "owner": "01-register-views",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.1"
      ],
      "setup": "Pack the local SDK with pinned tools.",
      "action": "Compile a consumer with the optional method and a legacy feature check.",
      "expected": "The installed archive works in Bundler and NodeNext. No host dependency is imported.",
      "check": "Run SDK typecheck, standalone and pack-candidate tests below. Inspect the new consumer in the compiled file list.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run view-generation first. Fail in the middle of staged publication and inspect the old callback after rollback. For view-sdk use the pinned npm invocation below because system npm differs. This order has no rendered changes.

Run from the repository root. In a fresh checkout first run `(cd apps && pnpm install --frozen-lockfile)`. Retain the focused command logs and observed outcomes per scenario.

```bash
(cd apps/web && pnpm exec vitest run lib/plugins/registry-changes-views.test.ts lib/plugins/registry.test.ts lib/plugins/sdk-contract.test.ts lib/plugins/host-lifecycle.test.ts)
(cd apps && pnpm --filter @kdlbs/plugin-sdk typecheck && pnpm --filter @kdlbs/plugin-sdk test)
npm exec --yes --package=npm@11.21.0 -- node --test scripts/pluginsdk/pack-candidate.test.mjs
(cd apps/web && pnpm exec oxlint lib/plugins/{registry,types,registry-registration-types,host,host-lifecycle.test,sdk-contract.test,registry.test}.ts)
git diff --check
```

## Files likely touched

- `apps/packages/plugin-sdk/src/index.ts`
- `apps/packages/plugin-sdk/package.json`
- `apps/packages/plugin-sdk/test/packed-consumer.node.mjs`
- `scripts/pluginsdk/pack-candidate.test.mjs`
- `scripts/pluginsdk/pack-candidate.mjs`
- `scripts/pluginsdk/pack-config.json`
- `apps/web/lib/plugins/types.ts`
- `apps/web/lib/plugins/registry.ts`
- `apps/web/lib/plugins/registry-registration-types.ts`
- `apps/web/lib/plugins/host.ts`
- `apps/web/lib/plugins/host-lifecycle.test.ts`
- `apps/web/lib/plugins/sdk-contract.test.ts`
- `apps/web/lib/plugins/registry.test.ts`
- `apps/web/lib/plugins/registry-changes-views.test.ts`
- `docs/plans/plugins/PLUGIN-API.md`
- `docs/public/plugins-authoring.md`

## Dependencies

None.

## Risks

Missing snapshot fields allow a failed update to erase the last good provider. The packer requires Node 24.19.0, npm 11.21.0 and access to the pinned TypeScript dependency.

## Parallelism

`parallel-safe`

## Inputs

[Requirement](../../specs/plugins/requirements/changes-views.md) and [design](../../specs/plugins/system-design/changes-views.md). The scenario manifest includes runtime and test references alongside edit targets.

## Results

The focused Vitest run first failed on missing registration and the packed consumer reported missing public types and method. The same checks now pass with 58 web tests, 5 pack tests, SDK typecheck and 3 SDK checks. Oxlint, formatting, public docs validation and diff checks passed. This order has no rendered changes.

```json
[
  {
    "id": "view-generation",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "6051c453a54bfe7e774720231c77211a857cca94e66e66ea71de426c4558861c",
    "observed": "A rejected candidate kept the prior callback, a valid candidate replaced it at commit, and unload removed it. Separate owners retained distinct choices.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/01-red-web.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-web.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-lint.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-format.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-diff.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/01-red-web.log": "dd43d4723b60804811ed3eaebbffd524cc00f008db19fe7a095e2498f7b20217",
      "/root/.cache/kdev-control/runs/changes-views/01-green-web.log": "a3fe7de815a43540ca505a7fb5b1acd728f41799b8be6248c5c63d5ff994b73f",
      "/root/.cache/kdev-control/runs/changes-views/01-green-lint.log": "f51a984d167567533a135714ac77317a28f9eb850d8d592b697f2204f1d6c089",
      "/root/.cache/kdev-control/runs/changes-views/01-green-format.log": "531bf9c86325f7128a69c1c2579b27b2c8fb8b1e6c6140bed75ccd82bb1340d7",
      "/root/.cache/kdev-control/runs/changes-views/01-green-diff.log": "d01365ca96778761ef88ce996c1625320c928aeba2873d2f9f35759bb0532a77"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "view-sdk",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "6051c453a54bfe7e774720231c77211a857cca94e66e66ea71de426c4558861c",
    "observed": "The packed consumer compiled in Bundler and NodeNext. Feature detection and SDK standalone checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/01-red-pack.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-pack.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-sdk.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-docs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/01-red-pack.log": "879367c847787a99a575d51d9de24702f4974f227ba70cc5a2679bf71d6fa300",
      "/root/.cache/kdev-control/runs/changes-views/01-green-pack.log": "9cbabac8df58dc56eb589deb51f2075c2336f60ea6507ad7ff1392e20992301a",
      "/root/.cache/kdev-control/runs/changes-views/01-green-sdk.log": "ce0decc3156c3dd68018fab3fad0f8fc39a834f977457b580ff5ca714d9e7e73",
      "/root/.cache/kdev-control/runs/changes-views/01-green-docs.log": "1cd018ef890c4ca8234274ea87386edceef1da5c17723bf871f429ed364204f4"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "view-generation",
    "attempt": 2,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "519eebebca19ebd397deadc419e5832aa6c5d84812d1868cdf437f115a53a30a",
    "observed": "A rejected candidate kept the prior callback, a valid candidate replaced it at commit, and unload removed it. Separate owners retained distinct choices.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/01-red-web.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-web.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-lint.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-format.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-diff.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/01-red-web.log": "dd43d4723b60804811ed3eaebbffd524cc00f008db19fe7a095e2498f7b20217",
      "/root/.cache/kdev-control/runs/changes-views/01-green-web.log": "a3fe7de815a43540ca505a7fb5b1acd728f41799b8be6248c5c63d5ff994b73f",
      "/root/.cache/kdev-control/runs/changes-views/01-green-lint.log": "f51a984d167567533a135714ac77317a28f9eb850d8d592b697f2204f1d6c089",
      "/root/.cache/kdev-control/runs/changes-views/01-green-format.log": "531bf9c86325f7128a69c1c2579b27b2c8fb8b1e6c6140bed75ccd82bb1340d7",
      "/root/.cache/kdev-control/runs/changes-views/01-green-diff.log": "d01365ca96778761ef88ce996c1625320c928aeba2873d2f9f35759bb0532a77",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."
  },
  {
    "id": "view-sdk",
    "attempt": 2,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "519eebebca19ebd397deadc419e5832aa6c5d84812d1868cdf437f115a53a30a",
    "observed": "The packed consumer compiled in Bundler and NodeNext. Feature detection and SDK standalone checks passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/01-red-pack.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-pack.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-sdk.log",
      "/root/.cache/kdev-control/runs/changes-views/01-green-docs.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/01-red-pack.log": "879367c847787a99a575d51d9de24702f4974f227ba70cc5a2679bf71d6fa300",
      "/root/.cache/kdev-control/runs/changes-views/01-green-pack.log": "9cbabac8df58dc56eb589deb51f2075c2336f60ea6507ad7ff1392e20992301a",
      "/root/.cache/kdev-control/runs/changes-views/01-green-sdk.log": "ce0decc3156c3dd68018fab3fad0f8fc39a834f977457b580ff5ca714d9e7e73",
      "/root/.cache/kdev-control/runs/changes-views/01-green-docs.log": "1cd018ef890c4ca8234274ea87386edceef1da5c17723bf871f429ed364204f4",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."
  },
{"id": "view-generation", "attempt": 3, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "d721ed639d17a187f3576541a6e05487b56b625f42e3d71cb9c45f6f59b0ac7b", "observed": "58 registry, SDK contract and host lifecycle tests passed. A rejected replacement kept the previous view.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/01-vitest.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/01-vitest.log": "aa0e743a5eb35386597a29aa8828e7a2f99beebe9083350663552e7a51a5f6ea"}, "verdict": "pass", "review": {}, "resolution": "Synced main, including ignored files in Changes."},
{"id": "view-sdk", "attempt": 3, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "d721ed639d17a187f3576541a6e05487b56b625f42e3d71cb9c45f6f59b0ac7b", "observed": "SDK type check and 3 contract tests passed on 0.12.0. All 5 packaging checks passed with npm 11.21.0.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/01-sdk.log", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/01-pack.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/01-sdk.log": "1fbe310251bb9c9793d27f3a9a5b59958ef7a4250fb63e732ab6f05ad5174c88", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/01-pack.log": "e48f7da520c128173d8581c84ff43d64a31f480cb895ed7db87e988442f628e9"}, "verdict": "pass", "review": {}, "resolution": "Synced main, including ignored files in Changes."},
{"id": "view-generation", "attempt": 4, "revision": "8bb228ff30999e13632a31e7681bf7107dea0cd5", "digest": "d02ea81ff4bc432d3b4a272f7ea2b0c948712b3dbdd4f1f9c97a8999bd31f6ef", "observed": "The combined Vitest run passed 185 tests in 17 files, including the registry, SDK contract and host lifecycle cases. A rejected staged replacement retained its previous view.", "evidence": ["~/.cache/kdev-control/runs/r01-dec30/vitest.log", "~/.cache/kdev-control/runs/r01-dec30/oxlint.log"], "sha256": {"~/.cache/kdev-control/runs/r01-dec30/oxlint.log": "70e64c2717678130e5aed3bd038ba2c87825eb5652d34a186ce0417260ff78d8", "~/.cache/kdev-control/runs/r01-dec30/vitest.log": "32c848cae91c668fcf00f5d5b28a6fc57336bda571caa2cda01bc6d0bd36bef1"}, "verdict": "pass", "review": {}, "resolution": "Refreshed after merging main at 8c3c89b04dd7."},
{"id": "view-sdk", "attempt": 4, "revision": "8bb228ff30999e13632a31e7681bf7107dea0cd5", "digest": "d02ea81ff4bc432d3b4a272f7ea2b0c948712b3dbdd4f1f9c97a8999bd31f6ef", "observed": "SDK 0.12.0 typecheck passed. All 3 standalone SDK tests and 5 packed-consumer and archive checks passed using npm 11.21.0.", "evidence": ["~/.cache/kdev-control/runs/r01-dec30/sdk.log", "~/.cache/kdev-control/runs/r01-dec30/pack.log"], "sha256": {"~/.cache/kdev-control/runs/r01-dec30/pack.log": "29b5653f8032649be795e39299d84147a5252ffa04a425da3ee3c420ca214375", "~/.cache/kdev-control/runs/r01-dec30/sdk.log": "c74dcf3b6caf91ac73971642efc01e4d6dc3887bbafa8abdc84bee3878bc1979"}, "verdict": "pass", "review": {}, "resolution": "Refreshed after merging main at 8c3c89b04dd7."}
]
```
