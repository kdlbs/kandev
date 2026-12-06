---
created: 2026-12-03
status: implemented
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002
  - REQ-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001
system_design:
  - ../../specs/agents/system-design/native-code-review-local-source.md
  - ../../specs/agents/system-design/native-code-review-writer-exclusion.md
legacy_specs: []
---

# Implementation Plan: Native code review MCP tools and local sources

## Overview

A task agent can publish review findings, but it cannot start a native review,
read review results, or point a review at a backend-local checkout outside the
task workspace, such as a gate-slot worktree. Add the runtime feature flag
`features.reviewMcpTools`, off by default, under which Kanban task agents get
three review MCP tools and reviews can read explicit or saved local Git
sources. A manual review an agent starts through MCP also takes part in the
existing opt-in writer exclusion.

## Technical approach

The flag adds an MCP profile capability, like `features.canvases`, registers
the source setter, and wires a source lookup into the review runner. The
runner collects an explicit source first, or the session workspace with the
saved source as a fallback. Every caller-supplied path is admitted against the
task's registered repositories and local session checkouts, and pinned to its
Git common directory and root. An operator-selected external checkout is
stored with a server-owned approval and rechecked at collection. The MCP
handler passes the caller's writer as `RunRequest.Origin`, which the runner
uses only when `features.reviewWriterExclusion` is on.

## Work orders

- [x] [Task 01: Review MCP tools and local Git review sources](task-01-review-mcp-sources.md)
