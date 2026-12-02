---
id: "01-artifact-download-media-type"
title: "Download artifact archives with the default media type"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-004
acceptance_criteria:
  - AC-RELEASE-NPM-PUBLICATION-004.1
  - AC-RELEASE-NPM-PUBLICATION-004.3
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
---

# Task 01: Download Artifact Archives with the Default Media Type

## Summary

The artifact archive endpoint rejects `Accept: application/octet-stream` with HTTP 415.
Remove the header and make the test fake enforce the real endpoint's media-type contract.

## In scope

- Remove the `-H`, `Accept: application/octet-stream` arguments from the archive call in `SDKUploadAttempts.artifactRecord`.
- In the `sdk-upload-attempts.test.mjs` fake, reject a `gh` call to `/actions/artifacts/<id>/zip` that carries that header.
  Reject it the way `execFile` does: throw an error with `stderr` containing the real 415 message.

## Out of scope

- Release-asset downloads in `sdk-assets.mjs`.
- Error formatting (task 02) and method extraction (task 03).

## Acceptance

1. Retained-intent verification and history resolution download archives through the default `gh api` media type.
2. The fake fails every archive download that sends `Accept: application/octet-stream`.

## TDD cases

Change the fake first.
Run `retains a bounded intent and verifies its exact artifact ID, digest, and retention`.
Observe `artifact archive could not be downloaded` before the production change.
Remove the header and observe the suite pass.
No new test is needed: every history test that reads an archive now guards the contract.

## Verification

Run from the repository root.

```bash
node --test scripts/release/sdk-upload-attempts.test.mjs scripts/release/publish-plugin-sdk.test.mjs
git diff --check
```

## Files likely touched

- `scripts/release/sdk-upload-attempts.mjs`
- `scripts/release/sdk-upload-attempts.test.mjs`

## Dependencies

None.

## Risks

- A fake that rejects every header would hide a future legitimate header. Reject only the incompatible media type on this endpoint.

## Parallelism

`sequential`

## Inputs

- [Evidence](plan.md#evidence-and-root-cause).
- [Design: Trust and retention](../../specs/release/system-design/npm-publication-reliability.md#trust-and-retention).
