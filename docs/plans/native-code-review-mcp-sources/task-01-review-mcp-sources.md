---
id: "01-review-mcp-sources"
title: "Review MCP tools and local Git review sources"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002
  - REQ-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001
acceptance_criteria:
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.1
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.2
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.3
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.4
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.5
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.6
  - AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.7
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.5
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.6
system_design:
  - ../../specs/agents/system-design/native-code-review-local-source.md
  - ../../specs/agents/system-design/native-code-review-writer-exclusion.md
---

# Task 01: Review MCP tools and local Git review sources

## Summary

Behind `features.reviewMcpTools`, expose `run_code_review_kandev`,
`set_review_source_kandev`, and `get_code_review_kandev` to Kanban task
agents, accept explicit and saved local Git review sources limited to the
task's own checkouts or an operator's approved selection, and pass the MCP
caller's writer to the opt-in writer exclusion.

## In scope

- Flag: `common/config/config.go`, `runtimeflags/registry.go`,
  `profiles/profiles.yaml`, `docs/public/configuration.md`, and the web
  feature defaults.
- MCP: `mcp/profile` capability and builtin catalog, `mcp/server/task_review.go`,
  `core_registration.go`, `pkg/websocket/actions.go`, and the orchestrator
  executor capability.
- Handlers: `mcp/handlers/review.go`, `review_source.go`,
  `review_source_admission.go`, `review_mcp_origin.go`.
- Review: `review/local_source.go`, `local_git.go`, `source_admission.go`,
  `runner_source.go`, `runner.go`, `origin.go`.
- Persistence: `task/models/task_metadata_update.go`,
  `task/repository/sqlite/review_source_approval.go`,
  `task_metadata_merge.go`, `task_handoffs_cas.go`, `base_schema.go`, and
  `task/service/review_source.go`, `service_task_metadata.go`.
- Wiring: `backendapp/review_source_metadata.go`, `review_wiring.go`,
  `helpers.go`, `orchestrator.go`.

## Out of scope

Office and external MCP surfaces for the review tools, a browser UI for
selecting a source, and cross-workspace review.

## Validation

`go test ./internal/review/ ./internal/mcp/handlers/ ./internal/mcp/profile/ ./internal/mcp/server/ ./internal/runtimeflags/ ./internal/task/repository/sqlite/`.
