---
id: "01-env-file-service"
title: "Env file parser and service"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 01: Env file parser and service

## Summary

Add a pure dotenv line editor and an agentctl env file service with list and
edit HTTP routes, as defined in
[Env file service](../../specs/workspaces/system-design/task-environment-manager.md#env-file-service).

## In scope

- `envfile` package: parse lines (entry, `export`, quotes, comments, blank,
  multiline, unparsed), `set`/`remove` ops, render preserving untouched bytes.
- `WorkspaceTracker`/manager env file service: discovery walk, skip list,
  limits, `worktree`/`shared`/`external` classification against a new
  `EnvFileSourceRoots` allowlist, `git ls-files` tracked flag, SHA-256.
- Edit: re-resolve target, `expected_sha256` check, temp file + rename in the
  target directory, mode preserved, symlink preserved.
- agentctl routes `GET /api/v1/workspace/env-files` and
  `POST /api/v1/workspace/env-files/edit`, and the instance config field
  `env_file_source_roots`.

## Out of scope

Backend client, WS actions, lifecycle population of the roots (Task 02), UI.

## Acceptance

1. Parser round-trips arbitrary files byte-for-byte with no ops, and `set` /
   `remove` change only the targeted lines (AC-005.3, AC-005.4 multiline flag).
2. Discovery returns ignored `.env*` files, honors skip list and limits with
   `truncated`, and classifies regular, in-root symlink, out-of-root symlink,
   and broken symlink correctly; external files carry no entries (AC-005.1,
   AC-005.2, AC-005.4).
3. Edit rejects a stale hash without writing, rejects non-discovered and
   external paths, and writes a shared target while keeping the link
   (AC-005.5).

## Verification

```bash
cd apps/backend
go test -trimpath ./internal/agentctl/envfile/... -count=1
go test -trimpath ./internal/agentctl/server/process -run 'EnvFile' -count=1
go test -trimpath ./internal/agentctl/server/api -run 'EnvFile' -count=1
```

## Likely files

- `apps/backend/internal/agentctl/envfile/envfile.go` (+ test)
- `apps/backend/internal/agentctl/server/process/workspace_env_files.go` (+ test)
- `apps/backend/internal/agentctl/server/api/workspace_env_files.go` (+ test)
- `apps/backend/internal/agentctl/server/instance/instance.go`, `manager.go`
- `apps/backend/internal/agentctl/server/process/manager.go` (roots setter)

## Risks

Containment: shared writes must use the canonical target and stay inside an
`EnvFileSourceRoots` entry; do not widen `resolveSafePath`. Respect the Go
function-length and complexity limits in `apps/backend/AGENTS.md`.

## Results

- The parser moved to `apps/backend/internal/agentctl/envfile/` so the wire
  types in `internal/agentctl/types` do not import a server package.
- Shared classification reuses agentctl's live workspace source roots, which
  already contain each repository's main checkout; the planned
  `EnvFileSourceRoots` field and launch plumbing were not needed. Shared files
  report their canonical `link_target`.
- agentctl responses identify files by `repository_name` (agentctl does not
  know repository IDs); the web client maps names to attached repositories.
- RED: envfile and route tests failed to compile / returned 404 before the
  implementation. GREEN: all three verification commands pass;
  `scripts/lint-go-changed` reports 0 issues.
