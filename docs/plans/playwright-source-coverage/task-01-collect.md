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

Refresh proof of the existing mapped build and explicit local collector. Leave the implementation unchanged.

## In scope

Run the existing range and lifecycle checks. Verify lookup identity, sanitized output and disabled behavior. Preserve the existing collector. Order 02 primes its managed build receipt before taking paired measurements.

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

Correction verified locally on 2026-12-22. The original delivery evidence below is historical.

Implemented and verified on 2026-12-21; review correction pass verified on 2026-12-22.

- Review correction pass: missing maps are accepted only for proven empty facade or virtual chunks, while unproven chunks and `decodeSourceMapAsset` with a null map fail closed; contexts register before arming so explicit second pages are awaited, all pages flush before close, script bytes are revalidated per script ID on reload, CDP detach is bounded, fixture slots have independent 20-second budgets and scratch failures remain outside test outcomes; the mapped build still produces 0 raw maps and the ordinary rebuild removes stale lookups before recording its receipt.
- Follow-up lifecycle pass: the browser fixture hook observes built-in `context`/`page` fixtures and test-created `browser.newContext()` contexts before navigation and flushes contexts before close; internal raw fixtures bypass auto-arming to preserve fixture budgets; API-only tests do not instantiate a browser; direct unobservable browser launches are still conservatively unknown; `counts.pages = 0` with executed units, loaded sources or postings is rejected. Real Chromium: built-in-page cross-step case complete with pages 1 and positive execution; cross-context plugin case complete with pages 2 and increased execution; API-only cross-step case complete with pages 0 and zero execution; original sidebar two-page, reload, desktop and mobile flows remain complete.
- `source-map.test.ts` (`ranges`): verified exact executed path attribution with nested zero counts, non-BMP UTF-16 offsets, unmapped segment boundaries, excluded vendor/virtual/generated/rejected classes, untrusted path rejection and no source sentinel leakage. Swapped JS, raw map presence, source-map reference presence, malformed maps and oversized lookups fail closed with fixed reason codes.
- `source-coverage.test.ts` (`pages`): verified initial, reload and second-page hits stay in one complete attempt with two pages; nested zero counts exclude uncalled ranges; early close, unsupported engine and teardown timeout yield unknown with fixed reasons; a fresh retry starts empty; atomic bounded records contain no raw URLs or source bytes.
- Command checks: `cd apps/web && pnpm exec vitest run e2e/scripts/source-map.test.ts e2e/scripts/source-coverage.test.ts` (13 tests passed; 97 across the 8-file targeted batch); `KANDEV_E2E_SOURCE_MAPS=1 make build-web-e2e` exited 0 with no `*.map` files in `apps/web/dist` and wrote `apps/web/source-map-lookup.json` (620 assets, 4917 paths, 527492 bytes, 0 raw maps); final byte verification passed against dist; ordinary rebuild removed the stale lookup and `host-build.py` receipt verified; `pnpm exec tsrs --noEmit --fast` and targeted Oxlint passed.
- Instrumentation failure path was exercised during development: incomplete output was discarded and the ordinary build ran with observation disabled; ordinary build failures remain fatal.
- Private evidence logs remain outside Git under `/tmp`.


```json
[
  {
    "id": "ranges",
    "attempt": 1,
    "observed": "source-map.test.ts ranges passed with proven-generated chunk exemptions, null-map rejection and pages=0 execution validation; mapped build 620 assets/4917 paths/527492 bytes and shared verifier valid",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "e5bb58cb9491c1cce509b11449279ee68d93cbd85a95acef815077207e0e413e",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-map.test.ts",
      "apps/web/e2e/scripts/source-map.ts",
      "apps/web/vite.config.ts",
      "apps/web/source-map-lookup.json",
      ".github/scripts/verify-source-map-lookup.mjs",
      "apps/web/e2e/scripts/source-coverage-format.ts"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-map.test.ts": "275493a2e75f4f5b89c6f5d5779f9503e4a5e78d34bb55e8cd92ebe25e81e7a8",
      "apps/web/e2e/scripts/source-map.ts": "f01794728b9e162ca07436849bc472e362e43ec5b26741b9aef2d1ce9759a416",
      "apps/web/vite.config.ts": "ed0819ebbc16245a0171522d3fba59c5f754d72539e4aa0356c4dba6de32c19a",
      "apps/web/source-map-lookup.json": "f1f17579957d91e253125e405b8d9ae606543407c3082f34ff21444477d0f854",
      ".github/scripts/verify-source-map-lookup.mjs": "4ea7e79048d0ebea6ecbe9e6fbb1a3b4843ca3090fc690a1b82190828ca7bc8f",
      "apps/web/e2e/scripts/source-coverage-format.ts": "018b43bc21515737990c166c954b5146794fbc26baa445035bed29adbf9984d9"
    }
  },
  {
    "id": "pages",
    "attempt": 1,
    "observed": "source-coverage.test.ts pages passed; real Chromium built-in-page (pages=1), cross-context (pages=2), API-only (pages=0 zero execution), two-page sidebar and reload probes passed with complete attempts; paired desktop/mobile complete",
    "revision": "ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6 + dirty implementation inputs",
    "digest": "e5bb58cb9491c1cce509b11449279ee68d93cbd85a95acef815077207e0e413e",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "apps/web/e2e/scripts/source-coverage.test.ts",
      "apps/web/e2e/fixtures/source-coverage.ts",
      "apps/web/e2e/fixtures/backend.ts",
      "apps/web/e2e/fixtures/test-base.ts",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-evidence-summary.md",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-extra-attempts.json",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-local-readback.json"
    ],
    "sha256": {
      "apps/web/e2e/scripts/source-coverage.test.ts": "81c090e5bdbcf5ccda308ebe19337dd317d9233e08b2c3fd44189364343cc02a",
      "apps/web/e2e/fixtures/source-coverage.ts": "fb1a389436222f9b38a0fca7650b4e4b04fff4f56212e162567551254ec4e7c1",
      "apps/web/e2e/fixtures/backend.ts": "e06a4add2f82b653fc69aa6df134d86d0be228d69ac98b8d58b2c98971d5e923",
      "apps/web/e2e/fixtures/test-base.ts": "a2a7d51867c8ebc4de4b5b78bdb2ecba3d0b8a0c59ef86205f248c375019c77a",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-evidence-summary.md": "b5df98721bd654309e0aba95e744e58c9015a5b195554b050cc8fa2805b53823",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-extra-attempts.json": "1449375f37daef44fefa2e1fb42cc46d32a1f6dca6aceaa1f4d1fba563919420",
      "/root/.cache/kdev-control/runs/playwright-source-coverage/followup-local-readback.json": "6f9527f9a5e5952d7d70ed7f410b6beb393a333c981bab66cf6e5a82943f5bd3"
    }
  },
  {
    "id": "ranges",
    "attempt": 2,
    "observed": "Mapped build passed with validated final asset hashes and no raw maps. Range and mapper tests passed.",
    "revision": "ad857d5b6cbdd8bc684a262ef34b11b34aa9a88a + working tree",
    "digest": "f8beb5f428b9461cd96e27a491978486e094ea83bb8d4fe3a0ad253f68be8416",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/collector-refresh.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/collector-refresh.txt": "9a2b289b3333302b6bbea79ccb8e4b3ef8355280687b7a465304c4c23df44669"
    }
  },
  {
    "id": "pages",
    "attempt": 2,
    "observed": "Collector lifecycle, retry isolation and timeout cases passed in the 13-test run.",
    "revision": "ad857d5b6cbdd8bc684a262ef34b11b34aa9a88a + working tree",
    "digest": "f8beb5f428b9461cd96e27a491978486e094ea83bb8d4fe3a0ad253f68be8416",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/collector-refresh.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/collector-refresh.txt": "9a2b289b3333302b6bbea79ccb8e4b3ef8355280687b7a465304c4c23df44669"
    }
  },
  {
    "id": "ranges",
    "attempt": 3,
    "observed": "Range tests and the receipt-bearing build passed lookup verification, with no raw maps in dist.",
    "revision": "29b9a06794a0bfd3fa245e5cf8da0dce715f715c + working tree",
    "digest": "f0a221a1ceb7ac894e66f38e7f4d083f279a19ff002f90976b03a3c4bcabe41e",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt": "dd4f2462ebe611688ee7bbeda4797a57ec97776864d45452babfb9da1d3bb3b7"
    }
  },
  {
    "id": "pages",
    "attempt": 3,
    "observed": "Collector lifecycle cases passed in the 85-test rerun.",
    "revision": "29b9a06794a0bfd3fa245e5cf8da0dce715f715c + working tree",
    "digest": "f0a221a1ceb7ac894e66f38e7f4d083f279a19ff002f90976b03a3c4bcabe41e",
    "verdict": "pass",
    "proof_kind": "local",
    "resolution": "Rechecked the current inputs after the automatic profiling policy changed.",
    "evidence": [
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt"
    ],
    "sha256": {
      "docs/plans/playwright-source-coverage/evidence/pr-fixup-build-reuse.txt": "dd4f2462ebe611688ee7bbeda4797a57ec97776864d45452babfb9da1d3bb3b7"
    }
  }
]
```
