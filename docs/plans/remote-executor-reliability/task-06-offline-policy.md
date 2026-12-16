---
id: "06-offline-policy"
specification_version: 1
title: "Verify offline policy at dispatch"
status: done
wave: 4
depends_on: ["01-replay", "02-sprites", "03-remote-docker", "04-ssh-kubernetes", "05-plugins"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-004
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-004.1
  - AC-PLATFORM-REMOTE-CONTINUITY-004.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 06: Verify offline policy at dispatch

## Summary

Ensure adapter requests carry effective limits and expose actual cancellation support. Reuse the existing clock and cancellation policy.

## In scope

Journaled and limited sessions with a one-minute profile and controlled clock. Extend offline_budget_test.go with TestRemoteContinuityBudget and the scenarios below. Capture the failure before changing behavior.

Table-test the effective budget and journal identity for Sprites, SSH, remote Docker, both Kubernetes claim types and opted-in plugins. Include negative controls for ephemeral pods and legacy plugins.

## Out of scope

Changing default budgets or adding a second cancellation clock.

## Acceptance

- Only the eligible expired turn cancels once with its permission. Stable recovery resets the timer. Limited mode bounds tool waits only.
- No successor cancellation, repeated call or false pause. Record failure and retain the actual outcome.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go","apps/backend/internal/agentctl/server/process/manager.go","apps/backend/internal/agentctl/server/process/offline_budget.go","apps/backend/internal/agentctl/server/process/offline_budget_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_docker.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go","apps/backend/internal/agent/runtime/lifecycle/executor_plugin.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go","apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go","apps/backend/internal/orchestrator/turn_status_record.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"scenarios":[{"id":"offline-policy-recovery","ac":["AC-PLATFORM-REMOTE-CONTINUITY-004.1"],"owner":"06-offline-policy","setup":"Journaled and limited sessions with a one-minute profile and controlled clock","action":"Dispatch an 85-second turn, drop the stream, flap before 30 seconds, then repeat with a stable attachment","expected":"Only the eligible expired turn cancels once with its permission. Stable recovery resets the timer. Limited mode bounds tool waits only","check":"offline_budget_test.go / TestRemoteContinuityBudget","surfaces":[]},{"id":"offline-policy-failure","ac":["AC-PLATFORM-REMOTE-CONTINUITY-004.2"],"owner":"06-offline-policy","setup":"Journaled and limited sessions with a one-minute profile and controlled clock","action":"Race completion and a successor against expiry, fail cancellation and interrupt a sent tool call","expected":"No successor cancellation, repeated call or false pause. Record failure and retain the actual outcome","check":"offline_budget_test.go / TestRemoteContinuityBudget","surfaces":[]},{"id":"provider-budget","ac":["AC-PLATFORM-REMOTE-CONTINUITY-004.1"],"owner":"06-offline-policy","setup":"All six journaled launch variants plus limited controls","action":"Build requests with default and custom budgets and dispatch through the controlled clock","expected":"Each durable adapter supplies the selected budget and registers its dispatch. Limited adapters never promise cancellation","check":"lifecycle/offline_budget_test.go / TestRemoteContinuityBudgetAdapters","surfaces":[]}]}
```

## Verification

Run from the repository root. Use all scenario IDs as subcases. Confirm the named test actually ran and report any provider simulation separately from live evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process -count=1 -v -run 'TestRemoteContinuityBudget|OfflineBudget')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/offline_budget.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/offline_budget.go`
- `apps/backend/internal/agentctl/server/process/offline_budget_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_docker.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_plugin.go`
- `apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go`

## Dependencies

01-replay, 02-sprites, 03-remote-docker, 04-ssh-kubernetes, 05-plugins.

## Risks

Timing races can mislabel completed work. Save ordered decision, dispatch, cancel and terminal records.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- Rechecked the focused recovery tests after merging the updated journal and plugin schema from main. The plugin SDK race tests and vet passed with regenerated bindings. Provider fixtures do not establish unattended reliability.

- Repeated the budget adapter checks after retaining the Docker environment ID in the cleanup metadata.

- Repeated the process budget and lifecycle adapter cases after the Docker, SSH and Kubernetes request corrections. These checks use fixtures.

- Repeated the offline budget and provider request tests after changing the Kubernetes and SSH journal setup. The helper and adapter simulations passed. The eight-hour controller test remains in task 08.


- Implemented `OfflineCancellationSupported(metadata)` and the adapter budget/identity plumbing across Sprites, SSH, Remote Docker, Kubernetes and plugin launch requests, plus the controlled offline-budget clock seam in agentctl `process.Manager`.
- Scenario verification: `TestRemoteContinuityBudget` passed `offline-policy-recovery` (flapping does not extend the budget, stable attachment resets it, limited mode bounds tool waits only) and `offline-policy-failure` (completion race, cancel failure and successor fence). `TestRemoteContinuityBudgetAdapters` passed default/custom budgets for all journaled adapters and limited controls.
- Regression verification: focused lifecycle and agentctl process tests passed. Offline-budget terminal processing persists a pause marker only after the idempotent `paused_offline_budget` status record is written, clears it on later normal terminal, and projects `turn_disposition=paused`; `TestTurnStatusRecordBudgetCancelPersistsPauseAndNormalTerminalClearsIt` and projection paused case passed.
- Evidence boundary: the budget tests use controlled clocks and simulated transports. The real eight-hour cross-budget case is blocked in Task 08 because live provider infrastructure is unavailable.

```json
[{"id":"offline-policy-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"2ebb9543ad8a24ec31459d82e6bbeae50dccf6f3a1798d26964283dafc20da87","observed":"Controlled-clock process fixture passed offline-policy-recovery: flapping did not extend budget, expired eligible turn cancelled once, stable attachment reset clock, limited mode bounded tool waits only.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c"},"verdict":"pass"},{"id":"offline-policy-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"2ebb9543ad8a24ec31459d82e6bbeae50dccf6f3a1798d26964283dafc20da87","observed":"Controlled-clock process fixture passed offline-policy-failure: completion race not paused, cancel failure preserved outcome without retry, successor not cancelled.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c","apps/backend/internal/orchestrator/turn_status_record_test.go":"ff822018af373ffaba3dd78b8641e5c3359a8b7f0c53240e48386ce28c8b93de"},"verdict":"pass"},{"id":"provider-budget","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"2ebb9543ad8a24ec31459d82e6bbeae50dccf6f3a1798d26964283dafc20da87","observed":"Adapter fixture passed provider-budget: all journaled variants supplied default/custom budget and limited adapters never promised cancellation.","evidence":["apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go":"6d8eb5a36b05ee340f9e29af28109e8a017f9fa1a3001c22c6ceace190d1baf3","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go":"c9e78ff5bb81cd9b58198605f708b9c94dafbf35aa7ba8464116c1e778d53b00"},"verdict":"pass"},{"id":"offline-policy-recovery","attempt":2,"revision":"4f85385aceea-dirty","digest":"bf9bf50c50d59aed734f6c7355cdd44e7c5a438f98f47e1ae16b346cca9042fd","observed":"Controlled-clock process fixture passed offline-policy-recovery: flapping did not extend budget, expired eligible turn cancelled once, stable attachment reset clock, limited mode bounded tool waits only.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"offline-policy-failure","attempt":2,"revision":"4f85385aceea-dirty","digest":"bf9bf50c50d59aed734f6c7355cdd44e7c5a438f98f47e1ae16b346cca9042fd","observed":"Controlled-clock process fixture passed offline-policy-failure: completion race not paused, cancel failure preserved outcome without retry, successor not cancelled.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c","apps/backend/internal/orchestrator/turn_status_record_test.go":"ff822018af373ffaba3dd78b8641e5c3359a8b7f0c53240e48386ce28c8b93de"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"provider-budget","attempt":2,"revision":"4f85385aceea-dirty","digest":"bf9bf50c50d59aed734f6c7355cdd44e7c5a438f98f47e1ae16b346cca9042fd","observed":"Adapter fixture passed provider-budget: all journaled variants supplied default/custom budget and limited adapters never promised cancellation.","evidence":["apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go":"6d8eb5a36b05ee340f9e29af28109e8a017f9fa1a3001c22c6ceace190d1baf3","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go":"c9e78ff5bb81cd9b58198605f708b9c94dafbf35aa7ba8464116c1e778d53b00"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"offline-policy-recovery","attempt":3,"revision":"4a926a262d8b-dirty","digest":"f0262ca5bee72e2631c824d05dd04be74b1ead89bbcee531556a4434a4cb550f","observed":"Controlled-clock process fixture passed offline-policy-recovery: flapping did not extend budget, expired eligible turn cancelled once, stable attachment reset clock, limited mode bounded tool waits only.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"offline-policy-failure","attempt":3,"revision":"4a926a262d8b-dirty","digest":"f0262ca5bee72e2631c824d05dd04be74b1ead89bbcee531556a4434a4cb550f","observed":"Controlled-clock process fixture passed offline-policy-failure: completion race not paused, cancel failure preserved outcome without retry, successor not cancelled.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c","apps/backend/internal/orchestrator/turn_status_record_test.go":"ff822018af373ffaba3dd78b8641e5c3359a8b7f0c53240e48386ce28c8b93de"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"provider-budget","attempt":3,"revision":"4a926a262d8b-dirty","digest":"f0262ca5bee72e2631c824d05dd04be74b1ead89bbcee531556a4434a4cb550f","observed":"Adapter fixture passed provider-budget: all journaled variants supplied default/custom budget and limited adapters never promised cancellation.","evidence":["apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go":"6d8eb5a36b05ee340f9e29af28109e8a017f9fa1a3001c22c6ceace190d1baf3","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go":"c9e78ff5bb81cd9b58198605f708b9c94dafbf35aa7ba8464116c1e778d53b00"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"offline-policy-recovery","attempt":4,"revision":"e4e28697d0c7-dirty","digest":"b830c7a5140e0a92ad79d85f3e4fe122bb88c54d8eaf220d8222a7995041853e","observed":"Controlled-clock process fixture passed offline-policy-recovery: flapping did not extend budget, expired eligible turn cancelled once, stable attachment reset clock, limited mode bounded tool waits only.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"offline-policy-failure","attempt":4,"revision":"e4e28697d0c7-dirty","digest":"b830c7a5140e0a92ad79d85f3e4fe122bb88c54d8eaf220d8222a7995041853e","observed":"Controlled-clock process fixture passed offline-policy-failure: completion race not paused, cancel failure preserved outcome without retry, successor not cancelled.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c","apps/backend/internal/orchestrator/turn_status_record_test.go":"ff822018af373ffaba3dd78b8641e5c3359a8b7f0c53240e48386ce28c8b93de"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"provider-budget","attempt":4,"revision":"e4e28697d0c7-dirty","digest":"b830c7a5140e0a92ad79d85f3e4fe122bb88c54d8eaf220d8222a7995041853e","observed":"Adapter fixture passed provider-budget: all journaled variants supplied default/custom budget and limited adapters never promised cancellation.","evidence":["apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go":"6d8eb5a36b05ee340f9e29af28109e8a017f9fa1a3001c22c6ceace190d1baf3","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go":"c9e78ff5bb81cd9b58198605f708b9c94dafbf35aa7ba8464116c1e778d53b00"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"offline-policy-recovery","attempt":5,"revision":"bdcff2793096-dirty","digest":"44da6d9f293ad6b29fff7ec9dc415b4be97bf7bc30fc51bd7c34e53f1d2f15a1","observed":"Controlled-clock process fixture passed offline-policy-recovery: flapping did not extend budget, expired eligible turn cancelled once, stable attachment reset clock, limited mode bounded tool waits only.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"offline-policy-failure","attempt":5,"revision":"bdcff2793096-dirty","digest":"44da6d9f293ad6b29fff7ec9dc415b4be97bf7bc30fc51bd7c34e53f1d2f15a1","observed":"Controlled-clock process fixture passed offline-policy-failure: completion race not paused, cancel failure preserved outcome without retry, successor not cancelled.","evidence":["apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"sha256":{"apps/backend/internal/agentctl/server/process/remote_continuity_budget_test.go":"372203cea5aa8951eb2ecd3740fd98afc55459aef2f17ac87556c9d0a851b63c","apps/backend/internal/orchestrator/turn_status_record_test.go":"ff822018af373ffaba3dd78b8641e5c3359a8b7f0c53240e48386ce28c8b93de"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"provider-budget","attempt":5,"revision":"bdcff2793096-dirty","digest":"44da6d9f293ad6b29fff7ec9dc415b4be97bf7bc30fc51bd7c34e53f1d2f15a1","observed":"Adapter fixture passed provider-budget: all journaled variants supplied default/custom budget and limited adapters never promised cancellation.","evidence":["apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/offline_budget_test.go":"6d8eb5a36b05ee340f9e29af28109e8a017f9fa1a3001c22c6ceace190d1baf3","apps/backend/internal/agent/runtime/lifecycle/offline_budget.go":"c9e78ff5bb81cd9b58198605f708b9c94dafbf35aa7ba8464116c1e778d53b00"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."}]
```
