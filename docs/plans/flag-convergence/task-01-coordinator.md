---
id: 01-coordinator
title: One coordinator level
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLATFORM-CONVERGENCE-001
acceptance_criteria:
  - AC-PLATFORM-CONVERGENCE-001.1
  - AC-PLATFORM-CONVERGENCE-001.2
system_design:
  - ../../specs/platform/system-design/flag-convergence.md
---

# One coordinator level

## Summary and scope

Replace the four phase cards with the selector. Update coordinator specs, runtime API documentation and all locales. Keep the compatibility encoding and existing permissions.

Likely files under apps/backend and apps/web include internal/runtimeflags/{handlers,service,sqlite}.go, internal/backendapp/coordinator.go, components/settings/system/feature-toggles-settings.tsx, use-coordinator-phase31-effective.ts.


## Acceptance and risks

- AC-PLATFORM-CONVERGENCE-001.1 Enumerate 16 inputs with mixed sources and verify the longest enabled prefix. Inject a failed write, issue locked and unauthorized requests, then reload to verify no partial mutation.
- AC-PLATFORM-CONVERGENCE-001.2 Save each level and reset on desktop and phone. Compare pending state to running state before restart, then inspect routes, tool visibility, worker activity and history access after restart. Check lowering autonomy stops unattended actions.

## ASCII UI preview

UI-01, System > Feature Toggles, AC-PLATFORM-CONVERGENCE-001.2 and 002.3.
One scrolling column on desktop and phone. Stack actions below the selector
on phones. Labels wrap. The grouping is required, wording illustrative.

```text
Coordinator level       [Control v]
Running: Proposals     Restart required
[Save] [Reset]
Dynamic agent routing          [On]
Office                         [On]
```

With an environment lock, disable editing and name the variable. Use the
existing settings error and confirmation patterns. On save failure keep
the running level visible. Check keyboard access and narrow layout using
the [UI review](../../../.agents/skills/qa/references/ui-review.md).

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the root after frozen install. Extend the named suites before changing behavior. Build the web and host fixtures with the managed runner before raw checks on a fresh checkout.

```sh
make -C apps/backend build-agentctl-linux build-mock-agent-linux
(cd apps/backend && go test -trimpath ./internal/runtimeflags ./internal/backendapp ./internal/coordinator -run 'Coordinator|Phase|Level')
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/feature-toggles-restart.spec.ts tests/settings/coordinator-level.spec.ts tests/settings/candidate-flags.spec.ts tests/coordinator/turn-ledger-flag.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/settings/mobile-feature-toggles-restart.spec.ts tests/settings/mobile-coordinator-level.spec.ts)
```

## Results

- Revision `1d1def0c9404` with a dirty working tree (implementation changes, no retries).
- `go test -trimpath -count=1 ./internal/runtimeflags ./internal/coordinator ...` focused run passed. Added coverage: all sixteen compatibility masks resolve by consecutive-true prefix; mixed bits normalize to cumulative startup permissions; canonical level writes and reset clear all four rows; environment lock blocks set and reset and reports locking names; individual coordinator PATCH returns migration guidance; handler validation rejects missing/unknown values; SQLite batch rollback leaves no partial rows.
- `go test -count=1 ./internal/runtimeflags ./internal/profiles ./internal/common/config ./internal/backendapp -run 'Coordinator|Phase|Level|RuntimeFlag'` and full changed-package suites passed for revision plus changes.
- Vitest `feature-toggles-settings.test.tsx` passed 5 new coordinator selector cases: one selector replaces four cards, five localized options, high-risk confirmation and PUT save, explicit-null reset, environment lock names, and save failure reload keeping the running level visible. The full task-04 Vitest command passed 268 tests in 37 files.
- Observed effect: running/requested roots are resolved from separate snapshots, and API writes canonical prefix/reset transactionally; routes, tools, jobs and feature boot booleans read normalized cumulative permissions.
- Playwright host command passed 8 tests (2 turn-ledger flag scenarios and 6 feature-toggles restart/disabled/env-lock scenarios); mobile-chrome raw passed the 3 mobile feature-toggles scenarios plus the mobile tier editor. No retries. Verdict: passed.
- Review remediation made PATCH return the coordinator level from its own committed snapshot, excluded the four coordinator compatibility keys from agent-mutable settings catalog writes, filtered coordinator rows from Settings dirty fingerprints, and guarded reload drafts against newer selector edits. Regression tests cover the patch snapshot, catalog mutability, false dirty state after a coordinator save, and an in-flight selector edit during reload.
