---
status: draft
system: ci
created: 2026-12-27
owners:
  - kandev
---

# Quick check reuse requirements

The CI system owns which executed checks can satisfy Full CI. Draft and ready
pull requests receive the same quick feedback. A persistent `run-full-ci`
request continues to require the
[review-first verification prerequisites](review-first-verification.md).
When a quick job already verified the applicable inputs, Full CI can use that
result and free its runner capacity for other jobs.

## Requirements

### REQ-CI-QUICK-REUSE-001: Verified reuse of static checks

- **AC-CI-QUICK-REUSE-001.1:** For an admitted review-first PR, Full CI shall
  omit an applicable repeat of Backend Static Checks or Run Frontend Lint
  and Build only when it can independently identify the successful direct
  quick job for the same repository, PR, source head, tested merge,
  trusted workflow definition and applicable inputs. Each job shall qualify
  independently. The reuse record shall identify the producing run, job and
  attempt.
- **AC-CI-QUICK-REUSE-001.2:** Missing, ambiguous, stale or mismatched reuse
  evidence shall leave the applicable Full CI job scheduled when admission
  otherwise permits it. Path exclusions shall keep their existing meaning.
  Skipped jobs, a newer unsuccessful or incomplete producer and approval
  holds shall never establish reuse. Existing admission blocks shall still
  block the full set.
- **AC-CI-QUICK-REUSE-001.3:** A verdict that credits reuse shall require
  independently verified producer evidence even after supersession or a
  partial rerun. Missing or invalid producer evidence shall block that
  verdict until current evidence or original execution is available.
  Fork runs shall satisfy the same conditions and continue to require any
  applicable GitHub approval and workflow review.

### REQ-CI-QUICK-REUSE-002: Full verification and capacity

- **AC-CI-QUICK-REUSE-002.1:** Existing required check names, review holds,
  full-suite verdicts, applicable matrices and report validation shall
  retain their coverage whether the two jobs execute in Full CI or their
  quick results are reused. Exact job-step evidence shall identify the job
  that executed the step. Legacy, direct/manual, main and merge-group
  verification shall retain their existing execution paths.
- **AC-CI-QUICK-REUSE-002.2:** Eligible reuse shall remove the corresponding
  repeat job from runner allocation without adding a hosted job. Operators
  shall be able to identify reuse and fallback independently for both jobs
  and measure runner occupancy separately from elapsed workflow time.

## Out of scope

Obsolete run cancellation, queue policy, runner capacity changes, suite
narrowing and reuse of binaries, caches or test reports between workflow runs.
