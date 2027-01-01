---
status: draft
system: platform
created: 2027-01-01
owners:
  - kandev
requirements:
  - REQ-PLATFORM-CI-NIGHTLY-COVERAGE-001
  - REQ-PLATFORM-CI-NIGHTLY-COVERAGE-002
---

# CI nightly run and coverage system design

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-CI-NIGHTLY-COVERAGE-001 | Nightly run, Failure issue |
| REQ-PLATFORM-CI-NIGHTLY-COVERAGE-002 | Coverage check |

## Nightly run

`.github/workflows/nightly-ci.yml` calls the four reusable workflows with
`full_suite: true`, which gives them concurrency groups that push runs do not
share. Scheduled and manual runs have no before-SHA, so change-scoped
formatting, lint and ratchet steps compare a branch with its fork point, and
`main` with the first-parent commit from 48 hours earlier.

## Failure issue

`.github/scripts/nightly-report.py` opens an issue labelled `nightly-ci` only
when none is open. Each failure mentions the login in `NIGHTLY_MENTION`. A
person closes the issue: a later pass can mean a flaky test or a
change that left the 48-hour window. A manually cancelled run reports nothing.

## Coverage check

`.github/scripts/ci-coverage-check.py` runs in the workflow lint job. A
Playwright project must be in both the shard planner and test discovery, be
named by a workflow or be excluded with a reason. A Go package whose tests read the Postgres DSN must be in
`POSTGRES_PACKAGES` or be excluded. The check works on whole projects and
packages, not individual specs or tests.
