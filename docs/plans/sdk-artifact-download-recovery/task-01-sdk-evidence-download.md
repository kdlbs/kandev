---
id: "01-sdk-evidence-download"
title: "Fix the SDK evidence download"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-004
acceptance_criteria:
  - AC-RELEASE-NPM-PUBLICATION-004.1
  - AC-RELEASE-NPM-PUBLICATION-004.3
  - AC-RELEASE-NPM-PUBLICATION-004.4
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
---

# Task 01. Fix the SDK evidence download

## Summary

Use the GitHub REST API media type for the retained upload intent and result. Verify the request through the existing GitHub CLI fixture.

## In scope

- Extend the existing ZIP endpoint fixture to require the GitHub API Accept header and binary stdout.
- Verify the current intent verification test fails with the old header before changing production code.
- Change the single archive request header in `SDKUploadAttempts.artifactRecord`.

## Acceptance

1. The intent verification test passes with the supported header and binary ZIP processing.
2. The SDK history tests still resolve trusted results and block uploads with missing or conflicting evidence.

## Verification

Run the first command before applying the production fix. Expect the retained intent test to fail at artifact download. Run the full block after the fix.

```bash
node --test scripts/release/sdk-upload-attempts.test.mjs
node --test scripts/release/publish-plugin-sdk.test.mjs
python3 .github/scripts/release-workflow-contract_test.py
git diff --check
```

Use the [release recovery steps](plan.md#release-recovery) for live verification after merge.

## Files likely touched

- `scripts/release/sdk-upload-attempts.mjs`
- `scripts/release/sdk-upload-attempts.test.mjs`

## Dependencies

None for the patch. Recovery depends on the patch reaching `main`.

## Risks

The local fixture verifies the request contract. The protected backfill verifies the live workflow token and npm publisher.

## Parallelism

Sequential.

## Inputs

- [Active requirements](../../specs/release/requirements/npm-publication-reliability.md#req-release-npm-publication-004-recoverable-sdk-upload-attempts)
- [Recovery design](../../specs/release/system-design/npm-publication-reliability.md#recovery-and-verification)
- [Incident evidence](plan.md#incident-evidence)

## Results

- The retained-intent regression failed at artifact download with the old header.
- `node --test scripts/release/sdk-upload-attempts.test.mjs` passed 21 tests.
- `node --test scripts/release/publish-plugin-sdk.test.mjs` passed 50 tests.
- `python3 .github/scripts/release-workflow-contract_test.py` passed 86 tests with GnuPG on PATH.
- `git diff --check` passed.
