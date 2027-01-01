---
id: "04-discord"
title: "Keep Discord concise and counts complete"
status: done
wave: 3
depends_on: ["02-stable-index"]
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-005
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-005.3
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Keep Discord concise and counts complete

## Summary and scope

Read signed PR totals separately from commit samples. Retain the existing fallback, exact link and attribution. Test using the same tagged fixture as GitHub.

## Out of scope

Publishing, changing existing tags, and changing unrelated delivery channels.

## Acceptance

Render a preview without a webhook. Assert 43 PRs for the snapshot, separate samples, no repeated totals, no mentions and at most 2,500 units. Cover old tags, missing notes, corrupt metadata and oversized entries.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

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

## Verification

```bash
python3 .github/scripts/discord-release-content_test.py
python3 .github/scripts/announce-discord-release_test.py
```

## Files likely touched

.github/scripts/announce-discord-release{,_test}.py, .github/scripts/discord-release-content{,_test}.py, docs/specs/release/system-design/discord-announcements.md

## Dependencies

02-stable-index

## Risks

Counting authored entries as additional merges inflates totals.

## Parallelism

Sequential delivery.

## Inputs

[Release design](../../specs/release/system-design/pr-changelog.md), the criteria above and existing release fixtures. Use the snapshot in [the plan](plan.md) for examples.

## Results

Discord formatter and delivery tests passed. The local payload with sample credit names counted 43 changes and displayed three of 11 notes. No message was sent.
