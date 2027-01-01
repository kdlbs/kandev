---
created: 2026-12-26
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-011
system_design:
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
legacy_specs: []
---

# Implementation Plan: Keep workflow review offers advisory

## Overview

An agent can offer review on a handoff. The next step follows the workflow settings even when that offer becomes stale. Deliver the signal and movement changes together so an accepted signal can reach the destination.

## Scope

### In scope

- Existing and new offers, MCP responses, automatic transition and durable evidence.

### Out of scope

- New settings, UI, manual overrides, changes to human approval and live task repair.

## Decisions

The user confirmed that an agent offer cannot introduce a required check. Preserve review evidence and existing work protections. An owner may retry a refused signal after upgrade.

## Technical approach

Separate review proof validation from admission at the handler, orchestrator and SQL boundaries. Preserve the existing configured condition evaluator. Update tool help and workflow guidance.

## Tests

Extend the focused handler, transition and repository tests in Task 01. Exercise configured approval and stale ownership as negative controls.

## E2E tests

Use the public MCP and persisted workflow journey fixtures to verify one committed transition after restart. The contract is nonvisual.

## Work orders

- [x] [Task 01: Separate review evidence from completion](task-01-advisory-review.md)

## Verification results

The focused Go suite passed across six packages with SQLite and isolated PostgreSQL. SQL guard, race-enabled store conformance, public documentation validation, specification checks and diff checks passed. The wider workflow completion specifications remain drafts pending their separate package.

## Risks

A partial change could leave a silent refusal at commit time. A broad bypass could ignore configured PR requirements.
