---
id: "02-publication"
specification_version: 1
title: "Publish the verified image repair"
status: done
wave: 2
depends_on:
  - "01-tool-images"
plan: "plan.md"
requirements:
  - REQ-TASKS-TOOL-IMAGES-001
acceptance_criteria:
  - AC-TASKS-TOOL-IMAGES-001.1
system_design:
  - ../../specs/tasks/system-design/tool-result-images.md
---

# Task 02: Publish the verified image repair

## Summary

Publish the user-authorized PR and its release highlight after Task 01 passes.
The highlight path becomes known only after GitHub assigns the PR number.

## In scope

PR 6321, its release note, existing verified screenshots and task association.

## Out of scope

New product behavior, merge, CI approval and independent review.

## Scenarios

```json
{
  "version": 1,
  "inputs": [".changelog/pr-6321.json"],
  "scenarios": [{
    "id": "publication",
    "ac": ["AC-TASKS-TOOL-IMAGES-001.1"],
    "owner": "02-publication",
    "setup": "Implemented image repair published as PR 6321",
    "action": "Validate the PR-specific release note against the exact base and read back PR identity and screenshot embeds",
    "expected": "Valid note, open ready PR on the intended branch, six accessible HTTPS screenshot embeds and recorded task association",
    "check": "Release-note validator, GitHub API readback and anonymous image requests",
    "surfaces": [],
    "cadence": "focused"
  }]
}
```

## Verification

```bash
node scripts/release/pr-changelog.mjs validate 6321 479299fbc793ad4188691ad304f2f09b75e27bdd HEAD
gh pr view 6321 --json url,state,isDraft,headRefName,baseRefName,headRefOid
```
Read the open PR's head/base, draft state and body. Confirm the six captured
screenshots remain anonymously accessible after deleting the upload comment.
Register the confirmed PR URL using the observation-only Kandev association.
Product and visual proof remain owned by Task 01; this order adds no UI.

## Results

Published and validated. Hosted CI and independent review remain pending.

```json
[
  {
    "id": "publication",
    "attempt": 1,
    "revision": "1969294d22c46e2924b5cd5daf1b72e848c38e6e+dirty",
    "digest": "e8d5959ff78c314e255f662e306f6420af69ef0d0d1ac6b7e900d5d45093330b",
    "observed": "PR 6321 is open and ready on the intended branch; release note validates against the exact base, six HTTPS image embeds load anonymously and Kandev confirmed its task association.",
    "evidence": [
      ".tmp/tool-images-proof/publication.json"
    ],
    "sha256": {
      ".tmp/tool-images-proof/publication.json": "7474bac50b940ade0250fe9f9968173819e026aa2cbe0a974ed6d1da46cd798d"
    },
    "verdict": "pass"
  },
  {
    "id": "publication",
    "attempt": 2,
    "revision": "1969294d22c46e2924b5cd5daf1b72e848c38e6e+dirty",
    "digest": "68d12174e3fbbff90d1e3c52be9075cee592abb8d6e33f7eba56371c31432e5f",
    "observed": "PR 6321 is open and ready on the intended branch; release note validates against the exact base, six HTTPS image embeds load anonymously and Kandev confirmed its task association.",
    "evidence": [
      ".tmp/tool-images-proof/publication.json"
    ],
    "sha256": {
      ".tmp/tool-images-proof/publication.json": "7474bac50b940ade0250fe9f9968173819e026aa2cbe0a974ed6d1da46cd798d"
    },
    "verdict": "pass",
    "resolution": "Record executable validation commands in the publication work order and rerun the release-note validator."
  },
  {
    "id": "publication",
    "attempt": 3,
    "revision": "a55221440fadf797125bbd004c0bf523372640b8+dirty",
    "digest": "25cdd8b836a34a7eb42908743474bc596338c75cd59c82ff39f68421928414b1",
    "observed": "PR remains open on the intended branch; all six replacement screenshot embeds load anonymously and the release note still validates.",
    "evidence": [
      ".tmp/tool-images-proof/publication-4.json"
    ],
    "sha256": {
      ".tmp/tool-images-proof/publication-4.json": "64d895fe37eae1c170fb5cdce436882d7c72d1220ff3b0f44e5dba7136277d1c"
    },
    "verdict": "pass",
    "resolution": "Refresh publication evidence after the committed image receipt repair; replace all affected screenshots and verify their anonymous access."
  }
]
```
