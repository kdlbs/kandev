---
created: 2026-12-14
status: implemented
requirements:
  - REQ-RELEASE-PR-CHANGELOG-004
  - REQ-RELEASE-PR-CHANGELOG-005
system_design:
  - ../../specs/release/system-design/pr-changelog.md
legacy_specs: []
---

# Stable PR highlights and complete release lists

## Overview and scope

Evaluate every agent PR for a curated highlight, recover the open release and make every merged PR discoverable. Keep historical tags, plugin releases, human opt-in, Nightly and webhook delivery unchanged. No publishing during implementation checks.

## Technical approach

At 0e1d832901d5, all 43 first-parent commits after v0.108.0 have distinct terminal PR numbers and none added fragments. The default minor bump is illustrative. Refresh against main before release. Do not use backfill_tag.

Start with the PR skill so this change documents itself. Extend compose and publishedSection in scripts/release/pr-changelog.mjs with a signed index before filtering. Keep the existing encoded commits for consumers. Load reviewed v2 entries only for the open baseline. Use the same rendered fixture for Discord and kdlbs/landing. Deploy the website reader before publication. See the [design](../../specs/release/system-design/pr-changelog.md) for contracts.

## ASCII UI preview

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

### UI-02 Discord announcement

For AC-RELEASE-PR-CHANGELOG-005.3. One scrolling message on desktop and phone, with wrapping text and linked contributor credits. Excerpt:

```text
Kandev v0.109.0
43 merged PRs | 12 features | 28 fixes | 1 performance
1 documentation | 1 other
[View full release on GitHub]
User-facing notes
  Find a file by name in the Changes panel. #5836
Commits / Fixes
  Show failed and running checks together #5818
```

The existing no-notes message and commit samples remain available. Verify counts and complete links in the payload preview.

## Work orders

- [x] [Evaluate every PR for a highlight](task-01-agent-notes.md)
- [x] [Build the complete Stable PR index](task-02-stable-index.md)
- [x] [Recover summaries for the open Stable range](task-03-catch-up.md)
- [x] [Keep Discord concise and counts complete](task-04-discord.md)
- [x] [Expose the full list on kandev.ai](task-05-landing.md)

## Tests and E2E tests

- AC-RELEASE-PR-CHANGELOG-004.1 in task 01, proposed case "Evaluate every PR for a highlight". Verify optional notes, PR ownership and immutable entries in the validator. Review the agent instructions for preserving human edits and reporting blocked writes.
- AC-RELEASE-PR-CHANGELOG-005.1, AC-RELEASE-PR-CHANGELOG-005.2 in task 02, proposed case "Build the complete Stable PR index". Compare dry-run Markdown to the signed-section path for mixed and missing notes. Check nested issue references, maintenance PRs, escaped titles, reversions, duplicate identities, body limits, and unchanged legacy and plugin output.
- AC-RELEASE-PR-CHANGELOG-004.2, AC-RELEASE-PR-CHANGELOG-004.3 in task 03, proposed case "Recover summaries for the open Stable range". Verify all 43 original identities plus subsequent merges against the refreshed source. Test missing, duplicate, foreign, reverted and real-entry conflicts and a later baseline. Run the composition command on the integrated candidate with git-cliff 2.13.1.
- AC-RELEASE-PR-CHANGELOG-005.3 in task 04, proposed case "Keep Discord concise and counts complete". Render a preview without a webhook. Assert 43 PRs for the snapshot, separate samples, no repeated totals, no mentions and at most 2,500 units. Cover old tags, missing notes, corrupt metadata and oversized entries.
- AC-RELEASE-PR-CHANGELOG-005.1, AC-RELEASE-PR-CHANGELOG-005.2 in task 05, proposed case "Expose the full list on kandev.ai". From the landing root configure the named projects and fixture server. Exercise the fourth highlight and fifth category, expand fixes by keyboard and touch, follow a PR link, and verify wrapping, alt text, unsafe URLs and fallback.

Use tests/changelog/release.spec.ts in landing for UI-01 on chromium and mobile-chrome. Compare the workflow preview and tagged output with an isolated Git fixture. Verify UI-02 with the Discord preview payload. No live posting.

## Verification results

Focused release checks and the landing preview passed. See the work orders for results.

## Risks

The published body must fit GitHub limits. The landing reader lives in a separate repository. Review the full list by running Stable with dry_run enabled, then compare the candidate SHA before any real release.
