---
id: "01-require-running-evidence"
title: "Require evidence for running state"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-007
  - REQ-AGENTS-BACKGROUND-WORK-008
  - REQ-AGENTS-BACKGROUND-WORK-009
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.1
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-BACKGROUND-WORK-002.5
  - AC-AGENTS-BACKGROUND-WORK-005.1
  - AC-AGENTS-BACKGROUND-WORK-005.2
  - AC-AGENTS-BACKGROUND-WORK-005.3
  - AC-AGENTS-BACKGROUND-WORK-005.6
  - AC-AGENTS-BACKGROUND-WORK-005.8
  - AC-AGENTS-BACKGROUND-WORK-005.9
  - AC-AGENTS-BACKGROUND-WORK-007.1
  - AC-AGENTS-BACKGROUND-WORK-007.2
  - AC-AGENTS-BACKGROUND-WORK-007.3
  - AC-AGENTS-BACKGROUND-WORK-007.4
  - AC-AGENTS-BACKGROUND-WORK-007.6
  - AC-AGENTS-BACKGROUND-WORK-007.7
  - AC-AGENTS-BACKGROUND-WORK-008.2
  - AC-AGENTS-BACKGROUND-WORK-008.3
  - AC-AGENTS-BACKGROUND-WORK-009.1
  - AC-AGENTS-BACKGROUND-WORK-009.4
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/background-work-opencode.md
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
---

# Task 01. Require evidence for running state

## Summary

An unverified detached launch writes one Unknown history record on its first
projection. Owned live observations and terminal outcomes update the existing
workload projection. Prompted and automatic turns use the same rule.

## In scope

- Set the in-process `WorkloadRunObservation.LaunchOnly` marker in
  `buildObservationFromNormalized`. Rebuild it on replay from `Unverified`.
- Preserve work, run, launch call, origin, and the command-derived title.
- Apply the [writer precedence](../../specs/agents/system-design/background-work-opencode.md#workload-observation-precedence)
  in task service. Return the committed observation and whether it changed.
- Retire completed unverified launch calls at automatic completion or prompt
  takeover. Keep prompted and cancel cleanup and the outcome plugin claim.
- Require verified evidence before registering background activity in the
  orchestrator tool-call and tool-update paths.
- Replay the captured sequence through the existing desktop and phone specs.
- Update the OpenCode support note in the public agent inspection guide.

Task 02 owns existing stale rows. The OpenCode producer package owns new
live observation sources. Prompt and resume admission follow their existing
contracts.

## Acceptance

1. A completed launch tool with explicitly unverified liveness creates one
   Unknown job and run. Automatic completion retires the launch tracking.
   The session returns to input with no background hold from the launch.
   A successor prompt and verified siblings retain their own tracking.
2. With two unverified or terminal siblings and one verified live run,
   the count is one. A matching late exit retains actual outcome evidence.
   Replaying the launch preserves the exit, origin, and newer live states.
   A current-owner evidence-loss observation can move a live run to Unknown.
   A duplicate launch or same-state cleanup with the same data preserves its
   revision and produces no workload publication.
3. Desktop and phone expose the same count and History. The independent panel
   entry, visible detail actions, Back navigation, and the unsent draft work
   when the running chip disappears.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). Both views use committed
Unknown states under AC-AGENTS-BACKGROUND-WORK-005.1 and criteria 005.6,
005.8, and 005.9.

```text
UI-01 Desktop: Add panel > Background Work > History
  PR poller A   Unknown   Open

UI-02 Phone: Panels > Background Work > History
  PR poller A   Unknown  > detail > Back
```

## Verification

Start with `TestUnverifiedDetachedLaunchIsInspectionOnly`. Assert the first
projected state before any turn boundary. Assert the same state after the
automatic completion. Assert that the completed launch does not register a
background hold, parked attestation, or known-work hold for idle suspension.
The initial assertion detects the confirmed bug.

Add `TestOpenCodeAsyncTurnRetiresUnverifiedLaunches` to the adapter suite.
Assert that completed unverified calls leave `activeToolCalls` and handoff
tracking. Verify the scoped retirement on prompt takeover and a queued
generation-zero completion that arrives after takeover. Keep the plugin claim
and verified sibling. Check that the successor has no leftover capacity hold
from the retired call. The existing capacity tests cover unresolved work owned
by the current prompt.

In `TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence`, test the two
writer paths and stable revisions. Extend the existing committed-publication
test to check for no duplicate WebSocket event after legacy cleanup.

Extend the OpenCode mock fixture to emit the launch after the initial prompt
response. Reuse the async follow-up emitter pattern. Include an observation
barrier in the test so it can distinguish this launch from prompt-owned work.
Record the red result before the implementation and the green results below.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator ./internal/task/service -run '^(TestUnverifiedDetachedLaunchIsInspectionOnly|TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence|TestLegacyBackgroundWorkWireStillAttestsParked|TestExplicitlyUnverifiedWireCannotAttestParked|TestBackgroundWorkProjectionReplayAndSuccessor|TestBackgroundWorkPublicationCarriesCommittedProjection|TestOpenCodeCapacityUnresolvedBackgroundDoesNotDispatch)$' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/process -run '^(TestOpenCodeAsyncTurnRetiresUnverifiedLaunches|TestOpenCodeLegacyBackgroundUnknown|TestOpenCodeLegacySettlementLeavesVerifiedWorkAlone|TestCapacityContinuationFencesRetainedBackgroundShellEvidence|TestOpenCodePluginOutcomeDuringSuccessorPrompt|TestOpenCodePluginDurableAckCommitsOneJournalEvent|TestWireTerminalExitUpdatesBackgroundWorkAfterDelisting)$' -count=1)
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/opencode-background-work.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-opencode-background-work.spec.ts
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_background_work.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/background_work_compatibility_test.go`
- `apps/backend/internal/orchestrator/background_work_committed_projection_test.go`
- `apps/backend/internal/agentctl/types/streams/background_work_contract.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background_test.go`
- `apps/backend/internal/task/service/background_work.go`
- `apps/backend/internal/task/service/background_work_evidence_test.go` (new)
- `apps/backend/internal/task/service/background_work_identity_test.go`
- `apps/backend/internal/task/repository/sqlite/background_work.go`
- `apps/backend/internal/office/testharness/background_work.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_delivery_test.go`
- `apps/backend/cmd/mock-agent/opencode_background_fixture.go`
- `apps/web/e2e/tests/task/opencode-background-work.spec.ts`
- `apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts`
- `docs/public/agents-and-profiles.md`

## Dependencies and risks

This work order comes first. The stored `Unverified` marker distinguishes the
incident from existing adapter attestation. Keep the older wire omission
compatible. Classify the launch during normalization and merge it in task
service. API reads and WebSocket events then use the same committed data.
Scope adapter retirement to its captured owner. A stale completion must
preserve newer tool calls and unresolved retry evidence.

Parallelism is sequential.

## Inputs

- [Root cause and file boundaries](plan.md#technical-approach)
- [Shared projection](../../specs/agents/system-design/background-work.md#lifecycle-and-reconciliation)
- [OpenCode running evidence](../../specs/agents/system-design/background-work-opencode.md#running-evidence)
- [OpenCode launch tracking](../../specs/agents/system-design/background-work-opencode.md#retire-unverified-launch-tracking)
- [Plugin projection](../../specs/agents/system-design/opencode-kandev-plugin.md#projection-and-visible-results)

## Results

Implemented in the shared normalized projection, task-service writer, OpenCode
adapter retirement, and orchestrator background registration. The browser specs
were extended for the automatic-launch replay and the mixed verified sibling.

| Lifecycle case | Result |
| --- | --- |
| Pause, resume, and new prompt | `TestOpenCodeAsyncTurnRetiresUnverifiedLaunches` passed: the idle finalizer publishes Unknown before the synthetic completion, prompt takeover retires only the superseded launch, and a queued generation-zero launch after takeover is retired. |
| Restart and recovery | `TestUnverifiedDetachedLaunchIsInspectionOnly` passed with one Unknown workload and run; the desktop spec reloads and reasserts the same history with no running count. Retained backend repair belongs to Task 02. |
| Duplicate and stale delivery | `TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence` passed: duplicate launch and cleanup keep revision 1 and report no publication; late completion refines the same run; launch replay preserves the terminal outcome. |
| Ownership changes | The adapter test kept the plugin claim and verified sibling while retiring the generation-zero launch. Review follow-up added an empty-finalizer no-op plus native generation and workload identity guards against successor calls. |
| Concurrent work | The writer test kept one terminal sibling while moving only the owned run, and a delayed nonterminal observation kept its own run terminal outcome. The desktop spec adds one verified running sibling and counts one job. |
| Entry paths | The focused orchestrator, task-service, ACP, `acpv2`, and process suites passed; the backend build and changed-package Go lint passed. |

Commands:

```text
go test -trimpath -p 2 ./internal/orchestrator ./internal/task/service -run '^(TestUnverifiedDetachedLaunchIsInspectionOnly|TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence|TestLaunchOnlyFillsHistoryWithoutReplacingLiveState|TestLegacyBackgroundWorkWireStillAttestsParked|TestExplicitlyUnverifiedWireCannotAttestParked|TestBackgroundWorkProjectionReplayAndSuccessor|TestBackgroundWorkPublicationCarriesCommittedProjection|TestOpenCodeCapacityUnresolvedBackgroundDoesNotDispatch)$' -count=1
go test -trimpath -p 2 ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/process -run '^(TestOpenCodeAsyncTurnRetiresUnverifiedLaunches|TestOpenCodeLegacyBackgroundUnknown|TestOpenCodeLegacySettlementLeavesVerifiedWorkAlone|TestCapacityContinuationFencesRetainedBackgroundShellEvidence|TestOpenCodePluginOutcomeDuringSuccessorPrompt|TestOpenCodePluginDurableAckCommitsOneJournalEvent|TestWireTerminalExitUpdatesBackgroundWorkAfterDelisting)$' -count=1
make -C apps/backend build
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/opencode-background-work.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-opencode-background-work.spec.ts
```

All passed. The desktop spec passed both tests, the phone spec passed its
single test, and the full `internal/task/service`,
`internal/task/repository/sqlite`, `internal/orchestrator`, and ACP adapter
package suites also passed.
