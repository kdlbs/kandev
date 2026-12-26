---
status: draft
system: ci
created: 2026-12-23
owners:
  - kandev
---

# Review-first verification requirements

## Overview

Contributors need early feedback without running the full matrix for every
review correction. CI owns admission, the evidence required to merge and the
feedback used to assess this policy. A candidate is one PR source repository
and head revision against one base revision, represented by the revision
actually tested. A full set covers every applicable suite for that candidate,
not every possible platform on unrelated changes.

## Requirements

### REQ-CI-VERIFY-001: Review before broad execution

#### Acceptance criteria

- **AC-CI-VERIFY-001.1:** Opening, reopening or updating a PR shall retain eligible AI review, documentation, architecture, formatting, lint, type and focused unit feedback without starting broad matrices. A fresh authorized `run-full-ci` label addition shall start applicable backend, frontend, integration and E2E verification. Main and merge groups shall verify automatically.
- **AC-CI-VERIFY-001.2:** Contributors shall see how to request a run and distinguish awaiting request, approval hold, running, failure and success. Unauthorized, duplicate, unrelated or stale requests shall not start another matrix. Fork approval shall remain separate.
- **AC-CI-VERIFY-001.3:** Feature delivery shall collect independent and available external review and quick feedback, batch accepted fixes, confirm the reviewed revision and request full verification before waiting for it. Later corrections shall require renewed review and fresh evidence.

### REQ-CI-VERIFY-002: Merge eligibility

#### Acceptance criteria

- **AC-CI-VERIFY-002.1:** Full CI Gate shall block merge until the current candidate has successful required checks and complete applicable full evidence. Missing, stale, cancelled, ambiguous, held or failed evidence shall never authorize merge. A synthetic merge result shall require its own proof. If the base advances while the PR source head stays the same, the previous quick checks do not cover the new tested revision; recovery shall update the PR branch, wait for all six quick checks on the refreshed candidate, then request full verification. Changes to review eligibility for modified verification definitions shall trigger same-head re-evaluation; prior success shall not survive a dismissal or active changes-requested review.
- **AC-CI-VERIFY-002.2:** For an unchanged candidate, recovery shall target failed jobs and necessary dependents, retain valid successful evidence and expose exhausted retries. A new revision shall not inherit any prior pass.

### REQ-CI-VERIFY-003: Independent PR feedback

#### Acceptance criteria

- **AC-CI-VERIFY-003.1:** Unrelated PR documentation checks shall progress independently without losing exception changes or publishing obsolete member or group verdicts. Irrelevant metadata shall not occupy the shared publication queue.
- **AC-CI-VERIFY-003.2:** A confirmed superseded fork review shall end without presenting an error or posting obsolete findings. Eligible current work shall have a recovery path without relaxing approval or duplicating an admitted review. Unexplained input failures shall remain visible.

### REQ-CI-VERIFY-004: Reliability and capacity decisions

#### Acceptance criteria

- **AC-CI-VERIFY-004.2:** The five recurring browser cases shall retain their assertions and pass targeted repeated first attempts. Retry changes shall be justified by attempt history and shall not silently weaken the existing verification contract.
- **AC-CI-VERIFY-004.3:** The release rollback, SSO upgrade and backend failure signatures shall each have a reproducible disposition. Missing prerequisites shall be explicit failures; repaired paths shall demonstrate the original behavior, not just a successful setup.
- **AC-CI-VERIFY-004.4:** Runner allocation changes shall require comparable loaded measurements, unchanged selected coverage and preserved trust boundaries. Inconclusive or worse results shall retain the existing allocation.

## Out of scope

No timer, automatic merging, blanket fork approvals, paid capacity expansion,
weaker assertions, new Kandev UI or automatic edits to existing user workflows.
Repository policy access, Actions event permissions and retained artifacts are
external prerequisites. Missing access blocks activation or tuning,
not the obligation to verify.
