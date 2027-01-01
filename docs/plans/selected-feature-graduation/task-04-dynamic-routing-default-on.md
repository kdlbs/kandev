---
id: 04-dynamic-routing-default-on
title: Promote dynamic agent routing
status: in_progress
wave: 4
depends_on:
  - "../runtime-control-rollout/task-07-account-holds.md"
  - "../runtime-control-rollout/task-05-keywords.md"
plan: plan.md
requirements:
  - REQ-AGENTS-DYNAMIC-ROUTING-GRADUATION-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.1
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.2
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.3
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.4
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.5
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.6
  - AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.7
system_design:
  - ../../specs/agents/system-design/dynamic-routing-graduation.md
---

# Promote dynamic agent routing

## Summary

Enable routing by default in production, development and E2E. Keep the installation off switch. First land [keyword consolidation](../runtime-control-rollout/task-05-keywords.md) under opt-in routing and record its pilot. Resolve the [base audit](../dynamic-agent-routing/plan.md#promotion-readiness-audit). Require passing [account hold release](../runtime-control-rollout/task-07-account-holds.md) evidence before the flip. Recovery must ship earlier or in the same release. Verify the new guide replaces browser-console instructions. No separate product decision remains.

## In scope

- Confirm [the base routing plan](../dynamic-agent-routing/plan.md) and its
  lifecycle, caller, Office, observability, and E2E work orders have completed
  with recorded results. That work remains owned by its existing package; the
  separate rollout-blocker plan does not close it.
- Set `KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING` true in every shipped profile.
  Keep all current flag gates and explicit override behavior across future upgrades.
- Prove concrete-profile behavior, dynamic selection, cross-provider fallback,
  ambiguous/post-result fail-closed behavior, restart recovery, and desktop/
  phone settings and task use. Update public feature status and agent guide.

## Out of scope

- Flag retirement, automatic conversion of existing bindings, or new
  telemetry-driven candidate selection.

## Acceptance

1. The base routing plan's recorded open work orders and project matrix are
   completed with exact results before a default-on release is cut.
2. Production-profile installations can explicitly create/select a dynamic
   profile without an override; `false` still disables new dynamic execution.
3. Desktop and phone profile and recovery flows pass, while concrete bindings
   and ambiguous provider failures retain their existing safe behavior.

4. AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.6 covers an upgraded installation containing only fixed profiles. With no dynamic profile created, seed two profiles sharing a credential and one independent profile. Induce qualifying failures, advance a controlled clock, restart during suspension and verify admission, single probe, recovery and override-off behavior. The unrelated resource stays available. No provider switch or automatic profile conversion. Compare with routing off. Record actual wait bounds, identity scope and visible recovery.

5. Exercise timed waits in two sessions with the same resource. In separate runs use Try now, Resume, Start fresh session and continue from history. Each permits one turn in the requesting session. Verify queued versus next input, a successful turn clearing the wait, and refusal or cancellation leaving siblings waiting. Exercise desktop and phone after restart.
6. Reproduce a confirmed account_blocked restriction on a single concrete profile. Restart after persistence and advance time beyond the timed ladder. No expiry, probe, Try now or recovery bypass is allowed. Other profiles sharing credentials remain eligible. Verify release after remediation using the approved recovery path. Require no automatic replay.

7. AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.2 requires clean and upgraded stores across all profiles, explicit saved false, contrary locked environment, reset and restart. Extend TestDefinitionsIncludeDynamicAgentRoutingMetadata and existing single-flag browser cases. Verify disabled routing rejects new dynamic launches, stops fixed charging and leaves profiles intact.
8. AC-AGENTS-DYNAMIC-ROUTING-GRADUATION-001.7 requires the [desktop and phone release scenarios](../runtime-control-rollout/task-07-account-holds.md#scenarios) on the integrated build. Reuse unchanged evidence and rerun any path affected by the new defaults without forcing the flag on. Check permissions, restart persistence and absence of replay.

## Upgrade and release notes

Even fixed-only installations participate in shared circuit admission when routing is enabled. Repeated qualifying failures can delay other launches sharing that resource. Backoff ranges from one minute to four hours. A later provider reset can extend it and owner-held accounts require explicit release. For a timed wait, Try now, Resume, Start fresh session or continuing from history permits one turn. A successful turn clears the shared wait. Refusal or cancellation leaves other sessions waiting. Account holds apply only to the affected execution profile and have no timer or Try now. Fix provider access first, then have someone with settings configuration access release the hold. Open Settings > Agents, select the affected profile and confirm Release hold. Refer to the [recovery guide](../../public/agents-and-profiles.md#release-a-provider-account-hold). Set KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING=false and restart to disable routing. Include these effects in the upgrade guide, configuration and release highlight. Do not promise that fixed profiles are unaffected.

## ASCII UI preview

`UI-01` and `UI-02` from [the plan](plan.md#ascii-ui-preview):

```text
Desktop Settings > Agents: Dynamic agents [Add profile] > [Edit]
Phone Settings > Agents > Dynamic profile: Candidates [Reorder] [Edit] [Save]
```

Phone editing remains a direct focused route, not a compressed desktop card.
Existing touch targets, internal scroll, and shared profile state remain.

## Verification

The base plan's exact open-work-order commands must have passed before this
task starts. Run these focused promotion checks:

```sh
(cd apps/backend && go test -trimpath ./internal/agent/runtime ./internal/agent/runtime/dynamic -run 'FixedProfileCircuit|CircuitFailureLadder|CircuitSuspension|CircuitResetHints')
(cd apps/backend && go test ./internal/profiles ./internal/runtimeflags ./internal/agent/runtime/dynamic ./internal/agent/settings/controller ./internal/orchestrator)
(cd apps && pnpm --filter @kandev/web exec vitest run lib/state/slices/features/features-contract.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --project chromium tests/session/provider-wait.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/session/mobile-provider-wait.spec.ts)
```

After rebuilding backend and web E2E artifacts, run the base plan's routed
session, caller, Office, settings, and mobile project matrix without a flag
override. The expected focused commands, after that plan creates the dedicated
projects and specs, include:

```sh
(cd apps/web && pnpm e2e:run --project=dynamic-routing tests/task/dynamic-agent-routing.spec.ts tests/settings/dynamic-utility-profile.spec.ts)
(cd apps/web && pnpm e2e:run --project=dynamic-routing-mobile tests/task/mobile-dynamic-agent-routing.spec.ts)
```

These project names are future prerequisites owned by base order 13. Require test discovery and actual execution before credit. Extend TestFixedProfileCircuitUsesDynamicRoutingFlag and TestCircuitFailureLadderAndSameIncident with the fixed-only journey.

## Files likely touched

- `apps/backend/internal/profiles/profiles.yaml` and profile/registry tests.
- Dynamic settings/task E2E fixtures; `docs/public/feature-status.md` and
  `docs/public/agents-and-profiles.md`.

## Dependencies and risks

The base routing plan is in progress and records missing lifecycle ownership,
Office handoff, observability, and E2E evidence. Its open work orders
remain release gates through the
[promotion-readiness audit](../dynamic-agent-routing/plan.md#promotion-readiness-audit)
even though that legacy plan package predates machine-readable dependency
metadata. Promotion waits for those results. Fallback must never retry after effects or persist an invisible
provider switch. This task retains the kill switch.

## Results

Default flipped by explicit user decision, ahead of the listed open gates. The
default is now on in `prod`, `dev`, and `e2e` in `profiles.yaml`; the restart-
required off switch remains in Feature Toggles, and an explicit saved or
environment `false` stays off after upgrade. User-facing docs, specs, and
contract tests reflect the new default. The account-hold release button remains
available.

Base-plan gates closed on 2026-12-31:
- Order 05: conductor owns production stop, resume launch options/generation
  fencing, lifecycle subscriptions, and startup/restart reconciliation;
  orchestrator failure cleanup releases conductor ownership. Full runtime and
  orchestrator suites plus dynamic-routing E2E passed.
- Order 10: Office legacy routing migrates at boot to dynamic profiles with
  retained/unread legacy tables; legacy runtime chain/endpoints/UI/seeding and
  `RouteOverride` removed; shared resolver handles Office author exclusion and
  concrete binding replacement. SQLite and PostgreSQL migration/retention
  tests passed.
- Orders 12/13/16: dedicated desktop/phone screens, route recovery, stale
  generation, capability replacement, restart/re-enable, concrete Office with
  dynamic off, legacy-row preservation, and prepared-session replacement E2E
  passed. A disposable real-provider trial using host logged-in CLI homes
  passed cheap synthetic prompts for claude-acp (dynamic route), codex-acp, and
  opencode-acp without reading/copying credentials.

Remaining open gates (not marked done):
- Other base-plan work orders (04, 06, 07, 09, 11, 14, and 15) retain their
  existing in_progress status with recorded gaps.
- Production-profile release scenarios and remaining pilots/receipts are not
  invented; prior passing pilots are limited to the recorded provider-wait,
  account-hold release, keyword fallback, and single-flag settings checks.

Earlier final verification on the default-on tree passed:
- `go build ./...`, `go vet ./...`, `go test -timeout 30m ./...`, and
  `golangci-lint run --build-tags fts5 --new-from-rev=HEAD ./...` (0 issues).
- Web typecheck, lint, and i18n check/parity.
- All four Vitest shards: 1002 files each; 9189, 8952, 9819, and 9487 tests
  passed, with 4 skipped in shard 4. The source-index timeout root cause was
  fixed with explicit per-test budgets; `source-index.test.ts` then passed 10/10
  in three consecutive runs under six busy-loop CPU workers.
- Public-doc, specification, and plan validation.
- Dedicated `dynamic-routing` (11 passed), `dynamic-routing-mobile` (2 passed),
  and `routing` (9 passed) Playwright projects.
- Desktop, auth, and phone E2E suite: 82 desktop, 25 auth, and 46 phone passed
  on the final artifacts. The phone oversized-message wait race was fixed at
  its root cause (queue clear/server persistence/gate sequencing); the focused
  spec then passed 3/3 repeats.
