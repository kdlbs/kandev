---
id: "01-expose-observation"
title: "Expose the live observation"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-002
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-002.8
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# Task 01: Expose the live observation

## Summary

Return the admission controller's current observation from the settings read
only when the caller asks for it.

## In scope

- `sessioncapacity.Observation`, an optional `ObservationSource` on the target,
  and the `observation` query.
- `orchestrator.Service.SessionCapacityObservation` projecting the existing
  controller observation.

## Out of scope

Waiting counts, UI, and admission behavior.

## Acceptance

- Without the query the response is unchanged.
- With it, counts appear only when the population is known.
- The response always returns `grade_limits` as an object.
- Under the `all` policy, known grade counts are returned with the observation.
- A target without a reader omits the object.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/system/sessioncapacity ./internal/orchestrator -run 'Test(Handler|SessionCapacityObservation)' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```
