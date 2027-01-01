---
status: draft
system: platform
created: 2027-01-01
owners:
  - kandev
---

# CI nightly run and coverage requirements

## Overview

Push runs on `main` are cancelled by later merges, and pull requests skip work
their changes cannot affect. Maintainers need one run that always finishes, and
a guard against code that silently drops out of CI.

## Requirements

### REQ-PLATFORM-CI-NIGHTLY-COVERAGE-001: A nightly run of main reports failures

**Intent:** Find and keep visible any failure the pull request runs missed.

#### Acceptance criteria

- **AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.1:** The backend, frontend, E2E and SSO full suites shall run on `main` daily at 05:00 UTC and on request, and a merge shall not cancel them.
- **AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.2:** A failed run shall open an issue, or comment on the one already open, and mention the maintainer. It names the commit and failed suites, and links failed jobs when GitHub can list them. If the issue cannot be written, the reporting job shall fail.
- **AC-PLATFORM-CI-NIGHTLY-COVERAGE-001.3:** A passing run shall comment on an open issue and shall leave it open.

### REQ-PLATFORM-CI-NIGHTLY-COVERAGE-002: Coverage gaps are explicit

**Intent:** Stop a browser project or Postgres test package from going untested unnoticed.

#### Acceptance criteria

- **AC-PLATFORM-CI-NIGHTLY-COVERAGE-002.1:** A pull request shall fail when a Playwright project or a package with Postgres tests is neither run in CI nor excluded with a reason.
- **AC-PLATFORM-CI-NIGHTLY-COVERAGE-002.2:** An exclusion that no longer applies shall fail the same check.

## Out of scope

- Closing the recorded gaps.

## Implementation plans

- [Nightly CI](../../../plans/nightly-ci/plan.md)
