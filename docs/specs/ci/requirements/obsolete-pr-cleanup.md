---
status: active
system: ci
created: 2026-12-27
owners:
  - kandev
---

# Obsolete PR verification cleanup requirements

## Overview

Obsolete PR verification occupies the same 60 hosted slots needed for
current work. CI owns the GitHub Actions cleanup policy and operational
evidence. This capability elaborates
[AC-CI-VERIFY-006.2](review-first-verification.md#req-ci-verify-006-queue-cleanup-without-lost-verification).
The shared review-first contract owns admission, required checks and merge
evidence.

## Requirements

### REQ-CI-PR-CLEANUP-001: Verified retirement of obsolete PR work

- **AC-CI-PR-CLEANUP-001.1:** Observation shall report attributable active
  runs on closed or merged PRs and superseded source heads with read-only
  authority. Reports shall distinguish identity matches, candidates and
  executed cancellations. Estimates shall exclude completed and already
  spent work and distinguish runner occupancy, queued jobs and cleanup cost.
- **AC-CI-PR-CLEANUP-001.2:** When a maintainer explicitly authorizes
  merged-PR cleanup, it shall cancel only uniquely attributable active
  attempts of explicitly allowed native PR verification workflows. Direct
  Backend and E2E verification from forks can qualify. An absent direct
  association can qualify only with independent, matching PR, commit and
  repository evidence. The exact run, attempt, workflow, event, source,
  base and merged PR shall still match at the final check. Incomplete
  proof, an open association, a newer attempt or unverified resource
  cleanup leaves the run untouched.
- **AC-CI-PR-CLEANUP-001.3:** Expanded cleanup shall default to disabled
  and allow independent rollback. Its audit shall distinguish requests,
  conflicts, unknown outcomes and confirmed cancellations of the intended
  attempt. A suspected false cancellation shall stop the expansion and have a
  recovery path using the existing current-revision checks and gate.
- **AC-CI-PR-CLEANUP-001.4:** Keep existing synchronize cancellation for
  obsolete Full CI and the persistent `run-full-ci` starter available.
  Draft checks, required coverage, current candidates, main, merge groups,
  manual work, gates, reviews, releases and resource teardown shall retain
  their policy.

## Out of scope for the first write scope

Writes for closed-unmerged PRs, superseded direct runs, unrelated workflows
or historical sweeps. These can remain visible under observation. Growing
write scope, changing capacity, suite selection, verdicts, reuse of quick
evidence, completion coalescing, preview lifecycle changes and automatic
verification retries require separate decisions.
