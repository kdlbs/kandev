---
created: 2026-12-02
status: implemented
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001
system_design:
  - ../../specs/agents/system-design/native-code-review-writer-exclusion.md
legacy_specs: []
---

# Implementation Plan: Native code review writer exclusion

## Overview

A workflow step's native code review can run on the same model that wrote the
change, which adds no independent signal. Add the runtime feature flag
`features.reviewWriterExclusion`, off by default, under which a workflow-step
review skips a reviewer that is the writer's profile or agent and model.

## Technical approach

The review runner reads the reviewed session's writer only for workflow-step
runs while the flag is on, and carries the exclusion on the run context. The
resolver keeps its precedence and skips writer matches. Dynamic profiles get a
request-scoped candidate filter in the profile execution resolver. The review
inference adapter re-checks the concrete profile before each attempt and
dispatches the checked model. Manual and agent reviews are unchanged.

## Work orders

- [x] [Task 01: Exclude the writer from workflow review](task-01-writer-exclusion.md)
