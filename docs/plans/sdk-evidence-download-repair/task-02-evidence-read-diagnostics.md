---
id: "02-evidence-read-diagnostics"
title: "Report unreadable GitHub evidence"
status: done
wave: 2
depends_on:
  - "01-artifact-download-media-type"
plan: "plan.md"
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-002
acceptance_criteria:
  - AC-RELEASE-NPM-PUBLICATION-002.4
  - AC-RELEASE-NPM-PUBLICATION-002.5
  - AC-RELEASE-NPM-PUBLICATION-002.6
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
---

# Task 02: Report Unreadable GitHub Evidence

## Summary

Keep the GitHub failure status when an attempt-evidence read fails.
Distinguish an unreadable history from missing or conflicting evidence and give its recovery action.

## In scope

- `SDKUploadAttempts.gh()` keeps the rejected command's `stderr` in memory.
  It derives `HTTP <status>` from `HTTP (\d{3})`, otherwise `timeout` (killed by the 120-second limit) or `transport`.
- Each `gh` caller passes a fixed read name: `artifact_list`, `artifact_download`, `run_metadata`, `job_list`, `workflow_runs`.
- Add an `unreadableError(version, read, status)` helper beside `attemptError`.
  It keeps code `SDK_UPLOAD_HISTORY_UNRESOLVED` and category `upload_history`, and adds `reason: "unreadable"`.
  Message: `SDK upload history for <version> is unreadable: <read> failed with <status>`.
- Optionally append a sanitized stderr summary through `sanitizeOutput`, capped at 512 bytes.
- Unreadable errors expose `readName` and `readStatus`.
- `sdk-diagnostics.mjs` recommends a helper or permission fix plus a backfill for HTTP 4xx. For HTTP 5xx, timeout, and transport failures, it recommends rerunning the failed SDK job in the same workflow run.

## Out of scope

- Automatic retries inside `gh()`. An HTTP 4xx indicates a helper or permission defect; HTTP 5xx, timeout, and transport failures are transient run failures.
- Changes to authorization outcomes or trust checks.

## Acceptance

1. A 415 download failure produces `artifact_download` and `HTTP 415` in the error and job summary.
2. Timeout and non-HTTP failures report `timeout` and `transport`.
3. Messages exclude response bodies, tokens, `Authorization` lines, and signed `https://…blob.core.windows.net/...?sig=` URLs.
4. Missing, expired, and conflicting evidence keep their existing messages and guidance.

## TDD cases

Start with `an unreadable artifact download names the read and HTTP status`, using the task 01 fake 415.
Observe the current generic `could not be downloaded` message before the change.
Add one table test over 415, 403, timeout, and transport stderr fixtures.
Include a stderr fixture with a bearer token and a signed blob URL; assert neither appears.
Add diagnostics cases that HTTP 4xx shows the helper recovery action and HTTP 5xx and timeout show rerun guidance.

## Verification

Run from the repository root.

```bash
node --test scripts/release/sdk-upload-attempts.test.mjs scripts/release/sdk-diagnostics.test.mjs scripts/release/sdk-evidence-probe.test.mjs scripts/release/publish-plugin-sdk.test.mjs
git diff --check
```

## Results

Passed on 2026-12-02 with Node 24.19.0: 98 tests passed across the targeted SDK upload, diagnostics, probe, and publisher suite. `git diff --check` passed.

## Files likely touched

- `scripts/release/sdk-upload-attempts.mjs`
- `scripts/release/sdk-upload-attempts.test.mjs`
- `scripts/release/sdk-diagnostics.mjs`
- `scripts/release/sdk-diagnostics.test.mjs`

## Dependencies

Task 01 supplies the 415 fake.

## Risks

- `json()` and `listArtifacts` share `gh()`. Keep their existing messages for parse errors; only command failures change.

## Parallelism

`sequential`

## Inputs

- [Design: Diagnostics and summaries](../../specs/release/system-design/npm-publication-reliability.md#diagnostics-and-summaries).
- `sanitizeOutput` and `FAILURE_GUIDANCE` in `scripts/release/sdk-diagnostics.mjs`.
