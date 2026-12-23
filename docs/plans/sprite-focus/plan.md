---
created: 2026-12-22
status: draft
requirements:
  - REQ-PLATFORM-SPRITE-FOCUS-001
system_design:
  - ../../specs/platform/system-design/sprite-focus.md
legacy_specs: []
---

# Sprite focus recovery

## Overview

Prove safe recovery for both generations before connecting foreground task selection to that path.

## Scope

### In scope

Provider state, private wake, verified reattachment, task cloud and retry on desktop and phone.

### Out of scope

Other providers, keepalives, migration and automatic replacement. Publication is deferred to the assigned PR step.

## Technical approach

Extend GetRemoteStatus and session_focus in the existing lifecycle and orchestrator paths. Reuse performResumeAction and the cloud views. See the [design](../../specs/platform/system-design/sprite-focus.md) for ordering. No schema migration.

| Backend | Binding and transport | Recovery proof | Unsupported response |
| --- | --- | --- | --- |
| sprites_1 | Saved name and v1 private proxy | Wake and verify original session via v1 fixture | Unknown, no wake |
| sprites_2 | Saved name and v2 private exec relay | Wake and verify original session via v2 fixture | Unknown, no wake |

## ASCII UI preview

UI-01 Desktop task cloud details and active chat, AC-PLATFORM-SPRITE-FOCUS-001.1 and AC-PLATFORM-SPRITE-FOCUS-001.4

```text
Board   [Task] [Cloud] -> Sprites.dev   Sleeping
Task    [Cloud] Waking up... > Reconnecting... > Connected
Chat    Recovery pending    [Resume]
Chat    Connection failed    [Retry]
```

UI-02 Phone task header and tapped details, same criteria

```text
[Back] Task          [Cloud]
       Sprites.dev
       Standby
       Waking up...
----------------------------
Chat   Recovery pending
       [Resume]
       Connection failed [Retry]
```

These are successive or alternative states. Keep cloud in the fixed header, details anchored on desktop and stacked on phone. Chat scrolls separately. Unknown offers Check again, stopped has no automatic action. Hide Retry during progress. Grouping and reachable actions are required. Wording and spacing are illustrative. Verify both views with the managed browser checks below.

## Tests

- AC-PLATFORM-SPRITE-FOCUS-001.2 and AC-PLATFORM-SPRITE-FOCUS-001.3 use executor_sprites_recovery_test.go TestSpriteFocusRecovery and idle_session_focus_test.go TestSpriteFocusGuards.
- AC-PLATFORM-SPRITE-FOCUS-001.1 and AC-PLATFORM-SPRITE-FOCUS-001.4 use remote-executor-status-resource.test.ts (provider states) and use-session-resumption.test.ts (focus retry).

## E2E tests

Run both backend fixtures through each browser journey for AC-PLATFORM-SPRITE-FOCUS-001.1 through AC-PLATFORM-SPRITE-FOCUS-001.4. Record UI states and count provider calls.

```bash
(cd apps/backend && go test -trimpath -run '^(TestSpriteFocus|TestRemoteContinuitySprites|TestGetTaskSessionStatus|TestGetRemoteStatusBySessionID|TestFocusTaskSession|TestAdmitOrDeferSeam4)' ./internal/agent/runtime/lifecycle ./internal/orchestrator)
(cd apps/web && pnpm exec vitest run hooks/domains/session/{use-session-recovery-feedback.test.ts,use-session-resumption.test.ts,use-session-resumption-guard-refusal.test.ts,remote-executor-status-resource.test.ts} components/task/{remote-cloud-tooltip.test.tsx,task-page-mobile-feedback.test.ts,task-page-recovery-feedback.test.tsx,executor-settings-button.test.tsx})
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/sprite-focus.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-sprite-focus.spec.ts
```

## Work orders

- [ ] [Task 01: Recover the original Sprite on authorized focus](task-01-recovery.md)
- [ ] [Task 02: Show status and reconnect the focused task](task-02-task-focus.md)

## Verification results

On December 22, 2026, 78 focused Go tests passed across lifecycle, orchestrator, executor and SQLite. Five PostgreSQL checks skipped because KANDEV_TEST_POSTGRES_DSN was unset. The web checks passed 134 tests, type checking, changed-file lint, formatting and localization. Chromium and mobile Chrome each passed four browser cases. Both views showed one pending notice and a reachable Retry control.

The managed race test landed in recovery_launch_coalescing_test.go and the rollback test in executor_sprites_recovery_test.go. These locations supersede the initial file suggestions below.

The Go tests cover both provider response formats and the private transport, controller, journal and persistence boundaries separately. Browser tests use controlled gateway and environment responses with saved mock conversations. They reproduce the duplicate focus during Retry and the mobile header overlap. They do not measure live Sprite wake latency or exercise a deployed account. Publication remains deferred.

## Risks

A cached running flag can hide a dead tunnel. Race two tabs while stopping one session. Provider fixtures cannot certify actual sleep latency or live account permissions.

The CI fixup separates passive Sprite access from explicit Kubernetes Sandbox activation and preserves the fresh status check on the read-only workspace path introduced on main. The focused backend suites and changed-package static checks passed. The desktop and phone continuity fixtures now expect Unknown provider status while retaining the saved session facts.

## Remaining verification

The PR fixup covered cold cached access, capacity refusal, completed workspace status and progress during STARTING. The initial browser runs used controlled statuses and launch responses. They did not cover a full provider wake with a lost controller, a mid-wake session switch, or a provider transport timeout. The work orders retain those scenarios as open. The existing Results record the earlier local fixture runs.

## Decisions

2026-12-22. The user requested fixes after the observed failed focus resume. Extend manual-only fallback in AC-PLATFORM-SPRITE-FOCUS-001.4 with AC-PLATFORM-SPRITE-FOCUS-001.5 and AC-PLATFORM-SPRITE-FOCUS-001.6. A verified absent controller now qualifies for automatic managed recovery. Ambiguous owners remain blocked. Repeat uncertain, managed-race, sibling-source and both browser recovery scenarios. UI-01 and UI-02 show Resume only when eligible.

At 21:55 UTC on December 22, focus triggered two automatic admissions. The first launch lacked a verified controller start. The next reached controller health but failed journal authorization while workspace reads also failed. The sibling checkpoint was rejected before focus. Logs do not identify the mismatched field or prove which caller owned shared work. Reproduce each independently before changing code.

Task 01 adds TestSpriteFocusManagedRace in cleanup_execution_coalescing_test.go, TestSpriteFocusRollback in executor_resume_test.go and TestSpriteFocusSiblingSource in silent_restart_recovery_boundaries_test.go against the real SQLite repository. Task 02 adds recovery and pending states to both managed browser checks above. Finish integration only after backend proof.
