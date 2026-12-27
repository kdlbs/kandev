---
id: "06-mixed"
specification_version: 1
title: "Verify mixed sessions and queue delivery"
status: pending
wave: 5
depends_on: ["05-inventory"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-001
  - REQ-AGENTS-MCP-APPLY-002
  - REQ-AGENTS-MCP-APPLY-003
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-001.1
  - AC-AGENTS-MCP-APPLY-001.8
  - AC-AGENTS-MCP-APPLY-002.2
  - AC-AGENTS-MCP-APPLY-002.3
  - AC-AGENTS-MCP-APPLY-003.1
  - AC-AGENTS-MCP-APPLY-003.2
  - AC-AGENTS-MCP-APPLY-003.3
  - AC-AGENTS-MCP-APPLY-003.4
  - AC-AGENTS-MCP-APPLY-003.5
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Verify mixed sessions and queue delivery

## Summary

Exercise one human save across several sessions. Verify existing desktop and phone feedback and the first real prompt after recovery.

## In scope

- Use the existing orchestrator and queue tests to interleave busy, idle and unsupported sessions. Test an equivalent save, conflicting saves, cancellation and lost acknowledgements.
- Verify progress after closing Connections. Check accepted tools after reopening. Keep input ordered through failed activation and explicit Retry.
- Update the public support list with tested combinations and known limits. Keep the existing UI structure.

## Out of scope

A new dashboard, revised layouts or simulated agents as evidence of native compatibility.

## Acceptance

- One idle provider applies immediately. Others settle independently or show why the saved change is pending.
- Only the latest authorized target can accept a new prompt. Retry and reload deliver the original queue item once.
- Desktop and phone show the same session state after reconnect. The live catalog agrees with Connections.

## Scenarios

```json
{"version":1,"inputs":[
  "apps/backend/internal/orchestrator/builtin_mcp_application.go",
  "apps/backend/internal/orchestrator/builtin_mcp_application_apply.go",
  "apps/backend/internal/orchestrator/builtin_mcp_application_concurrency_test.go",
  "apps/backend/internal/orchestrator/builtin_mcp_queue_test.go",
  "apps/backend/internal/orchestrator/builtin_mcp_mixed_test.go",
  "apps/web/e2e/helpers/task-mcp-application.ts",
  "apps/web/e2e/tests/settings/task-mcp-application.spec.ts",
  "apps/web/e2e/tests/settings/mobile-task-mcp-application.spec.ts",
  "docs/public/builtin-mcp-packages.md",
  "apps/web/components/task/chat/mcp-explorer/mcp-composer-progress.tsx",
  "apps/web/hooks/domains/session/use-builtin-mcp-session.ts"
],"scenarios":[
  {"id": "mixed", "ac": ["AC-AGENTS-MCP-APPLY-001.1", "AC-AGENTS-MCP-APPLY-001.8", "AC-AGENTS-MCP-APPLY-002.2", "AC-AGENTS-MCP-APPLY-003.2"], "owner": "06-mixed", "setup": "One task has idle, active and unsupported sessions", "action": "Save twice, disconnect after commit and settle the active session", "expected": "Each session converges independently to the latest target or a stable pending reason. One replacement at a time.", "check": "TestBuiltinApplicationMixedProviders checks accepted revisions, wakeups and start counts", "surfaces": []},
  {"id": "retry-input", "ac": ["AC-AGENTS-MCP-APPLY-002.3", "AC-AGENTS-MCP-APPLY-003.1", "AC-AGENTS-MCP-APPLY-003.3"], "owner": "06-mixed", "setup": "Interrupt activation after a message enters the queue", "action": "Reload, authorize Retry and lose the accept response", "expected": "One queue ID, one provider submission and one visible reply in the same conversation", "check": "TestBuiltinApplicationMixedProviders compares queue rows, model calls and transcript", "surfaces": []},
  {"id": "feedback", "ac": ["AC-AGENTS-MCP-APPLY-001.8", "AC-AGENTS-MCP-APPLY-002.3", "AC-AGENTS-MCP-APPLY-003.1", "AC-AGENTS-MCP-APPLY-003.3", "AC-AGENTS-MCP-APPLY-003.4", "AC-AGENTS-MCP-APPLY-003.5"], "owner": "06-mixed", "setup": "Open the existing composer with a draft on each viewport", "action": "Save, close the menu, queue input, reopen Connections, switch sessions, retry and reload", "expected": "Focus and draft survive. Status and active servers agree with each session. The reply appears once.", "check": "Run both Playwright projects. Capture each state and inspect keyboard, touch, wrapping and reduced motion per the UI review guide.", "surfaces": ["desktop/pending", "desktop/applying", "desktop/failed", "desktop/applied", "phone/pending", "phone/applying", "phone/failed", "phone/applied"]}
]}
```

## Verification

Run from the repository root under the [plan's resource limits](plan.md#work-orders).
Use the scenarios above to compare observed effects with expected results. A skipped case provides no proof.

```bash
(cd apps/backend && go test -race -count=1 ./internal/orchestrator -run 'TestBuiltinApplication')
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/task-mcp-application.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/settings/mobile-task-mcp-application.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The scenario inputs list the source files and tests for this order.

## Dependencies

05-inventory

## Risks

An active connection can conceal stale tools. In the isolated walkthrough, compare the effective model tools and provider catalog with the same session in Connections.

## Parallelism

sequential

## Inputs

Use the linked design, the [coverage matrix](plan.md#coverage-at-the-starting-commit) and the evidence inputs above.

## Results

The focused orchestrator race tests passed for independent idle, busy and unsupported sessions,
two quick saves, lost responses and the queue barrier. A Go test overlay selected the MCP
tests and their test dependencies. It kept the complete production package.
The helper test reopened a durable queue item and delivered it once. It refused to replay
a dispatch whose result was uncertain. After a reload, the SQL view returned a verified catalog for one session and an explicit unverified result for another. These are separate checks. The combined native
mixed-provider UI scenario remains open.

Chromium and mobile Chrome passed the composer and Connections tests with controlled
application responses. The tests cover the draft, progress, Retry and the updated catalog.
At touch widths, the Retry check waits for the browser to render a height of at least
44 CSS pixels.
