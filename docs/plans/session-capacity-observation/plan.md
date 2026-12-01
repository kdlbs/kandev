---
created: 2026-12-01
status: done
requirements:
  - REQ-AGENTS-SESSION-CEILING-002
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
legacy_specs: []
---

# Implementation Plan: Session capacity observation

## Overview

External automation cannot read how many executions the admission controller
counts. The settings read returns only configured limits. This adds an opt-in
read of the controller's existing observation to that endpoint.

## Scope

### In scope

- `?observation=true` on `GET /api/v1/system/session-capacity/settings`.
- Reuse `Service.CurrentSessionCeilingObservation`.

### Out of scope

- Waiting counts by refusal reason, dashboards, and any change to admission.

## Work orders

- [x] [Task 01: Expose the live observation](task-01-expose-observation.md)

## Verification results

Handler and orchestrator unit tests pass. Pre-commit Go lint and spec lint pass.
