---
status: draft
system: agents
created: 2026-12-24
owners:
  - kandev
---

# Copilot background events

## Overview

Copilot can report the end of a background shell through its native session
events. Without that report, a shell that ends after its turn stays listed as
running until a later shell result or the end of the process. This contract
settles it when Copilot reports the outcome.

## Requirements

### REQ-AGENTS-COPILOT-BACKGROUND-EVENTS-001: Reported shell completion

**Intent:** Settle a background shell from Copilot's own evidence.

- **AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1:** When Copilot reports that a tracked background shell completed, only that shell shall leave the running count, once. Its reported exit code shall appear in background history and on the original chat card.
- **AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.2:** The shell shall settle even when its turn has completed or was cancelled. The report alone shall not start, extend or complete a turn or release a wakeup hold.
- **AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.3:** When a report has no shell identity, names an unknown shell or another conversation, comes from a child agent, or has an unsupported form, the system shall not create or settle a job.
- **AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.4:** When the Copilot runtime does not send these reports, existing shell-result recognition shall continue unchanged.

## Exclusions

- Copilot's empty background-task change event, which identifies no job.
- Native reports other than shell completion, until their form is captured.
- Preventing a wakeup. [Wakeup hold](wakeup-hold.md) owns that behavior.

## Related contracts

- [Design](../system-design/copilot-background-events.md)
- [Agent background work](background-work.md)
