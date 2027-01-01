---
created: 2026-12-31
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-012
system_design:
  - ../../specs/agents/system-design/background-work-omp.md
legacy_specs: []
---

# Implementation plan for recovery after background reports

## Overview

A background job can report during a later prompt. The backend then took the prompt
that launched the job as the one to recover. After a connection loss it found that
prompt settled and did not attach to the running one.

## Technical approach

Background events no longer set the recovered submission, with and without durable
delivery. The event and its receipt keep the submission of the launch prompt.

## Out of scope

- Recovery on connections without durable delivery. They keep their disconnect handling.
- Tool updates and other event types.

## Work orders

- [x] [Task 01 Keep recovery on the current prompt](task-01-recovery-owner.md)

## Verification strategy

Lifecycle tests deliver both background event types of an earlier prompt, and then
recover against submissions that answer by their ID.

## Risks

- Every agent with background events uses this path. Other live events and adoption
  after a backend restart still set the submission.
