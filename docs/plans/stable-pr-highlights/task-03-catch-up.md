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

Simulate the squash locally because fragment ownership depends on the final
PR suffix. Use git-cliff 2.13.1 on PATH. The offline check used a wrapper
that passes `--offline` to git-cliff and skips live contributor lookups.

```bash
node --test scripts/release/pr-changelog.test.mjs
python3 .github/scripts/release-workflow-contract_test.py
source_sha=$(git commit-tree "$(git rev-parse 645158bf13cb^{tree})" -p 0e1d832901d5 -m 'feat(release): pair curated highlights with a complete categorized PR list (#5887)')
node scripts/release/pr-changelog.mjs compose v0.109.0 v0.108.0 "$source_sha" > /tmp/kandev-stable-preview.md
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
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

- `node --test scripts/release/pr-changelog.test.mjs` passed all 7 cases, including source binding, conflicts, duplicates, reverts and later releases.
- `python3 .github/scripts/release-workflow-contract_test.py` passed all 94 cases.
- The `git commit-tree` and `node scripts/release/pr-changelog.mjs compose` commands above passed for the simulated squash. The preview contained 11 recovered highlights plus the new note for PR 5887 and indexed all 44 PRs. No tag was created.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed without whitespace errors.
