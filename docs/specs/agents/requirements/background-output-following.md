---
status: active
system: agents
created: 2026-12-29
owners:
  - kandev
---

# Background output following

## Overview

Users watch a running job while switching between its tab and the chat. This
extends the output view in [background work](background-work.md).

## Requirements

### REQ-AGENTS-BACKGROUND-OUTPUT-001: Follow the newest output

**Intent:** Show the newest output without a manual scroll.

- **AC-AGENTS-BACKGROUND-OUTPUT-001.1:** While auto-scroll is on and the view is visible, each output update shall bring the newest line into view without lagging behind.
- **AC-AGENTS-BACKGROUND-OUTPUT-001.2:** When output arrived while the view was hidden and auto-scroll is on, showing the view shall bring the newest line into view, even if the job has ended.
- **AC-AGENTS-BACKGROUND-OUTPUT-001.3:** When no output arrived while the view was hidden, or auto-scroll is off, showing the view shall keep its scroll position.

## Exclusions

The phone drawer has no auto-scroll control and keeps its current behavior.
