---
id: "02-stable-composition"
title: "Compose PR notes into Stable releases"
status: done
wave: 2
depends_on:
  - "01-pr-note-capture"
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-002
  - REQ-RELEASE-PR-CHANGELOG-003
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-002.6
  - AC-RELEASE-PR-CHANGELOG-003.1
  - AC-RELEASE-PR-CHANGELOG-003.2
  - AC-RELEASE-PR-CHANGELOG-003.3
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Publish and browse user-facing entries

Compose Stable and independent plugin releases. Verify signed output, plugin identity, and timeline filtering before and after a plugin update.

Check the yellow Warning and subdued Breaking change labels beside their
entries. Verify that What's New groups only the three unseen Kandev releases
after a three-release update and keeps plugin highlights below them. Select an
older commit-only release and verify that View commits reveals its commits.
Return to the group, close the dialog, and reopen it to see the current release.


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

Release fixture tests cover full reverts of published changes and reverts
that restore an entry before publication. Browser fixtures check that plugin
entries link to both the published release and the originating pull request.

In-app release fixtures check that known authors, including maintainers,
have GitHub profile links and that entries keep their PR links. Generating
in-app notes from the published v0.109.0 section linked all 12 authors and
removed the repeated release links.

Review fixtures cover titles with several PR links, legacy release tags,
bot links, and different PR and commit authors. The release composer checks
the squash SHA before assigning credit. The in-app commit list uses the
last PR link to look up that credit.

From the repository root, run `node --test scripts/release/pr-changelog.test.mjs
scripts/release/user-changelog.test.mjs scripts/release/pr-changelog-consumers.test.mjs
plugin-registry/*.test.mjs` with `git-cliff` and `gpg` on `PATH`. The release
contract uses `python3 .github/scripts/release-workflow-contract_test.py`.
The specification and diff checks use `python3 scripts/lint-spec-files.py --all`
and `git diff --check`.
