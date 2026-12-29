---
id: "02-current-workspace"
title: "Read the current task workspace for local review"
status: done
wave: 2
depends_on: ["01-local-source-fallback"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001
acceptance_criteria:
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.5
system_design:
  - ../../specs/agents/system-design/native-code-review-recovery.md
---

# Task 02: Read the current task workspace

## Summary

The local review fallback read the session's persisted worktree paths. After a
task environment moves or is inherited, those paths can point at a stale or
missing checkout while the agent works elsewhere. Read the session's current
admitted workspace instead, the same one a workspace-only execution would use.

## In scope

- `internal/agent/runtime/lifecycle/session_workspace_inspection.go`: read-only
  inspection that reuses workspace admission, checkout validation, and the
  repository path resolution of a workspace execution.
- `internal/backendapp/review_local_workspace.go` and
  `review_local_source.go`: use the inspected view, keep task/session identity
  and the local-only restriction, and keep persisted paths only when no
  inspector is wired.
- `internal/backendapp/review_wiring.go`: wire the lifecycle manager.

## Out of scope

Repairing, starting, moving, or creating a workspace. A caller-supplied path.

## Validation

`go test ./internal/backendapp/ -run 'LocalReviewReadsCurrentWorkspace|ReviewLocal|ReviewAgentctl'`.
