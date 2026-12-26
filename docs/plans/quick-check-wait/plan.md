---
created: 2026-12-26
status: done
requirements: [REQ-CI-VERIFY-001]
system_design: [../../specs/ci/system-design/review-first-verification.md]
legacy_specs: []
---

# Wait for automatic checks before full CI

## Scope

Review needs feedback before a maintainer requests broad verification.
Delivery still requires the complete result on the approved candidate.

## Technical approach

Use the existing PR snapshot and wait loop. Match the six automatic jobs by
workflow and name, retain failures and holds, and report deferred checks.
Verify the GitHub Actions publisher before crediting a successful gate.

## Work orders

- [x] [01: Separate quick feedback from full verification](task-01-wait.md)

## Test mapping

- AC-CI-VERIFY-001.2 uses `scripts/pr-state.test.sh` for publisher identity
  and `scripts/pr-await.test.sh` for JSON and text outcomes.
- AC-CI-VERIFY-001.3 uses the waiter fixtures to compare quick and default
  waits and exercise the registration window after draft promotion.

## Verification results

The [initial verification](evidence/verification.md) covered the live pending
path. The [review follow-up](evidence/review.md) covers a successful-looking
status with unknown policy. Hosted gate success remains untested locally.

## Risks

Workflow renames can leave quick jobs missing. A label event can also be
skipped. Check the actual run and tested revision before accepting full CI.
