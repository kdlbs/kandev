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

The session ceiling counts task sessions in `STARTING` or `RUNNING` state and
Office run attempts in `preparing` or `running` state. Office stores these
attempts in `office_run_sessions`, not `task_sessions`. Without this source,
the ceiling could admit a task launch when Office runs already filled its limit.
The all-execution policy also missed their grades.

This plan adds one source for live Office attempts. It keeps the existing
admission owner, lock, reservations and replay. It also preserves known task
ownership when the Office source is unreadable and keeps failed attempts counted
until runtime cleanup and row settlement are confirmed.

## Delivery order and dependencies

One PR slice with no dependent PR.

- [Implementation and verification](task-01-count-office-run-sessions.md)

## Scope and risks

In scope: counting live Office run sessions in total population under both
policies, loading grades only under the all-execution policy, preserving known
task ownership on optional-source errors, and retaining unsettled attempts.

Out of scope: admitting or deferring the Office launch itself against the
ceiling, native review or utility inference capacity, and queue ordering
across launch sources. Office still bounds its own claims with the existing
per-agent ceiling.

Risk: under the all-execution policy an Office agent without an explicit grade
now reports missing configuration, the same rule that already applies to task
sessions without a grade.

## Verification strategy

Focused orchestrator, backendapp, Office scheduler and Office service tests
cover source errors, attempt cleanup, fallback prevention and existing capacity
behavior. Specification validation covers the updated requirements and designs.
