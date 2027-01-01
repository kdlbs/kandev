# ADR-2026-12-21-change-aware-ci: Select PR work before allocating runners

**Status:** accepted
**Date:** 2026-12-21
**Area:** workflow

## Context

Drafts depend on CI for verification that contributors no longer duplicate locally.
The shared plan supports 60 concurrent hosted jobs. Operators occasionally pay for
bursts. A smaller test list in a fixed matrix still occupies scarce slots.

## Decision

Use the complete candidate and an audited dependency boundary to select PR work
before allocating shards. Compare proposed omissions with full executions first.
Only a reviewed policy on the base branch may authorize narrowing. Keep existing
full integration runs and the [test-only exemption](2026-10-08-capacity-aware-ci-verification.md).
Extend that decision to proven independent portions of application PRs without
expanding the exemption to the whole application. Historical timings allocate
work. They cannot establish independence. Reuse verified inputs inside current
commands and keep fresh mandatory outcomes.

## Consequences

The default during rollout costs the same matrix as today plus analysis.
Each mapping needs maintenance, a full fallback and an observable rollback.
A missed failure invalidates the corresponding selection rule. Only full runs
can establish the [complete CI target](2026-10-14-complete-ci-latency-budget.md).

## Alternatives considered

Draft exemptions remove needed proof. Last-push diffs lose unfinished work from
earlier commits. A cache of green check names cannot identify tested inputs.
Additional hosted capacity increases cost. Individual suite schedulers duplicate
fallback rules and can disagree on the same diff.
