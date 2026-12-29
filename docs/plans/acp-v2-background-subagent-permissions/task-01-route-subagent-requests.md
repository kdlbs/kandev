---
id: "01-route-subagent-requests"
specification_version: 1
title: "Route background subagent requests"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-V2-002
acceptance_criteria:
  - AC-AGENTS-ACP-V2-002.7
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Route background subagent requests

## Summary

Send permission requests and questions from background subagents through the
configured handlers while the main agent is idle.

## In scope

1. Open, retire, block and reopen one interaction scope per listed subagent.
2. Resolve nested subagents to the listed ancestor.
3. Carry the background marker to the orchestrator and attach the request to an
   existing turn.
4. Log refused requests with a bounded reason.
5. Keep background requests out of prompt admission and queue guards, and apply
   a stop to subagents when the session is already idle.

## Out of scope

No change to ACP v1, approval defaults, UI, persistence, or whether a provider
stops its background subagents.

## Acceptance

- A request from a listed subagent reaches the handler with the root idle.
- Only the finish of that subagent, a stop, or loss of the session withdraws it.
- A subagent permission never opens a turn.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/process/antigravity_permission_test.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/provider_admission.go",
    "apps/backend/internal/agentctl/server/api/background_requests_test.go",
    "apps/backend/internal/agentctl/server/process/background_permission_test.go",
    "apps/backend/internal/agentctl/types/streams/permission.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/orchestrator/permission_guard.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/external_user_follow_up.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/types/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/events_permission_run_owner_test.go",
    "apps/backend/internal/orchestrator/agent_permissions.go",
    "apps/backend/internal/orchestrator/background_permission_test.go",
    "apps/backend/internal/orchestrator/event_handlers_context_permission.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go"
  ],
  "scenarios": [
    {
      "id": "ownership",
      "owner": "01-route-subagent-requests",
      "ac": ["AC-AGENTS-ACP-V2-002.7"],
      "setup": "Link a direct and a nested subagent to their launch calls, then list the direct one in an idle root state.",
      "action": "Request permission from each. End the foreground turn, start another prompt, omit the list, finish the subagent, stop the session and close the adapter.",
      "expected": "Listed subagents reach the handler. A pending request survives turn changes and is withdrawn when its subagent finishes, on stop and on close. Requests after a stop are refused until the next prompt.",
      "check": "TestWireBackgroundChildPermissions and TestWireBackgroundChildFormSettlesOnNextIdle under the race detector, plus the full acpv2 package.",
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "turn",
      "owner": "01-route-subagent-requests",
      "ac": ["AC-AGENTS-ACP-V2-002.7"],
      "setup": "Persist a session with a completed turn, and another with an open turn.",
      "action": "Deliver a background permission request to each and approve it.",
      "expected": "The idle session keeps its latest turn and waiting state. The open turn owns its request and resumes running.",
      "check": "TestBackgroundPermissionTurnAttribution, TestBackgroundPermissionDoesNotHoldPrompts, TestStopOnIdleSessionBlocksBackgroundRequests, TestCancelForegroundPermissionsKeepsBackgroundRequests, TestBlockBackgroundRequestsAction, TestPublishPermissionRequest_CarriesHumanInputClassification and the existing permission, wake and unattended tests.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire(Background|Wake|Permission|Elicitation|UnsolicitedNotification)' -count=3)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process ./internal/orchestrator ./internal/agent/runtime/lifecycle -run 'Permission|Wake|Unattended|Background' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The files listed as scenario inputs, plus the linked requirement and design.

## Dependencies

None.

## Risks

An automatic approval after a stop could run a command. Block open scopes
before sending the cancel.

## Parallelism

sequential

## Inputs

Read the linked design section, `interactions.go` and
`event_handlers_context_permission.go`.

## Results

`TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses` fails in a
shell that inherits a Kandev provider workload variable. It passes with a clean
environment and is unrelated to this change.

```json
[
 {
  "id": "ownership",
  "attempt": 1,
  "revision": "1344827998 plus this change",
  "digest": "6bedba189d264b69a9e0c35432a33f296f351965460e5e1983e2dc3e3f6a6c0d",
  "command": "go test -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire(Background|Wake|Permission|Elicitation|UnsolicitedNotification)' -count=3, then the full package",
  "observed": "Listed direct and nested subagents reached the handler with the root idle. A pending request survived the end of the turn and the next prompt, and was withdrawn on finish, stop and close. Before the change, a temporary wire test returned cancelled for the same idle request.",
  "evidence": [
   "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go"
  ],
  "verdict": "pass",
  "sha256": {
   "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go": "b6bcfdb3e074645d7e9cce6825103ae69cf399a7ed6553210c92cd14110667fd"
  }
 },
 {
  "id": "turn",
  "attempt": 1,
  "revision": "1344827998 plus this change",
  "digest": "6bedba189d264b69a9e0c35432a33f296f351965460e5e1983e2dc3e3f6a6c0d",
  "command": "go test ./internal/orchestrator/... ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process",
  "observed": "The idle session kept its latest turn and waiting state, and the open turn owned its request and resumed running. The background marker reached the published event.",
  "evidence": [
   "apps/backend/internal/orchestrator/background_permission_test.go"
  ],
  "verdict": "pass",
  "sha256": {
   "apps/backend/internal/orchestrator/background_permission_test.go": "79ba77c025da38e9ab15baeb79c978db18b4ca0ce36e9d6345636af3c6dd5605"
  }
 },
 {
  "id": "ownership",
  "attempt": 2,
  "revision": "fdb743dcc2 plus the lint correction",
  "digest": "79f90d5786c0cdad72c5c47bb860d47bf21af3216d3ac0b493c2f5e891a363b6",
  "command": "go test -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire(Background|Wake|Permission|Elicitation|UnsolicitedNotification)' -count=3",
  "observed": "The race run passed again with the same ownership and lifetime outcomes.",
  "evidence": [
   "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go"
  ],
  "verdict": "pass",
  "sha256": {
   "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go": "b6bcfdb3e074645d7e9cce6825103ae69cf399a7ed6553210c92cd14110667fd"
  },
  "resolution": "Flattened the turn lookup reported by nestif without changing its behavior."
 },
 {
  "id": "turn",
  "attempt": 2,
  "revision": "fdb743dcc2 plus the lint correction",
  "digest": "79f90d5786c0cdad72c5c47bb860d47bf21af3216d3ac0b493c2f5e891a363b6",
  "command": "go test ./internal/orchestrator -run 'Permission|Wake|Unattended|Background' -count=1",
  "observed": "Both turn attribution cases and the existing permission, wake and unattended tests passed after the correction.",
  "evidence": [
   "apps/backend/internal/orchestrator/background_permission_test.go"
  ],
  "verdict": "pass",
  "sha256": {
   "apps/backend/internal/orchestrator/background_permission_test.go": "79ba77c025da38e9ab15baeb79c978db18b4ca0ce36e9d6345636af3c6dd5605"
  },
  "resolution": "Flattened the turn lookup reported by nestif without changing its behavior."
 },
 {
  "id": "ownership",
  "attempt": 3,
  "revision": "d901f24dbe plus the review corrections",
  "digest": "4e5c3260eb93b6a61c776ca02f25f7c0ade4c38e3819d1521aebc7982e3de46c",
  "command": "go test -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWire(Background|Wake|Permission|Elicitation|UnsolicitedNotification)' -count=3, then the full package",
  "observed": "All ownership cases passed, including the two added for the review findings.",
  "evidence": [
   "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go"
  ],
  "verdict": "pass",
  "sha256": {
   "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go": "837653e3b4036d00e94feff7edf95ace3d5084e0a304d8e55310de13368de9e3"
  },
  "resolution": "A stopped child stays blocked when it is relisted, and a child that finishes during session replacement withdraws its request."
 },
 {
  "id": "turn",
  "attempt": 3,
  "revision": "d901f24dbe plus the review corrections",
  "digest": "4e5c3260eb93b6a61c776ca02f25f7c0ade4c38e3819d1521aebc7982e3de46c",
  "command": "go test ./internal/orchestrator -run 'Permission|Wake|Unattended|Background|Cancel|Steer|Queue|External'; go test ./internal/agentctl/server/process ./internal/agentctl/server/api -run 'Permission|Prompt|Background|Cancel|ProviderReplacementWorkload'; go test ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle ./internal/backendapp -run 'Permission|Cancel|WakeReconnect|LifecycleAdapter'",
  "observed": "A background request survived prompt admission and did not hold prompts. An idle stop blocked subagents without cancelling the agent.",
  "evidence": [
   "apps/backend/internal/orchestrator/background_permission_test.go"
  ],
  "verdict": "pass",
  "sha256": {
   "apps/backend/internal/orchestrator/background_permission_test.go": "4b518b1205a07c0c5d82463a0844f7d78cf748fddda9bb290d63ef601f866a83"
  },
  "resolution": "Prompt admission and queue guards now ignore background requests, and a stop reaches subagents when the session is idle."
 }
]
```
