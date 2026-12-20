# ADR-2026-12-19-ci-burst-prerequisites: Start Linux verification on burst capacity

**Status:** accepted
**Date:** 2026-12-19
**Area:** infra, workflow

## Context

During the December 19 queue spike, twelve successful change-detection jobs
waited a median 9m30s to run for 30s. The [frontend planner](https://github.com/kdlbs/kandev/actions/runs/50522699585/job/155891381296)
blocked even the shards intended for external capacity. Backend Linux tests
also occupied standard slots for many minutes.

## Decision

Amend the [initial pilot](2026-09-06-opt-in-external-e2e-runners.md) placement
and singleton rules only for the expansion defined in the
[runner design](../specs/platform/system-design/external-e2e-runner-capacity.md#burst-prerequisites).
A positive burst moves the three change detectors and selected E2E build
together. Sample Linux backend static checks and both ordinary test matrices.
Retain the per-tier fallback and zero-cost off switch.

## Consequences

The approved ephemeral fleet can see the existing read-only job tokens,
checkout, CI cache and artifacts. Its planner outputs can affect downstream
placement and test selection. Review the provider, branch-scoped caches and
artifact integrity before rollout. Keep privileged jobs and service workloads
outside this exception. A small positive percentage can still pay for every
prerequisite, even when change detection skips subsequent work.

## Alternatives Considered

Sampling prerequisites would leave some external shards waiting for a hosted
slot. A separate hosted allocation job creates that wait on every run.
A paid GitHub pool duplicates capacity management. A global reroute would
include privileged and host-dependent jobs without compatibility evidence.
