---
created: 2026-12-23
status: implemented
requirements:
  - REQ-PLATFORM-TOOL-TARBALL-001
system_design:
  - ../../specs/platform/system-design/managed-tool-tarballs.md
legacy_specs: []
---

# Restore hard links in managed tool installs

## Overview

[Issue #6130](https://github.com/kdlbs/kandev/issues/6130) affects embedded
VS Code on Linux ARM64. At 4852921e10 a temporary Go overlay supplied the
official 4.96.4 ARM64 archive to the real installer on Linux x86_64.
Both calls returned success with only 15 of 24 native modules and no
`node_modules/argon2/lib/binding/napi-v3/argon2.node`. Only one download
occurred. All 11 hard links target earlier regular entries.

## Scope and technical approach

Implement the [requirements](../../specs/platform/requirements/managed-tool-tarballs.md)
and [design](../../specs/platform/system-design/managed-tool-tarballs.md)
in one order. In `apps/backend/internal/tools/installer/github_tarball_strategy.go`,
`extractTarEntry` silently skips hard links and `GithubTarballStrategy.Install`
then trusts a legacy completion marker. Handle links before changing marker
eligibility so a refresh cannot certify another incomplete tree.
Keep 4.96.4, file opening, logging policy, PATH resolution and UI unchanged.

## Tests

In `apps/backend/internal/tools/installer/github_tarball_hardlinks_test.go`
use `TestExtractTarGz_HardLink`, `TestExtractTarGz_HardLinkReplacement` and
`TestExtractTarGz_RegularFileRefusesDirectory` for AC-PLATFORM-TOOL-TARBALL-001.1,
`TestGithubTarballStrategyInstallRejectsInvalidHardLink` for
AC-PLATFORM-TOOL-TARBALL-001.2 and
`TestGithubTarballStrategyInstallRepairsLegacyMarker` for
AC-PLATFORM-TOOL-TARBALL-001.3. The VS Code E2E fixture accepts only a
matching complete v2 host cache and copies its marker into the temporary
install as a local file; helper tests cover legacy-only and incomplete cache
rejection.

## E2E tests

Exercise managed resolution through download, extraction, filesystem
readback, failure and cache reuse with a local ordered tar fixture. This
covers the changed backend boundary. No rendered surface changes. The
reporter's Raspberry Pi launch evidence is external context only. The focused
VS Code panel spec verifies fixture compilation and skips when only a
legacy-only host cache is available.

## Work orders

- [x] [Task 01: Restore links and repair cached installs](task-01-restore-links.md)

## Verification results

Implementation checks passed for all four scenarios in Task 01. The focused
red run reproduced missing link extraction, hard-link overwrite corruption,
accepted invalid links and stale legacy-marker reuse. The focused green run
passed link identity and independent replacement bytes across two extractions,
ten invalid-link variants with retry, legacy refresh with offline cache reuse,
and the v2 E2E fixture selection and local-marker checks. The installer package
passed, and the focused VS Code Playwright path built and skipped both cases on
the available legacy-only host cache.

## Risks

Filesystems without hard links must surface errors. Old managed caches
need network access once, even on unaffected platforms. A successful
fresh installation alone cannot establish recovery. An older installer can
mutate a tree without clearing the v2 marker, and concurrent installs have no
shared-directory lock; safely addressing those cases needs install ownership
or atomic replacement beyond this scope.
