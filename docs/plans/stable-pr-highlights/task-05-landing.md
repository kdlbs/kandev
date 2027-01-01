---
id: "05-landing"
title: "Expose the full list on kandev.ai"
status: done
wave: 3
depends_on: ["02-stable-index"]
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-005
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-005.1
  - AC-RELEASE-PR-CHANGELOG-005.2
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Expose the full list on kandev.ai

## Summary and scope

In kdlbs/landing consume the shared fixture and render accessible disclosures on the existing timeline. Retain the older format and GitHub fallback. Roll out the reader before the first new release.

## Out of scope

Publishing, changing existing tags, and changing unrelated delivery channels.

## Acceptance

From the landing root configure the named projects and fixture server. Exercise the fourth highlight and fifth category, expand fixes by keyboard and touch, follow a PR link, and verify wrapping, alt text, unsafe URLs and fallback.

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
pnpm exec vitest run lib/github-releases.test.ts
pnpm exec playwright test --config playwright.changelog.config.ts --project=chromium --project=mobile-chrome
```

## Files likely touched

kdlbs/landing adjacent repository, lib/github-releases.ts, lib/github-releases.test.ts, app/changelog/page.tsx, tests/changelog/release.spec.ts

## Dependencies

02-stable-index

## Risks

Separate repository access and deployment are required. The current reader truncates groups.

## Parallelism

Sequential delivery.

## Inputs

[Release design](../../specs/release/system-design/pr-changelog.md), the criteria above and existing release fixtures. Use the snapshot in [the plan](plan.md) for examples.

## Results

[Landing PR 199](https://github.com/kdlbs/landing/pull/199) passed five parser tests, TypeScript and Playwright on desktop and phone with a generated preview and a fixture. Deployment remains separate.
