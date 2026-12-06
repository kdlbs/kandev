---
id: "01-writer-exclusion"
title: "Exclude the writer from workflow review"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001
acceptance_criteria:
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.1
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.2
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.3
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.4
  - AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.5
system_design:
  - ../../specs/agents/system-design/native-code-review-writer-exclusion.md
---

# Task 01: Exclude the writer from workflow review

## Summary

Behind `features.reviewWriterExclusion`, read the reviewed session's writer
for a workflow-step review, skip reviewer candidates that match it at every
selection level and on dynamic fallback, and run exactly the checked model.

## In scope

- Flag: `common/config/config.go`, `runtimeflags/registry.go`,
  `profiles/profiles.yaml`, `docs/public/configuration.md`, and the web
  feature defaults.
- `internal/review/origin.go`, `runner.go`, `resolver.go`: writer identity,
  distinct resolution, and the run-scoped exclusion.
- `internal/agent/runtime/execution_candidate_filter.go` and
  `dynamic_resolver.go`: request-scoped candidate filter.
- `internal/backendapp/review_origin.go`, `review_wiring.go`: writer lookup,
  concrete re-check, and checked-model dispatch.
- `hostutility/public.go`, `lifecycle/utility.go`: profile prompts that accept
  an explicit model.

## Out of scope

Review MCP tools, an explicit local Git review source, and a per-step setting.

## Validation

`go test ./internal/review/ ./internal/backendapp/ -run 'WriterExclusion|WorkflowReview|ReviewerCandidateAllowed|OriginFromSession'`.
