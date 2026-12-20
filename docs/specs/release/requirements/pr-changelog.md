---
status: active
system: release
created: 2026-12-04
owners:
  - kandev
---

# User-facing changelog requirements

Readers need both a short explanation of each change and a complete record of merged work. A highlight is the authored explanation. The PR index lists every shipped merge, including work without a highlight.

### REQ-RELEASE-PR-CHANGELOG-001: Commit optional user-facing entries

- **AC-RELEASE-PR-CHANGELOG-001.1:** A GitHub PR can commit one short entry explaining what users can do or should know. Optional media has alternative text.
- **AC-RELEASE-PR-CHANGELOG-001.2:** The entry identifies its PR in the base repository. Personal branch authority and stale-head protection apply. Failed and uncertain writes preserve the draft.
- **AC-RELEASE-PR-CHANGELOG-001.3:** A PR without an entry passes validation. A malformed entry or an entry for another PR fails validation. The editor has one entry and optional media. An author can mark the entry Warning or Breaking change. Published views show a yellow Warning label or a stronger Breaking change label beside the entry text.

### REQ-RELEASE-PR-CHANGELOG-002: Browse host and plugin changes

- **AC-RELEASE-PR-CHANGELOG-002.1:** The desktop and phone changelog combines host changes and installed plugin changes. Users can filter by installed plugin.
- **AC-RELEASE-PR-CHANGELOG-002.2:** What's New groups Kandev entries by release when several releases are new to the user. It shows recent installed plugin entries below the Kandev releases, with installed and available versions. Users can select a single Kandev release and view its commits, including for a commit-only release.
- **AC-RELEASE-PR-CHANGELOG-002.3:** Entries remain discoverable after an update. Older releases without entries remain usable.
- **AC-RELEASE-PR-CHANGELOG-002.4:** When multiple versions are available, one selector stays in the What's New header as notes scroll. It shows the new release count for the group or the selected version. The menu marks the current choice and separates the group from individual versions. Keyboard users can select or dismiss and return focus to the selector.
- **AC-RELEASE-PR-CHANGELOG-002.5:** The selector sits between the title and close action on desktop and fills a separate header row on phones. Its inset chevron stays clear of the label and border. Touch targets remain at least 44 px high and long labels leave the close action reachable.
- **AC-RELEASE-PR-CHANGELOG-002.6:** Kandev release entries link each known author to their GitHub profile, including maintainers. The release heading links to GitHub. Each entry keeps its PR link without repeating the release link.

### REQ-RELEASE-PR-CHANGELOG-003: Publish entries with the shipped release

- **AC-RELEASE-PR-CHANGELOG-003.1:** Stable and plugin releases collect authored entries from the shipped Git range. Highlights omit PRs without an entry and attach release links.
- **AC-RELEASE-PR-CHANGELOG-003.2:** Stable preserves previous sections and signed-tag publication. A dedicated plugin repository publishes independently versioned notes bound to its plugin ID and repository.
- **AC-RELEASE-PR-CHANGELOG-003.3:** Stable guards the exact source before tagging. Invalid entries fail composition. Optional plugin metadata cannot prevent installation from a valid package.

### REQ-RELEASE-PR-CHANGELOG-004: Agent authoring and catch-up

- **AC-RELEASE-PR-CHANGELOG-004.1:** Agents shall evaluate every Kandev PR and commit and validate one tailored note for standout features, important fixes, noticeable performance improvements and all breaking changes once the PR number exists. Routine changes need no note. Updates preserve human edits and optional media. An agent unable to write shall report the missing entry. Human PRs without entries remain valid.
- **AC-RELEASE-PR-CHANGELOG-004.2:** The next normal Stable release after v0.108.0 shall support reviewed summaries for selected standout PRs in its range. Maintainers can preview the full list, including later merges, and correct it before tagging without rewriting history or changing existing releases.
- **AC-RELEASE-PR-CHANGELOG-004.3:** Catch-up entries shall retain original PR identity, attribution and category, never displace authored entries, and never leak into a later release. Invalid or ambiguous associations shall fail before publication.

### REQ-RELEASE-PR-CHANGELOG-005: Highlights and complete PR browsing

- **AC-RELEASE-PR-CHANGELOG-005.1:** GitHub and kandev.ai shall show every tailored highlight once with its PR link, severity and supplied accessible media. Below them, independently expandable categories shall show counts and every matching PR title and link, including PRs without notes. Empty categories are absent. An empty highlights section shall never hide available PRs.
- **AC-RELEASE-PR-CHANGELOG-005.2:** Each merged PR in the Stable range shall count once, including maintenance work. Related issue references shall not count. Dry-run and published output shall agree for the same source. The website shall support keyboard and phone use and preserve older release navigation.
- **AC-RELEASE-PR-CHANGELOG-005.3:** Discord shall sample tailored highlights and separate commit highlights within its existing single-message limit, link the exact release for all entries and show complete counts without counting a highlight twice. Existing notification eligibility, attribution, recovery and in-app commit browsing shall remain intact.

## Exclusions

No changes to Nightly, plugin publishing, historical tags, mandatory checks for human authors or Discord delivery frequency.
