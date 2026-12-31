---
id: 06-canvases-retirement
title: Superseded canvas retirement
status: cancelled
wave: 6
depends_on:
  - 03-canvases-default-on
plan: plan.md
requirements:
  - REQ-CANVASES-DEFAULT-AVAILABILITY-001
acceptance_criteria:
  - AC-CANVASES-DEFAULT-AVAILABILITY-001.2
  - AC-CANVASES-DEFAULT-AVAILABILITY-001.3
  - AC-CANVASES-DEFAULT-AVAILABILITY-001.4
  - AC-CANVASES-DEFAULT-AVAILABILITY-001.5
system_design:
  - ../../specs/canvases/system-design/default-availability.md
---

# Canvas retirement cancelled

## Summary

The administrator off switch remains supported. Do not remove the registry identity, retire its environment variable or ignore persisted opt-outs.

## Results

Cancelled before implementation. [Installation controls](../runtime-control-rollout/task-03-controls.md) supersedes this work. Task 03 of this package already shipped default-on availability.
