---
id: "02-dynamic-profile-environment"
specification_version: 1
title: "Check environments of dynamic profile sessions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
  - REQ-WORKSPACES-TASK-ENV-MANAGER-009
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-008.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-009.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.4
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 02: Check environments of dynamic profile sessions

## Summary

Compare a dynamic session against the concrete profile that runs. Show that
profile in the Environment panel and refresh when it changes. Fixes #6362.

## In scope

- One shared `resolveSessionProfile` for Kubernetes recovery and the
  environment checks, with `ExecutionProfileID` on the check request.
- Inventory and refresh targets that include the execution profile.
- One dynamic-profile journey shared by the desktop and phone panel specs.

## Out of scope

- Dynamic routing, profile selection and launch records.
- The comparison rule for fixed and Office sessions.

## Acceptance

- For a dynamic session with a selection, conflict and pending checks succeed
  and report changes of the selected profile. Without a selection they still
  fail with `ErrVirtualProfile`.
- A fixed profile ignores an unrelated execution profile.
- The panel lists the selected profile's keys, and editing that profile
  refreshes the status without a reload.

## ASCII UI preview

`UI-02: Environment panel, dynamic profile session`
([full preview](plan.md#ascii-ui-preview),
AC-WORKSPACES-TASK-ENV-MANAGER-008.1, 010.1):

```text
1 change pending: LOG_LEVEL
Agent profile: <selected profile>
  LOG_LEVEL   ******
```

The phone Views entry shows the same rows.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/handlers/task_environment_handlers.go","apps/backend/internal/agent/handlers/task_environment_handlers_test.go","apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go","apps/backend/internal/agent/runtime/lifecycle/environment_dynamic_profile_test.go","apps/backend/internal/agent/runtime/lifecycle/launch_environment_slots.go","apps/backend/internal/agent/runtime/lifecycle/org_secret_kubernetes_recovery.go","apps/backend/internal/agent/runtime/lifecycle/profile_resolver.go","apps/web/lib/state/task-environment-refresh.ts","apps/web/lib/state/task-environment-freshness.ts","apps/web/lib/settings/agent-display-order.ts","apps/web/components/task/environment/environment-profiles.ts","apps/web/components/task/environment/environment-profiles.test.ts","apps/web/components/task/environment/environment-live-refresh.test.ts","apps/web/components/task/environment/task-environment-freshness.test.ts","apps/web/components/task/environment/use-task-environment-sources.ts","apps/web/e2e/tests/task/task-environment-dynamic-journey.ts","apps/web/e2e/tests/task/task-environment-freshness-flows.ts","apps/web/e2e/tests/task/task-environment-freshness-journeys.ts","apps/web/e2e/tests/task/task-environment-panel.spec.ts","apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts"],"scenarios":[{"id":"pending-dynamic","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.1","AC-WORKSPACES-TASK-ENV-MANAGER-010.3"],"owner":"02-dynamic-profile-environment","setup":"a launch record for a selected profile, with dynamic, fixed and unselected sessions","action":"change the selected or an unrelated profile and call TaskEnvironmentPending","expected":"the selected profile's key is reported; an unrelated profile is ignored; no selection returns ErrVirtualProfile","check":"go test TestTaskEnvironmentPendingUsesTheProfileADynamicProfileSelected","surfaces":[]},{"id":"conflicts-dynamic","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-009.4"],"owner":"02-dynamic-profile-environment","setup":"a dynamic session whose selected profile and executor profile define the same key differently","action":"call TaskEnvironmentConflicts through the handler request and the manager","expected":"the handler forwards both profile IDs and the result includes the selected profile's source for the key","check":"go test TestTaskEnvironmentConflictsUsesTheProfileADynamicProfileSelected and TestTaskEnvironmentConflictsReturnsKeysAndOrigins","surfaces":[]},{"id":"refresh-inventory","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-008.1","AC-WORKSPACES-TASK-ENV-MANAGER-010.4"],"owner":"02-dynamic-profile-environment","setup":"a dynamic session with a selected profile, one without a selection, and a fixed session","action":"load the agent profile source, then emit agent.profile.updated for the selected and an unrelated profile","expected":"the selected profile's keys, no profile without a selection, the fixed profile unchanged; only session profiles trigger a refresh","check":"vitest environment-profiles, environment-live-refresh and task-environment-freshness tests","surfaces":[]},{"id":"dynamic-journey","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-008.1","AC-WORKSPACES-TASK-ENV-MANAGER-010.1","AC-WORKSPACES-TASK-ENV-MANAGER-010.4"],"owner":"02-dynamic-profile-environment","setup":"start a task with a dynamic profile whose candidate defines a variable, and open Environment","action":"change the candidate's variable while the panel is open, then reload","expected":"the panel lists the candidate's key as current, then reports it as changed without a reload and still after the reload","check":"managed Playwright, one shared journey in the desktop and phone panel specs","surfaces":["desktop/panel","phone/panel"]}]}
```

## Verification

The main risk is a check that passes in the backend but never reruns, because
the client watches the routing profile. `refresh-inventory` and
`dynamic-journey` expose it.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle ./internal/agent/handlers -run 'TaskEnvironment|KubernetesRecovery')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment/environment-profiles.test.ts components/task/environment/environment-live-refresh.test.ts components/task/environment/task-environment-freshness.test.ts)
(cd apps/web && pnpm run e2e:run tests/task/task-environment-panel.spec.ts --project chromium --grep "dynamic profile")
(cd apps/web && pnpm run e2e:run tests/task/mobile-task-environment-panel.spec.ts --project mobile-chrome --grep "dynamic profile")
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/handlers/task_environment_handlers.go` and its test
- `apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go`
- `apps/backend/internal/agent/runtime/lifecycle/environment_dynamic_profile_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/launch_environment_slots.go`
- `apps/backend/internal/agent/runtime/lifecycle/org_secret_kubernetes_recovery.go`
- `apps/web/lib/state/task-environment-refresh.ts` and `task-environment-freshness.ts`
- `apps/web/components/task/environment/environment-profiles.ts` and its test
- `apps/web/components/task/environment/use-task-environment-sources.ts`
- `apps/web/e2e/tests/task/` panel specs and freshness helpers

## Dependencies

None

## Risks

- `loadPendingSlotTrust` rereads the session. Copy both profile IDs there, or
  a changed selection compares against a stale profile.

## Parallelism

`parallel-safe`

## Inputs

- [Dynamic agent profiles](../../specs/workspaces/system-design/task-environment-focus.md#dynamic-agent-profiles)
- `kubernetesRecoveryAgent` and `launchRecordManager`
- `ApiClient.createDynamicAgentProfile` and `runFreshnessRefreshJourney`
- The patch in issue #6362

## Results

Red first: the pending and conflicts tests failed with the virtual execution family error, and four web cases failed before the change. The browser journey was added after the fix and was not run against the unfixed code. Go lint was not run locally (golangci-lint is not installed); CI covers it.

```json
[
 {
  "id": "pending-dynamic",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "d2df96b6abfc9b277afa2159937c261ad7445d697e738aa2d126c81c15a279fd",
  "observed": "Selected profile changes are reported, unrelated ones ignored, no selection keeps ErrVirtualProfile.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment.log": "183b00bf877ec44a4bb00ec862e0e9d91468b4b9b14dc409fa1357c47d2a9107"
  },
  "verdict": "pass"
 },
 {
  "id": "conflicts-dynamic",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "d2df96b6abfc9b277afa2159937c261ad7445d697e738aa2d126c81c15a279fd",
  "observed": "Handler forwards both profile IDs and the result includes the selected profile source.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment.log": "183b00bf877ec44a4bb00ec862e0e9d91468b4b9b14dc409fa1357c47d2a9107"
  },
  "verdict": "pass"
 },
 {
  "id": "refresh-inventory",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "d2df96b6abfc9b277afa2159937c261ad7445d697e738aa2d126c81c15a279fd",
  "observed": "Selected profile is listed and triggers refresh; no selection lists none; fixed profile unchanged.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-environment.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-environment.log": "3c2fcebe294bd5bb0af0d1b9c8e8d241174e3ae349913e205d48d6391899dfe9"
  },
  "verdict": "pass"
 },
 {
  "id": "dynamic-journey",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "d2df96b6abfc9b277afa2159937c261ad7445d697e738aa2d126c81c15a279fd",
  "observed": "Panel lists the selected candidate, reports its change without reload and still after reload.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-desktop.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-phone.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-Desktop.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-Phone.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-desktop.log": "7ce178405e4318a520eadcb1b810c795979021cdebe73944ba25af2fc56b2afb",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-phone.log": "dd2aa82f7cd9e67bd48bc9265f022c28b52047d3616f9be4150166245d72d129",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-Desktop.png": "e1e3771ceeff6ea414d2945dc5f18d61aa77e5e40346b6aa5da79ab1aa739d22",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-Phone.png": "8a9ec386c7a061218e502a6e5fee11b9e741a06db11f733dd90594027cea24a6"
  },
  "verdict": "pass",
  "review": {
   "desktop/panel": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-Desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Selected profile shows in the existing group",
    "visual_verdict": "pass",
    "visual": "Pending notice and row are clear"
   },
   "phone/panel": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-Phone.png",
    "simplicity_verdict": "pass",
    "simplicity": "Same inventory through the Views entry",
    "visual_verdict": "pass",
    "visual": "No horizontal overflow; long profile names truncate in the unchanged group header"
   }
  }
 },
 {
  "id": "pending-dynamic",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c0feb7f152ec583211f91b663c2c5c7d70f7dfcdd83dc23f2fba500bcfe1ec11",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt2.log": "d9a97acc368c4666c8e0282ec6da54b89c3c2a9dae535e384aa5726f73455655"
  },
  "verdict": "pass",
  "resolution": "Review finding: journey cleanup could skip releasing the backend override. Rerun after the nested finally."
 },
 {
  "id": "conflicts-dynamic",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c0feb7f152ec583211f91b663c2c5c7d70f7dfcdd83dc23f2fba500bcfe1ec11",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt2.log": "d9a97acc368c4666c8e0282ec6da54b89c3c2a9dae535e384aa5726f73455655"
  },
  "verdict": "pass",
  "resolution": "Review finding: journey cleanup could skip releasing the backend override. Rerun after the nested finally."
 },
 {
  "id": "refresh-inventory",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c0feb7f152ec583211f91b663c2c5c7d70f7dfcdd83dc23f2fba500bcfe1ec11",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-environment-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-environment-attempt2.log": "e96821821afa70f3b7c77082e9ea8c39eeebcf96a31c4405457882b894f521fb"
  },
  "verdict": "pass",
  "resolution": "Review finding: journey cleanup could skip releasing the backend override. Rerun after the nested finally."
 },
 {
  "id": "dynamic-journey",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c0feb7f152ec583211f91b663c2c5c7d70f7dfcdd83dc23f2fba500bcfe1ec11",
  "observed": "Rerun on desktop and phone after the cleanup change.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-desktop-attempt2.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-phone-attempt2.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Desktop.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Phone.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-desktop-attempt2.log": "f71e1a34464711ddb6ff7ae4e1084f9f87e7003e1b2159b67f9467a63042088d",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-phone-attempt2.log": "1fa1967c2cf8499edd402ee4bffb6bb6fe75b5d63031d11a949195acd62e2bd5",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Desktop.png": "97330a0fb6583e89eef42dca2d7b3492c83fe6abb87b9e3b29d2ce0b497de496",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Phone.png": "8a9ec386c7a061218e502a6e5fee11b9e741a06db11f733dd90594027cea24a6"
  },
  "verdict": "pass",
  "review": {
   "desktop/panel": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing panel rows and controls only",
    "visual_verdict": "pass",
    "visual": "Selected profile and changed key shown without clipping"
   },
   "phone/panel": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Phone.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing panel rows and controls only",
    "visual_verdict": "pass",
    "visual": "Rows fit; the profile name truncates in the existing header"
   }
  },
  "resolution": "Review finding: journey cleanup could skip releasing the backend override. Rerun after the nested finally."
 },
 {
  "id": "pending-dynamic",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8f45d7c8b318c548f5d73297e02ac9d97fe306b81ddab01b46b9e7bfc4816296",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt4.log": "17d73f724fe63f0996918e20ae50ece845f93b5f612d50b39a9f8c03ec5be6f1"
  },
  "verdict": "pass",
  "resolution": "Review finding: the journey could compare before the initial check finished. Rerun after the journey waits for the current status."
 },
 {
  "id": "conflicts-dynamic",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8f45d7c8b318c548f5d73297e02ac9d97fe306b81ddab01b46b9e7bfc4816296",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-environment-attempt4.log": "17d73f724fe63f0996918e20ae50ece845f93b5f612d50b39a9f8c03ec5be6f1"
  },
  "verdict": "pass",
  "resolution": "Review finding: the journey could compare before the initial check finished. Rerun after the journey waits for the current status."
 },
 {
  "id": "refresh-inventory",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8f45d7c8b318c548f5d73297e02ac9d97fe306b81ddab01b46b9e7bfc4816296",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-environment-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-environment-attempt4.log": "abcc7e99246f5be60dc6ba7dd37ac64d0663dd2140256e6f7e5c348ffbc05c06"
  },
  "verdict": "pass",
  "resolution": "Review finding: the journey could compare before the initial check finished. Rerun after the journey waits for the current status."
 },
 {
  "id": "dynamic-journey",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8f45d7c8b318c548f5d73297e02ac9d97fe306b81ddab01b46b9e7bfc4816296",
  "observed": "Rerun on desktop and phone after the journey waits for the current status; panel captures are reused from attempt 2 because the panel UI has not changed.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-desktop-attempt3.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-phone-attempt3.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Desktop.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Phone.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-desktop-attempt3.log": "8180075f7363bbd7d62d4c83b855e264160dc9de3973fc3b51434fa6ab6d5ee1",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/e2e-panel-phone-attempt3.log": "b334c051254dca93eda75d3b5eba0c5f3bbba394d9dd3833d84f0732fd5499c2",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Desktop.png": "97330a0fb6583e89eef42dca2d7b3492c83fe6abb87b9e3b29d2ce0b497de496",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Phone.png": "8a9ec386c7a061218e502a6e5fee11b9e741a06db11f733dd90594027cea24a6"
  },
  "verdict": "pass",
  "review": {
   "desktop/panel": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Desktop.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing panel rows and controls only",
    "visual_verdict": "pass",
    "visual": "Selected profile and changed key shown without clipping"
   },
   "phone/panel": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/panel-attempt2-Phone.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing panel rows and controls only",
    "visual_verdict": "pass",
    "visual": "Rows fit; the profile name truncates in the existing header"
   }
  },
  "resolution": "Review finding: the journey could compare before the initial check finished. Rerun after the journey waits for the current status."
 }
]
```
