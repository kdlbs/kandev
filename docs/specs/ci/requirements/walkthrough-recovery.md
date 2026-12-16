---
status: active
system: ci
created: 2026-12-15
owners: [kandev]
---

# Walkthrough generation recovery

## Overview

CI owns retry authorization during PR automation. The
[walkthrough contract](../../ui/requirements/pr-walkthrough.md) owns model
discovery, free-model eligibility, verified output, publication and reviewer
experience. Free-tier capacity behavior remains owned by
AC-UI-PR-WALKTHROUGH-001.16 and .17.

## Requirements

### REQ-CI-WALKTHROUGH-RECOVERY-001: Recover interrupted generation

**Intent:** As a maintainer I want a current PR to recover from an interrupted
runner without restarting work I cancelled or exposing outdated PR context.

#### Acceptance criteria

- **AC-CI-WALKTHROUGH-RECOVERY-001.1:** After a failed first run with interrupted generation and no outcome report, CI shall request one fresh generation attempt for the same open, ready, authorized PR head. Verified recovery shall allow normal publication and linking.
- **AC-CI-WALKTHROUGH-RECOVERY-001.2:** CI shall skip automatic recovery for cancelled runs, superseded or ambiguous heads, revoked access, disabled automation, duplicate deliveries after retry, later attempts, handled model errors and unrelated failures. Failed recovery shall remain visible without publishing incomplete output or starting a retry loop.

## Out of scope

Other workflows, general provider retries, cross-run quota caches, new models,
artifact reuse, timeout increases and rendered UI changes.
