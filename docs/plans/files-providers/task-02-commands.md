---
id: "02-commands"
specification_version: 1
title: "Guard host intents and settle writes"
status: pending
wave: 2
depends_on: ["01-projection"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-FILES-002
acceptance_criteria:
  - AC-PLUGINS-FILES-002.1
  - AC-PLUGINS-FILES-002.2
  - AC-PLUGINS-FILES-002.3
system_design:
  - ../../specs/plugins/system-design/files-providers.md
---

# Task 02 — Guard host intents and settle writes

## Summary

Connect the controller to host effects and executor checks. Prove settlement before exposing writes.

## In scope

Bind lease and operation status to server context. Preserve existing prompts and route successful rename through the editor adapter. Exercise local and remote execution.

## Out of scope

Direct path access, provider-owned prompts and viewer replacement.

## Acceptance

  - Allowed actions use the correct target. Denied actions never reach the effect.
  - Only authorized confirmed items change. Each result agrees with disk.
  - One rename settles in original scope. Unknown outcomes never replay.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/lib/ws/workspace-files.ts",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/web/components/task/files-controller.ts",
    "apps/web/components/task/file-browser-tree-reader.ts",
    "apps/web/components/task/file-browser-data.ts",
    "apps/web/components/task/file-browser-search.ts",
    "apps/web/components/task/file-browser-tree-cache.ts",
    "apps/backend/internal/agent/handlers/files_commands.go",
    "apps/backend/internal/agent/handlers/files_commands_test.go",
    "apps/backend/internal/plugins/approval_service.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/files_commands_test.go",
    "apps/web/components/task/files-intents.ts",
    "apps/web/components/task/files-intents.test.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-move.ts",
    "apps/web/hooks/use-file-operations.ts"
  ],
  "scenarios": [
    {
      "id": "intents",
      "ac": [
        "AC-PLUGINS-FILES-002.1"
      ],
      "owner": "02-commands",
      "setup": "Seed multi-root selection and read-only actor",
      "action": "Dispatch each local and host action then revoke rights",
      "expected": "Allowed actions use the correct target. Denied actions never reach the effect.",
      "check": "files-intents.test.ts checks exact arguments and zero calls on denial.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "guards",
      "ac": [
        "AC-PLUGINS-FILES-002.2"
      ],
      "owner": "02-commands",
      "setup": "Pause prompts on local and remote roots",
      "action": "Swap a symlink, recreate an ID, change policy, cancel upload and attempt self-move and mixed bulk delete",
      "expected": "Only authorized confirmed items change. Each result agrees with disk.",
      "check": "TestFilesCommands compares source, destination and outside-root bytes before and after each case.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "settle",
      "ac": [
        "AC-PLUGINS-FILES-002.3"
      ],
      "owner": "02-commands",
      "setup": "Dirty file and admitted rename",
      "action": "Drop reply, retire view, repeat request, query status and expire ledger",
      "expected": "One rename settles in original scope. Unknown outcomes never replay.",
      "check": "TestFilesCommands counts executor dispatches and independently reads disk. files-intents.test.ts checks dirty tab binding.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

A delayed delete could hit a recreated file. Pause after approval and replace the target before commit. Fail closed if executor identity or outcome tracking is unavailable.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/agent/handlers ./internal/agentctl/server/process -run TestFilesCommands)
(cd apps/web && pnpm exec vitest run components/task/files-intents.test.ts)
```

Retain commands, exact input revisions, assertions and observed outcomes
with hashes under the private run directory. Reconcile inputs with actual
files before evidence capture. This checkpoint covers a nonvisual contract.

## Files likely touched

  - `apps/packages/plugin-sdk/src/index.ts`
  - `apps/web/lib/ws/workspace-files.ts`
  - `apps/backend/internal/agent/handlers/workspace_file_handlers.go`
  - `apps/web/components/task/files-controller.ts`
  - `apps/web/components/task/file-browser-tree-reader.ts`
  - `apps/web/components/task/file-browser-data.ts`
  - `apps/web/components/task/file-browser-search.ts`
  - `apps/web/components/task/file-browser-tree-cache.ts`
  - `apps/backend/internal/agent/handlers/files_commands.go`
  - `apps/backend/internal/agent/handlers/files_commands_test.go`
  - `apps/backend/internal/plugins/approval_service.go`
  - `apps/backend/internal/agentctl/server/process/workspace_files.go`
  - `apps/backend/internal/agentctl/server/process/files_commands_test.go`
  - `apps/web/components/task/files-intents.ts`
  - `apps/web/components/task/files-intents.test.ts`
  - `apps/web/components/task/file-browser-actions.ts`
  - `apps/web/components/task/file-browser-move.ts`
  - `apps/web/hooks/use-file-operations.ts`

## Dependencies

01-projection. Apply the [entry gates](plan.md#decisions).

## Risks

A delayed delete could hit a recreated file.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/files-providers.md),
[design](../../specs/plugins/system-design/files-providers.md) and scenario inputs above.

## Results

Pending.
