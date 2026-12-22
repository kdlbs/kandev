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

Implemented and verified on 2026-12-21; review correction pass verified on 2026-12-22.

- Review correction pass: missing maps are accepted only for proven empty facade or virtual chunks, while unproven chunks and `decodeSourceMapAsset` with a null map fail closed; contexts register before arming so explicit second pages are awaited, all pages flush before close, script bytes are revalidated per script ID on reload, CDP detach is bounded, fixture slots have independent 20-second budgets and scratch failures remain outside test outcomes; the mapped build still produces 0 raw maps and the ordinary rebuild removes stale lookups before recording its receipt.
- `source-map.test.ts` (`ranges`): verified exact executed path attribution with nested zero counts, non-BMP UTF-16 offsets, unmapped segment boundaries, excluded vendor/virtual/generated/rejected classes, untrusted path rejection and no source sentinel leakage. Swapped JS, raw map presence, source-map reference presence, malformed maps and oversized lookups fail closed with fixed reason codes.
- `source-coverage.test.ts` (`pages`): verified initial, reload and second-page hits stay in one complete attempt with two pages; nested zero counts exclude uncalled ranges; early close, unsupported engine and teardown timeout yield unknown with fixed reasons; a fresh retry starts empty; atomic bounded records contain no raw URLs or source bytes.
- Command checks: `cd apps/web && pnpm exec vitest run e2e/scripts/source-map.test.ts e2e/scripts/source-coverage.test.ts` (11 tests passed); `KANDEV_E2E_SOURCE_MAPS=1 make build-web-e2e` exited 0 with no `*.map` files in `apps/web/dist` and wrote `apps/web/source-map-lookup.json` (620 assets, 4917 paths, 527492 bytes, 0 raw maps); final byte verification passed against dist; ordinary rebuild removed the stale lookup and `host-build.py` receipt verified; `pnpm exec tsrs --noEmit --fast` and targeted Oxlint passed.
- Instrumentation failure path was exercised during development: incomplete output was discarded and the ordinary build ran with observation disabled; ordinary build failures remain fatal.
- Private evidence logs remain outside Git under `/tmp`.


```json
[
  {
    "id": "ranges",
    "attempt": 1,
    "observed": "source-map.test.ts ranges passed with proven-generated chunk exemptions and null-map rejection; mapped build 620 assets/4917 paths/527492 bytes and shared verifier valid",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "f7dbb0837cac7850fcf05bb2ad0ae81beaf43ff1257f49e59e15fc76b2788e3a",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-map.test.ts",
      "apps/web/e2e/scripts/source-map.ts",
      "apps/web/vite.config.ts",
      "apps/web/source-map-lookup.json",
      ".github/scripts/verify-source-map-lookup.mjs"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-map.test.ts": "275493a2e75f4f5b89c6f5d5779f9503e4a5e78d34bb55e8cd92ebe25e81e7a8",
      "apps/web/e2e/scripts/source-map.ts": "f01794728b9e162ca07436849bc472e362e43ec5b26741b9aef2d1ce9759a416",
      "apps/web/vite.config.ts": "ed0819ebbc16245a0171522d3fba59c5f754d72539e4aa0356c4dba6de32c19a",
      "apps/web/source-map-lookup.json": "63a670d4dbb858a627c01ac762e992fbf2bfcec528e3e463fdf9aa6e6ebc51ae",
      ".github/scripts/verify-source-map-lookup.mjs": "4ea7e79048d0ebea6ecbe9e6fbb1a3b4843ca3090fc690a1b82190828ca7bc8f"
    }
  },
  {
    "id": "pages",
    "attempt": 1,
    "observed": "source-coverage.test.ts pages passed; real Chromium two-page and pre-reload hit survival probes passed with complete attempts; paired desktop/mobile runs complete",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "f7dbb0837cac7850fcf05bb2ad0ae81beaf43ff1257f49e59e15fc76b2788e3a",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-coverage.test.ts",
      "apps/web/e2e/fixtures/source-coverage.ts",
      "apps/web/e2e/fixtures/test-base.ts",
      "apps/web/e2e/fixtures/backend.ts",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/review-fix-evidence-summary.md",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/review-fix-local-readback.json"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-coverage.test.ts": "b1af77b652b03d8381e20eaa16fe7ae8548cc81bb786b7677ab6f3400a8ead6a",
      "apps/web/e2e/fixtures/source-coverage.ts": "a6e91bd9c19ab774d98f9f2adce213ca3163c7d45b9267e84f28fa555751ee61",
      "apps/web/e2e/fixtures/test-base.ts": "bd30f5c06ed8b3d63b261615e6bc878af297943d943ed3085e8206b4ba7261a8",
      "apps/web/e2e/fixtures/backend.ts": "0e231e146861087b3fe73839a0eaaf058db716c6792e870006e1aec3eb1472d8",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/review-fix-evidence-summary.md": "ce844e37b33934d44bd758d6aba8cb38297f34286a064021ed84ceb943513b4d",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/review-fix-local-readback.json": "8f49547d8aecbf67e7910a25453b77c2a63270e67b61cbf4fd74c460ad3da1b4"
    }
  }
]
```
