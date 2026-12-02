---
created: 2026-12-02
status: complete
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-002
  - REQ-RELEASE-NPM-PUBLICATION-004
  - REQ-RELEASE-NPM-PUBLICATION-005
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
legacy_specs: []
---

# Implementation Plan: SDK Attempt-Evidence Download Repair

## Overview

Repair the SDK publisher's artifact download so the retained upload intent can be verified.
Report the GitHub read failure precisely.
Exercise the same download path before a normal Stable release creates its tag.
Document the recovery path for a defect in the publisher helper itself.

## Evidence and root cause

- [Release 46874378726](https://github.com/kdlbs/kandev/actions/runs/46874378726) published `v0.106.0` to GitHub Release, npm, Homebrew, Scoop, and GHCR.
- [SDK job 143489263347](https://github.com/kdlbs/kandev/actions/runs/46874378726/job/143489263347) failed in `Publish exact SDK archive`.
  The message was `SDK upload history for 0.6.0 is unresolved: artifact archive could not be downloaded`.
- The intent artifact `15608218270` was retained one second earlier with digest `sha256:eaa5a592…`.
- `SDKUploadAttempts.artifactRecord` in `scripts/release/sdk-upload-attempts.mjs` calls `gh api repos/kdlbs/kandev/actions/artifacts/<id>/zip -H "Accept: application/octet-stream"`.
- A local reproduction against artifact `15608218270` returned `HTTP 415: Unsupported 'Accept' header: 'application/octet-stream'. Must accept 'application/json'.`
- The same command without the header returned 496 bytes whose SHA-256 matched GitHub's metadata, with one `intent.json` entry.
- `sdk-assets.mjs` uses the same header correctly for release assets. The artifact path copied it.
- The `gh` fake in `sdk-upload-attempts.test.mjs` matches only the endpoint and ignores headers, so the tests passed.
- `gh()` and the download `catch` discard stderr, so the job log hid the HTTP 415.
- This release was the first to exercise the path added in #5545 with a changed SDK version.
- The retained result records `never_started`. npm still lists `@kdlbs/plugin-sdk` `0.5.0` as `latest`; `0.6.0` is absent.

The defect violates `AC-RELEASE-NPM-PUBLICATION-004.1` and `AC-RELEASE-NPM-PUBLICATION-004.3`: the retained intent cannot be verified, so no upload is authorized.
The hidden status falls short of the new `AC-RELEASE-NPM-PUBLICATION-002.6`.
The late discovery motivates `REQ-RELEASE-NPM-PUBLICATION-005`.

## Scope

### In scope

- Remove the custom media type from the artifact archive download.
- Make the test `gh` fake reject `Accept: application/octet-stream` on artifact archive endpoints.
- Report the GitHub read name and HTTP status for evidence read failures.
- Classify GitHub read failures without including response bodies, credentials, or signed URLs.
- Give unreadable history status-specific recovery actions: repair permanent HTTP 4xx defects, wait and retry rate limits, and retry transient HTTP 5xx, timeout, or transport failures.
- Direct a transient read during retained-intent verification to a same-tag backfill because the run can retain `never_started`; use a same-run retry for retained-history resolution.
- Add the `sdk-evidence-preflight` job and `scripts/release/sdk-evidence-probe.mjs`.
- Share one archive download method between history resolution and the probe.
- Update public release instructions and the release skill.

### Out of scope

- Release-asset downloads in `sdk-assets.mjs`, which correctly use `application/octet-stream`.
- Changes to attempt-record schema, trust rules, retention, or authorization outcomes.
- A PR-triggered live API smoke workflow. The pre-tag probe covers the same failure before any publication.
- Running the probe in dry runs, desktop validation, backfills, or Nightly.
- Product UI, browser tests, and new dependencies.

## Technical approach

### Wave 1: Correct the download

Drop the `-H Accept: application/octet-stream` pair from the artifact archive call.
`gh api` sends its JSON media type and follows the redirect to the archive bytes.
In the test fake, return a rejected command for that header on `/actions/artifacts/<id>/zip`.
Existing history tests then fail before the correction for the production reason.

### Wave 2: Readable failures

Change `gh()` to keep `stderr` from the rejected `execFile` call.
Parse `HTTP (\d{3})` from it; otherwise classify `timeout` or `transport`.
Throw an error with the fixed read name and status.
Map it to `SDK upload history for <version> is unreadable: artifact_download failed with HTTP 415`.
Keep the `upload_history` category and add the unreadable recovery guidance in `sdk-diagnostics.mjs`.

### Wave 3: Pre-tag evidence probe

Extract `downloadArtifactArchive({ id, sizeInBytes, digest, version })` from `artifactRecord`.
It owns the download, size and digest checks, temporary archive write, and entry listing.
`artifactRecord` and the new probe both call it.

Add the `sdk-evidence-preflight` job in `release.yml` with the `npm-auth-preflight` condition.
It writes `probe.json`, uploads `sdk-evidence-probe-<run_id>-<run_attempt>` with `retention-days: 1`, and runs the probe script.
`prepare` needs both preflight jobs and requires each to succeed or be skipped in a permitted mode.

```text
npm-auth-preflight ─┐
                    ├─> prepare ─> builds ─> publish-release ─> ... ─> publish-plugin-sdk
sdk-evidence-preflight ┘
```

### Wave 4: Recovery documentation

In `docs/public/release-process.md`, add the unreadable-history case under "Recover an SDK upload".
State that a helper defect requires a fix on `main` and a backfill, because a rerun reuses the failed workflow revision.
Describe the new early evidence gate beside the npm authentication gate.
Mirror the recovery rule in `.agents/skills/release/SKILL.md`.

## Tests

| Criteria         | Evidence                                                                                                                                                            |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `004.1`, `004.3` | Header-strict fake: retained-intent verification and history resolution download archives without the rejected header.                                              |
| `002.6`          | 415, rate-limited 403/429, ordinary 403, 5xx, timeout, and transport cases retain the read status and get stage-specific guidance; bodies, tokens, and redirect URLs stay out of the message. |
| `005.1`, `005.4` | Probe tests cover success, ID/digest/size mismatch, extra entries, HTTP 415, and identity mismatch; probe names do not match attempt names.                         |
| `005.2`, `005.3` | Workflow contract: probe permissions, mode conditions, uploaded artifact ID/digest/name arguments, `prepare` dependency, and blocked preparation on probe failure. |

All numbers refer to `AC-RELEASE-NPM-PUBLICATION-<number>`.

## Work orders

- [x] [Task 01: Download artifact archives with the default media type](task-01-artifact-download-media-type.md).
- [x] [Task 02: Report unreadable GitHub evidence](task-02-evidence-read-diagnostics.md).
- [x] [Task 03: Probe attempt evidence before Stable preparation](task-03-evidence-preflight.md).
- [x] [Task 04: Document helper-defect recovery](task-04-recovery-docs.md).

Sequential implementation in order. Task 03 depends on tasks 01 and 02. Task 04 depends on task 03.

## Post-merge recovery of v0.106.0

These maintainer steps follow the merged repair. They are not work orders.

1. Dispatch **Release** on `main` with `channel=stable` and `backfill_tag=v0.106.0`.
   Do not rerun run 46874378726; it reuses workflow revision `cb29729` with the defect.
2. For the recorded `v0.106.0` `never_started` result, the backfill reads the intent and authorizes one upload of the signed `0.6.0` archive. Accepted or uncertain results resume observation.
3. Confirm `npm view @kdlbs/plugin-sdk@0.6.0` and that "Verify Stable publication completion" succeeds.
4. Run **Announce Discord release** for `v0.106.0` in preview mode, then `create` after checking the channel.
5. Run **Notify release contributors** for `v0.106.0` if notices are wanted.

## Verification results

Design validation passed on 2026-12-02 before the base advanced:

- `python3 scripts/list-docs.py validate`: 476 decisions and 2179 specifications passed.
- `python3 scripts/lint-spec-files.py --all`: all specification files passed.
- `git diff --check`: passed.

At the planning checkpoint, no production or permanent test file had changed.

Implementation validation passed on 2026-12-02:

- `node --test scripts/release/sdk-*.test.mjs` with Node 24.19.0 and npm 11.21.0: 83 tests passed.
- `node --test scripts/release/sdk-upload-attempts.test.mjs scripts/release/sdk-diagnostics.test.mjs scripts/release/sdk-evidence-probe.test.mjs scripts/release/publish-plugin-sdk.test.mjs`: 98 tests passed.
- `python3 .github/scripts/release-workflow-contract_test.py`: 89 tests passed.
- `python3 .github/scripts/lint-action-pinning_test.py`: 9 tests passed.
- Public docs tests: 63 passed; public docs validation: 56 pages passed.
- `python3 scripts/list-docs.py validate`: 476 decisions and 2181 specifications passed.
- `python3 scripts/lint-spec-files.py --all`: passed.
- Prettier check for changed JavaScript files and `git diff --check`: passed.
- `zizmor` found no new issue in `release.yml`; the full workflow scan reported existing findings in unrelated workflows. `actionlint` was not installed.

Follow-up review corrections passed on 2026-12-02 after fast-forwarding to current `origin/main`:

- HTTP 415 and other permanent 4xx reads direct maintainers to repair and backfill. Rate-limited 429 and confirmed 403 reads direct them to wait and retry.
- A transient read during retained-intent verification directs maintainers to a same-tag backfill. A transient read during history resolution directs them to rerun the failed SDK job.
- Backfill guidance includes `rejected` and `never_started` attempts, plus a missing result artifact with a skipped publish step. Probe read errors identify the evidence probe.
- SDK (83 tests), workflow contract (89 tests), action-pinning (9 tests), public documentation (63 tests and 56 pages), specification (476 decisions and 2181 specifications), Prettier, and diff checks all passed after the corrections.

PR review fixup results on 2026-12-02:

- The diagnostics expose rate-limit classification only for HTTP 429 or HTTP 403 with a confirmed rate-limit message. Other HTTP 403 responses retain permanent helper or permission guidance.
- The upload runner marks unreadable retained-intent checks before npm starts. Diagnostics then require a same-tag backfill because the attempt can be retained as `never_started`.
- The workflow contract test checks the probe's uploaded artifact ID, digest, and name arguments. The root `test-scripts` target runs the probe, attempt, diagnostics, and publisher tests.
- `RUSTUP_TOOLCHAIN=1.90.0 make test-scripts` passed after `pnpm --filter @kandev/desktop build:vite` created the desktop preview assets required by that target.
- `node --test scripts/release/sdk-*.test.mjs` passed with Node 24.19.0 and npm 11.21.0: 87 tests.
- The targeted upload, diagnostics, probe, and publisher suite passed: 103 tests. The release workflow contract passed: 89 tests. Action pinning passed: 9 tests.
- Public documentation tests passed: 63. Public docs validation passed: 56 pages. Specification validation passed: 476 decisions and 2181 specifications. Specification lint passed.
- Prettier checks for the changed JavaScript files and `git diff --check` passed.

## Risks and recovery

- The probe uses real GitHub artifact storage. An outage blocks a normal Stable release before tagging; rerun the failed workflow after service returns.
- The extracted download method must keep every existing size, digest, and entry check for attempt records.
- stderr parsing must not retain response bodies, credentials, or signed redirect URLs in diagnostics.
- A backfill from `main` uses the repaired helpers. Existing failed runs keep their original revision.

## Related records

- [Requirements](../../specs/release/requirements/npm-publication-reliability.md).
- [Design](../../specs/release/system-design/npm-publication-reliability.md#early-attempt-evidence-gate).
- [Upload attempt decision](../../decisions/2026-11-26-sdk-npm-upload-attempts.md).
- [SDK registry resilience](../sdk-registry-resilience/plan.md).
