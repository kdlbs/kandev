---
created: 2026-12-26
status: done
requirements:
  - REQ-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002
system_design:
  - ../../specs/platform/system-design/agent-runtime-availability.md
legacy_specs: []
---

# Implementation plan: reconnect to a live adopted agentctl

A short overload must not disconnect an adopted agentctl for good. See the
[design](../../specs/platform/system-design/agent-runtime-availability.md),
"Detection and process containment".

| Work order | Outcome |
| --- | --- |
| [Task 01](task-01-suspend-and-resume.md) | Non-terminal evidence suspends the binding and a healthy server resumes it |
