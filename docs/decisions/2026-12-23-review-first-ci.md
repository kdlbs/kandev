# ADR-2026-12-23-review-first-ci: Separate review feedback from full verification

**Status:** accepted
**Date:** 2026-12-23
**Area:** infra, workflow

## Context

Review corrections replace candidates after expensive jobs have started.
Test-level recovery does not enqueue another workflow, but a new push does.
The December 23 sample showed both cancelled runner time and a saturated
documentation lock. They need different remedies.

## Decision

Keep automatic quick feedback. Admit broad PR verification on an explicit,
one-shot label event for a reviewed head. Require independent positive
evidence at merge, including synthetic merge results. Keep the existing
coverage, runner constraints and
[full-set latency budget](2026-10-14-complete-ci-latency-budget.md).

## Consequences

Review and heavy testing overlap less. A maintainer may need to request a
fork run. Automation must request verification before waiting, not confuse
a missing run with success. Activation depends on a protected branch rule
and a demonstrated recovery path.

## Alternatives considered

A timer occupies capacity and misses long review cycles. Draft status can
suppress reviews and is not a verification policy. A comment command adds
another privileged parser and event bridge. A persistent label silently
restarts broad checks on every correction. Skipped jobs alone can satisfy
GitHub check requirements without executing the intended work.
