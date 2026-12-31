---
id: "02-automation-events"
specification_version: 1
title: "Pushed automation changes"
status: done
wave: 2
depends_on:
  - "01-navigation-data"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-IDLE-LIVE-UPDATES-003
acceptance_criteria:
  - AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
  - AC-PLATFORM-IDLE-LIVE-UPDATES-003.2
  - AC-PLATFORM-IDLE-LIVE-UPDATES-003.3
  - AC-PLATFORM-IDLE-LIVE-UPDATES-003.4
system_design:
  - ../../specs/platform/system-design/idle-live-updates.md
---

# Task 02: Pushed automation changes

## Summary

Publish `automation.changed` for each definition change and run deletion. Then run the automation timer only while a run is open, a retry is pending, or a read failed.

## In scope

- Publish after commit from the sources in the design table.
- Forward two identifiers to the workspace through the existing broadcaster.
- Add the web handler, channel, and debounced refresh for navigation, the run list, and the detail page.
- Gate the navigation timer on active work or failure.

## Out of scope

- Pushing run status changes.
- Publishing for `last_triggered_at` updates.

## Acceptance

- Each source in the design table publishes once after commit, and a failed write publishes nothing.
- A user without workspace access receives no event.
- An idle, connected surface has no automation timer.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/specs/office/system-design/automation-run-recorded-events.md",
  "apps/backend/internal/events/types.go",
  "apps/backend/pkg/websocket/actions.go",
  "apps/backend/internal/automation/changed.go",
  "apps/backend/internal/automation/changed_test.go",
  "apps/backend/internal/automation/service.go",
  "apps/backend/internal/automation/managed_schedule_service.go",
  "apps/backend/internal/backendapp/orchestrator.go",
  "apps/backend/internal/gateway/websocket/automation_notifications.go",
  "apps/backend/internal/gateway/websocket/automation_notifications_test.go",
  "apps/backend/internal/gateway/websocket/system_notifications.go",
  "apps/web/lib/automation-changed.ts",
  "apps/web/lib/types/automation.ts",
  "apps/web/lib/types/backend.ts",
  "apps/web/lib/ws/handlers/automation-runs.ts",
  "apps/web/lib/ws/handlers/automation-runs.test.ts",
  "apps/web/components/runs/use-automation-changed.ts",
  "apps/web/components/runs/runs-list-page.tsx",
  "apps/web/components/runs/automation-detail-page.tsx",
  "apps/web/hooks/domains/sidebar/use-sidebar-shortcut-catalog.ts",
  "apps/web/hooks/domains/sidebar/use-shortcut-activity.ts",
  "apps/web/hooks/domains/sidebar/use-shortcut-activity.test.ts",
  "apps/backend/internal/automation/handlers.go",
  "apps/backend/internal/automation/handlers_runs_test.go",
  "apps/web/components/runs/automation-detail-page-polling.test.tsx",
  "apps/web/components/runs/use-automation-activity.ts",
  "apps/web/components/runs/use-debounced-automation-event.ts",
  "apps/web/components/runs/use-in-flight-refresh.ts",
  "apps/backend/internal/backendapp/main.go",
  "apps/web/components/runs/automation-detail-page-live.test.tsx",
  "apps/web/components/runs/automation-detail-page.test.tsx",
  "apps/web/components/runs/automation-rows.ts",
  "apps/web/components/runs/runs-list-page.test.tsx",
  "apps/web/components/runs/use-automation-activity.test.ts",
  "apps/web/components/runs/use-automation-run-recorded.ts",
  "apps/web/components/runs/use-workspace-runs.test.ts",
  "apps/web/components/runs/use-workspace-runs.ts",
  "apps/web/components/runs/automation-event-debounce.ts",
  "apps/web/components/runs/use-automation-changed.test.ts",
  "apps/web/src/locales/en/automations.json",
  "apps/web/src/locales/fr/automations.json",
  "apps/web/src/locales/ja/automations.json",
  "apps/web/src/locales/ko/automations.json",
  "apps/web/src/locales/pseudo/automations.json",
  "apps/web/src/locales/pt-pt/automations.json",
  "apps/web/src/locales/zh-cn/automations.json",
  "apps/web/src/locales/zh-hk/automations.json",
  "apps/web/src/locales/zh-tw/automations.json"
 ],
 "scenarios": [
  {
   "id": "publish-sources",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-003.1"
   ],
   "owner": "02-automation-events",
   "setup": "create one automation with a trigger and a run",
   "action": "run each change in the design table, and one failing update",
   "expected": "one event for each committed change and none for the failure",
   "check": "Go table test",
   "surfaces": []
  },
  {
   "id": "workspace-scope",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-003.3"
   ],
   "owner": "02-automation-events",
   "setup": "connect an owner and a foreign user with authentication enabled",
   "action": "publish a change with an extra field",
   "expected": "the owner receives two identifiers and the foreign user receives nothing",
   "check": "Go gateway test",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "active-timer",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-003.2"
   ],
   "owner": "02-automation-events",
   "setup": "load idle summaries",
   "action": "deliver a run-created event, then return summaries with an open run and later a finished one",
   "expected": "the timer starts from the event and stops when the run and its retries finish",
   "check": "Vitest with fake timers",
   "surfaces": []
  },
  {
   "id": "deleted-detail",
   "ac": [
    "AC-PLATFORM-IDLE-LIVE-UPDATES-003.4"
   ],
   "owner": "02-automation-events",
   "setup": "open the detail page of an automation",
   "action": "delete the automation",
   "expected": "the reads return NOT_FOUND, the page offers a way back to the list, and polling stops",
   "check": "Go handler test and Vitest with fake timers",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && env $(env | sed -n 's/^\(KANDEV_FEATURES_[A-Z0-9_]*\)=.*/-u \1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile|ReportADeletedAutomationAsNotFound' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)
(cd apps/web && pnpm run typecheck)
```

## Files likely touched

- `apps/backend/internal/events/types.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/automation/changed.go`
- `apps/backend/internal/automation/changed_test.go`
- `apps/backend/internal/automation/service.go`
- `apps/backend/internal/automation/managed_schedule_service.go`
- `apps/backend/internal/backendapp/orchestrator.go`
- `apps/backend/internal/gateway/websocket/automation_notifications.go`
- `apps/backend/internal/gateway/websocket/automation_notifications_test.go`
- `apps/backend/internal/gateway/websocket/system_notifications.go`
- `apps/web/lib/automation-changed.ts`
- `apps/web/lib/types/automation.ts`
- `apps/web/lib/types/backend.ts`
- `apps/web/lib/ws/handlers/automation-runs.ts`
- `apps/web/lib/ws/handlers/automation-runs.test.ts`
- `apps/web/components/runs/use-automation-changed.ts`
- `apps/web/components/runs/runs-list-page.tsx`
- `apps/web/components/runs/automation-detail-page.tsx`
- `apps/web/hooks/domains/sidebar/use-sidebar-shortcut-catalog.ts`
- `apps/web/hooks/domains/sidebar/use-shortcut-activity.ts`
- `apps/web/hooks/domains/sidebar/use-shortcut-activity.test.ts`

## Dependencies

Task 01, which supplies the one owner that receives the event.

## Risks

- A delete must resolve the workspace before it removes the row.
- Agent profile removal calls the store directly from `internal/backendapp/orchestrator.go`, so it needs its own publish call.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/platform/system-design/idle-live-updates.md): Automation events.
- `run_recorded.go` and `use-automation-run-recorded.ts` for the event pattern.

## Results

Implemented in the working tree and corrected after review. Final verification:
exact Task 02 Go test command passed; exact Task 02 Vitest command passed (29
files, 296 tests); Task 01 Vitest suite passed (54 files, 567 tests); full Go
tests for `internal/automation` and `internal/gateway/websocket` passed;
`pnpm install --frozen-lockfile`, typecheck, oxlint, `gofmt -l`, and
`git diff --check` passed.

Automation service, trigger, managed schedule, workspace delete, agent profile
disable, and run cleanup writes publish `automation.changed` after commit, with
partial delete/create failure publication, idempotent replay silence, and
warn-and-continue publish failures. A committed delete now publishes when a
later cleanup step errors; a committed create publishes when trigger creation
fails, and creation still succeeds as it did before this change. The gateway forwards only
`workspace_id` and `automation_id` to workspace members. Web handlers and
debounced consumers refresh navigation, runs list, and detail page; not-found
automation reads drop retained data and stop polling; run pages return combined
promises and reuse in-flight reads; shared debounced-event and in-flight refresh
helpers remove duplication.

Coordinator review corrections:

- `automation.get`, `automation.runs.list`, and `automation.summary` return
  `NOT_FOUND` for a deleted automation. They returned an internal error before,
  so the page kept polling. `TestWsAutomationReadsReportADeletedAutomationAsNotFound`
  covers the server response.
- The run list and detail pages read on reconnect and on return to the foreground.
- The detail page subscribes with the active workspace, so a change during its
  first read is not missed.

No commit or publication performed.

Step 2 final-tree verification: exact Task 02 Go command passed; exact Task 02
Vitest command passed (29 files, 299 tests); `(cd apps/web && pnpm run typecheck)`
passed.

```json
[
 {
  "id": "publish-sources",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "dbbd233ad7d644543fb1047481c74144c26d0adc2c61dd9b3b868816acaa54d2",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Exact Go command passed for internal/automation, internal/gateway/websocket, and internal/backendapp (no backendapp matching tests): table tests cover post-commit AutomationChanged sources and failed writes publishing nothing.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go.log": "771a450bdbe509a212dd60480cd4d2bd08e70cb13bc03e18eadc85b4136f0a60"
  },
  "verdict": "pass"
 },
 {
  "id": "workspace-scope",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "dbbd233ad7d644543fb1047481c74144c26d0adc2c61dd9b3b868816acaa54d2",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Exact Go command passed: gateway tests cover workspace-scoped owner delivery and foreign users receiving no event, with identifiers only.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go.log": "771a450bdbe509a212dd60480cd4d2bd08e70cb13bc03e18eadc85b4136f0a60"
  },
  "verdict": "pass"
 },
 {
  "id": "active-timer",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "dbbd233ad7d644543fb1047481c74144c26d0adc2c61dd9b3b868816acaa54d2",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "Vitest passed (29 files, 299 tests): fake-timer tests cover timer start from automation.run-created and stop when runs and pending retries finish.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest.log": "c8c27295c2fed0d4637636bc07b9af2fee4884cd26ff094e1f5895730d9eddc1"
  },
  "verdict": "pass"
 },
 {
  "id": "deleted-detail",
  "attempt": 1,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "dbbd233ad7d644543fb1047481c74144c26d0adc2c61dd9b3b868816acaa54d2",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp) ; (cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "Go handler tests passed and Vitest passed (29 files, 299 tests): deleted automation reads return NOT_FOUND, the detail page drops retained data and shows the missing state, and polling stops.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go.log": "771a450bdbe509a212dd60480cd4d2bd08e70cb13bc03e18eadc85b4136f0a60",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest.log": "c8c27295c2fed0d4637636bc07b9af2fee4884cd26ff094e1f5895730d9eddc1"
  },
  "verdict": "pass"
 },
 {
  "id": "publish-sources",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "5df00d81b83f12748b0b677749ad3af2c4bbd01e23171637bbf8397b9df9c818",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Exact Go command passed for internal/automation, internal/gateway/websocket, and internal/backendapp (no backendapp matching tests): table tests cover post-commit AutomationChanged sources and failed writes publishing nothing.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r2.log": "42a88a93ddd419f5edef428ce2a74a88ba06d61cb36a817aae4b7b761c0701aa"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "workspace-scope",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "5df00d81b83f12748b0b677749ad3af2c4bbd01e23171637bbf8397b9df9c818",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Exact Go command passed: gateway tests cover workspace-scoped owner delivery and foreign users receiving no event, with identifiers only.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r2.log": "42a88a93ddd419f5edef428ce2a74a88ba06d61cb36a817aae4b7b761c0701aa"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "active-timer",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "5df00d81b83f12748b0b677749ad3af2c4bbd01e23171637bbf8397b9df9c818",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "Vitest passed (29 files, 299 tests): fake-timer tests cover timer start from automation.run-created and stop when runs and pending retries finish.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r2.log": "03d53c86cb2b5d4fb20b733b06cb157d7ff40099da55b08c6d8e641aa59cdade"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "deleted-detail",
  "attempt": 2,
  "revision": "1e9e5bc4f22e2578f5ab2d014a643ee75b74f97c+dirty",
  "digest": "5df00d81b83f12748b0b677749ad3af2c4bbd01e23171637bbf8397b9df9c818",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp) ; (cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "Go handler tests passed and Vitest passed (29 files, 299 tests): deleted automation reads return NOT_FOUND, the detail page drops retained data and shows the missing state, and polling stops.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r2.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r2.log": "42a88a93ddd419f5edef428ce2a74a88ba06d61cb36a817aae4b7b761c0701aa",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r2.log": "03d53c86cb2b5d4fb20b733b06cb157d7ff40099da55b08c6d8e641aa59cdade"
  },
  "verdict": "pass",
  "resolution": "Declared the amended specification documents as inputs of this order and reran its checks. Product code did not change after attempt 1."
 },
 {
  "id": "publish-sources",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "f52d0c99cde1e6cbea51fb07949b31f64a52a89919c9813263df747533737fca",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Automation and gateway packages passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r3.log": "97e4215d1e1812d42aaef193c8d3558cfb2eae35351a2f77cbb6a273fd8482e7"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "workspace-scope",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "f52d0c99cde1e6cbea51fb07949b31f64a52a89919c9813263df747533737fca",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Automation and gateway packages passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r3.log": "97e4215d1e1812d42aaef193c8d3558cfb2eae35351a2f77cbb6a273fd8482e7"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "active-timer",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "f52d0c99cde1e6cbea51fb07949b31f64a52a89919c9813263df747533737fca",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "29 files and 299 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r3.log": "973f4161d5901e71a7192d6eb6e76a645a195aa7ad304c1bae45a4551dab0c9a"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "deleted-detail",
  "attempt": 3,
  "revision": "9d1780ff190b884e8bcccf90f2dcfe0bb518423f+dirty",
  "digest": "f52d0c99cde1e6cbea51fb07949b31f64a52a89919c9813263df747533737fca",
  "command": "(cd apps/backend && env $(env | sed -n 's/^\\(KANDEV_FEATURES_[A-Z0-9_]*\\)=.*/-u \\1/p') go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp) ; (cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "Go packages passed; 29 files and 299 web tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r3.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-r3.log": "97e4215d1e1812d42aaef193c8d3558cfb2eae35351a2f77cbb6a273fd8482e7",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-r3.log": "973f4161d5901e71a7192d6eb6e76a645a195aa7ad304c1bae45a4551dab0c9a"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package. Reran the checks on the final tree."
 },
 {
  "id": "publish-sources",
  "attempt": 4,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "65bd0f9b4079d1d10588ef9c10a23511b1741c40b2780f0b06f312cd06f2431d",
  "command": "(cd apps/backend && go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Automation, gateway and backend application packages passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-fx.log": "05e42059ca234a557224df3a3a7d67c581d1312006bdcea8b087ff5dd324c200"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 },
 {
  "id": "workspace-scope",
  "attempt": 4,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "65bd0f9b4079d1d10588ef9c10a23511b1741c40b2780f0b06f312cd06f2431d",
  "command": "(cd apps/backend && go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)",
  "observed": "Automation, gateway and backend application packages passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-fx.log": "05e42059ca234a557224df3a3a7d67c581d1312006bdcea8b087ff5dd324c200"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 },
 {
  "id": "active-timer",
  "attempt": 4,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "65bd0f9b4079d1d10588ef9c10a23511b1741c40b2780f0b06f312cd06f2431d",
  "command": "(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "29 files and 299 tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-fx.log": "b43a6ada3b856031d7d82ecea17ad7b6c5b6f531568a7105a8ed53c111767d3e"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 },
 {
  "id": "deleted-detail",
  "attempt": 4,
  "revision": "a58f09b204e27ae43e23db8565331332687b7602+dirty",
  "digest": "65bd0f9b4079d1d10588ef9c10a23511b1741c40b2780f0b06f312cd06f2431d",
  "command": "(cd apps/backend && go test -trimpath -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile' ./internal/automation ./internal/gateway/websocket ./internal/backendapp) ; (cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/ws/handlers/automation-runs.test.ts hooks/domains/sidebar/ components/runs/)",
  "observed": "Go packages passed; 29 files and 299 web tests passed.",
  "evidence": [
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-fx.log",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-fx.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/idle-live-updates/task02-go-fx.log": "05e42059ca234a557224df3a3a7d67c581d1312006bdcea8b087ff5dd324c200",
   "~/.cache/kdev-control/runs/idle-live-updates/task02-vitest-fx.log": "b43a6ada3b856031d7d82ecea17ad7b6c5b6f531568a7105a8ed53c111767d3e"
  },
  "verdict": "pass",
  "resolution": "The specification, scenario inputs and base commit changed when Tasks 07 and 08 joined the package, and this fixup changed two shared files. Reran the checks on the final tree."
 }
]
```

## Expanded checks

The receipts above keep the Go command as it was executed. The Verification
command above adds `ReportADeletedAutomationAsNotFound` to its `-run` filter.
That expanded filter ran separately and is not a receipt:

- Command: `(cd apps/backend && env $(env | sed -n 's/^\(KANDEV_FEATURES_[A-Z0-9_]*\)=.*/-u \1/p') go test -trimpath -count=1 -run 'AutomationChanged|AutomationRunCreated|RunRecorded|DisableByAgentProfile|ReportADeletedAutomationAsNotFound' ./internal/automation ./internal/gateway/websocket ./internal/backendapp)`
- Revision: Go sources at `dbc3f345c5`. `-count=1` disables the Go test cache.
- Result: pass. `internal/automation` and `internal/gateway/websocket` ran their tests. `internal/backendapp` matched no tests.
- Evidence: `~/.cache/kdev-control/runs/idle-live-updates/task02-go-expanded.log` (sha256 `fde35c6f43811f878879d4f343e82d53906c51edb0cd12937cd9d6cbfe6cd057`)
