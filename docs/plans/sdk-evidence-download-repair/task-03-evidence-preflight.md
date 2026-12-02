---
id: "03-evidence-preflight"
title: "Probe attempt evidence before Stable preparation"
status: done
wave: 3
depends_on:
  - "01-artifact-download-media-type"
  - "02-evidence-read-diagnostics"
plan: "plan.md"
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-005
acceptance_criteria:
  - AC-RELEASE-NPM-PUBLICATION-005.1
  - AC-RELEASE-NPM-PUBLICATION-005.2
  - AC-RELEASE-NPM-PUBLICATION-005.3
  - AC-RELEASE-NPM-PUBLICATION-005.4
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
---

# Task 03: Probe Attempt Evidence Before Stable Preparation

## Summary

Run the SDK publisher's artifact list and download path against a fresh probe artifact before `prepare`.
A broken path then fails before any tag or publication.

## In scope

- Extract `downloadArtifactArchive({ id, sizeInBytes, digest, version })` from `artifactRecord`.
  It downloads, checks size and digest, writes the temporary zip, and returns the entry list and archive path.
  `artifactRecord` keeps its trust, expiry, retention, and identity checks and calls the new method.
- Add `scripts/release/sdk-evidence-probe.mjs`.
  Arguments: `--artifact-id`, `--artifact-digest`, `--name`.
  It reuses `SDKUploadAttempts.listArtifacts` and `downloadArtifactArchive`, requires one `probe.json`, and checks `run_id`, `run_attempt`, and `workflow_sha` against the environment.
  It prints one JSON result line and exits nonzero on failure.
- Add `sdk-evidence-preflight` to `.github/workflows/release.yml`:
  - The same `if` as `npm-auth-preflight`.
  - `permissions: contents: read, actions: read`; no environment and no secrets.
  - Pinned checkout at `github.workflow_sha` with `persist-credentials: false`, and pinned Node 24 setup.
  - Write `probe.json`, upload `sdk-evidence-probe-${{ github.run_id }}-${{ github.run_attempt }}` with `retention-days: 1` and `if-no-files-found: error`.
  - Run the probe with the upload step's `artifact-id` and `artifact-digest` outputs and `GH_TOKEN: ${{ github.token }}`.
- Change `prepare` to `needs: [npm-auth-preflight, sdk-evidence-preflight]`.
  Apply the existing success-or-permitted-skip clause to each job.
- Extend `.github/scripts/release-workflow-contract_test.py`.
- Add the probe, SDK attempt, diagnostics, and publisher tests to the root `test-scripts` target.

## Out of scope

- Running the probe in dry runs, desktop validation, backfills, or Nightly.
- Retention or trust checks on the probe.
- A PR-triggered live API workflow.

## Acceptance

1. Normal Stable runs the probe, and `prepare` starts only after it succeeds.
2. A failed probe skips `prepare` and every later build and publication job.
3. Dry run, desktop validation, backfill, and Nightly skip the probe and still reach their existing paths.
4. The probe job has no write permission beyond the artifact upload, no environment, and no secrets.
5. History resolution never reads a probe artifact.
6. The root `test-scripts` target runs the probe, attempt, diagnostics, and publisher test files.

## TDD cases

Start with the workflow contract case `prepare requires the evidence probe for a normal Stable release`.
Observe it fail on the current workflow.
Extend the existing mode-evaluation table to cover both preflight results, including one success with one failure.
Add `sdk-evidence-probe.test.mjs` cases for success, digest mismatch, size mismatch, an extra entry, a wrong run identity, and a 415 download.
Keep existing `sdk-upload-attempts` tests passing to prove the extraction kept attempt-record checks.
Assert `artifactNames()` output never starts with `sdk-evidence-probe-`.

## Verification

Run from the repository root.

```bash
node --test scripts/release/sdk-upload-attempts.test.mjs scripts/release/sdk-evidence-probe.test.mjs scripts/release/publish-plugin-sdk.test.mjs
node --test scripts/release/sdk-*.test.mjs
python3 .github/scripts/release-workflow-contract_test.py
git diff --check
```

Check that the `backend-tests.yml` path filter `scripts/release/sdk-*` covers the new script and test.
Run actionlint if available on `.github/workflows/release.yml`.

## Results

Passed on 2026-12-02: the 87-test SDK suite, the 89-test workflow contract suite, the 9-test action-pinning suite, and the 103-test targeted upload, diagnostics, probe, and publisher suite. The root `test-scripts` target also passed with Rust 1.90 after building the desktop Vite preview assets.

## Files likely touched

- `scripts/release/sdk-upload-attempts.mjs`
- `scripts/release/sdk-evidence-probe.mjs`
- `scripts/release/sdk-evidence-probe.test.mjs`
- `.github/workflows/release.yml`
- `.github/scripts/release-workflow-contract_test.py`

## Dependencies

Tasks 01 and 02. The probe needs the working download and readable errors.

## Risks

- A `prepare` condition change can make a validation mode unreachable. Evaluate every mode in the contract table.
- Pin `actions/upload-artifact` to the SHA already used by the SDK job.

## Parallelism

`sequential`

## Inputs

- [Design: Early attempt-evidence gate](../../specs/release/system-design/npm-publication-reliability.md#early-attempt-evidence-gate).
- [Design: Workflow modes](../../specs/release/system-design/npm-publication-reliability.md#workflow-modes).
- Existing `npm-auth-preflight` job and its contract tests.
