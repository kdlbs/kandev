---
created: 2026-12-20
status: implemented
requirements:
  - REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-003
system_design:
  - ../../specs/platform/system-design/acp-debug-log-retention.md
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Implementation Plan: ACP v2 session debug logging

## Overview

The running debug host enabled agent message logging. A Codex ACP 2.14.1
session produced terminal and tool events but no per-session files. The
v2 adapter bypasses both shared writers. Platform owns the
[diagnostic contract](../../specs/platform/requirements/acp-debug-log-retention.md)
because the same agentctl writer manages log access and retention across providers.

## Scope

Restore opt-in session diagnostics in one order. Exclude command parsing,
job detection, UI, transport negotiation, log policy and historical recovery.

## Technical approach

Under `apps/backend/internal/agentctl/server/adapter/transport/acpv2/`,
instrument `updates.go` at handleUpdate and `adapter.go` at project.
Reuse the sibling shared/debug.go writers. Preserve the [v2 wire capture
boundary](../../specs/agents/system-design/acp-v2-preview.md#diagnostics-and-verification).

| Provider and transport | Identity | Behavior and evidence |
| --- | --- | --- |
| Codex and other negotiated ACP v2 peers | AgentID and notification or event session | Wire fixture checks both logs, including raw-only state |
| Sessionless setup | No session ID | Fixture checks exclusion |
| ACP v1 or fallback | Existing v1 adapter | Unchanged, run transport tests |
| Native app server | Outside ACP | No hooks or support claims |

## Tests

In acpv2/debug_test.go, TestV2SessionDebugLogging covers AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.1
with a wire-to-file regression that initially fails on absent files. Its
disabled and storage failure cases cover AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.2.

## Work orders

- [x] [Task 01: Log v2 session updates and events](task-01-session-logs.md)

## Verification results

The initial wire-to-file run failed on absent v2 log files. After implementation, `TestV2SessionDebugLogging/capture`, `TestV2SessionDebugLogging/isolation/disabled` and `TestV2SessionDebugLogging/isolation/storage_failure` passed, along with the `acp`, `acpv2` and `shared` transport tests, changed-file Go lint, documentation validation, specification lint and diff check. See the [order results](task-01-session-logs.md#results).

## Risks

Replay may duplicate staged frames. A global test process can leak sensitive
fixture content to a developer's real directory. Isolate tests before enabling capture.
