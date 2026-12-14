---
id: "03-catch-up"
title: "Recover summaries for the open Stable range"
status: done
wave: 3
depends_on: ["02-stable-index"]
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-004
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-004.2
  - AC-RELEASE-PR-CHANGELOG-004.3
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Recover summaries for the open Stable range

## Summary and scope

Review merged changes and write a specific summary for each standout PR. Add the source-bound file and checks together. Include routine changes only in the complete index. Document refresh and normal Stable steps with the docs-maintainer skill.

## Out of scope

Publishing, changing existing tags, and changing unrelated delivery channels.

## Acceptance

Verify all 43 original identities plus subsequent merges against the refreshed source. Test missing, duplicate, foreign, reverted and real-entry conflicts and a later baseline. Run the composition command on the integrated candidate with git-cliff 2.13.1.

## Verification

```bash
node --test scripts/release/pr-changelog.test.mjs
python3 .github/scripts/release-workflow-contract_test.py
node scripts/release/pr-changelog.mjs compose v0.109.0 v0.108.0 HEAD > /tmp/kandev-stable-preview.md
```

## Files likely touched

scripts/release/notes/v0.108.0.json, scripts/release/pr-changelog{,-git,-format,.test}.mjs, .github/workflows/release.yml, docs/public/release-process.md

## Dependencies

02-stable-index

## Risks

Review late merges in the dry run for additional standout changes.

## Parallelism

Sequential delivery.

## Inputs

[Release design](../../specs/release/system-design/pr-changelog.md), the criteria above and existing release fixtures. Use the snapshot in [the plan](plan.md) for examples.

## Results

The offline git-cliff 2.13.1 preview recovered 11 selected notes. Fixture tests verified source binding, conflicts, duplicates, reverts and later releases.
