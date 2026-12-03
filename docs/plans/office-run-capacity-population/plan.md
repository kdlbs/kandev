---
created: 2026-12-03
status: implemented
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
legacy_specs: []
---

# Implementation Plan: Count taskless Office runs in session capacity

## Overview

The session ceiling counts task sessions in `STARTING` or `RUNNING` state.
Taskless Office runs start an agent process through the Office run-session
launcher and are tracked in `office_run_sessions`, not `task_sessions`. The
ceiling therefore could not see them: with every slot held by Office runs, a
new task launch was still admitted, and under the all-execution policy their
grades were missing from the grade counts.

This plan adds one population source for live Office run sessions. It keeps
the existing admission owner, lock, reservations and replay unchanged.

## Delivery order and dependencies

One PR slice with no dependent PR.

- [Implementation and verification](task-01-count-office-run-sessions.md)

## Scope and risks

In scope: counting preparing and running Office run sessions in the total and
grade population, under both capacity policies.

Out of scope: admitting or deferring the Office launch itself against the
ceiling, native review or utility inference capacity, and queue ordering
across launch sources. Office still bounds its own claims with the existing
per-agent ceiling.

Risk: under the all-execution policy an Office agent without an explicit grade
now reports missing configuration, the same rule that already applies to task
sessions without a grade.

## Verification strategy

Focused orchestrator and backendapp tests for the new source, plus the
existing ceiling and grade capacity tests in the touched packages.
