---
id: "01-provider-failure-signal-gaps"
title: "Route quota notices, startup agent types, and OpenCode reset units"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-001
  - REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-002
  - REQ-AGENTS-DYNAMIC-LAUNCH-FAILURE-001
acceptance_criteria:
  - AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.1
  - AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.2
  - AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.3
  - AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.4
  - AC-AGENTS-PROVIDER-FAILURE-SIGNALS-001.5
  - AC-AGENTS-PROVIDER-FAILURE-SIGNALS-002.1
  - AC-AGENTS-DYNAMIC-LAUNCH-FAILURE-001.6
system_design:
  - ../../specs/agents/system-design/provider-failure-signal-gaps.md
  - ../../specs/agents/system-design/dynamic-launch-failure-classification.md
---

# Task 01: Route quota notices, startup agent types, and OpenCode reset units

## Acceptance

- A normal ACP prompt return whose last assistant text is a quota notice
  returns the quota provider error; output after the notice keeps the normal
  completion.
- `classifyDynamicLaunchFailure` uses `AgentStartupFailure.ProviderID` and
  falls back to the execution profile id.
- `openCodeResetAt` accepts seconds and comma or "and" separators.

## Verification

```bash
cd apps/backend && go test ./internal/agent/runtime/routingerr/ ./internal/agentctl/server/adapter/transport/acp/ ./internal/agentctl/types/streams/ ./internal/orchestrator/...
```

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Completion report

- Tests added: `agent_quota_notice_test.go` (ACP notice streaming, and
  `TestRelativeQuotaNoticeSettlesNormalPromptReturn` through `Adapter.Prompt`),
  `TestDynamicAttemptEvidenceCorrelatesFragmentedQuotaNotice`,
  `TestDynamicLaunchStartupClassifiesByStartupAgentType`,
  `TestDynamicLaunchStartupFallsBackToExecutionProfileID`,
  `TestOpenCodeResetAtAcceptsSecondsAndJoinedUnits`.
- Blockers: none.

## Files likely touched

- `apps/backend/internal/agent/runtime/routingerr/agent_notice.go`
- `apps/backend/internal/agent/runtime/routingerr/provider_neutral_rules.go`
- `apps/backend/internal/agent/runtime/routingerr/resethint.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/agent_quota_notice.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter*.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_stderr.go`
- `apps/backend/internal/agentctl/types/streams/provider_error.go`
- `apps/backend/internal/orchestrator/dynamic_evidence.go`
- `apps/backend/internal/orchestrator/dynamic_launch_failure.go`
