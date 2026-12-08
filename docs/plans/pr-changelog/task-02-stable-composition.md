---
id: "02-stable-composition"
title: "Compose PR notes into Stable releases"
status: done
wave: 2
depends_on:
  - "01-pr-note-capture"
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-003
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-003.1
  - AC-RELEASE-PR-CHANGELOG-003.2
  - AC-RELEASE-PR-CHANGELOG-003.3
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Publish and browse user-facing entries

Compose Stable and independent plugin releases. Verify signed output, plugin identity, and timeline filtering before and after a plugin update.

Check distinct Warning and Breaking change labels. Verify the commit view for the selected release, including a commit-only release.


## Results

The Stable and dedicated-plugin fixture composers passed. The signed-tag
fixture matches the authored section in the application and verifies that
the separate commit view retains commit-only changes. Registry fixtures
reject mismatched plugin IDs, repositories, versions, and release links.

Desktop and phone tests filter the timeline and install a fixture package
upgrade. The plugin notes show installed v1.0.0 and available v1.1.0 before
the upgrade. They remain visible as installed v1.1.0 afterward. The desktop
fixture verifies What's New and the commit view for an older host release.
GitHub writes and marketplace responses use local stubs. The package
installation uses the normal Kandev API.
