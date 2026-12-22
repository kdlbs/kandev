---
id: "01-collect"
specification_version: 1
title: "Collect mapped execution"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PLAYWRIGHT-COVERAGE-001
acceptance_criteria:
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.2
  - AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4
system_design:
  - ../../specs/platform/system-design/playwright-source-coverage.md
---

# Collect mapped execution

## Summary

Implement opt-in local E2E attribution. Produce a bounded observation per attempt for the report consumer.

## In scope

Build a sanitized lookup, instrument owned pages and expose private local output. Compare the Playwright API with precise CDP snapshots on a controlled navigation. Retain the simplest single collector that preserves phase and range evidence. Include teardown and late-page detection in the shared helper.

## Out of scope

No workflow activation or historical merge. No product UI or viewport changes.

## Acceptance

- Map verified executed spans without crediting unrelated bundled files.
- Keep attempts isolated and mark lifecycle gaps unknown.
- Prove sanitized output and disabled behavior.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".gitignore",
    "apps/pnpm-lock.yaml",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/fixtures/docker-test-base.ts",
    "apps/web/e2e/fixtures/kubernetes-test-base.ts",
    "apps/web/e2e/fixtures/remote-docker-test-base.ts",
    "apps/web/e2e/fixtures/source-coverage.ts",
    "apps/web/e2e/fixtures/ssh-test-base.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/scripts/source-coverage-format.ts",
    "apps/web/e2e/scripts/source-coverage.test.ts",
    "apps/web/e2e/scripts/source-map.test.ts",
    "apps/web/e2e/scripts/source-map.ts",
    "apps/web/package.json",
    "apps/web/scripts/build-e2e.mjs",
    "apps/web/vite.config.ts"
  ],
  "scenarios": [
    {
      "id": "ranges",
      "ac": [
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.4"
      ],
      "owner": "01-collect",
      "setup": "Two original files in one chunk, non-BMP text, nested zero counts, untrusted paths and a source sentinel",
      "action": "Decode and intersect ranges, then swap JS, remove the map and exceed limits",
      "expected": "Only executed paths survive. Invalid inputs are unknown and sentinel text never leaves the mapper",
      "check": "source-map.test.ts ranges, inspect serialized allowlist and built dist",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "pages",
      "ac": [
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.1",
        "AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.2"
      ],
      "owner": "01-collect",
      "setup": "Controlled page lifecycle with distinct initial, reloaded and second-page functions",
      "action": "Arm before navigation, flush before close, then simulate early close, unsupported engine, timeout and retry",
      "expected": "All three hits stay in one healthy attempt. Faults yield unknown and a fresh retry starts empty",
      "check": "source-coverage.test.ts pages, inspect ordered profiler calls and attempt records",
      "surfaces": []
    }
  ]
}
```

## Verification

A positive wrapper can falsely attribute a never-called sibling. Require the exact expected path set before integrating. Keep the failing regression and the passing decoded path sets. Use a
small generated JS fixture with a known map and a mocked profiler event stream.
Inspect the build for absent sourceMappingURL and raw maps in generated app
chunks. Run real browser checks once in order 02.

```bash
set -e
(cd apps/web && pnpm exec vitest run e2e/scripts/source-map.test.ts e2e/scripts/source-coverage.test.ts)
KANDEV_E2E_SOURCE_MAPS=1 make build-web-e2e
test -z "$(find apps/web/dist -name '*.map' -print -quit)"
```

## Files likely touched

- `apps/web/vite.config.ts`
- `apps/web/package.json`
- `apps/pnpm-lock.yaml`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/fixtures/backend.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/fixtures/docker-test-base.ts`
- `apps/web/e2e/fixtures/ssh-test-base.ts`
- `apps/web/e2e/fixtures/remote-docker-test-base.ts`
- `apps/web/e2e/fixtures/kubernetes-test-base.ts`
- `apps/web/e2e/fixtures/source-coverage.ts`
- `apps/web/e2e/scripts/source-map.ts`
- `apps/web/e2e/scripts/source-map.test.ts`
- `apps/web/e2e/scripts/source-coverage.test.ts`

## Dependencies

None.

## Risks

A positive wrapper can falsely attribute a never-called sibling. Require the exact expected path set before integrating.

## Parallelism

sequential

## Inputs

Use the linked design and the source and fixture inventory above. Reconcile
actual paths before collecting evidence. Keep private logs outside Git and
record commands, revision, dirty inputs, first failures and sanitized proof.

## Results

Implemented and verified on 2026-12-21.

- `source-map.test.ts` (`ranges`): verified exact executed path attribution with nested zero counts, non-BMP UTF-16 offsets, unmapped segment boundaries, excluded vendor/virtual/generated/rejected classes, untrusted path rejection and no source sentinel leakage. Swapped JS, raw map presence, source-map reference presence, malformed maps and oversized lookups fail closed with fixed reason codes.
- `source-coverage.test.ts` (`pages`): verified initial, reload and second-page hits stay in one complete attempt with two pages; nested zero counts exclude uncalled ranges; early close, unsupported engine and teardown timeout yield unknown with fixed reasons; a fresh retry starts empty; atomic bounded records contain no raw URLs or source bytes.
- Command checks: `cd apps/web && pnpm exec vitest run e2e/scripts/source-map.test.ts e2e/scripts/source-coverage.test.ts` (6 tests passed); `KANDEV_E2E_SOURCE_MAPS=1 make build-web-e2e` exited 0 with no `*.map` files in `apps/web/dist` and wrote `apps/web/source-map-lookup.json` (620 assets, 4917 paths, 527492 bytes, 0 raw maps); final byte verification passed against dist; `pnpm exec tsrs --noEmit --fast` and targeted Oxlint passed.
- Instrumentation failure path was exercised during development: incomplete output was discarded and the ordinary build ran with observation disabled; ordinary build failures remain fatal.
- Private evidence logs remain outside Git under `/tmp`.


```json
[
  {
    "id": "ranges",
    "attempt": 1,
    "observed": "source-map.test.ts ranges passed; mapped build had 620 assets and 0 raw maps in dist",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "67b2f8c98109b1b2ea41c7907a8f4bae0578b71e376754786f159658b04ab58c",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-map.test.ts",
      "apps/web/e2e/scripts/source-map.ts",
      "apps/web/source-map-lookup.json"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-map.test.ts": "4bf86a5fd3828d132d664458b8b764db875257c6b4dfc7a69032aabf0fa297a9",
      "apps/web/e2e/scripts/source-map.ts": "9a141c5414ebbe787c87789de11a6e1b25ef1d542776bf8dde3042351573b7f5",
      "apps/web/source-map-lookup.json": "85b1e537ddc7766fcd4af1716e8b5f0b2b81164042fb2aa282ee0500210a30d0"
    }
  },
  {
    "id": "pages",
    "attempt": 1,
    "observed": "source-coverage.test.ts pages passed; paired enabled runs produced complete attempts for desktop and mobile",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "67b2f8c98109b1b2ea41c7907a8f4bae0578b71e376754786f159658b04ab58c",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-coverage.test.ts",
      "apps/web/e2e/fixtures/source-coverage.ts",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/evidence-summary.md"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-coverage.test.ts": "2689f80303bd094fa0f779ab4b6f4f646cbb86c42a4820eea4e17d74d5a667cf",
      "apps/web/e2e/fixtures/source-coverage.ts": "05a831c8fd7fa20c6f49060d780acf4fb62e466ad8473054b7d9156b8afa2fb6",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/evidence-summary.md": "2b8b013033fb8891e165c41d69dcf43d0116764ed90aec762a6ec6ca1d75c61c"
    }
  }
]
```
