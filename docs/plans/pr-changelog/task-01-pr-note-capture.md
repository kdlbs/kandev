---
id: "01-pr-note-capture"
title: "Capture and review notes on the PR branch"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-001
  - REQ-RELEASE-PR-CHANGELOG-002
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-001.1
  - AC-RELEASE-PR-CHANGELOG-001.2
  - AC-RELEASE-PR-CHANGELOG-001.3
  - AC-RELEASE-PR-CHANGELOG-002.1
  - AC-RELEASE-PR-CHANGELOG-002.2
  - AC-RELEASE-PR-CHANGELOG-002.3
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Commit an optional user-facing entry

Replace per-file fields with a summary and optional media. Retain the PR identity and branch protections. Verify Go, format, and browser authoring fixtures.

Check both optional categories in the shared validation fixtures.


## Results

The Go, web, and format tests passed. Desktop and phone fixtures save a
Breaking change entry with optional media through the Kandev API. The
fixture GitHub provider commits the entry with the expected head. The
browser reopens it and the fixture Stable release carries its release link.
The validation fixtures cover omitted entries, wrong PR ownership, invalid
categories, and stale or uncertain writes.

Run the backend tests from `apps/backend` with `go test ./internal/github
-run PRChangelog`. Run the shared format checks from the repository root with
`node --test scripts/release/pr-changelog-validation.test.mjs`. The desktop
and phone `pr-changelog` Playwright specs use the managed `pnpm e2e:run` runner
from `apps/web`.
