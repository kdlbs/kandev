---
status: draft
system: release
created: 2026-12-04
owners:
  - kandev
---

# User-facing changelog requirements

### REQ-RELEASE-PR-CHANGELOG-001: Commit optional user-facing entries

- **AC-RELEASE-PR-CHANGELOG-001.1:** A GitHub PR can commit one short entry explaining what users can do or should know. Optional media has alternative text.
- **AC-RELEASE-PR-CHANGELOG-001.2:** The entry identifies its PR in the base repository. Personal branch authority and stale-head protection apply. Failed and uncertain writes preserve the draft.
- **AC-RELEASE-PR-CHANGELOG-001.3:** A PR without an entry passes validation. A malformed entry or an entry for another PR fails validation. The editor has one entry and optional media. An author can mark the entry Warning or Breaking change. Published views show a yellow Warning label or a stronger Breaking change label beside the entry text.

### REQ-RELEASE-PR-CHANGELOG-002: Browse host and plugin changes

- **AC-RELEASE-PR-CHANGELOG-002.1:** The desktop and phone changelog combines host changes and installed plugin changes. Users can filter by installed plugin.
- **AC-RELEASE-PR-CHANGELOG-002.2:** What's New groups Kandev entries by release when several releases are new to the user. It shows recent installed plugin entries below the Kandev releases, with installed and available versions. Users can select a single Kandev release and view its commits, including for a commit-only release.
- **AC-RELEASE-PR-CHANGELOG-002.3:** Entries remain discoverable after an update. Older releases without entries remain usable.

### REQ-RELEASE-PR-CHANGELOG-003: Publish entries with the shipped release

- **AC-RELEASE-PR-CHANGELOG-003.1:** Stable and plugin releases collect authored entries from the shipped Git range. They omit PRs without an entry and attach release links.
- **AC-RELEASE-PR-CHANGELOG-003.2:** Stable preserves previous sections and signed-tag publication. A dedicated plugin repository publishes independently versioned notes bound to its plugin ID and repository.
- **AC-RELEASE-PR-CHANGELOG-003.3:** Stable guards the exact source before tagging. Invalid entries fail composition. Optional plugin metadata cannot prevent installation from a valid package.
