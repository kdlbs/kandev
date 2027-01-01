---
id: "02-stable-index"
title: "Build the complete Stable PR index"
status: done
wave: 2
depends_on: ["01-agent-notes"]
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-005
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-005.1
  - AC-RELEASE-PR-CHANGELOG-005.2
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Build the complete Stable PR index

## Summary and scope

Collect the unfiltered first-parent PR list, persist it separately and render it only for public output. Share the tagged and preview renderer. Isolate notification links and strip metadata from the in-app reader. Supply a fixture for downstream consumers.

## Out of scope

Publishing, changing existing tags, and changing unrelated delivery channels.

## Acceptance

Compare dry-run Markdown to the signed-section path for mixed and missing notes. Check nested issue references, maintenance PRs, escaped titles, reversions, duplicate identities, body limits, and unchanged legacy and plugin output.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-01 GitHub and kandev.ai release detail

For AC-RELEASE-PR-CHANGELOG-005.1 and 005.2. The current snapshot produces an empty GitHub body and a website link fallback. Proposed excerpt with Bug Fixes opened and other categories closed:

```text
Kandev v0.109.0
Highlights
  Features
    Find a file by name in the Changes panel. #5836
    Use your saved views on mobile. #4841
  Bug Fixes
    Opening a task takes you to its newest live session. #5832
All merged PRs (43)
  > Features (12)
  v Bug Fixes (28)
      Restore configuration chat attachments #5881
      Show failed and running checks together #5818
      ...
  > Performance (1)
  > Documentation (1)
  > Other changes (1)
```

All categories start closed. Every entry links to its PR. Omit Highlights when empty. Keep the GitHub release link on the website even if parsing fails. Use the existing landing timeline with date beside the release on desktop. On phones place date above the heading, use full-width disclosure targets and wrap titles with links in the page scroll. No hover or horizontal scrolling. Native GitHub layout follows its host. Check opening and closing groups by keyboard and touch. Counts and wording illustrate the pinned snapshot.

## Verification

```bash
node --test scripts/release/pr-changelog.test.mjs scripts/release/pr-changelog-consumers.test.mjs
python3 .github/scripts/notify-release-contributors_test.py
node --test plugin-registry/plugin-changelog.test.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

scripts/release/pr-changelog{,.test,-consumers.test}.mjs, apps/web/scripts/changelog-section.mjs, .github/scripts/notify-release-contributors{,_test}.py, .github/workflows/release.yml

## Dependencies

01-agent-notes

## Risks

Markdown inside details needs blank lines. New links could expand contributor notifications.

## Parallelism

Sequential delivery.

## Inputs

[Release design](../../specs/release/system-design/pr-changelog.md), the criteria above and existing release fixtures. Use the snapshot in [the plan](plan.md) for examples.

## Results

- `node --test scripts/release/pr-changelog.test.mjs scripts/release/pr-changelog-consumers.test.mjs` passed all 8 cases including the signed fixture and app generators.
- `python3 .github/scripts/notify-release-contributors_test.py` passed all 24 cases.
- `node --test plugin-registry/plugin-changelog.test.mjs` passed the plugin compatibility case.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed without whitespace errors.
