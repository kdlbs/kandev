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

- A quota-only ACP `end_turn` sends one diagnostic, then one quota failure
  through the ordered agent stream. Earlier tool activity reaches recovery
  before the failure. Later output and cancellation preserve ordinary output.
- `classifyDynamicLaunchFailure` uses `AgentStartupFailure.ProviderID` and
  falls back to the execution profile id.
- `openCodeResetAt` accepts seconds and comma or "and" separators.

## Verification

```bash
cd apps/backend
go test -trimpath -tags fts5 -p=2 ./internal/agent/runtime/routingerr ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/types/streams ./internal/orchestrator
go test -trimpath -tags fts5 -race -p=2 ./internal/agentctl/server/adapter/transport/acp -run 'RelativeQuota|PromptHandoff|PromptSteer|OpenCodeDiagnosticPrompt' -count=1
```

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

## Completion report

- `TestRelativeQuotaNoticeSettlesNormalPromptReturn` covers fragmented
  input, event order, prompt identity, and submission identity. It exercises
  `Adapter.Prompt` with the ACP reply and earlier tool activity.
- `TestRelativeQuotaNoticeKeepsOrdinaryOutput` and
  `TestRelativeQuotaNoticeWaitsForResultAndHonorsUserCancel` cover follow-up
  output and cancellation before the prompt completes.
- `TestRelativeQuotaQuoteDoesNotReplaceCodexPromptError` covers the error
  path when an ordinary answer quotes the notice.
- `TestDynamicAttemptEvidenceMatchesRelativeQuotaNotice` covers the terminal
  snapshot when the stream subscriber has yet to receive the notice. The
  inferred reset survives classification and tool activity prevents replay.
- The ACP buffer is local to the active prompt. The terminal event uses
  existing durable submission and recovery records.
- The four Go package suites, focused ACP race checks, documentation checks,
  and whitespace check passed.

## Files likely touched

- `apps/backend/internal/agent/runtime/routingerr/agent_notice.go`
- `apps/backend/internal/agent/runtime/routingerr/provider_catalog_rules.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/agent_quota_notice.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter*.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_stderr.go`
- `apps/backend/internal/agentctl/types/streams/provider_error.go`
- `apps/backend/internal/orchestrator/dynamic_launch_failure.go`
