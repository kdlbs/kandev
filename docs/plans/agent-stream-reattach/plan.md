---
created: 2026-12-06
status: done
requirements:
  - REQ-PLATFORM-RETAINED-AGENT-RECOVERY-001
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
legacy_specs: []
---

# Keep a running agent usable after a stream drop

## Overview

A remote agent can keep running after its updates stream drops. Today
lifecycle fails the turn, and a later Resume then finds the old agent still
running in the agentctl instance and the built-in MCP binding already held.
Related issue: [#4536](https://github.com/kdlbs/kandev/issues/4536).

## Scope

- Re-attach a durable updates stream after an abnormal close.
- Stop a leftover agent without stopping retained workspace tools before
  reconfiguring on Resume.
- Adopt a held built-in MCP binding that matches exactly.

## Exclusions

- Re-attach for legacy delivery, which cannot replay a lost completion.
- Changes to recovery UI, admission, or the delivery journal.

## Approach

The [restart recovery requirements](../../specs/platform/requirements/durable-restart-reconciliation.md)
define the retained-agent recovery criteria. The
[restart recovery design](../../specs/platform/system-design/durable-restart-reconciliation.md#still-running-agent-after-a-stream-drop)
defines the re-attach, stop, and adoption boundaries.

## Work order

- [x] [Task 01 – Re-attach the stream and resume a still-running agent](task-01-reattach-and-resume.md)

## Risks

A re-attach could compete with recovery or a newer startup. The exclusive,
generation-bound dial prevents a second stream and never cancels another
dial. The health monitor must follow the socket owner. Resume must stop only
the leftover agent and preserve workspace tools.

## Results

Maintainer fixes are in progress. Record post-fix validation before delivery.
