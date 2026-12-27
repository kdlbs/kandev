---
id: "01-replace-profile-model"
specification_version: 1
title: "Replace a profile model safely"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001
acceptance_criteria:
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.1
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.2
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.3
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.4
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.5
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.6
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.7
  - AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.8
system_design:
  - ../../specs/plugins/system-design/agent-profile-model-write.md
---

# Task 01: Replace a profile model safely

## Summary

Add a Host write that replaces the start or fallback model of an instance-wide
profile. It succeeds only if the saved model is the one the plugin expected and
the profile itself offers the new one.

## In scope

- The RPC, the SDK accessor, the caller classification and the capability.
- `FallbackModel`, `Kind`, `Enabled` and `RequireExactModel` on the SDK's
  `AgentProfile`.
- The conditional store update, validation, browser update, log line and
  documentation.

## Out of scope

- Any other profile field, workspace-owned profiles, dynamic profiles and custom
  providers.
- Workflow rules and existing sessions.

## Acceptance

- A choice that changed after the plugin read it is never overwritten, on SQLite
  and PostgreSQL.
- A refused or conflicting call leaves the whole profile row unchanged.
- After a replacement, a new session uses the saved model with the plugin stopped.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/proto/kandev/plugin/v1/plugin.pb.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin_grpc.pb.go",
    "pluginsdk/agent_profile_model.go",
    "pluginsdk/agent_profile_model_test.go",
    "pluginsdk/data_types.go",
    "pluginsdk/data_types_test.go",
    "pluginsdk/host_call_classification.go",
    "pluginsdk/protocol_test.go",
    "pluginsdk/serve_test.go",
    "pluginsdk/sdk-release.json",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    ".github/workflows/backend-tests.yml",
    "apps/backend/internal/agent/hostutility/profile_probe_test.go",
    "apps/backend/internal/agent/settings/dto/dto.go",
    "apps/backend/internal/agent/settings/models/models.go",
    "apps/backend/internal/agent/settings/store/store.go",
    "apps/backend/internal/agent/settings/store/sqlite.go",
    "apps/backend/internal/agent/settings/store/profile_model_replace_test.go",
    "apps/backend/internal/agent/settings/controller/controller.go",
    "apps/backend/internal/agent/settings/controller/profile_discovery.go",
    "apps/backend/internal/agent/settings/controller/profile_model_replace.go",
    "apps/backend/internal/agent/settings/controller/profile_model_replace_test.go",
    "apps/backend/internal/agent/settings/controller/custom_tui_test.go",
    "apps/backend/internal/agent/settings/controller/reconciler_test.go",
    "apps/backend/internal/plugins/host_agent_profile_model.go",
    "apps/backend/internal/plugins/host_agent_profile_model_test.go",
    "apps/backend/internal/plugins/host_data.go",
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "docs/decisions/2026-12-23-plugin-model-access-boundary.md",
    "docs/plans/plugins/GRPC-CONTRACT.md",
    "docs/public/plugins-authoring.md",
    "docs/public/plugins-manifest.md",
    "docs/specs/platform/system-design/profile-enabled-omission.md"
  ],
  "deleted": [
    "apps/backend/internal/agent/settings/store/sqlite_profile_model_test.go"
  ],
  "scenarios": [
    {
      "id": "conditional-write",
      "ac": [
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.1",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.2"
      ],
      "owner": "01-replace-profile-model",
      "setup": "A saved profile with many settings filled, on SQLite and PostgreSQL",
      "action": "Replace each model field, use an old expected value after another save, and wait behind another writer's transaction on PostgreSQL",
      "expected": "Only the chosen column, the customized mark and the update time change. The person's model stays",
      "check": "TestReplaceAgentProfileModel and TestReplaceAgentProfileModelPostgres",
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "refusals",
      "ac": [
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.2",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.3",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.4",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.5",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.7"
      ],
      "owner": "01-replace-profile-model",
      "setup": "Profiles of each refused kind, each discovery status, and secrets that need a signed-in user",
      "action": "Request a replacement for each, including a model that only the agent-wide list offers, a save of the model or of another setting during discovery, and a cached list that lacks the model",
      "expected": "Each call has its own refusal, the row is identical and browsers get no update. A list older than one minute is refreshed once before a refusal",
      "check": "TestReplaceProfileModel, TestReplaceProfileModelRefusals, TestReplaceProfileModelKeepsChoiceMadeDuringCheck, TestReplaceProfileModelRepeatsAfterSaveDuringCheck, TestReplaceProfileModelRefreshesOldList and TestReplaceProfileModelResolvesSecretsWithoutUser",
      "surfaces": []
    },
    {
      "id": "permission",
      "ac": [
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.6",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.7"
      ],
      "owner": "01-replace-profile-model",
      "setup": "Plugins with and without the capability over the real broker connection, with workspace collaboration on and no live caller",
      "action": "List profiles and replace a model",
      "expected": "The first succeeds and receives the new profile fields. The second gets PermissionDenied",
      "check": "TestReplaceAgentProfileModelWire, TestReplaceAgentProfileModelWireRequiresWriteCapability and TestReplaceAgentProfileModelWireRefusals",
      "surfaces": []
    },
    {
      "id": "without-plugin",
      "ac": [
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.1",
        "AC-PLUGINS-AGENT-PROFILE-MODEL-WRITE-001.8"
      ],
      "owner": "01-replace-profile-model",
      "setup": "An isolated backend with the mock agent, one existing session and a plugin that replaced the start model",
      "action": "Disable the plugin, restart Kandev, start a new session and read both sessions",
      "expected": "The new session runs the replaced model, and the existing session keeps its own",
      "check": "Live check with a throwaway plugin built against pluginsdk, TestReplacedProfileModelIsUsedByNextSession and TestReplacedProfileModelSurvivesStartupSync",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely serious failure is a plugin that overwrites a model that a person
has just chosen. The store test forces that order on both databases. Set
`KANDEV_TEST_POSTGRES_DSN` to run the PostgreSQL case; a skipped case is not proof.

```bash
make -C pluginsdk proto
(cd pluginsdk && go test -trimpath -race -count=1 ./...)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/settings/... ./internal/agent/hostutility ./internal/plugins)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
node scripts/validate-public-docs.mjs
```

## Files likely touched

See the scenario inputs.

## Dependencies

None.

## Risks

- Discovery can take up to a minute. The conditional update runs after it, so a
  choice made during discovery wins.

## Parallelism

`sequential`

## Inputs

- System design, Control flow.
- `UpdateAgentProfileModelIfEmpty` and its store test.

## Results

The store, controller and Host tests failed on their expected assertions against
stubs before the implementation, and pass after it. The SDK types and their
round-trip tests were written together, because the contract was given.

PostgreSQL ran against a disposable PostgreSQL 18 server and was not skipped.

Attempt 2 covers the refresh of an old model list. The live run used an agent whose
list gained a model: a recent list was refused without a new agent start, and a
list over a minute old was refreshed with one start.

Attempt 3 covers the merge of the current `main`, which added Copilot Fusion. The
new refusal for a Fusion start model failed before the check was added. The live
run used the merged build, the Latest Models plugin and the Codex agent.

Attempt 4 covers two review findings. Each new test failed before its fix: a save
of another setting during the check let an unchecked model through, and the startup
sync restored the default model of a profile that Kandev had created.

```json
[
  {
    "id": "conditional-write",
    "attempt": 1,
    "revision": "4efb6ccd6a1 plus the uncommitted change",
    "digest": "b4bae70083d0dfcaa35a94e91b3fc65332a6b21892ba71cbf2e59b7cfc8347b9",
    "observed": "On both databases only the chosen model column and updated_at changed. A PostgreSQL replacement that waited behind another writer kept that writer's model",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt": "3b9cb4907cd274c6954aabc295c3a2a5ee31f726ea55fcaa80172867ec8f9fb4",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages.txt": "3259029d6c3d5550dc48d0375fba084baf6e459e8af3f8550daa2aae864e0942"
    },
    "verdict": "pass"
  },
  {
    "id": "refusals",
    "attempt": 1,
    "revision": "4efb6ccd6a1 plus the uncommitted change",
    "digest": "b4bae70083d0dfcaa35a94e91b3fc65332a6b21892ba71cbf2e59b7cfc8347b9",
    "observed": "Each refusal returned its own error, the saved row was identical and no browser update was sent",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt": "3b9cb4907cd274c6954aabc295c3a2a5ee31f726ea55fcaa80172867ec8f9fb4"
    },
    "verdict": "pass"
  },
  {
    "id": "permission",
    "attempt": 1,
    "revision": "4efb6ccd6a1 plus the uncommitted change",
    "digest": "b4bae70083d0dfcaa35a94e91b3fc65332a6b21892ba71cbf2e59b7cfc8347b9",
    "observed": "Over the real broker with collaboration on and no caller, the declared plugin succeeded and received the new fields, and the other got PermissionDenied",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt": "3b9cb4907cd274c6954aabc295c3a2a5ee31f726ea55fcaa80172867ec8f9fb4",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live.txt": "03d823964eb64eb75c049262f9bf4bc4db136e197d30941fe3658cf9e936f53d"
    },
    "verdict": "pass"
  },
  {
    "id": "without-plugin",
    "attempt": 1,
    "revision": "4efb6ccd6a1 plus the uncommitted change",
    "digest": "b4bae70083d0dfcaa35a94e91b3fc65332a6b21892ba71cbf2e59b7cfc8347b9",
    "observed": "With both plugins stopped, a new mock-agent session ran mock-smart and the earlier session kept mock-fast",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/live.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live-backend-log.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/live.txt": "03d823964eb64eb75c049262f9bf4bc4db136e197d30941fe3658cf9e936f53d",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live-backend-log.txt": "e16c5b499fdf54c9666c6376aa7776542dc8822b7c8d42b07e652f8cd34cace4",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused.txt": "3b9cb4907cd274c6954aabc295c3a2a5ee31f726ea55fcaa80172867ec8f9fb4"
    },
    "verdict": "pass"
  },
  {
    "id": "conditional-write",
    "attempt": 2,
    "revision": "993b9602f3f plus the uncommitted change",
    "digest": "6bde79c07527c6bebcf1eed7efb1ab08929bdb48f83056ff83ff4a7bbb1eb9b5",
    "observed": "The conditional write passed again on both databases",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt": "62403cc71bb3c4657dad5e08456ab696764bfcb2aed054f6f85eb0cec9d45688",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages2.txt": "386782c4c58d36a14ff0848b639891f0de9023037cce0d93c12a2543e4181196"
    },
    "verdict": "pass",
    "resolution": "Repeated because the Host now refreshes an old model list before it refuses a model"
  },
  {
    "id": "refusals",
    "attempt": 2,
    "revision": "993b9602f3f plus the uncommitted change",
    "digest": "6bde79c07527c6bebcf1eed7efb1ab08929bdb48f83056ff83ff4a7bbb1eb9b5",
    "observed": "An old list that lacked the model was refreshed once. A model in the new list was saved, a model in neither list was refused, a failed refresh was unavailable, and a choice made during the refresh stayed",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt": "62403cc71bb3c4657dad5e08456ab696764bfcb2aed054f6f85eb0cec9d45688",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live2.txt": "be9432e4bb08865f7d0f97d492eb5ef97d52ec055bca64d015062544604f58bb"
    },
    "verdict": "pass",
    "resolution": "Repeated because the Host now refreshes an old model list before it refuses a model"
  },
  {
    "id": "permission",
    "attempt": 2,
    "revision": "993b9602f3f plus the uncommitted change",
    "digest": "6bde79c07527c6bebcf1eed7efb1ab08929bdb48f83056ff83ff4a7bbb1eb9b5",
    "observed": "Over the real broker with collaboration on and no caller, the declared plugin succeeded and the other got PermissionDenied",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt": "62403cc71bb3c4657dad5e08456ab696764bfcb2aed054f6f85eb0cec9d45688",
      "~/.cache/kdev-control/runs/agent-profile-model-write/live2.txt": "be9432e4bb08865f7d0f97d492eb5ef97d52ec055bca64d015062544604f58bb"
    },
    "verdict": "pass",
    "resolution": "Repeated because the Host now refreshes an old model list before it refuses a model"
  },
  {
    "id": "without-plugin",
    "attempt": 2,
    "revision": "993b9602f3f plus the uncommitted change",
    "digest": "6bde79c07527c6bebcf1eed7efb1ab08929bdb48f83056ff83ff4a7bbb1eb9b5",
    "observed": "With both plugins stopped, a new mock-agent session ran the replaced model and the earlier session kept mock-fast",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/live2.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/live2.txt": "be9432e4bb08865f7d0f97d492eb5ef97d52ec055bca64d015062544604f58bb",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused2.txt": "62403cc71bb3c4657dad5e08456ab696764bfcb2aed054f6f85eb0cec9d45688"
    },
    "verdict": "pass",
    "resolution": "Repeated because the Host now refreshes an old model list before it refuses a model"
  },
  {
    "id": "conditional-write",
    "attempt": 3,
    "revision": "64ccebf45e4 merged with main 8999931fd, plus the uncommitted change",
    "digest": "f525a683b63a16d748c6a4d9f6bc6072cf9d7be709bd9a6320c052855d45837b",
    "observed": "The conditional write passed on SQLite and PostgreSQL 18, and the PostgreSQL case was not skipped",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt": "0f13bfcc929d7bc82d5682f4cbf91c37169e7f4f8e8bcc74c9c1b5227a89d621",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages3.txt": "a256332547549b81ee71cebe3297747c4dac74bdbbad105777167c7cf08776e5"
    },
    "verdict": "pass",
    "resolution": "Repeated because main was merged and a Copilot Fusion start model is now refused"
  },
  {
    "id": "refusals",
    "attempt": 3,
    "revision": "64ccebf45e4 merged with main 8999931fd, plus the uncommitted change",
    "digest": "f525a683b63a16d748c6a4d9f6bc6072cf9d7be709bd9a6320c052855d45837b",
    "observed": "Every refusal passed, including the new one for a Copilot Fusion start model, and the saved row was identical",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt": "0f13bfcc929d7bc82d5682f4cbf91c37169e7f4f8e8bcc74c9c1b5227a89d621",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages3.txt": "a256332547549b81ee71cebe3297747c4dac74bdbbad105777167c7cf08776e5"
    },
    "verdict": "pass",
    "resolution": "Repeated because main was merged and a Copilot Fusion start model is now refused"
  },
  {
    "id": "permission",
    "attempt": 3,
    "revision": "64ccebf45e4 merged with main 8999931fd, plus the uncommitted change",
    "digest": "f525a683b63a16d748c6a4d9f6bc6072cf9d7be709bd9a6320c052855d45837b",
    "observed": "Over the real broker with collaboration on and no caller, the declared plugin succeeded and the other got PermissionDenied",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt": "0f13bfcc929d7bc82d5682f4cbf91c37169e7f4f8e8bcc74c9c1b5227a89d621",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages3.txt": "a256332547549b81ee71cebe3297747c4dac74bdbbad105777167c7cf08776e5"
    },
    "verdict": "pass",
    "resolution": "Repeated because main was merged and a Copilot Fusion start model is now refused"
  },
  {
    "id": "without-plugin",
    "attempt": 3,
    "revision": "64ccebf45e4 merged with main 8999931fd, plus the uncommitted change",
    "digest": "f525a683b63a16d748c6a4d9f6bc6072cf9d7be709bd9a6320c052855d45837b",
    "observed": "The Latest Models plugin moved a Codex profile. With the plugin disabled, a new session ran the replaced model and the earlier session kept its own",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/live3.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/live3.txt": "82da11b83c6183d9fd81702c9c25473d787d25ce4d65b41aec78b452fcd6dbe1",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused3.txt": "0f13bfcc929d7bc82d5682f4cbf91c37169e7f4f8e8bcc74c9c1b5227a89d621"
    },
    "verdict": "pass",
    "resolution": "Repeated because main was merged and a Copilot Fusion start model is now refused"
  },
  {
    "id": "conditional-write",
    "attempt": 4,
    "revision": "514409e0b plus the uncommitted change",
    "digest": "c0f1c45456aaddf926d4f38e5def1becaa69ae0a7342f5a549e472735fd20f42",
    "observed": "On SQLite and PostgreSQL 18, without a skipped case, the write stopped after any later save and otherwise changed only the model, the customized mark and the update time",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages5.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt": "3c11a5453951d2781c0c75eaa9700397fe4222284da41b37aa8f3d93643f2729",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages5.txt": "e580a3b85fcf814441b8ee292ac57427e5abff9403e700454f857223f0c65a2e"
    },
    "verdict": "pass",
    "resolution": "Repeated because the write now depends on the checked profile version and marks the profile as customized"
  },
  {
    "id": "refusals",
    "attempt": 4,
    "revision": "514409e0b plus the uncommitted change",
    "digest": "c0f1c45456aaddf926d4f38e5def1becaa69ae0a7342f5a549e472735fd20f42",
    "observed": "Every refusal passed. An environment change or a rename during the check saved nothing, and the repeated request succeeded",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages5.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt": "3c11a5453951d2781c0c75eaa9700397fe4222284da41b37aa8f3d93643f2729",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages5.txt": "e580a3b85fcf814441b8ee292ac57427e5abff9403e700454f857223f0c65a2e"
    },
    "verdict": "pass",
    "resolution": "Repeated because the write now depends on the checked profile version and marks the profile as customized"
  },
  {
    "id": "permission",
    "attempt": 4,
    "revision": "514409e0b plus the uncommitted change",
    "digest": "c0f1c45456aaddf926d4f38e5def1becaa69ae0a7342f5a549e472735fd20f42",
    "observed": "Over the real broker with collaboration on and no caller, the declared plugin succeeded and the other got PermissionDenied",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages5.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt": "3c11a5453951d2781c0c75eaa9700397fe4222284da41b37aa8f3d93643f2729",
      "~/.cache/kdev-control/runs/agent-profile-model-write/packages5.txt": "e580a3b85fcf814441b8ee292ac57427e5abff9403e700454f857223f0c65a2e"
    },
    "verdict": "pass",
    "resolution": "Repeated because the write now depends on the checked profile version and marks the profile as customized"
  },
  {
    "id": "without-plugin",
    "attempt": 4,
    "revision": "514409e0b plus the uncommitted change",
    "digest": "c0f1c45456aaddf926d4f38e5def1becaa69ae0a7342f5a549e472735fd20f42",
    "observed": "The plugin moved the Codex profile that Kandev had created. With the plugin disabled and Kandev restarted, the model stayed and a new session used it",
    "evidence": [
      "~/.cache/kdev-control/runs/agent-profile-model-write/live5.txt",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/agent-profile-model-write/live5.txt": "b94abb1e70c0bf854ae26fabc551056f46a2cd9db67c13e70a67c0d7757c7c64",
      "~/.cache/kdev-control/runs/agent-profile-model-write/focused5.txt": "3c11a5453951d2781c0c75eaa9700397fe4222284da41b37aa8f3d93643f2729"
    },
    "verdict": "pass",
    "resolution": "Repeated because the write now depends on the checked profile version and marks the profile as customized"
  }
]
```
