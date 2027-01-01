---
id: "03-env-file-git-status"
title: "Env file Git status"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.8
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 03: Env file Git status

## Summary

Report whether Git ignores each untracked worktree env file.
Design: [Git status](../../specs/workspaces/system-design/task-environment-manager.md#git-status).

## In scope

- `ignore_status` on `EnvFileInfo`: `ignored`, `not_ignored`,
  `not_applicable`, or `unknown`.
- One `git check-ignore -z --stdin --non-matching --verbose` per repository
  root for untracked `worktree` files.
- Web type update; a missing field reads as `unknown`.

## Out of scope

Rendering the warning (Task 05).

## Acceptance

1. In a test repository, an untracked `.env` matched by `.gitignore` is
   `ignored`, an unmatched `.env.local` is `not_ignored`, a tracked
   `.env.example` and a linked file are `not_applicable`.
2. With Git unavailable, discovery still succeeds and reports `unknown`.

## Verification

```bash
cd apps/backend && go test ./internal/agentctl/server/process/ -run 'EnvFile' -count=1
cd apps/backend && go test ./internal/agentctl/server/api/ -run 'EnvFile' -count=1
bash scripts/lint-go-changed <changed-go-files>
```

## Likely files

- `apps/backend/internal/agentctl/server/process/workspace_env_files.go` (+ tests)
- `apps/backend/internal/agentctl/types/env_files.go`
- `apps/web/lib/types/` env file type

## Risks

`check-ignore` exits 1 when no path matches; treat exit 1 as success.

## Results

- `git check-ignore -z --stdin --verbose --non-matching` sets `ignore_status`
  on discovery and edit; exit code 1 (nothing ignored) is accepted. Tests
  cover ignored, not ignored, unknown without Git, and the edit response.
