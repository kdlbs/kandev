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
share. A schedule has no before-SHA, so change-scoped formatting, lint and
ratchet steps compare with the first-parent commit from 48 hours earlier.

## Failure issue

`.github/scripts/nightly-report.py` keeps at most one open issue labelled
`nightly-ci`. A person closes it: a later pass can mean a flaky test or a
change that left the 48-hour window. A manually cancelled run reports nothing.

## Coverage check

`.github/scripts/ci-coverage-check.py` runs in the workflow lint job. A
Playwright project must be in the shard planner, be named by a workflow or be
excluded. A Go package whose tests read the Postgres DSN must be in
`POSTGRES_PACKAGES` or be excluded. The check works on whole projects and
packages, not individual specs or tests.
