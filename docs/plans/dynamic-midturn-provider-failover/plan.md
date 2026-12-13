---
created: 2026-10-20
updated: 2026-12-11
status: done
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
legacy_specs: []
---

# Implementation Plan: Dynamic profile opt-in mid-turn provider failover

## Overview

A dynamic task attempt that hits a provider rate limit after it already
produced output or effects stops in manual recovery, because the pre-result
safety contract forbids replacing the provider. This plan adds a setting on the
dynamic agent profile, off by default, that lets such a classified provider-capacity failure
perform one automatic Try next per failed route generation, using the existing
atomic route action and continuation package. The default behavior is
unchanged. The setting lives on the dynamic profile, not the workspace,
because the profile already owns the candidate order and the fallback rules
(maintainer review on #5650).

## Scope

In scope: the dynamic profile setting (model, SQLite column and migration on
`dynamic_agent_profiles`, the versioned profile create/update API and DTO), the
resolver read of the driving profile, the orchestrator trigger and detached
worker, the resolver's automatic Try next action, the dynamic profile editor
toggle with locale copy, the requirement, safety-contract, and design
updates, and their tests.

Excluded: new provider classification, candidate-order or circuit changes, a
new runtime flag (the behavior already sits behind `features.dynamicAgentRouting`
and only applies to dynamic sessions), Office routing, utility invocations, and
durable persistence of the automatic-handoff chain.

## Technical approach

`routeDynamicAgentFailureWithEvidence` keeps its decline for an effect-unsafe
classified failure; it additionally asks `scheduleMidTurnProviderFailover` to
queue one automatic action when the failure qualifies and
`ProfileExecutionResolver.MidTurnFailoverEnabled` reports that the session's
dynamic profile opted in. The trigger is fenced on
the live prompt attempt (execution plus prompt generation). A process-local
claim admits one handoff per failed generation and execution and stops a chain
that repeats a code on a candidate it already tried. The detached worker reuses
the route-action lock and settled-turn check of `ApplyRouteAction`, re-reads
the session, and calls the same backend route-action handler with `Automatic`
set, so selection, persistence, predecessor shutdown, continuation, and
successor launch stay in one transaction. It records the selected generation
before launch so a fast successor failure cannot erase the prior failure
history. A ceiling deferral keeps the route in `starting` while the durable
deferred-launch record owns the selected generation.

## Work orders

- [x] [Task 01: Dynamic profile opt-in mid-turn provider failover](task-01-profile-midturn-failover.md)

## Changed-path coverage

The work order owns the dynamic profile setting plumbing under
`apps/backend/internal/agent/settings/`, the route-action mapping in
`apps/backend/internal/backendapp/`, the orchestrator trigger in
`apps/backend/internal/orchestrator/`, the resolver action and profile read in
`apps/backend/internal/agent/runtime/`, the dynamic profile editor and profile
normalization under `apps/web/`, the `agents` locale catalogs, the new E2E spec,
the profile recovery requirement and design, and the dynamic-routing rollout
safety requirement.

## Verification

Permanent tests cover the off default, one automatic handoff with the bounded
continuation, duplicate delivery, repeated same-code stop, chain reset after a
completed turn, ineligible codes, unknown evidence, other prompt generations,
stale generations, superseded executions, a profile turned off or deleted
before the failure, the resolver action and profile read, the backend request
mapping, the profile create/update round trip with omitted and stale updates,
the editor draft, and the save payload. The fix-up adds coverage for a
successor failure before the first route-action handler returns, bounds the
retained execution-ID history, and binds the superseded-execution test to a
current attempt so it reaches the intended fence. A Playwright spec covers the
toggle in the profile editor.

Fix-up checks on 2026-12-11 passed on Linux:

- `go test ./internal/orchestrator -run 'MidTurn|LaunchDynamicRouteAction|RelaunchDynamicTaskAfterFailure' -count=1`
- `pnpm --filter @kandev/web exec vitest run components/settings/dynamic-agent-profile-editor-state.test.ts`
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `git diff --check`

The prior PR head's completed Windows backend jobs passed, including native,
persistence, process, and settings jobs. The prior frontend CI run failed in the
profile editor state test because it rendered the feature hook without a
`StateProvider`. The fix-up test passes with the provider. CI must confirm the
new PR head after push.

## Risks

- An automatic handoff after effects can repeat work. The successor receives
  only durable task state and must inspect it before repeating work; the
  setting is off by default and documented as an opt-in.
- The chain is process-local, so a restart forgets prior automatic handoffs;
  each failed generation still hands off at most once.
