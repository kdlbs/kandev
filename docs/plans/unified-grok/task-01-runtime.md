---
id: "01-runtime"
specification_version: 1
title: "Detect and check unified Grok"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GROK-001
acceptance_criteria:
  - AC-AGENTS-GROK-001.1
  - AC-AGENTS-GROK-001.2
system_design:
  - ../../specs/agents/system-design/unified-grok.md
---

# Detect and check unified Grok

## Summary

Only distinct providers appear. Installation verifies 2.x and check results use native versions without any install side effect.

## In scope

Use DisplayOrder 13 for Grok and 20 for Cursor. Test same-target aliases and independent wrappers reporting unified versions. Remove the Grok npm source, link unified guidance and cover LocalInstallAgent versus the copyable Unix InstallScript. Implement the native context and explicit Retry invalidation through a scoped POST /agent-update/grok-acp/retry under the existing settings authorization. Test unknown TTL bypass, in-flight stale completions, config/channel changes and manual ownership. Verify both production handshake consumers (Adapter.Initialize and buildInitProbeFields) prefer standard version then Grok-only _meta.agentVersion. Assert host CLI readback, EffectiveVersion and running/installed mismatch through controller status.

Implement GrokACP discovery, prepare script, NativeUpdateCheckAgent and guidance. Exercise missing, current, newer, timeout, malformed and conflicting results then retry. Use the linked design and expand scenario inputs for any additional touched files before collecting proof.

## Out of scope

Automatic upgrades, copying secrets and unrelated provider behavior.

## Acceptance

- Only distinct providers appear. Installation verifies 2.x and check results use native versions without any install side effect.
- Exercise the failure and recovery case described under Risks.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/launcher/local_agent_path_test.go",
    "apps/backend/internal/agent/agents/cursor_acp.go",
    "apps/backend/internal/agent/agents/cursor_acp_test.go",
    "apps/backend/internal/agent/agents/detect.go",
    "apps/backend/internal/agent/agents/executor_launch.go",
    "apps/backend/internal/agent/agents/executor_launch_test.go",
    "apps/backend/internal/agent/agents/grok_acp.go",
    "apps/backend/internal/agent/agents/grok_acp_test.go",
    "apps/backend/internal/agent/agents/grok_install.go",
    "apps/backend/internal/agent/agents/grok_install_test.go",
    "apps/backend/internal/agent/agents/grok_update_check.go",
    "apps/backend/internal/agent/agents/grok_update_check_test.go",
    "apps/backend/internal/agent/agents/helpers.go",
    "apps/backend/internal/agent/agents/native_update_check.go",
    "apps/backend/internal/agent/agents/runtime_update_sources.go",
    "apps/backend/internal/agent/discovery/host_cli.go",
    "apps/backend/internal/agent/hostcli/spec.go",
    "apps/backend/internal/agent/hostcli/version.go",
    "apps/backend/internal/agent/hostutility/manager_test.go",
    "apps/backend/internal/agent/hostutility/profile_probe.go",
    "apps/backend/internal/agent/hostutility/profile_probe_test.go",
    "apps/backend/internal/agent/hostutility/public.go",
    "apps/backend/internal/agent/registry/runtime_update_coverage_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/command.go",
    "apps/backend/internal/agent/runtime/lifecycle/utility.go",
    "apps/backend/internal/agent/runtime/lifecycle/utility_test.go",
    "apps/backend/internal/agent/settings/controller/agent_install.go",
    "apps/backend/internal/agent/settings/controller/agent_runtime_coverage_test.go",
    "apps/backend/internal/agent/settings/controller/agent_update_native_check_cache_test.go",
    "apps/backend/internal/agent/settings/controller/agent_update_native_check_test.go",
    "apps/backend/internal/agent/settings/controller/host_cli_models.go",
    "apps/backend/internal/agent/settings/controller/host_cli_models_test.go",
    "apps/backend/internal/agent/settings/controller/native_update_check_runner.go",
    "apps/backend/internal/agent/settings/controller/native_update_check_status.go",
    "apps/backend/internal/agent/settings/handlers/agent_settings_org_scope_test.go",
    "apps/backend/internal/agent/settings/handlers/agent_update_handlers_test.go",
    "apps/backend/internal/agent/settings/handlers/handlers.go",
    "apps/backend/internal/agent/settings/handlers/interim_settings_interlock_test.go",
    "apps/backend/internal/agentctl/acpcompat/grok.go",
    "apps/backend/internal/agentctl/acpcompat/grok_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_launch_verify_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor_test.go"
  ],
  "scenarios": [
    {
      "id": "runtime",
      "ac": [
        "AC-AGENTS-GROK-001.1",
        "AC-AGENTS-GROK-001.2"
      ],
      "owner": "01-runtime",
      "setup": "Use fake PATH entries for Grok 1.x, 2.x with public 1.x metadata, aliases and independent Cursor. Stub the installer and native check.",
      "action": "Implement GrokACP discovery, prepare script, NativeUpdateCheckAgent and guidance. Exercise missing, current, newer, timeout, malformed and conflicting results then retry. Use DisplayOrder 13 for Grok and 20 for Cursor. Test same-target aliases and independent wrappers reporting unified versions. Remove the Grok npm source, link unified guidance and cover LocalInstallAgent versus the copyable Unix InstallScript. Implement the native context and explicit Retry invalidation through a scoped POST /agent-update/grok-acp/retry under the existing settings authorization. Test unknown TTL bypass, in-flight stale completions, config/channel changes and manual ownership. Verify both production handshake consumers (Adapter.Initialize and buildInitProbeFields) prefer standard version then Grok-only _meta.agentVersion. Assert host CLI readback, EffectiveVersion and running/installed mismatch through controller status.",
      "expected": "Only distinct providers appear. Installation verifies 2.x and check results use native versions without any install side effect.",
      "check": "(cd apps/backend && go test -trimpath -run 'Grok|CursorACP|RuntimeUpdateCoverage|AgentRuntimeCoverage|NativeUpdateCheck' ./internal/agent/agents ./internal/agent/registry ./internal/agent/discovery ./internal/agent/settings/controller ./internal/agent/settings/handlers ./internal/agentctl/acpcompat ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp) Retain assertion output at the nonvisual Go boundary.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Use fake PATH entries for Grok 1.x, 2.x with public 1.x metadata, aliases and independent Cursor. Stub the installer and native check. Implement GrokACP discovery, prepare script, NativeUpdateCheckAgent and guidance. Exercise missing, current, newer, timeout, malformed and conflicting results then retry. Only distinct providers appear. Installation verifies 2.x and check results use native versions without any install side effect. Preserve evidence of both outcomes including the failure described below.

```bash
(cd apps/backend && go test -trimpath -run 'Grok|CursorACP|RuntimeUpdateCoverage|AgentRuntimeCoverage|NativeUpdateCheck' ./internal/agent/agents ./internal/agent/registry ./internal/agent/discovery ./internal/agent/settings/controller ./internal/agent/settings/handlers ./internal/agentctl/acpcompat ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)
```

The launcher PATH cases use scripted Cursor executables. Recheck them with `(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run '^TestLocalAgentPath' ./internal/launcher)`.

## Files likely touched

- `apps/backend/internal/agent/agents/grok_acp.go`
- `apps/backend/internal/agent/agents/grok_acp_test.go`
- `apps/backend/internal/agent/agents/runtime_update_sources.go`
- `apps/backend/internal/agent/agents/native_update_check.go`
- `apps/backend/internal/agent/agents/grok_update_check.go`
- `apps/backend/internal/agent/agents/grok_update_check_test.go`
- `apps/backend/internal/agent/agents/cursor_acp.go`
- `apps/backend/internal/agent/agents/detect.go`
- `apps/backend/internal/agent/settings/controller/native_update_check_runner.go`
- `apps/backend/internal/agent/agents/cursor_acp_test.go`
- `apps/backend/internal/agent/registry/runtime_update_coverage_test.go`
- `apps/backend/internal/agent/settings/controller/agent_runtime_coverage_test.go`
- `apps/backend/internal/agent/settings/controller/native_update_check_status.go`
- `apps/backend/internal/agent/settings/controller/agent_update_native_check_cache_test.go`
- `apps/backend/internal/agent/settings/controller/agent_install.go`
- `apps/backend/internal/agent/settings/handlers/handlers.go`
- `apps/backend/internal/agent/settings/handlers/agent_update_handlers_test.go`
- `apps/backend/internal/agent/discovery/host_cli.go`
- `apps/backend/internal/agentctl/acpcompat/grok.go`
- `apps/backend/internal/agentctl/acpcompat/grok_test.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go`

## Dependencies

None

## Risks

An npm comparison can hide updates. Assert exact argv and retry after replacing the executable.

## Parallelism

sequential

## Inputs

Use the linked design, the scenario fixtures and existing adjacent tests.

## Results

Focused backend checks passed for the installer, discovery, native update status, authorization and diagnostic probe before the verified local launch selection was added. The live adapter regression also passed. The final candidate requires the checks recorded in Resume.

```json
[
  {
    "id": "runtime",
    "attempt": 1,
    "revision": "e26a97c8b120 with working tree inputs",
    "digest": "bde278f702804291707a36e4834bfd12e0f9d2986019fc3cbdde75d2b3aef61f",
    "observed": "The final focused backend batch passed. The previously failing process workload test passed with inherited workload identity removed. The executor launch regression refused an unverified provider before starting it.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/process-clean.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/executor-launch.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log": "05b0b6e67b9b8c3dfae4b34bde6b87663c5239e1fd240d9b9f3d44b9a4e0c606",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/process-clean.log": "8278532991f8ede34a639702a74ff0ff9f0b237785506eebd9bf6b1b45341489",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/executor-launch.log": "0740a918b385935fe2b6c791953dfb1739a93a5d0eae568eec9dd9cf610c73fe"
    }
  },
  {
    "id": "runtime",
    "attempt": 2,
    "revision": "97e2816cd455",
    "digest": "2cb019b8e40191a14e78921078be8aaffbac787bcdd0a225b8357c58bef7730a",
    "observed": "The focused runtime suite passed, including a shadowed or missing install directory on PATH and no host CLI note for Grok.",
    "verdict": "pass",
    "resolution": "Rechecked after the PR 6282 review fixes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/runtime.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/runtime.log": "c215883a82aa5587ae14d441f7cf4024145c93a264b54fd448aab9f88c4a8b82"
    }
  },
  {
    "id": "runtime",
    "attempt": 3,
    "revision": "0b9c625a5085",
    "digest": "2cb019b8e40191a14e78921078be8aaffbac787bcdd0a225b8357c58bef7730a",
    "observed": "Full CI shard 4 and the focused reproduction failed six launcher PATH tests. The Cursor scripts lacked the date-and-build version response required by discovery.",
    "verdict": "fail",
    "resolution": "Preserved the failure before adapting the fixture.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-launcher-red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-launcher-red.log": "8ff50c3bbed0a315301594400fb65d92e7cc8e6b708f74c262281e362f0ce0c4"
    }
  },
  {
    "id": "runtime",
    "attempt": 4,
    "revision": "0b9c625a5085 plus the launcher test fixture correction",
    "digest": "77d4a3ae8c00f6625977b2a7089b90cc3fecd4107f3d672d7ceae8311ff728a1",
    "observed": "All launcher PATH tests passed with fts5 and the race detector after the scripts answered the Cursor version probe. The previous focused Grok runtime results still apply to unchanged runtime code.",
    "verdict": "pass",
    "resolution": "Corrected the launcher test fixture. Compared the executable sources and reused unaffected evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/runtime.log",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-fixture-delta.log",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-launcher-green.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/runtime.log": "c215883a82aa5587ae14d441f7cf4024145c93a264b54fd448aab9f88c4a8b82",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-fixture-delta.log": "064ca60e58c72873e9c76e4ab543a51b895d0cc9c685852c9f55e912aee9c62c",
      "/root/.cache/kdev-control/runs/review6282-0b9/delivery-launcher-green.log": "d57446d1e60b5f99b9df9eb43b18504312917b5206c10171fd85806bcb6243e8"
    }
  },
  {
    "id": "runtime",
    "attempt": 5,
    "revision": "92b75e6c71ef",
    "digest": "170079641d6337ce3b60f12b0c7cb5ba4b6394b83cdf00a60bf99c8b69b64493",
    "observed": "Grok runtime selections and the launcher PATH cases passed on the rebased tree.",
    "verdict": "pass",
    "resolution": "Rechecked after rebasing onto main, which changed backend inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/runtime.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/runtime.log": "24c0b80a04b39f8b34192abcdb4705f3ffe2204d127ea7f9405d467b2273edca"
    }
  }
]
```
