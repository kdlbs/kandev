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
- Unreadable errors expose `readName`, `readStatus`, and a rate-limit signal without retaining response bodies.
- `sdk-diagnostics.mjs` treats HTTP 429 and HTTP 403 with a rate-limit signal as transient. It treats other HTTP 4xx responses as helper or permission defects.
- Transient reads during history resolution recommend a same-run job rerun. A transient read while verifying the retained intent before npm starts can retain `never_started` and requires a same-tag backfill.

## Out of scope

- Automatic retries inside `gh()`.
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
Add diagnostics cases for HTTP 415, HTTP 429, rate-limited and ordinary HTTP 403, HTTP 5xx, timeout, and transport recovery.
Exercise a pre-upload read failure and make sure its summary requires a same-tag backfill.

## Verification

Run from the repository root.

```bash
node --test scripts/release/sdk-upload-attempts.test.mjs scripts/release/sdk-diagnostics.test.mjs scripts/release/sdk-evidence-probe.test.mjs scripts/release/publish-plugin-sdk.test.mjs
git diff --check
```

## Results

Passed on 2026-12-02: 103 tests passed across the targeted SDK upload, diagnostics, probe, and publisher suite. The 87-test full SDK suite also passed with Node 24.19.0 and npm 11.21.0. `git diff --check` passed.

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
