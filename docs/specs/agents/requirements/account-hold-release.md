---
status: draft
system: agents
created: 2026-12-29
owners:
  - kandev
---

# Account hold recovery

## Overview

Extend [owner release](account-blocked-classification.md#req-agents-account-block-002-owner-release) with an interface for users who can configure settings. A hold suspends one execution profile until released. A timed resource wait has separate recovery actions.

## Requirements

### REQ-AGENTS-HOLD-RELEASE-001: Release a held execution profile

**Intent** Recover a profile on desktop or phone without logs or a developer console.

#### Acceptance criteria

- **AC-AGENTS-HOLD-RELEASE-001.1:** After restart, a settings configurator shall be able to identify the held concrete profile, review provider remediation guidance and release it from Settings. Cancellation shall make no change. Success shall clear only that hold across reload and restart without resuming work, replaying input or changing credentials.
- **AC-AGENTS-HOLD-RELEASE-001.2:** Other viewers shall receive guidance to contact someone with configuration access and no release action. Unauthorized direct writes shall fail. A stale release shall distinguish an already cleared hold from success. An unavailable or failed release shall show recovery guidance without falsely claiming success.
- **AC-AGENTS-HOLD-RELEASE-001.3:** A timed wait shall retain its one-turn actions. A persisted hold shall have no countdown, Try now, automatic probe or bypass through Resume or Start fresh session. Other profiles sharing credentials shall remain unaffected.

## Exclusions

No new release authority, credential repair, automatic retry, routing default change or expansion to workspace-scoped profiles.

## Implementation plans

[Work order](../../../plans/runtime-control-rollout/task-07-account-holds.md)
