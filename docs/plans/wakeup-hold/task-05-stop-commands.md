---
id: "05-stop-commands"
specification_version: 1
title: "List and stop commands left running"
status: done
wave: 4
depends_on: []
finishes_after: ["04-hold-controls"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-003
acceptance_criteria:
  - AC-AGENTS-WAKEUP-HOLD-003.1
  - AC-AGENTS-WAKEUP-HOLD-003.2
  - AC-AGENTS-WAKEUP-HOLD-003.3
  - AC-AGENTS-WAKEUP-HOLD-003.4
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
---

# Task 05: List and stop commands left running

## Summary

Show commands that survived Stop, including those the agent did not report, and let
the user end one safely. The hold already prevents the exit from waking the agent.

## In scope

- Process-group listing in agentctl with opaque handles, and a client method.
- Capture a best-effort process-group snapshot before agent stdin closes; prove
  ownership through live descent, a previously recorded identity or the provider
  workload marker. `KANDEV_SESSION_ID` is not ownership evidence.
- Exact, unambiguous matching to reported shell jobs.
- Revalidate the same leader identity and its membership in the current verified
  inventory before each signal; stop through the existing `stop` action and
  receipts.
- Unknown-process notice, Stop command control, locales and docs.

## Out of scope

- Ending commands automatically or outside a hold.
- Windows process inspection and output of unreported commands.

## Acceptance

1. Only the selected command's group exits; the agent and siblings keep running.
2. PID reuse, ambiguity or an excluded process never receives a signal.
3. Unknown inspection is never shown as nothing running.

## ASCII UI preview

UI-04. Job detail while held. AC-AGENTS-WAKEUP-HOLD-003.1 to .4. Phone uses the
existing full-height detail with the same action order.

```text
Running   scripts/pr-await 6171                [Stop command]
Not reported by the agent. Output unavailable.
```

When processes cannot be inspected, the overview shows
"Kandev cannot check for other running commands here."

Order, grouping and actions are requirements. Spacing and icons are illustrative.
The chat is the only scroll owner. Phone targets are at least 44px.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/mock-agent/scenarios.go","apps/backend/cmd/mock-agent/wakeup_hold_commands_fixture.go","apps/backend/cmd/mock-agent/wakeup_hold_process_other.go","apps/backend/cmd/mock-agent/wakeup_hold_process_unix.go","apps/backend/internal/agent/runtime/agentctl/background_probe.go","apps/backend/internal/agent/runtime/agentctl/client_background_work.go","apps/backend/internal/agent/runtime/agentctl/client_background_work_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_background_work.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go","apps/backend/internal/agentctl/server/adapter/transport/acp/tool_call_update_test.go","apps/backend/internal/agentctl/server/api/agent_background.go","apps/backend/internal/agentctl/server/api/agent_background_test.go","apps/backend/internal/agentctl/server/api/server.go","apps/backend/internal/agentctl/server/process/managed_startup_evidence.go","apps/backend/internal/agentctl/server/process/manager.go","apps/backend/internal/agentctl/server/process/probe/groups.go","apps/backend/internal/agentctl/server/process/probe/groups_ownership_test.go","apps/backend/internal/agentctl/server/process/probe/groups_test.go","apps/backend/internal/agentctl/server/process/probe/mcp_process_matching.go","apps/backend/internal/agentctl/server/process/probe/probe.go","apps/backend/internal/agentctl/server/process/probe/processtable_darwin.go","apps/backend/internal/agentctl/server/process/probe/processtable_linux.go","apps/backend/internal/agentctl/server/process/probe/processtable_other.go","apps/backend/internal/agentctl/server/process/probe/provider.go","apps/backend/internal/agentctl/server/process/probe/provider_platform.go","apps/backend/internal/agentctl/server/process/probe/provider_platform_test.go","apps/backend/internal/agentctl/server/process/provider_start.go","apps/backend/internal/agentctl/server/process/provider_stop.go","apps/backend/internal/agentctl/server/process/turn_process_group.go","apps/backend/internal/agentctl/server/process/turn_process_group_inventory.go","apps/backend/internal/agentctl/server/process/turn_process_group_linux_test.go","apps/backend/internal/agentctl/server/process/turn_process_group_other_test.go","apps/backend/internal/agentctl/server/process/turn_process_group_ownership_test.go","apps/backend/internal/agentctl/server/process/turn_process_group_test.go","apps/backend/internal/agentctl/server/process/wakeup_hold_control_test.go","apps/backend/internal/agentctl/types/streams/background_work.go","apps/backend/internal/agentctl/types/streams/tool_payload.go","apps/backend/internal/agentctl/types/streams/turn_process_group.go","apps/backend/internal/orchestrator/event_handlers_background_work.go","apps/backend/internal/orchestrator/launch_failure_replay_test.go","apps/backend/internal/orchestrator/turn_process_group_background_work_test.go","apps/backend/internal/orchestrator/watcher/watcher.go","apps/backend/internal/task/handlers/background_work_handlers.go","apps/backend/internal/task/service/background_work_actions.go","apps/backend/internal/task/service/background_work_actions_test.go","apps/backend/internal/task/service/background_work_process_groups.go","apps/backend/internal/task/service/background_work_process_groups_test.go","apps/backend/internal/task/service/service.go","apps/web/components/task/chat/background-work/background-work-chip.tsx","apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx","apps/web/components/task/chat/background-work/background-work-overview.tsx","apps/web/components/task/chat/background-work/background-work-panel.test.tsx","apps/web/components/task/chat/background-work/background-work-panel.tsx","apps/web/e2e/helpers/api-client.ts","apps/web/e2e/tests/task/mobile-wakeup-hold-commands.spec.ts","apps/web/e2e/tests/task/wakeup-hold-commands.spec.ts","apps/web/e2e/tests/task/wakeup-hold-helpers.ts","apps/web/hooks/domains/session/use-background-work.test.ts","apps/web/hooks/domains/session/use-background-work.ts","apps/web/lib/api/domains/background-work-api.ts","apps/web/lib/background-work/turn-process-groups.test.ts","apps/web/lib/background-work/turn-process-groups.ts","apps/web/lib/state/app-state-types.ts","apps/web/lib/state/slices/session-runtime/background-output-window.ts","apps/web/lib/state/slices/session-runtime/background-work-clear-window.test.ts","apps/web/lib/state/slices/session-runtime/session-runtime-background-work.ts","apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts","apps/web/lib/state/slices/session-runtime/types.ts","apps/web/lib/types/background-work.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","docs/decisions/2026-12-24-wakeup-hold-after-stop.md","docs/public/agents-and-profiles.md"],"scenarios":[{"id":"list-groups","ac":["AC-AGENTS-WAKEUP-HOLD-003.1","AC-AGENTS-WAKEUP-HOLD-003.3"],"owner":"05-stop-commands","setup":"Real process tree with agent, helper, MCP server, two shells in own groups, a same-session unmarked terminal, and an earlier shell","action":"List from the turn start, stop the agent after a pre-stop snapshot, then list again; repeat with an unreadable table","expected":"Only owned shell groups are listed; the terminal, MCP and earlier shell are excluded. Exact-command matching uses turn_started_at for same-turn workloads even when their reported timestamp follows process creation. After stop, verified captured rows remain with unknown status; an unreadable table is unknown.","check":"TestMatchConfiguredMCPProcessRecognizesNpxLaunchers, TestListTurnProcessGroupsExcludesNpxTitleLauncherAndOwnGroupChild, TestListTurnProcessGroupsUnreadableMCPAncestorMakesInventoryIncomplete, TestListTurnProcessGroupsExcludesReparentedNpxServerAsUnknown, TestListTurnProcessGroups_UsesAgentMarkerForDetachedOwnership, and TestStopTurnProcessGroup_AfterAgentStopCapturesAndStopsOnUnix on macOS and Linux","surfaces":[]},{"id":"stop-group","ac":["AC-AGENTS-WAKEUP-HOLD-003.2","AC-AGENTS-WAKEUP-HOLD-003.3","AC-AGENTS-WAKEUP-HOLD-003.4"],"owner":"05-stop-commands","risk":"high","cadence":"early","setup":"Two independent shell groups, an unmarked terminal carrying the same session ID, a shell in the agent's group, stale and reused-identity handles, a replacement agent generation, and a shell that ignores SIGTERM","action":"Stop one captured group after the agent exits, refresh inventory so an older handle is no longer verified, try each invalid or old-generation handle, and stop an agent whose shell shares its process group","expected":"On macOS and Linux, the selected captured tree exits while its sibling and terminal stay live; a shell in the agent group exits with it and is not listed; invalid, stale-inventory, and old-generation handles send no signal; success requires confirmed group exit.","check":"TestStopTurnProcessGroup_AfterAgentStopCapturesAndStopsOnUnix, TestStopTurnProcessGroup_AgentGroupShellEndsWithAgent, and TestNewAgentProcessGenerationRejectsOldTurnProcessGroupHandles with real processes; TestStopTurnProcessGroup_StopsOnlySelectedGroup","surfaces":[]},{"id":"stop-journey","ac":["AC-AGENTS-WAKEUP-HOLD-003.1","AC-AGENTS-WAKEUP-HOLD-003.2","AC-AGENTS-WAKEUP-HOLD-003.4"],"owner":"05-stop-commands","setup":"Mock agent held with one reported and one unreported real child command while a desktop or phone Terminal remains open","action":"Open jobs, confirm the exact two command groups, stop the unreported command, and reload","expected":"The unreported row ends, the reported sibling and terminal remain, and the agent does not wake. The incomplete-inventory notice appears only when the process-group result is unknown.","check":"Playwright wakeup-hold-commands.spec.ts and mobile-wakeup-hold-commands.spec.ts with UI review; use-background-work.test.ts: shares the winning held process-group snapshot between chip and panel hooks","surfaces":["desktop/list","desktop/detail","phone/detail"]}]}
```

## Verification

The highest risk is signalling the wrong process. Prove `stop-group` with real
processes before any UI work. Run the process tests on macOS locally and confirm the
Linux result in CI.

```bash
(cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/probe -run '^(TestMatchConfiguredMCPProcessRecognizesNpxLaunchers|TestListTurnProcessGroupsExcludesNpxTitleLauncherAndOwnGroupChild|TestListTurnProcessGroupsUnreadableMCPAncestorMakesInventoryIncomplete|TestListTurnProcessGroupsExcludesReparentedNpxServerAsUnknown|TestListTurnProcessGroups_UsesAgentMarkerForDetachedOwnership)$')
(cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground')
(cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp -run '^TestConvertToolCallUpdateCarriesStartedAtIntoBackgroundWork$')
(cd apps/backend && go test -v -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/agent/runtime/lifecycle -run 'TurnProcessGroup|BackgroundWork|WakeupHold')
(cd apps/web && pnpm test components/task/chat/background-work && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold-commands.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold-commands.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/probe/groups.go`
- `apps/backend/internal/agentctl/server/process/probe/provider_platform.go`
- `apps/backend/internal/agentctl/server/process/turn_process_group.go`
- `apps/backend/internal/agentctl/server/process/turn_process_group_inventory.go`
- `apps/backend/internal/agentctl/server/process/provider_stop.go`
- `apps/backend/internal/task/service/background_work_process_groups.go`
- `apps/backend/internal/agentctl/server/api/agent_background.go`
- `apps/web/components/task/chat/background-work/background-work-panel.tsx`

## Dependencies

04-hold-controls provides the held UI and fixture.

## Risks

- On macOS, a command that reparented before agentctl recorded it and hides its
  environment cannot be listed or stopped.
- A command that starts after the pre-stop snapshot can be omitted from the
  unknown-status result.
- A command line can contain secrets; apply redaction before it leaves agentctl.

## Parallelism

`sequential`

## Inputs

- [Surviving commands](../../specs/agents/system-design/wakeup-hold.md#surviving-commands)
- [Decision](../../decisions/2026-12-24-wakeup-hold-after-stop.md)

## Results

```json
[
  {
    "id": "list-groups",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "d37f602b3b264756b67b7b635660599f62c29491b8fcbe6acdff280ac763ab44",
    "command": "cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'",
    "observed": "macOS real-process tests passed. Descendant groups were captured before stop and remained listable with unknown status afterward; same-session unmarked terminal groups were excluded. Marker-read errors kept verified rows and reported an incomplete inventory. Same-turn workload matching used the turn start bound.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-final-process-20261225.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-refresh-acp-20261224.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-refresh-service-20261224.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-final-process-20261225.log": "bc292025d979c79383aedc9be67447a7cf517455b60dbf53932a4e767fcd6b55",
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-refresh-acp-20261224.txt": "f5e11120d6680cbb67873f5b8561964f3f9fe8a52457146ade6ebf5bd1d63d26",
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-refresh-service-20261224.txt": "3deafaa2954635a677cd2679acef8286bc1445cb254088ce932e444b09fdb6cb"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-group",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "d37f602b3b264756b67b7b635660599f62c29491b8fcbe6acdff280ac763ab44",
    "command": "cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'",
    "observed": "Real-process tests passed for stopping one captured group after agent exit while its sibling and same-session unmarked terminal survived; agent-group shell retirement, stale inventory and generation handles, PID-reuse identity rejection, and stop confirmation also passed.",
    "evidence": ["~/.cache/kdev-control/runs/wakeup-hold/task-05-final-process-20261225.log"],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-final-process-20261225.log": "bc292025d979c79383aedc9be67447a7cf517455b60dbf53932a4e767fcd6b55"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-journey",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "d37f602b3b264756b67b7b635660599f62c29491b8fcbe6acdff280ac763ab44",
    "command": "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/opencode-background-work.spec.ts tests/task/wakeup-hold-commands.spec.ts; CAPTURE_PR_ASSETS=true pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-opencode-background-work.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts",
    "observed": "The desktop command journey and all four current phone tests passed. The desktop list showed exactly two surviving command groups with the Terminal open; stopping the unreported command left the reported sibling and held session intact. The phone detail exposed the same Stop action.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-desktop.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-phone-20261225.log",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-desktop.log": "b79f1e1bf3f43f33756f55296163a19583ab0a3e949f2fd0ad81510a044d74f6",
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-phone-20261225.log": "24a0e105bb2d05616f3f499d1303c9eb734c75e6c1ac8131452f3ec38873dcdb",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png": "2e5b6a99c4c14071d8a7f2581fadf21a4be93caf070abef47566b24d1c578c86",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png": "1000c58543d9abe958096fc27b24a3474ab379f2bf599e12c93fe7ad82180012",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png": "57d6bc834618c9540ab24867c2c8850f25e6bcadb498ebf6b9313c3a17d73cd7"
    },
    "proof_environment": "Local macOS host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/list": {
        "capture": "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both surviving groups are listed with the incomplete-inventory notice while the Terminal remains open.",
        "visual_verdict": "pass",
        "visual": "The two command rows, status badges and notice are readable at desktop width."
      },
      "desktop/detail": {
        "capture": "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected command has one clear Stop command action.",
        "visual_verdict": "pass",
        "visual": "Command identity, shell state and Stop action are visible without crowding."
      },
      "phone/detail": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone detail puts Stop command directly beside the selected command state.",
        "visual_verdict": "pass",
        "visual": "The Stop target is touch-sized and the command detail fits without horizontal overflow."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "list-groups",
    "attempt": 2,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "00de9ce0c8bcb52db27d785703678affb5bf32b8b50e6285c14532cabf850700",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/probe -run '^(TestMatchConfiguredMCPProcessRecognizesNpxLaunchers|TestListTurnProcessGroupsExcludesNpxTitleLauncherAndOwnGroupChild|TestListTurnProcessGroupsUnreadableMCPAncestorMakesInventoryIncomplete|TestListTurnProcessGroupsExcludesReparentedNpxServerAsUnknown|TestListTurnProcessGroups_UsesAgentMarkerForDetachedOwnership)$'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'",
    "observed": "The MCP launcher table and inventory ownership tests passed with the race detector on macOS and Linux. Exact npx/npm/interpreter matches exclude descendants across process groups; uncertain and reparented matches are excluded and mark inventory incomplete. An unreadable PID unrelated to any listed row does not make the inventory incomplete.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task05-macos-probe-final.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task05-macos-integrated-final.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/linux-task05-race-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task05-macos-probe-final.log": "1cbf0390ec4af306ba8c97b2165df37c09fb9d8ae81d8616be2b7c963e74f298",
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task05-macos-integrated-final.log": "9fec30445408d5fab99ab30bd928796de4c1d837651ef0c0238942484f877498",
      "~/.cache/kdev-control/runs/wakeup-hold/final/linux-task05-race-final.log": "1fb228dac75a911278700e34b8c91371ff608e6bd43826443d3afd383b9f0bad"
    },
    "verdict": "pass",
    "resolution": "Reran the focused launcher, ownership and inventory regressions on both supported Unix process-table implementations."
  },
  {
    "id": "stop-group",
    "attempt": 2,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "00de9ce0c8bcb52db27d785703678affb5bf32b8b50e6285c14532cabf850700",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'",
    "observed": "Real-process macOS and Linux checks passed: only the selected captured group stopped; its sibling and same-session unmarked terminal stayed live; an agent-group child ended with the agent and was not listed; stale inventory, generation and identity handles were rejected; success required confirmed group exit.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task05-macos-integrated-final.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/linux-task05-race-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task05-macos-integrated-final.log": "9fec30445408d5fab99ab30bd928796de4c1d837651ef0c0238942484f877498",
      "~/.cache/kdev-control/runs/wakeup-hold/final/linux-task05-race-final.log": "1fb228dac75a911278700e34b8c91371ff608e6bd43826443d3afd383b9f0bad"
    },
    "verdict": "pass",
    "resolution": "Reran the real-process signal and identity checks on macOS and Linux after the process-fixture correction."
  },
  {
    "id": "stop-journey",
    "attempt": 2,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "00de9ce0c8bcb52db27d785703678affb5bf32b8b50e6285c14532cabf850700",
    "command": "export KANDEV_RUN_QUIET_DIR=\"$HOME/.cache/kdev-control/runs/wakeup-hold/final\"; export CAPTURE_PR_ASSETS=true; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts tests/task/opencode-background-work.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts tests/task/mobile-opencode-background-work.spec.ts",
    "observed": "The fresh desktop and phone E2E runs passed all ten tests. The command list showed the two surviving groups and incomplete-inventory notice while Terminal stayed open; Stop command ended only the unreported command and the held session remained idle. Inspected list, detail and phone captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.pes3atH0.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.397PcwoJ.log",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.pes3atH0.log": "a5be36fff77b2118ca1a87850ba8afebab1f2c140f19f96700c26fec519fd966",
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.397PcwoJ.log": "5b60fa1e0c2b3d400f9bd15bb7043061528fbf1d2e683eb4b62891cc646728fa",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png": "b79eed21399ebaecc6c7da0bb019f7a37cbf08f69981f943fa03787fea9f3f9c",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png": "945a56290890986d72ef1ad3bbb34f22a25e22af699504655c99fe9da3685ce7",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png": "57d6bc834618c9540ab24867c2c8850f25e6bcadb498ebf6b9313c3a17d73cd7"
    },
    "proof_environment": "Local macOS host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/list": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "The two rows are directly visible while the open Terminal remains available.",
        "visual_verdict": "pass",
        "visual": "Both command identities and the incomplete-inventory notice are readable."
      },
      "desktop/detail": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected command has one clear Stop command action.",
        "visual_verdict": "pass",
        "visual": "Command identity, running state and Stop action remain legible."
      },
      "phone/detail": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stop command is available beside the selected command state.",
        "visual_verdict": "pass",
        "visual": "The touch-sized action and command details fit the phone surface."
      }
    },
    "verdict": "pass",
    "resolution": "Rebuilt and reran the desktop and phone journeys against current assets and durable logs."
  }
  ,
  {
    "id": "list-groups",
    "attempt": 3,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "4860fb3506d2e74556587c45cdee3a55dd21c71a3de758f94774771752f088a8",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/probe -run '^(TestMatchConfiguredMCPProcessRecognizesNpxLaunchers|TestListTurnProcessGroupsExcludesNpxTitleLauncherAndOwnGroupChild|TestListTurnProcessGroupsUnreadableMCPAncestorMakesInventoryIncomplete|TestListTurnProcessGroupsExcludesReparentedNpxServerAsUnknown|TestListTurnProcessGroups_UsesAgentMarkerForDetachedOwnership)$'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'",
    "observed": "The npx/npm exec title, interpreter-script and cache-matching table passed. Exact launchers and descendants were excluded; uncertain and reparented cache processes were excluded and marked incomplete. An unreadable process unrelated to a listed row did not make inventory incomplete.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-probe.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-process-api-orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-probe.log": "4967404226385bb9b45e630af86b0239fd7d311e2fb7bbf9a5073b8008375ed3",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-process-api-orchestrator.log": "4bba911558cf1d3c19ed2d532aa678e7aa77b4d84ed39158ab4a2a7917f8fc78"
    },
    "verdict": "pass",
    "resolution": "Reran npx matching, inventory-completeness and integration regressions on the merged final code."
  },
  {
    "id": "stop-group",
    "attempt": 3,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "4860fb3506d2e74556587c45cdee3a55dd21c71a3de758f94774771752f088a8",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'; cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -v -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/agent/runtime/lifecycle -run 'TurnProcessGroup|BackgroundWork|WakeupHold'",
    "observed": "Real-process tests passed: only the selected captured group stopped; its sibling and same-session unmarked terminal stayed live; agent-group children ended with the agent; stale identity, inventory and generation handles were rejected.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-process-api-orchestrator.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-service-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-process-api-orchestrator.log": "4bba911558cf1d3c19ed2d532aa678e7aa77b4d84ed39158ab4a2a7917f8fc78",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task05-service-lifecycle.log": "86e1eab90b3f777c3edc797152ae561f07d671bff4de95ec94d414e30b3a5479"
    },
    "verdict": "pass",
    "resolution": "Reran real-process stop and service-side authorization checks on the final code."
  },
  {
    "id": "stop-journey",
    "attempt": 3,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "4860fb3506d2e74556587c45cdee3a55dd21c71a3de758f94774771752f088a8",
    "command": "export CAPTURE_PR_ASSETS=true; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts tests/task/opencode-background-work.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts tests/task/mobile-opencode-background-work.spec.ts",
    "observed": "The fresh desktop and phone E2E runs passed all ten tests. The desktop list showed both surviving groups while Terminal remained open; Stop command ended only the unreported command, and the held session remained idle. Inspected list, detail and phone captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.v3vUAFWv.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.fE9zuKNv.log",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.v3vUAFWv.log": "1929511ee2d3f4cdd06644989b21727f43053390d0470d083820c4021ca6c23a",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.fE9zuKNv.log": "5dbb3329c365a1b955709f5636b1bb1c8da75e440a902c2e5eb85090c6d38162",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png": "b50132aa61520502882c10c33bb76c38efcbba4e3b208c2728b99c206f3ff64b",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png": "d213b02860ae0ce31a6f2a80b29909243e7440b0560bf5d81db7ad72a092294f",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png": "57d6bc834618c9540ab24867c2c8850f25e6bcadb498ebf6b9313c3a17d73cd7"
    },
    "proof_environment": "Local macOS host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/list": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both surviving groups are directly listed while the Terminal remains open.",
        "visual_verdict": "pass",
        "visual": "The command rows and statuses are readable at desktop width."
      },
      "desktop/detail": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "One clear Stop command action is available for the selected group.",
        "visual_verdict": "pass",
        "visual": "Command identity, state and action are legible."
      },
      "phone/detail": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stop command is available beside the selected command state.",
        "visual_verdict": "pass",
        "visual": "The touch-sized action and command details fit the phone surface."
      }
    },
    "verdict": "pass",
    "resolution": "Reran the desktop and phone journeys against freshly rebuilt artifacts and inspected the current captures."
  },
  {
    "id": "list-groups",
    "attempt": 4,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "4eefd3468d8fbce6fc8ebe925b2d7b0389fb63c1d977a11f2a50de5a700707df",
    "command": "cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/probe -run '^(TestMatchConfiguredMCPProcessRecognizesNpxLaunchers|TestListTurnProcessGroupsExcludesNpxTitleLauncherAndOwnGroupChild|TestListTurnProcessGroupsUnreadableMCPAncestorMakesInventoryIncomplete|TestListTurnProcessGroupsExcludesReparentedNpxServerAsUnknown|TestListTurnProcessGroups_UsesAgentMarkerForDetachedOwnership)$'; cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'; cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/adapter/transport/acp -run '^TestConvertToolCallUpdateCarriesStartedAtIntoBackgroundWork$'",
    "observed": "The npx/npm exec launcher and cache-matching cases passed. Exact launches and descendants were excluded; uncertain and reparented cache processes were excluded and marked incomplete. Unreadable unrelated processes did not make inventory incomplete.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-probe.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-groups.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-acp-started-at.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-probe.log": "3b40c852da0093507b84eadeab84238d6d2c3fa0af07eafad2390de948e39cdb",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-groups.log": "413022566492eef01ec286a79c001cdbd9c14f7846004d28114d56c7e76edaaa",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-acp-started-at.log": "cf70a85c23c96ad5283f5d6164c0f62a0c6c2493c33b55431dae9194751bc6b6"
    },
    "verdict": "pass",
    "resolution": "Refreshed process inventory and ACP timestamp regressions after rebase."
  },
  {
    "id": "stop-group",
    "attempt": 4,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "4eefd3468d8fbce6fc8ebe925b2d7b0389fb63c1d977a11f2a50de5a700707df",
    "command": "cd apps/backend && go test -v -race -trimpath -count=1 ./internal/agentctl/server/process/... ./internal/agentctl/server/api ./internal/orchestrator -run 'TurnProcessGroup|ProbeBackground'; cd apps/backend && go test -v -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/agent/runtime/lifecycle -run 'TurnProcessGroup|BackgroundWork|WakeupHold'",
    "observed": "Real-process tests passed: only the selected captured group stopped; its sibling and same-session unmarked terminal stayed live; agent-group children ended with the agent; stale identity, inventory and generation handles were rejected.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-groups.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-service.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-groups.log": "413022566492eef01ec286a79c001cdbd9c14f7846004d28114d56c7e76edaaa",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task05-service.log": "5c1718b92c1f446db8381b79101e24c66b866edb55a086e58ecddcb814cdc787"
    },
    "verdict": "pass",
    "resolution": "Refreshed real-process identity, stop authorization and lifecycle regressions after rebase."
  },
  {
    "id": "stop-journey",
    "attempt": 4,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "4eefd3468d8fbce6fc8ebe925b2d7b0389fb63c1d977a11f2a50de5a700707df",
    "command": "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts tests/task/opencode-background-work.spec.ts tests/session/session-resume-settings-recovery.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts tests/task/mobile-opencode-background-work.spec.ts tests/session/mobile-session-resume-settings-recovery.spec.ts",
    "observed": "Fresh desktop and phone E2E runs passed all twelve cases. The desktop list showed both surviving groups with Terminal open; stopping the unreported command left its sibling and the held session intact. Reviewed desktop list/detail and phone detail.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.xAr08zuw.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.jxUA1Qo6.log",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.xAr08zuw.log": "d03cb3c954467cc154573d6f3611d8a678276016d3d8057de64aa1f74209125a",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.jxUA1Qo6.log": "8006355320716c0a0048e175edcb0e1151b863e4f009785d42bafc7034b904bc",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png": "b50132aa61520502882c10c33bb76c38efcbba4e3b208c2728b99c206f3ff64b",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png": "d213b02860ae0ce31a6f2a80b29909243e7440b0560bf5d81db7ad72a092294f",
      "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png": "57d6bc834618c9540ab24867c2c8850f25e6bcadb498ebf6b9313c3a17d73cd7"
    },
    "proof_environment": "Local macOS production builds; Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/list": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both surviving groups are directly listed while Terminal remains open.",
        "visual_verdict": "pass",
        "visual": "Both command identities and states are readable at desktop width."
      },
      "desktop/detail": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "One clear Stop command action is available for the selected group.",
        "visual_verdict": "pass",
        "visual": "Command identity, state and action are legible."
      },
      "phone/detail": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "Stop command is available beside the selected command state.",
        "visual_verdict": "pass",
        "visual": "The touch-sized action and command details fit the phone surface."
      }
    },
    "verdict": "pass",
    "resolution": "Reran both project journeys from fresh artifacts and inspected the current desktop and phone captures."
  },
  {
    "id": "list-groups",
    "attempt": 5,
    "revision": "5fedbf3404ec",
    "digest": "079fb061ae59174bb3ffe97042ff0eac197857ecb130f500b2a0c052ecc4977b",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-pr6251-fixup.txt": "cf2d760a97b10dd118cd507600f9a609390159a81b7689555d4e5ce3f132bdb6"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "stop-group",
    "attempt": 5,
    "revision": "5fedbf3404ec",
    "digest": "079fb061ae59174bb3ffe97042ff0eac197857ecb130f500b2a0c052ecc4977b",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-pr6251-fixup.txt": "cf2d760a97b10dd118cd507600f9a609390159a81b7689555d4e5ce3f132bdb6"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "stop-journey",
    "attempt": 5,
    "revision": "5fedbf3404ec",
    "digest": "079fb061ae59174bb3ffe97042ff0eac197857ecb130f500b2a0c052ecc4977b",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed, and the desktop and phone journeys passed on rebuilt artifacts.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-pr6251-fixup.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-fixup-e2e.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-05-pr6251-fixup.txt": "cf2d760a97b10dd118cd507600f9a609390159a81b7689555d4e5ce3f132bdb6",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-fixup-e2e.txt": "68105d6112cddef6091ef304013903663dfe289f095235af365c9c309a5d5d4f",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold-commands--stop-unreported-command-desktop-list.png": "a14d4a100abacf71a85505f17a6e0c9f72f54015277e033bbe24423e4341878c",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold-commands--stop-unreported-command-desktop-detail.png": "e23f1f99521fc7f380721ebd3708bfa3b7bacb3557548b67852fc91b188d47ff",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png": "57d6bc834618c9540ab24867c2c8850f25e6bcadb498ebf6b9313c3a17d73cd7"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun.",
    "review": {
      "desktop/list": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold-commands--stop-unreported-command-desktop-list.png",
        "simplicity": "Existing Background Work list with both commands.",
        "visual": "Rows, status and the inventory notice are readable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/detail": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold-commands--stop-unreported-command-desktop-detail.png",
        "simplicity": "One Stop command action in the detail view.",
        "visual": "Command and unavailable output are clear.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/detail": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/mobile-wakeup-hold-commands--stop-unreported-command-phone-detail.png",
        "simplicity": "One Stop command action in the detail view.",
        "visual": "Full width layout with large targets and no clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
