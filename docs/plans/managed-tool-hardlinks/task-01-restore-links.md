---
id: "01-restore-links"
specification_version: 1
title: "Restore links and repair cached installs"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-TOOL-TARBALL-001
acceptance_criteria:
  - AC-PLATFORM-TOOL-TARBALL-001.1
  - AC-PLATFORM-TOOL-TARBALL-001.2
  - AC-PLATFORM-TOOL-TARBALL-001.3
system_design:
  - ../../specs/platform/system-design/managed-tool-tarballs.md
---

# Task 01: Restore links and repair cached installs

## Summary

Make managed tarball installation preserve native module aliases.
Recover existing installations that silently skipped those entries.

## In scope

Use an ordered archive fixture and the existing download stub. First show
that TestExtractTarGz_HardLink fails on missing binding readback and
TestGithubTarballStrategyInstallRepairsLegacyMarker skips the repair.
Implement the rooted single-pass extraction and completion marker change
in the linked design. Keep the VS Code E2E fixture aligned with v2 completion
markers so it only reuses a complete host install and does not trigger a
download through symlinked archive files. Retain existing partial-install and
symlink tests.

## Out of scope

Release upgrades, new platforms, forward links, agentctl and browser behavior
changes.

## Acceptance

- Verify the binding bytes and shared inode after extraction and reinstall.
- Replacing a hard-linked path with a regular file leaves its source bytes
  unchanged and produces an independent inode after extraction and reinstall.
- Fail invalid links before marking success and prove a valid retry works.
- Refresh a legacy cache once and reuse the repaired binary offline.
- Select only a matching complete v2 host cache for VS Code E2E, copy its v2
  marker locally, and skip legacy-only or incomplete caches.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6150.json",
    "apps/backend/internal/tools/installer/github_tarball_strategy.go",
    "apps/backend/internal/tools/installer/github_tarball_strategy_test.go",
    "apps/backend/internal/tools/installer/github_tarball_hardlinks_test.go",
    "apps/backend/internal/tools/installer/download.go",
    "apps/backend/internal/tools/installer/download_test.go",
    "apps/backend/internal/tools/installer/resolve.go",
    "apps/web/e2e/helpers/code-server-install.ts",
    "apps/web/e2e/helpers/code-server-install.test.ts",
    "apps/web/e2e/tests/settings/vscode-open-panel.spec.ts"
  ],
  "scenarios": [
    {
      "id": "binding",
      "ac": ["AC-PLATFORM-TOOL-TARBALL-001.1"],
      "owner": "01-restore-links",
      "setup": "Archive an argon2 build file, its archive-root hard link under lib/binding/napi-v3, then a regular replacement at the linked path",
      "action": "Extract twice to the same directory",
      "expected": "After each pass the binding replacement reads its own bytes, the original source retains its bytes, and os.SameFile confirms the paths are independent",
      "check": "TestExtractTarGz_HardLink and TestExtractTarGz_HardLinkReplacement",
      "surfaces": []
    },
    {
      "id": "invalid",
      "ac": ["AC-PLATFORM-TOOL-TARBALL-001.2"],
      "owner": "01-restore-links",
      "risk": "high",
      "cadence": "early",
      "setup": "Place the binary first, then vary the link source across absolute, escaping, self, missing, stale on disk, directory and symlink cases. Include symlinked parents on either side.",
      "action": "Install each fixture and retry with valid bytes",
      "expected": "Error, no new alias or completion marker, outside sentinel unchanged, then successful retry with a new request",
      "check": "TestGithubTarballStrategyInstallRejectsInvalidHardLink",
      "surfaces": []
    },
    {
      "id": "legacy",
      "ac": ["AC-PLATFORM-TOOL-TARBALL-001.3"],
      "owner": "01-restore-links",
      "setup": "Seed binary and empty .install-complete without binding, isolate PATH and serve a local release fixture",
      "action": "ResolveBinary with a failed download, retry successfully and resolve again with network disabled",
      "expected": "First error propagates, second call restores binding and current marker, third returns same path with no third request",
      "check": "TestGithubTarballStrategyInstallRepairsLegacyMarker",
      "surfaces": []
    },
    {
      "id": "e2e-fixture",
      "ac": ["AC-PLATFORM-TOOL-TARBALL-001.3"],
      "owner": "01-restore-links",
      "setup": "Provide either an exact-version, exact-platform host install with a regular v2 marker, a legacy-only cache, a nonmatching version, or an existing legacy-only local mirror",
      "action": "Select the host cache and seed the temporary backend install",
      "expected": "Only the matching complete v2 host install is selected; its marker is copied as a local regular file, no legacy marker is written, and an existing legacy-only mirror is rejected",
      "check": "code-server-install.test.ts and vscode-open-panel.spec.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the focused selector before and after the fix. Record the initial
failures, then retain passing output with file identity, marker state and
request-count assertions for each scenario. The main risk is a false cache
hit. Seed the literal old suffix independently of production constants.
Check the full installer package on stable inputs. No ARM hardware or live
download is needed for these nonvisual checks.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestExtractTarGz_(HardLink|HardLinkReplacement|RegularFileRefusesDirectory)|TestGithubTarballStrategyInstall(RejectsInvalidHardLink|RepairsLegacyMarker))$' ./internal/tools/installer)
(cd apps/backend && go test -trimpath -count=1 ./internal/tools/installer)
pnpm --dir apps/web exec vitest run --project=browser-locales e2e/helpers/code-server-install.test.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build tests/settings/vscode-open-panel.spec.ts
gofmt -l apps/backend/internal/tools/installer/github_tarball_strategy{,_test}.go
git diff --check
```

## Files likely touched

- `apps/backend/internal/tools/installer/github_tarball_strategy.go`
- `apps/backend/internal/tools/installer/github_tarball_strategy_test.go`
- `apps/backend/internal/tools/installer/github_tarball_hardlinks_test.go`
- `apps/web/e2e/helpers/code-server-install.ts`
- `apps/web/e2e/helpers/code-server-install.test.ts`
- `apps/web/e2e/tests/settings/vscode-open-panel.spec.ts`

## Dependencies

None.

## Risks

Do not accept a pre-existing source as proof of archive membership.
Keep download client swaps serial and isolated.

## Parallelism

Sequential.

## Inputs

Use the paired [design](../../specs/platform/system-design/managed-tool-tarballs.md)
and [requirements](../../specs/platform/requirements/managed-tool-tarballs.md).
Reuse stubGithubTarballDownload and the partial-install test pattern.

## Results

```json
[
  {
    "id": "binding",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "693d1a2feca2a1093618756b7f49b5d1e311989250f7648a3435ccbef2d3d571",
    "observed": "Two extraction passes created the missing binding parent directories, returned the expected bytes and preserved source inode identity.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-02/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-02/implementation-proof.txt": "8400e34ce48de6f4f858509ce6fd2b4b0d815c96b8a9947ca9b606495dc9c982"},
    "verdict": "pass"
  },
  {
    "id": "invalid",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "693d1a2feca2a1093618756b7f49b5d1e311989250f7648a3435ccbef2d3d571",
    "observed": "All ten invalid source and symlink-parent cases failed without an alias or v2 completion marker, preserved the outside sentinel, and succeeded on a valid retry.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-02/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-02/implementation-proof.txt": "8400e34ce48de6f4f858509ce6fd2b4b0d815c96b8a9947ca9b606495dc9c982"},
    "verdict": "pass"
  },
  {
    "id": "legacy",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "693d1a2feca2a1093618756b7f49b5d1e311989250f7648a3435ccbef2d3d571",
    "observed": "The first failed refresh cleared the legacy marker and wrote no v2 marker. The retry restored the hard link and wrote v2; a third call reused the same install without another request.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-02/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-02/implementation-proof.txt": "8400e34ce48de6f4f858509ce6fd2b4b0d815c96b8a9947ca9b606495dc9c982"},
    "verdict": "pass"
  },
  {
    "id": "binding",
    "attempt": 2,
    "revision": "c068828ac64f5bd298170e46e5e96f7249f3e0ef",
    "digest": "2f3fd18c176f7cc7186ad1ca4b9f4f310c320e445ef2127671d8b4d839dee1e1",
    "observed": "Two extraction passes created the missing binding parent directories, returned the expected bytes and preserved source inode identity.",
    "resolution": "Refreshed the receipt after adding the PR changelog to declared inputs and reran the extraction regression.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-03/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-03/implementation-proof.txt": "e62483b592cb31d084acbff1ec905a4e5316dda030e2f4f307379c3882b4baa8"},
    "verdict": "pass"
  },
  {
    "id": "invalid",
    "attempt": 2,
    "revision": "c068828ac64f5bd298170e46e5e96f7249f3e0ef",
    "digest": "2f3fd18c176f7cc7186ad1ca4b9f4f310c320e445ef2127671d8b4d839dee1e1",
    "observed": "All ten invalid source and symlink-parent cases failed without an alias or v2 completion marker, preserved the outside sentinel, and succeeded on a valid retry.",
    "resolution": "Refreshed the receipt after adding the PR changelog to declared inputs and reran all invalid-link and retry cases.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-03/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-03/implementation-proof.txt": "e62483b592cb31d084acbff1ec905a4e5316dda030e2f4f307379c3882b4baa8"},
    "verdict": "pass"
  },
  {
    "id": "legacy",
    "attempt": 2,
    "revision": "c068828ac64f5bd298170e46e5e96f7249f3e0ef",
    "digest": "2f3fd18c176f7cc7186ad1ca4b9f4f310c320e445ef2127671d8b4d839dee1e1",
    "observed": "With PATH isolated, ResolveBinary propagated the failed refresh, then returned the repaired install path. The hard link and v2 marker were present, and offline reuse returned the same path without a third request.",
    "resolution": "Updated the regression to use ResolveBinary with an isolated PATH and verified its returned path through offline reuse.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-03/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-03/implementation-proof.txt": "e62483b592cb31d084acbff1ec905a4e5316dda030e2f4f307379c3882b4baa8"},
    "verdict": "pass"
  },
  {
    "id": "binding",
    "attempt": 3,
    "revision": "d9afbc13148255bc492a7709fb00b9c7e735d9ab",
    "digest": "98b4aa78d0d0557e0bec66b2e8c9612ae09e4a3884892c5f6cbc41c9ee6188aa",
    "observed": "Two extraction passes created the missing binding parent directories, returned the expected bytes and preserved source inode identity.",
    "resolution": "Refreshed this scenario receipt after correcting the invalid-link fixture input and reran the focused extraction regression.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-04/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-04/implementation-proof.txt": "59d3ce0129da8dddf9f0510544d2c79c770270a9f8f2a797c48f062f96af1a21"},
    "verdict": "pass"
  },
  {
    "id": "invalid",
    "attempt": 3,
    "revision": "d9afbc13148255bc492a7709fb00b9c7e735d9ab",
    "digest": "98b4aa78d0d0557e0bec66b2e8c9612ae09e4a3884892c5f6cbc41c9ee6188aa",
    "observed": "All ten invalid-link cases passed. The two symlink fixtures created release/lib first and asserted both the hard-link rejection and the expected source or symlinked-parent reason; invalid cases left no alias or v2 marker and preserved the outside sentinel.",
    "resolution": "Created release/lib before the symlink entries and asserted hard-link errors with their expected reasons, replacing the prior missing-parent setup failures.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-04/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-04/implementation-proof.txt": "59d3ce0129da8dddf9f0510544d2c79c770270a9f8f2a797c48f062f96af1a21"},
    "verdict": "pass"
  },
  {
    "id": "legacy",
    "attempt": 3,
    "revision": "d9afbc13148255bc492a7709fb00b9c7e735d9ab",
    "digest": "98b4aa78d0d0557e0bec66b2e8c9612ae09e4a3884892c5f6cbc41c9ee6188aa",
    "observed": "With PATH isolated, ResolveBinary propagated the failed refresh, then returned the repaired install path. The hard link and v2 marker were present, and offline reuse returned the same path without a third request.",
    "resolution": "Refreshed the resolver scenario receipt after updating the invalid-link fixture assertions and reran the full focused regression group.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-04/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-04/implementation-proof.txt": "59d3ce0129da8dddf9f0510544d2c79c770270a9f8f2a797c48f062f96af1a21"},
    "verdict": "pass"
  },
  {
    "id": "binding",
    "attempt": 4,
    "revision": "19657dfa0a2369f2c535fae6ab65b0612e626c51",
    "digest": "0b2846244b2523ee174fb984541c88195dc5d090a5655f06dff9e2b949954a3d",
    "observed": "The hard link retains shared inode identity, then a later regular entry replaces only its alias. Across two extractions the source keeps its original bytes, the replacement has independent bytes and inode identity, and directory replacement is refused.",
    "resolution": "Detached an existing non-directory path before creating the regular archive entry with O_EXCL; added replacement and directory-refusal regressions and reran them on the committed candidate.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt": "dcb423e42d6e0cb6806ce50f5716d1de04cbcf8e5b6aa7f6c158ff636a3ef302"},
    "verdict": "pass"
  },
  {
    "id": "invalid",
    "attempt": 4,
    "revision": "19657dfa0a2369f2c535fae6ab65b0612e626c51",
    "digest": "0b2846244b2523ee174fb984541c88195dc5d090a5655f06dff9e2b949954a3d",
    "observed": "All ten invalid-link cases passed. The symlink-source fixture rejects a source that was not an earlier regular archive entry; the source-parent fixture reports the symlinked parent. Each invalid install leaves no alias or v2 marker and succeeds on a valid retry.",
    "resolution": "Refreshed the invalid-link receipt against the integrated source and plan inputs and reran the committed focused regression group.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt": "dcb423e42d6e0cb6806ce50f5716d1de04cbcf8e5b6aa7f6c158ff636a3ef302"},
    "verdict": "pass"
  },
  {
    "id": "legacy",
    "attempt": 4,
    "revision": "19657dfa0a2369f2c535fae6ab65b0612e626c51",
    "digest": "0b2846244b2523ee174fb984541c88195dc5d090a5655f06dff9e2b949954a3d",
    "observed": "With PATH isolated, ResolveBinary returned the repaired install path after a valid retry. The hard link and v2 marker were present, and offline reuse returned that path without another request.",
    "resolution": "Refreshed the resolver receipt after the accepted review fixes and reran the committed focused regression and complete installer package.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt": "dcb423e42d6e0cb6806ce50f5716d1de04cbcf8e5b6aa7f6c158ff636a3ef302"},
    "verdict": "pass"
  },
  {
    "id": "e2e-fixture",
    "attempt": 1,
    "revision": "19657dfa0a2369f2c535fae6ab65b0612e626c51",
    "digest": "0b2846244b2523ee174fb984541c88195dc5d090a5655f06dff9e2b949954a3d",
    "observed": "Three fixture helper tests passed: the exact matching v2 host cache was selected, the marker was copied into the mirror as a regular file, and legacy-only, nonmatching and existing legacy-only caches were rejected. The focused VS Code Playwright path built successfully and skipped both cases on this host's legacy-only cache.",
    "evidence": ["/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt"],
    "sha256": {"/root/.cache/kdev-control/runs/issue-6130/attempt-05/implementation-proof.txt": "dcb423e42d6e0cb6806ce50f5716d1de04cbcf8e5b6aa7f6c158ff636a3ef302"},
    "verdict": "pass"
  }
]
```
