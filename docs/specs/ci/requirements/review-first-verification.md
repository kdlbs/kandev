---
status: active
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

- **AC-CI-VERIFY-001.1:** Opening, reopening or updating a PR shall retain eligible AI review, documentation, architecture, formatting, lint, type and focused unit feedback without starting broad matrices. While an open PR carries an authorized `run-full-ci` label, each new candidate shall start applicable backend, frontend, integration and E2E verification once its quick checks pass. Main and merge groups shall verify automatically.
- **AC-CI-VERIFY-001.2:** Contributors shall see how to request a run and distinguish awaiting request, approval hold, running, failure and success. Unauthorized, duplicate, unrelated or stale requests shall not start another matrix. Fork approval shall remain separate.
- **AC-CI-VERIFY-001.3:** Feature delivery shall collect independent and available external review and quick feedback, batch accepted fixes, confirm the reviewed revision and request full verification before waiting for it. Later corrections shall require renewed review and fresh evidence.
- **AC-CI-VERIFY-001.6:** For both draft and ready PRs, `run-full-ci` shall stay in effect across commits until someone removes it. Expensive work shall start without another label action, and only when all six quick checks have succeeded for the same current source, base and tested merge. Adding the label before they finish shall start it once they pass. A failed, missing or ambiguous quick check shall start nothing. Each candidate shall get at most one automatic full set, and a failed or cancelled set shall never restart by itself. Removing the label shall prevent later starts without stopping a running set. Waiting shall not occupy a runner. A label shall never replace fork approval, review or merge evidence.
- **AC-CI-VERIFY-001.7:** Every direct pull-request workflow shall run its applicable quick checks for draft, ready, same-repository and fork PRs, independent of the value or presence of `KANDEV_REVIEW_FIRST_CI`. Its stable direct contexts shall be `Backend quick checks`, `Frontend quick checks` and `E2E quick checks`, plus `Architecture boundaries do not regress`, `All action refs are SHA-pinned` and `Harness files pass lint`. A direct pull-request event shall not schedule expensive suite jobs. The full wrapper contexts `Run Backend Tests`, `Frontend Tests Passed` and `E2E Tests Passed` shall be emitted for PRs only by admitted full-suite wrappers; a direct quick-only success shall not satisfy any full-suite verdict. Full PR suites shall run only after the exact current candidate has all six direct quick contexts successful and the open PR retains the authorized `run-full-ci` label. Other labels, including `safe-to-review`, shall not admit Full CI. Push-to-main, merge-group and manual full-suite behavior shall remain intact.
- **AC-CI-VERIFY-001.5:** Backend static checks on a verified PR merge shall avoid fetching unrelated history while producing the same changed-file inventory and incremental lint baseline as complete history. Uncertain history shall trigger full-history recovery. An unprovable baseline or failed diff shall block success. Other event types shall retain their existing comparison semantics.

### REQ-CI-VERIFY-002: Merge eligibility

#### Acceptance criteria

- **AC-CI-VERIFY-002.1:** Full CI Gate shall block merge until the current PR head has successful required checks with exact hosted tested-SHA markers and complete applicable full evidence. A direct quick-only context shall never satisfy a full wrapper or suite verdict. Missing, stale, cancelled, ambiguous, held or failed evidence shall never authorize merge. A merge group shall require proof for its own synthetic SHA. If only the live `main` tip moves while the PR head and tested merge SHA stay the same, valid exact-SHA evidence shall not require a branch update or rebase, label cycle, approval renewal or another CI set. If GitHub regenerates the merge SHA, old results remain attributed to their recorded SHA and cannot satisfy checks for the new SHA. Missing current-SHA markers remain a real blocker, including before Full CI admission; the gate shall report the actual missing or pending check and require the narrowest necessary current-SHA recovery. Where no run exists for the new SHA, recovery is a manual PR branch update, after which a retained `run-full-ci` label starts full verification once the six quick checks pass. It shall not start an automatic branch, label or CI loop. `MERGEABLE/BLOCKED` can reflect outstanding checks or review and is not by itself a file conflict. Gate decisions shall distinguish the live base tip, PR-recorded base snapshot, actual first parent of the tested merge and each tested SHA. Local merge-tree, path comparison or focused-test results may guide integration review but shall not replace hosted exact-SHA evidence. Changed source or verification definitions, failed or incomplete checks, ambiguous identity, approval holds, untrusted input and merge-group candidates remain blocked until their own required proof is current.
- **AC-CI-VERIFY-002.2:** For an unchanged candidate, recovery shall target failed jobs and necessary dependents, retain valid successful evidence and expose exhausted retries. A new revision shall not inherit any prior pass.
- **AC-CI-VERIFY-002.3:** A pull request that changes workflow files shall need a current-head approval from another repository member, except when a person opened it from a branch of this repository and no other open pull request shares its head. Fork and bot pull requests keep the requirement. An active change request from any commit shall block every pull request.
- **AC-CI-VERIFY-002.4:** Full CI Gate shall evaluate a fork pull request on the same evidence as a repository branch, although GitHub links its runs and open head commit to no pull request. A run shall count only for the one open main pull request with its head repository, branch and commit.

### REQ-CI-VERIFY-003: Independent PR feedback

#### Acceptance criteria

- **AC-CI-VERIFY-003.1:** Unrelated PR documentation checks shall progress independently without losing exception changes or publishing obsolete member or group verdicts. Irrelevant metadata shall not occupy the shared publication queue.
- **AC-CI-VERIFY-003.2:** A confirmed superseded fork review shall end without presenting an error or posting obsolete findings. Eligible current work shall have a recovery path without relaxing approval or duplicating an admitted review. Unexplained input failures shall remain visible.

### REQ-CI-VERIFY-004: Reliability and capacity decisions

#### Acceptance criteria

- **AC-CI-VERIFY-004.2:** The five recurring browser cases shall retain their assertions and pass targeted repeated first attempts. Retry changes shall be justified by attempt history and shall not silently weaken the existing verification contract.
- **AC-CI-VERIFY-004.3:** The release rollback, SSO upgrade and backend failure signatures shall each have a reproducible disposition. Missing prerequisites shall be explicit failures; repaired paths shall demonstrate the original behavior, not just a successful setup.
- **AC-CI-VERIFY-004.4:** Runner allocation changes shall require comparable loaded measurements, unchanged selected coverage and preserved trust boundaries. Inconclusive or worse results shall retain the existing allocation.

### REQ-CI-VERIFY-005: Reviewed candidate admission

#### Acceptance criteria

- **AC-CI-VERIFY-005.1:** Gate scheduling shall allocate no resolver for a completed push with no supported status target. Every supported PR, review, recovery and synthetic group event shall retain its publication or explicit failure path, including a failed signal followed by ordinary completions.
- **AC-CI-VERIFY-005.2:** On drafts and ready PRs, a verification request shall neither trigger nor interrupt review. Contributors shall collect six current quick verdicts, independent approval and every applicable AI review, disposition actionable feedback and renew review after corrections before requesting expensive work. A deadline, missing result or unexplained skip shall leave a visible hold with a recovery action.
- **AC-CI-VERIFY-005.3:** In enforced mode a request shall require verifiable prior review clearance for this PR, head, base and tested merge plus current quick success. Missing, revoked, ambiguous or stale clearance shall block admission and gate success. A GitHub approval alone, a zero-approval rule or a bypass merge shall never establish independent review or AI feedback clearance. A maintainer can restore evidence and reconcile without overriding review or fork authorization.
- **AC-CI-VERIFY-005.4:** Duplicate requests shall preserve one admitted set. After admission, verification shall retain affected and mandatory coverage, full applicable fallback for uncertain selection, independent full main and merge-group coverage and all seven required checks. Recovery shall preserve exact successful siblings and expose first failure, retry and exhaustion separately.

### REQ-CI-VERIFY-006: Queue cleanup without lost verification

#### Acceptance criteria

- **AC-CI-VERIFY-006.1:** Cancellation shall suppress further verdict work while preserving necessary cleanup and ordinary failure reporting. A cancelled run or missing or skipped required verdict shall never satisfy verification. Direct PR, reusable full and manual SSO work shall remain isolated. A direct PR shall omit its SSO verdict only when all three dependencies explicitly report the expected quick-only skip, and shall not allocate the SSO verdict job for that all-skipped no-op. Unexpected or missing results on an active run shall still produce failure. The omission shall confer no verification credit.
- **AC-CI-VERIFY-006.2:** Closed and merged PRs shall be eligible for cancellation of uniquely attributable active PR verification, including their final head. Open PR cleanup shall target only proven superseded heads. Reopened, ambiguous, unrelated, completed or changed attempts shall be protected. Operators shall see uncertain outcomes and a recovery path.
- **AC-CI-VERIFY-006.3:** Only redundant pending ordinary refreshes for a verified identical candidate may share work before runner allocation. Cancellation bursts, stale success, review holds and recovery shall retain their effects. Without proof of safe replacement each supported event shall retain independent processing.

## Out of scope

No timer, automatic merging, blanket fork approvals, paid capacity expansion,
weaker assertions, new Kandev UI or automatic edits to existing user workflows.
Repository policy access, Actions event permissions and retained artifacts are
external prerequisites. Missing access blocks activation or tuning,
not the obligation to verify.
