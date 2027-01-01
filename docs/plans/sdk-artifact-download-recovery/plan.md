---
created: 2026-12-02
status: in_progress
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-004
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
legacy_specs: []
---

# Implementation plan for SDK artifact download recovery

## Overview

Fix the GitHub Actions artifact download request so Stable can verify retained SDK upload evidence. After the fix reaches `main`, backfill `v0.106.0` using the existing release workflow.

## Incident evidence

- [PR #5545](https://github.com/kdlbs/kandev/pull/5545) added verification of the retained intent. The [v0.105.0 SDK job](https://github.com/kdlbs/kandev/actions/runs/46297659436/job/141482507805) reused public SDK 0.5.0 and skipped the upload step.
- The [Stable run](https://github.com/kdlbs/kandev/actions/runs/46874378726) published the host release. The [SDK publisher](https://github.com/kdlbs/kandev/actions/runs/46874378726/job/143489263347) then failed with `SDK_UPLOAD_HISTORY_UNRESOLVED`.
- The publisher ran helpers from workflow commit `cb29729a278d2743c84f8060b57d36738cd06292`. The publisher used host tag `v0.106.0` at commit `fe894ee24ad8d618abf1e4696d776da65fab226e`.
- GitHub returned HTTP 415 for `Accept: application/octet-stream` at the artifact ZIP endpoint. Both ZIPs downloaded with `Accept: application/vnd.github+json`, the [documented media type](https://docs.github.com/en/rest/actions/artifacts#download-an-artifact). Both SHA-256 digests matched their GitHub metadata.
- A read-only probe used the existing history reader with only the header substituted in memory. It verified the original intent and result against the retained receipt and authenticated producer records. It returned `never_started` for run `46874378726`, attempt `1`. The archive SHA-512 matched the published receipt.
- The npm registry already lists `kandev@0.106.0`. At the time of the incident, the separate SDK package had `0.5.0` as latest and no `0.6.0` entry. The [SDK GitHub Release](https://github.com/kdlbs/kandev/releases/tag/pluginsdk/v0.6.0) retains the archive, receipt, and detached signature.

## Scope

Read the same retained records through the existing authenticated API. Keep the current repository, artifact digest, producer, candidate, and retention requirements. The existing recovery contract covers this defect under `AC-RELEASE-NPM-PUBLICATION-004.1`, `.3`, and `.4`. The published release procedure already covers the backfill.

## Technical approach

Change the Accept header in `SDKUploadAttempts.artifactRecord` to `application/vnd.github+json`. Keep binary stdout for the redirected ZIP so digest verification reads its original bytes. This shared method serves both pre-upload verification and recovery history. The workflow loads the helper from its own revision, including when a backfill uses an older host tag.

## Work orders

- [x] [Task 01. Fix the SDK evidence download](task-01-sdk-evidence-download.md)

## Release recovery

1. Merge the fix and verify `v0.106.0` is still the latest Stable tag. Preserve both artifacts and the original producer run.
2. Dispatch **Release** from `main` with `channel=stable` and `backfill_tag=v0.106.0`. Leave dry run and desktop validation off. A rerun of the original job uses the original revision.
3. Verify the new job verifies the signed candidate and prior `never_started` result. Verify npm publishes the exact retained archive and both public consumers pass. Verify the SDK version, channel, and `stable-complete`.

## Verification results

Live API reproduction and the read-only history probe passed. The regression reproduced the download failure before the patch. After the patch, all 71 targeted Node tests and 86 release workflow contract tests passed. The documentation catalog, specification lint, and PR documentation coverage preflight passed. The protected backfill is pending.

## Risks

The download remains subject to GitHub availability and the existing evidence window. The backfill requires current registry reads and valid trusted publisher settings.
